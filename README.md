# media-cleanup

A single-binary tool that cross-references Sonarr, Radarr, rTorrent, and Tautulli to find orphaned files, duplicates, non-hardlinked copies, and unwatched content in your media library.

## What It Finds

| Check | Description |
|-------|-------------|
| 📁 **Download Orphans** | Files in `Downloads/completed` not hardlinked to any Sonarr/Radarr library file |
| 📚 **Library Orphans** | Folders in Movies/TV dirs not tracked by Sonarr/Radarr |
| ❌ **Missing Files** | Sonarr/Radarr entries whose files don't exist on disk |
| 🧟 **Stale Torrents** | Torrents in rTorrent whose files no longer exist |
| 🎬📺 **Duplicates** | Same content in multiple qualities/releases |
| 🔗 **Non-Hardlinked** | Files in completed dir also in library but not hardlinked (wasting space) |
| 👀 **Unwatched** | Content no one has played within a configurable window (via Tautulli) |

## Install

Download the latest binary from [Releases](https://github.com/oxfordllama/media-cleanup/releases):

```bash
chmod +x media-cleanup-linux-amd64
./media-cleanup-linux-amd64 --check-config
```

Or build from source:

```bash
go build -o media-cleanup .
```

## Quick Start

```bash
export SONARR_URL="http://localhost:8989"
export SONARR_API_KEY="your-key"
export RADARR_URL="http://localhost:7878"
export RADARR_API_KEY="your-key"
export TAUTULLI_URL="http://localhost:8181"
export TAUTULLI_API_KEY="your-key"

# Optional
export RTORRENT_URL="https://host/RPC2"
export RTORRENT_USER="user"
export RTORRENT_PASSWORD="pass"

# Verify everything is configured correctly
./media-cleanup --check-config

# Preview what data will be analyzed (no filesystem checks)
./media-cleanup --dry-run

# Run the full analysis
./media-cleanup
```

## Configuration

All configuration is via environment variables:

| Variable | Required | Default | Description |
|----------|----------|---------|-------------|
| `SONARR_URL` | ✅ | — | Sonarr base URL |
| `SONARR_API_KEY` | ✅ | — | Sonarr API key |
| `RADARR_URL` | ✅ | — | Radarr base URL |
| `RADARR_API_KEY` | ✅ | — | Radarr API key |
| `TAUTULLI_URL` | ✅ | — | Tautulli base URL |
| `TAUTULLI_API_KEY` | ✅ | — | Tautulli API key |
| `RTORRENT_URL` | — | — | rTorrent XMLRPC URL |
| `RTORRENT_USER` | — | — | rTorrent basic auth user |
| `RTORRENT_PASSWORD` | — | — | rTorrent basic auth password |
| `COMPLETED_DIR` | — | `/media/media/Downloads/completed` | Downloads completed directory |
| `MOVIE_DIRS` | — | `/media/media/Movies` | Comma-separated movie directories |
| `TV_DIRS` | — | `/media/media/TV Shows,/media/media/Anime` | Comma-separated TV directories |
| `UNWATCHED_DAYS` | — | `180` | Days threshold for "unwatched" content |
| `PATH_MAP` | — | — | Container→host path mappings (see below) |
| `ORPHAN_LABELS` | — | — | Only flag orphans matching these torrent labels (see below) |

### Path Mapping

If your *arr apps run in Docker with different mount paths than the host, use `PATH_MAP` to translate:

```bash
export PATH_MAP="/downloads=/media/media,/movies=/media/media/Movies,/tv=/media/media/TV Shows"
```

Format: `container_prefix=host_prefix` pairs, comma-separated. The tool translates all paths from Sonarr/Radarr/rTorrent before checking the filesystem. Use `--dry-run` to preview path translations.

### Orphan Label Filtering

If your completed directory contains torrents from multiple sources (Sonarr, Radarr, music trackers, etc.), you can filter orphan detection to only flag torrents with specific rTorrent labels:

```bash
export ORPHAN_LABELS="sonarr,radarr"
```

This will skip orphan detection for torrents labeled `music`, etc. Files with no matching torrent are always flagged.

## Flags

| Flag | Description |
|------|-------------|
| `--check-config` | Verify env vars, test filesystem paths, and ping all services |
| `--dry-run` | Fetch all API data and show summary, but skip filesystem analysis |
| `-json` | Output JSON instead of human-readable report |
| `-o FILE` | Write report to file instead of stdout |

## How It Works

### Orphan Detection

Download orphan detection uses **inode comparison** rather than path matching. When Sonarr/Radarr imports a torrent, it hardlinks the file from the completed directory to the library. A file in the completed directory is only flagged as an orphan if it doesn't share an inode with *any* tracked library file.

For directories in the completed dir, the tool scans all media files inside and checks if any share an inode with a library file. If none do, the entire directory is flagged as an orphan.

### Unwatched Detection

Unwatched content is identified via Tautulli's library media info. Items that have never been played (`play_count` is null) or were last played before the configured threshold are flagged. The tool matches Tautulli items to Sonarr/Radarr entries by title+year for size and path information. Series sizes are computed from the sum of episode files.

## Output

### Human-readable (default)
```bash
./media-cleanup
```

### JSON output
```bash
./media-cleanup -json
```

### Write to file
```bash
./media-cleanup -o report.txt
./media-cleanup -json -o report.json
```

## ⚠️ Read-Only

This tool **only reports** — it never deletes, moves, or modifies anything. All cleanup actions are left to you.

## License

MIT
