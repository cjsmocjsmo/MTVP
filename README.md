# MTVP

MTVP is a Go-based media catalog and web UI. It scans your configured movie, TV, and video directories, stores metadata in SQLite, and serves the site plus static assets over HTTP.

## Requirements

- Go 1.19 or newer
- A writable SQLite database path
- Media directories for the content you want to import
- Thumbnail directories if you want image URLs to resolve locally

## Configuration

The application loads environment variables from `env/.env` automatically when you start it from the `go/` directory.

At minimum, set:

- `MTVGO_DB_PATH` - path to the SQLite database file
- `MTVGO_RAW_ADDR` - host address for the HTTP server, such as `127.0.0.1`
- `MTVGO_SERVER_PORT` - port for the HTTP server, such as `8090`

Common optional variables:

- `MTVGO_MOVIES_PATH` - directory of movie files
- `MTVGO_TV_PATH` - directory of TV show files
- `MTVGO_VIDEOS_PATH` - directory of general video files
- `MTVGO_POSTER_PATH` - directory containing movie poster images
- `MTVGO_TV_POSTER_PATH` - directory containing TV poster images
- `MTVGO_THUMBNAIL_PATH` - directory served at `/thumbnails/`
- `MTVGO_TV_THUMBNAIL_PATH` - directory served at `/tvthumbnails/`
- `MTVGO_UPDATE_TOKEN` - token used by update handlers, if you use them

Example `env/.env`:

```env
MTVGO_DB_PATH=/absolute/path/to/mtvp.db
MTVGO_RAW_ADDR=127.0.0.1
MTVGO_SERVER_PORT=8090
MTVGO_MOVIES_PATH=/media/movies
MTVGO_TV_PATH=/media/tv
MTVGO_VIDEOS_PATH=/media/videos
MTVGO_POSTER_PATH=/media/posters
MTVGO_TV_POSTER_PATH=/media/tv-posters
MTVGO_THUMBNAIL_PATH=/media/thumbs
MTVGO_TV_THUMBNAIL_PATH=/media/tv-thumbs
```

## Build

From the `go/` directory:

```bash
go build
```

This produces a local `mtvp` binary in the same directory.

## Run

From the `go/` directory:

```bash
./mtvp
```

You can also run it without building first:

```bash
go run .
```

The program will:

1. Load `../env/.env`
2. Open the SQLite database from `MTVGO_DB_PATH`
3. Create missing tables and synchronize configured media directories
4. Start the HTTP server on `MTVGO_RAW_ADDR:MTVGO_SERVER_PORT`

Synchronization adds new movies, TV shows, videos, and poster images, and removes
records for missing files. It also removes unreferenced generated thumbnails for
missing posters. Existing records and unrelated tables are retained. The scan
runs at startup and can also be requested using `GET` or `POST` on `/update`
(all configured media), `/movupdate` (movies and movie posters), or `/tvupdate`
(TV shows and TV posters). When `MTVGO_UPDATE_TOKEN` is configured, supply it in
the `X-Update-Token` header or the `token` query parameter.

All selected, configured source directories are scanned before database records
are removed. A missing, unreadable, or invalid configured directory causes the
scan to fail; startup exits or the update endpoint returns an error. Unconfigured
directories are skipped, and image records outside configured poster directories
are left unchanged. Poster directories require their corresponding thumbnail
directory setting. Update responses include inserted and removed counts in the
`summary` object. An error during database updates or thumbnail cleanup may leave
earlier changes in place; correct the error and rerun the scan.

## systemd service

The provided `mtvp.service` starts the compiled binary from the `go/` directory
and restarts it on failure. Before installing it, build the binary and adjust
`User`, `Group`, `WorkingDirectory`, `ExecStart`, and `RequiresMountsFor` to
match the deployment. Ensure that the service user can read `env/.env` and
the media directories, and can write the database and thumbnail directories.
Configure systemd mount dependencies for the actual media mounts: an unmounted
directory that remains accessible but appears empty cannot be distinguished
from an intentionally empty library.

Movies play through `mpv` in the desktop session of the service user, so that
user must be logged in (for example with automatic login). The unit sets
`XDG_RUNTIME_DIR=/run/user/1000` and `WAYLAND_DISPLAY=wayland-0` for a Wayland
desktop. Change them if `id -u <user>` or the socket name in that directory
differs.

After checking the unit paths, install and start it with:

```bash
sudo cp mtvp.service /etc/systemd/system/mtvp.service
sudo systemctl daemon-reload
sudo systemctl enable --now mtvp.service
sudo systemctl status mtvp.service
```

View startup, scan, and `mpv` playback errors with `journalctl -u mtvp.service`.

## Notes

- Run the application from `go/` so the relative `.env` path resolves correctly.
- If media paths are not set, the setup step skips those directories.