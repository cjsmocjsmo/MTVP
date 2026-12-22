package server

import (
	"database/sql"
	"encoding/json"
	"log"
	"mtvp/setup"
	"net/http"
	"os"
	"strings"
	"time"
)

var updateSem = make(chan struct{}, 1)

func writeJSON(w http.ResponseWriter, status int, payload interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeJSONError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]interface{}{
		"status":  "error",
		"message": message,
	})
}

func authorizeUpdateRequest(r *http.Request) (bool, string) {
	requiredToken := strings.TrimSpace(os.Getenv("MTVGO_UPDATE_TOKEN"))
	if requiredToken == "" {
		return true, ""
	}
	requestToken := strings.TrimSpace(r.Header.Get("X-Update-Token"))
	if requestToken == "" {
		requestToken = strings.TrimSpace(r.URL.Query().Get("token"))
	}
	if requestToken == "" {
		return false, "missing update token; provide X-Update-Token header or token query parameter"
	}
	if requestToken != requiredToken {
		return false, "invalid update token"
	}
	return true, ""
}

func updateHandler(db *sql.DB, scope setup.SyncScope, name string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		log.Printf("[%s] update request started method=%s remote=%s", name, r.Method, r.RemoteAddr)
		if r.Method != http.MethodGet && r.Method != http.MethodPost {
			writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		if ok, reason := authorizeUpdateRequest(r); !ok {
			writeJSONError(w, http.StatusUnauthorized, reason)
			return
		}
		select {
		case updateSem <- struct{}{}:
			defer func() { <-updateSem }()
		default:
			writeJSONError(w, http.StatusConflict, "update already in progress")
			return
		}

		result, err := setup.Sync(db, scope)
		if err != nil {
			log.Printf("[%s] update failed: %v", name, err)
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}

		summary := map[string]interface{}{"images": result.Images}
		payload := map[string]interface{}{
			"status": "ok", "method": r.Method, "duration": time.Since(start).String(),
			"summary": summary,
		}
		if scope&setup.SyncMovies != 0 {
			summary["movies"] = result.Movies
			payload["moviesInserted"] = result.Movies.Inserted
		}
		if scope&setup.SyncTV != 0 {
			summary["tvshows"] = result.TVShows
			payload["tvshowsInserted"] = result.TVShows.Inserted
		}
		if scope&setup.SyncVideos != 0 {
			summary["videos"] = result.Videos
			payload["videosInserted"] = result.Videos.Inserted
		}
		log.Printf("[%s] update completed duration=%s result=%+v", name, time.Since(start), result)
		writeJSON(w, http.StatusOK, payload)
	}
}

func UpdateHandler(db *sql.DB) http.HandlerFunc {
	return updateHandler(db, setup.SyncAll, "UpdateHandler")
}

func MovUpdateHandler(db *sql.DB) http.HandlerFunc {
	return updateHandler(db, setup.SyncMovies, "MovUpdateHandler")
}

func TVUpdateHandler(db *sql.DB) http.HandlerFunc {
	return updateHandler(db, setup.SyncTV, "TVUpdateHandler")
}
