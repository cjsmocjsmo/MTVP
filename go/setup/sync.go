package setup

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type SyncScope uint8

const (
	SyncMovies SyncScope = 1 << iota
	SyncTV
	SyncVideos
	SyncAll = SyncMovies | SyncTV | SyncVideos
)

type SyncResult struct {
	Movies  SyncCounts `json:"movies"`
	TVShows SyncCounts `json:"tvshows"`
	Videos  SyncCounts `json:"videos"`
	Images  SyncCounts `json:"images"`
}

type SyncCounts struct {
	Scanned  int `json:"scanned"`
	Inserted int `json:"inserted"`
	Skipped  int `json:"skipped"`
	Failed   int `json:"failed"`
	Removed  int `json:"removed"`
}

type mediaScan struct {
	table, column string
	paths         []string
	insert        func(*sql.DB, []string, int) error
	result        *SyncCounts
}

type imageScan struct {
	root, thumbDir string
	paths          []string
}

// Sync scans every selected, configured directory before changing any records.
func Sync(db *sql.DB, scope SyncScope) (SyncResult, error) {
	var result SyncResult
	var media []mediaScan
	var images []imageScan
	var otherImages []imageScan

	addMedia := func(table, column, env string, exts []string, insert func(*sql.DB, []string, int) error, counts *SyncCounts) error {
		root := os.Getenv(env)
		if root == "" {
			return nil
		}
		paths, err := scanDirectory(root, exts)
		if err != nil {
			return fmt.Errorf("%s: %w", env, err)
		}
		media = append(media, mediaScan{table, column, paths, insert, counts})
		return nil
	}
	addImages := func(rootEnv, thumbEnv string) error {
		root := os.Getenv(rootEnv)
		if root == "" {
			return nil
		}
		thumbDir := os.Getenv(thumbEnv)
		if thumbDir == "" {
			return fmt.Errorf("%s must be set when %s is configured", thumbEnv, rootEnv)
		}
		paths, err := scanDirectory(root, []string{".jpg"})
		if err != nil {
			return fmt.Errorf("%s: %w", rootEnv, err)
		}
		images = append(images, imageScan{root, thumbDir, paths})
		return nil
	}

	if scope&SyncMovies != 0 {
		if err := addMedia("movies", "Path", "MTVGO_MOVIES_PATH", []string{".mp4", ".mkv", ".avi", ".mpg"}, InsertMovies, &result.Movies); err != nil {
			return result, err
		}
		if err := addImages("MTVGO_POSTER_PATH", "MTVGO_THUMBNAIL_PATH"); err != nil {
			return result, err
		}
	}
	if scope&SyncTV != 0 {
		if err := addMedia("tvshows", "Path", "MTVGO_TV_PATH", []string{".mp4", ".mkv", ".avi"}, InsertTVShows, &result.TVShows); err != nil {
			return result, err
		}
		if err := addImages("MTVGO_TV_POSTER_PATH", "MTVGO_TV_THUMBNAIL_PATH"); err != nil {
			return result, err
		}
	}
	if scope&SyncVideos != 0 {
		if err := addMedia("videos", "VidPath", "MTVGO_VIDEOS_PATH", []string{".mp4", ".mkv", ".avi"}, InsertVideos, &result.Videos); err != nil {
			return result, err
		}
	}
	if scope&SyncMovies == 0 && os.Getenv("MTVGO_POSTER_PATH") != "" && os.Getenv("MTVGO_THUMBNAIL_PATH") != "" {
		otherImages = append(otherImages, imageScan{root: os.Getenv("MTVGO_POSTER_PATH"), thumbDir: os.Getenv("MTVGO_THUMBNAIL_PATH")})
	}
	if scope&SyncTV == 0 && os.Getenv("MTVGO_TV_POSTER_PATH") != "" && os.Getenv("MTVGO_TV_THUMBNAIL_PATH") != "" {
		otherImages = append(otherImages, imageScan{root: os.Getenv("MTVGO_TV_POSTER_PATH"), thumbDir: os.Getenv("MTVGO_TV_THUMBNAIL_PATH")})
	}

	for _, scan := range media {
		if err := syncMedia(db, scan); err != nil {
			return result, fmt.Errorf("synchronize %s: %w", scan.table, err)
		}
	}
	if len(images) != 0 {
		if err := syncImages(db, images, otherImages, &result.Images); err != nil {
			return result, fmt.Errorf("synchronize images: %w", err)
		}
	}
	return result, nil
}

func scanDirectory(root string, extensions []string) ([]string, error) {
	info, err := os.Stat(root)
	if err != nil {
		return nil, fmt.Errorf("cannot access directory %s: %w", root, err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("%s is not a directory", root)
	}
	walkRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return nil, fmt.Errorf("cannot resolve directory %s: %w", root, err)
	}
	paths, err := WalkMediaDirs(walkRoot, extensions)
	if err != nil {
		return nil, fmt.Errorf("cannot scan directory %s: %w", root, err)
	}
	for i, path := range paths {
		rel, err := filepath.Rel(walkRoot, path)
		if err != nil {
			return nil, fmt.Errorf("cannot resolve scanned path %s: %w", path, err)
		}
		paths[i] = filepath.Join(root, rel)
	}
	return paths, nil
}

func syncMedia(db *sql.DB, scan mediaScan) error {
	rows, err := db.Query("SELECT " + scan.column + ", Idx FROM " + scan.table)
	if err != nil {
		return err
	}
	existing := make(map[string]bool)
	maxIdx := 0
	for rows.Next() {
		var path string
		var idx sql.NullInt64
		if err := rows.Scan(&path, &idx); err != nil {
			rows.Close()
			return err
		}
		existing[path] = true
		if idx.Valid && int(idx.Int64) > maxIdx {
			maxIdx = int(idx.Int64)
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	if err := rows.Close(); err != nil {
		return err
	}

	found := make(map[string]bool, len(scan.paths))
	var added []string
	for _, path := range scan.paths {
		found[path] = true
		if !existing[path] {
			added = append(added, path)
		}
	}
	scan.result.Scanned = len(added)
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for path := range existing {
		if found[path] {
			continue
		}
		// A path outside the current scan can still exist after a configuration change.
		info, err := os.Stat(path)
		if err == nil && !info.IsDir() {
			continue
		}
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("cannot check %s: %w", path, err)
		}
		res, err := tx.Exec("DELETE FROM "+scan.table+" WHERE "+scan.column+" = ?", path)
		if err != nil {
			return err
		}
		n, err := res.RowsAffected()
		if err != nil {
			return err
		}
		scan.result.Removed += int(n)
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	if err := scan.insert(db, added, maxIdx); err != nil {
		return err
	}
	if len(added) == 0 {
		return nil
	}
	rows, err = db.Query("SELECT " + scan.column + " FROM " + scan.table)
	if err != nil {
		return err
	}
	insertedPaths := make(map[string]bool)
	for rows.Next() {
		var path string
		if err := rows.Scan(&path); err != nil {
			rows.Close()
			return err
		}
		insertedPaths[path] = true
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	if err := rows.Close(); err != nil {
		return err
	}
	for _, path := range added {
		if !insertedPaths[path] {
			return fmt.Errorf("file %s was not inserted, possibly due to an existing ID", path)
		}
		scan.result.Inserted++
	}
	return nil
}

type imageRecord struct {
	rowID     int64
	path      string
	thumbPath string
}

func withinDir(root, path string) (bool, error) {
	root, err := filepath.Abs(root)
	if err != nil {
		return false, err
	}
	path, err = filepath.Abs(path)
	if err != nil {
		return false, err
	}
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return false, err
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)), nil
}

func syncImages(db *sql.DB, scans, otherScans []imageScan, counts *SyncCounts) error {
	rows, err := db.Query("SELECT rowid, Path, ThumbPath, Idx FROM images")
	if err != nil {
		return err
	}
	var records []imageRecord
	maxIdx := 0
	for rows.Next() {
		var record imageRecord
		var idx sql.NullInt64
		if err := rows.Scan(&record.rowID, &record.path, &record.thumbPath, &idx); err != nil {
			rows.Close()
			return err
		}
		records = append(records, record)
		if idx.Valid && int(idx.Int64) > maxIdx {
			maxIdx = int(idx.Int64)
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	if err := rows.Close(); err != nil {
		return err
	}

	type imageKey struct{ path, thumb string }
	existing := make(map[imageKey]bool)
	var remove []imageRecord
	for _, record := range records {
		managed := false
		for _, scan := range scans {
			inside, err := withinDir(scan.root, record.path)
			if err != nil {
				return err
			}
			managed = managed || inside
		}
		if managed && record.thumbPath != "" {
			for _, scan := range otherScans {
				inside, err := withinDir(scan.root, record.path)
				if err != nil {
					return err
				}
				same, err := sameFilePath(filepath.Join(scan.thumbDir, filepath.Base(record.path)), record.thumbPath)
				if err != nil {
					return err
				}
				if inside && same {
					alsoSelected := false
					for _, selected := range scans {
						selectedInside, err := withinDir(selected.root, record.path)
						if err != nil {
							return err
						}
						selectedThumb, err := sameFilePath(filepath.Join(selected.thumbDir, filepath.Base(record.path)), record.thumbPath)
						if err != nil {
							return err
						}
						alsoSelected = alsoSelected || (selectedInside && selectedThumb)
					}
					if !alsoSelected {
						managed = false
					}
				}
			}
		}
		key := imageKey{record.path, record.thumbPath}
		if managed {
			info, err := os.Stat(record.path)
			if errors.Is(err, os.ErrNotExist) || (err == nil && (info.IsDir() || existing[key])) {
				remove = append(remove, record)
				continue
			}
			if err != nil {
				return fmt.Errorf("cannot check image %s: %w", record.path, err)
			}
		}
		existing[key] = true
	}

	for _, scan := range scans {
		var added []string
		for _, path := range scan.paths {
			key := imageKey{path, filepath.Join(scan.thumbDir, filepath.Base(path))}
			if !existing[key] {
				added = append(added, path)
				existing[key] = true
			}
		}
		counts.Scanned += len(added)
		if len(added) == 0 {
			continue
		}
		if err := InsertImages(db, added, maxIdx, scan.thumbDir, os.Getenv("MTVGO_SERVER_ADDR")); err != nil {
			return err
		}
		maxIdx += len(added)
		counts.Inserted += len(added)
	}

	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, record := range remove {
		if _, err := tx.Exec("DELETE FROM images WHERE rowid = ?", record.rowID); err != nil {
			return err
		}
		counts.Removed++
	}
	rows, err = tx.Query("SELECT ThumbPath FROM images WHERE ThumbPath IS NOT NULL AND ThumbPath != ''")
	if err != nil {
		return err
	}
	var referenced []string
	for rows.Next() {
		var path string
		if err := rows.Scan(&path); err != nil {
			rows.Close()
			return err
		}
		referenced = append(referenced, path)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	if err := rows.Close(); err != nil {
		return err
	}
	for _, record := range remove {
		if record.thumbPath == "" {
			continue
		}
		shared := false
		for _, path := range referenced {
			same, err := sameFilePath(record.thumbPath, path)
			if err != nil {
				return err
			}
			shared = shared || same
		}
		if shared {
			continue
		}
		allowed := false
		for _, scan := range scans {
			same, err := sameFilePath(filepath.Join(scan.thumbDir, filepath.Base(record.path)), record.thumbPath)
			if err != nil {
				return err
			}
			allowed = allowed || same
		}
		if !allowed {
			return fmt.Errorf("thumbnail %s does not match a configured thumbnail location for %s", record.thumbPath, record.path)
		}
		if err := os.Remove(record.thumbPath); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("remove thumbnail %s: %w", record.thumbPath, err)
		}
	}
	return tx.Commit()
}

func sameFilePath(a, b string) (bool, error) {
	absA, err := filepath.Abs(a)
	if err != nil {
		return false, err
	}
	absB, err := filepath.Abs(b)
	if err != nil {
		return false, err
	}
	if absA == absB {
		return true, nil
	}
	infoA, err := os.Stat(a)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	infoB, err := os.Stat(b)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return os.SameFile(infoA, infoB), nil
}
