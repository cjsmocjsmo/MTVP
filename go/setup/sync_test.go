package setup

import (
	"database/sql"
	"image"
	"image/jpeg"
	"os"
	"path/filepath"
	"testing"
)

func writeTestFile(t *testing.T, path, contents string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(contents), 0644); err != nil {
		t.Fatal(err)
	}
}

func writeTestImage(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := jpeg.Encode(file, image.NewRGBA(image.Rect(0, 0, 2, 2)), nil); err != nil {
		file.Close()
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
}

func rowCount(t *testing.T, db *sql.DB, table string) int {
	t.Helper()
	var count int
	if err := db.QueryRow("SELECT COUNT(*) FROM " + table).Scan(&count); err != nil {
		t.Fatal(err)
	}
	return count
}

func configureSync(t *testing.T) string {
	t.Helper()
	base := t.TempDir()
	for env, dir := range map[string]string{
		"MTVGO_MOVIES_PATH":       "movies",
		"MTVGO_TV_PATH":           "tv",
		"MTVGO_VIDEOS_PATH":       "videos",
		"MTVGO_POSTER_PATH":       "posters",
		"MTVGO_TV_POSTER_PATH":    "tv-posters",
		"MTVGO_THUMBNAIL_PATH":    "thumbs",
		"MTVGO_TV_THUMBNAIL_PATH": "tv-thumbs",
	} {
		path := filepath.Join(base, dir)
		t.Setenv(env, path)
		if err := os.MkdirAll(path, 0755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("MTVGO_DB_PATH", filepath.Join(base, "catalog.db"))
	return base
}

func TestRunReconcilesPersistentDatabase(t *testing.T) {
	base := configureSync(t)
	movie := filepath.Join(base, "movies", "Action", "Old (2020).mp4")
	tv := filepath.Join(base, "tv", "SciFi", "Show S01E01.mkv")
	video := filepath.Join(base, "videos", "old.avi")
	poster := filepath.Join(base, "posters", "old.jpg")
	tvPoster := filepath.Join(base, "tv-posters", "show.jpg")
	writeTestFile(t, movie, "movie")
	writeTestFile(t, tv, "tv")
	writeTestFile(t, video, "video")
	writeTestImage(t, poster)
	writeTestImage(t, tvPoster)

	if err := Run(); err != nil {
		t.Fatal(err)
	}
	db, err := OpenDB(os.Getenv("MTVGO_DB_PATH"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec("INSERT INTO weather (Location) VALUES ('preserved')"); err != nil {
		t.Fatal(err)
	}
	if err := Run(); err != nil {
		t.Fatal(err)
	}
	for table, want := range map[string]int{"movies": 1, "tvshows": 1, "videos": 1, "images": 2, "weather": 1} {
		if got := rowCount(t, db, table); got != want {
			t.Fatalf("after repeated run %s: got %d, want %d", table, got, want)
		}
	}

	for _, path := range []string{movie, tv, video, poster, tvPoster} {
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
	}
	writeTestFile(t, filepath.Join(base, "movies", "Action", "New (2021).mp4"), "new movie")
	writeTestFile(t, filepath.Join(base, "tv", "SciFi", "Show S01E02.mkv"), "new tv")
	writeTestFile(t, filepath.Join(base, "videos", "new.avi"), "new video")
	writeTestImage(t, filepath.Join(base, "posters", "new.jpg"))

	if err := Run(); err != nil {
		t.Fatal(err)
	}
	for table, want := range map[string]int{"movies": 1, "tvshows": 1, "videos": 1, "images": 1, "weather": 1} {
		if got := rowCount(t, db, table); got != want {
			t.Fatalf("after reconciliation %s: got %d, want %d", table, got, want)
		}
	}
	for _, thumb := range []string{filepath.Join(base, "thumbs", "old.jpg"), filepath.Join(base, "tv-thumbs", "show.jpg")} {
		if _, err := os.Stat(thumb); !os.IsNotExist(err) {
			t.Fatalf("thumbnail %s was not removed: %v", thumb, err)
		}
	}
}

func TestSyncScanFailureDoesNotRemoveRecords(t *testing.T) {
	base := configureSync(t)
	movie := filepath.Join(base, "movies", "Action", "Old.mp4")
	writeTestFile(t, movie, "movie")
	if err := Run(); err != nil {
		t.Fatal(err)
	}
	db, err := OpenDB(os.Getenv("MTVGO_DB_PATH"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := os.Remove(movie); err != nil {
		t.Fatal(err)
	}
	t.Setenv("MTVGO_TV_POSTER_PATH", filepath.Join(base, "missing"))
	if _, err := Sync(db, SyncAll); err == nil {
		t.Fatal("expected inaccessible configured directory to fail")
	}
	if got := rowCount(t, db, "movies"); got != 1 {
		t.Fatalf("scan failure removed movie: count %d", got)
	}
}

func TestSyncKeepsVideosWithIdenticalContents(t *testing.T) {
	base := configureSync(t)
	writeTestFile(t, filepath.Join(base, "videos", "one.mp4"), "same video")
	writeTestFile(t, filepath.Join(base, "videos", "two.mp4"), "same video")
	if err := Run(); err != nil {
		t.Fatal(err)
	}
	db, err := OpenDB(os.Getenv("MTVGO_DB_PATH"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if got := rowCount(t, db, "videos"); got != 2 {
		t.Fatalf("got %d videos, want 2", got)
	}
	if err := Run(); err != nil {
		t.Fatal(err)
	}
	if got := rowCount(t, db, "videos"); got != 2 {
		t.Fatalf("repeated run: got %d videos, want 2", got)
	}
}

func TestSyncImagesKeepsSharedThumbnailAndRemovesDuplicates(t *testing.T) {
	base := configureSync(t)
	first := filepath.Join(base, "posters", "one", "shared.jpg")
	second := filepath.Join(base, "posters", "two", "shared.jpg")
	writeTestImage(t, first)
	writeTestImage(t, second)
	if err := Run(); err != nil {
		t.Fatal(err)
	}

	db, err := OpenDB(os.Getenv("MTVGO_DB_PATH"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`INSERT INTO images SELECT * FROM images WHERE Path = ?`, second); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(first); err != nil {
		t.Fatal(err)
	}
	result, err := Sync(db, SyncMovies)
	if err != nil {
		t.Fatal(err)
	}
	if got := rowCount(t, db, "images"); got != 1 || result.Images.Removed != 2 {
		t.Fatalf("images count=%d removed=%d, want 1 and 2", got, result.Images.Removed)
	}
	thumb := filepath.Join(base, "thumbs", "shared.jpg")
	file, err := os.Open(thumb)
	if err != nil {
		t.Fatalf("shared thumbnail removed: %v", err)
	}
	if _, err := jpeg.Decode(file); err != nil {
		file.Close()
		t.Fatalf("shared thumbnail is invalid: %v", err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(second); err != nil {
		t.Fatal(err)
	}
	if _, err := Sync(db, SyncMovies); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(thumb); !os.IsNotExist(err) {
		t.Fatalf("unreferenced thumbnail was not removed: %v", err)
	}
}

func TestScopedSyncPreservesOtherPosterRecordsInSharedDirectory(t *testing.T) {
	base := configureSync(t)
	t.Setenv("MTVGO_TV_POSTER_PATH", filepath.Join(base, "posters"))
	poster := filepath.Join(base, "posters", "shared.jpg")
	writeTestImage(t, poster)
	if err := Run(); err != nil {
		t.Fatal(err)
	}
	db, err := OpenDB(os.Getenv("MTVGO_DB_PATH"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := os.Remove(poster); err != nil {
		t.Fatal(err)
	}
	if _, err := Sync(db, SyncMovies); err != nil {
		t.Fatal(err)
	}
	if got := rowCount(t, db, "images"); got != 1 {
		t.Fatalf("movie sync left %d image records, want 1 TV record", got)
	}
	if _, err := os.Stat(filepath.Join(base, "tv-thumbs", "shared.jpg")); err != nil {
		t.Fatalf("movie sync removed TV thumbnail: %v", err)
	}
	if _, err := Sync(db, SyncTV); err != nil {
		t.Fatal(err)
	}
	if got := rowCount(t, db, "images"); got != 0 {
		t.Fatalf("TV sync left %d image records", got)
	}
}

func TestSyncScansSymlinkedRoot(t *testing.T) {
	base := configureSync(t)
	link := filepath.Join(base, "movie-link")
	if err := os.Symlink(filepath.Join(base, "movies"), link); err != nil {
		t.Fatal(err)
	}
	t.Setenv("MTVGO_MOVIES_PATH", link)
	writeTestFile(t, filepath.Join(base, "movies", "Action", "Movie.mp4"), "movie")
	if err := Run(); err != nil {
		t.Fatal(err)
	}
	db, err := OpenDB(os.Getenv("MTVGO_DB_PATH"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var path string
	if err := db.QueryRow("SELECT Path FROM movies").Scan(&path); err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(link, "Action", "Movie.mp4"); path != want {
		t.Fatalf("got path %s, want %s", path, want)
	}
}

func TestSyncRetainsImageRecordWhenThumbnailRemovalFails(t *testing.T) {
	base := configureSync(t)
	poster := filepath.Join(base, "posters", "poster.jpg")
	writeTestImage(t, poster)
	if err := Run(); err != nil {
		t.Fatal(err)
	}
	db, err := OpenDB(os.Getenv("MTVGO_DB_PATH"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	thumb := filepath.Join(base, "thumbs", "poster.jpg")
	if err := os.Remove(poster); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(thumb); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, filepath.Join(thumb, "block-removal"), "block")
	if _, err := Sync(db, SyncMovies); err == nil {
		t.Fatal("expected thumbnail cleanup failure")
	}
	if got := rowCount(t, db, "images"); got != 1 {
		t.Fatalf("cleanup failure removed image record: count %d", got)
	}
}
