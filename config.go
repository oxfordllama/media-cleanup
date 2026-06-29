package main

import (
	"fmt"
	"os"
	"strconv"
	"strings"
)

// PathMapping maps a container/remote path prefix to a local path prefix.
type PathMapping struct {
	From string // container/remote prefix (e.g. "/downloads")
	To   string // local prefix (e.g. "/media/media")
}

// Config holds all configuration for the media cleanup tool.
type Config struct {
	// Sonarr
	SonarrURL    string
	SonarrAPIKey string

	// Radarr
	RadarrURL    string
	RadarrAPIKey string

	// ruTorrent / rTorrent XMLRPC
	RTorrentURL      string
	RTorrentUser     string
	RTorrentPassword string

	// Tautulli
	TautulliURL    string
	TautulliAPIKey string

	// Filesystem paths
	CompletedDir string
	MovieDirs    []string
	TVDirs       []string

	// Path mappings: translate container paths to host paths
	// Format: "container_prefix=host_prefix" (comma-separated for multiple)
	PathMappings []PathMapping

	// Analysis settings
	UnwatchedDays int  // Consider content "unwatched" if not played in this many days
	JSONOutput    bool // Output JSON instead of human-readable

	// Orphan filtering: only flag orphans whose matching torrent has one of these labels.
	// Empty means no filtering (flag all orphans).
	OrphanLabels   []string
	UnwatchedSort  string // "size" or "date"
	MaxPlaysMovies int    // flag movies with this many plays or fewer (0 = never watched only)
	MaxPlaysShows  int    // flag shows with this many plays or fewer (0 = never watched only)
}

// MapPath translates a container/remote path to a local path using configured mappings.
// Returns the original path if no mapping matches.
func (c *Config) MapPath(path string) string {
	for _, m := range c.PathMappings {
		if strings.HasPrefix(path, m.From) {
			return m.To + path[len(m.From):]
		}
	}
	return path
}

func ConfigFromEnv() (*Config, error) {
	cfg := &Config{
		SonarrURL:        getEnv("SONARR_URL", ""),
		SonarrAPIKey:     getEnv("SONARR_API_KEY", ""),
		RadarrURL:        getEnv("RADARR_URL", ""),
		RadarrAPIKey:     getEnv("RADARR_API_KEY", ""),
		RTorrentURL:      getEnv("RTORRENT_URL", ""),
		RTorrentUser:     getEnv("RTORRENT_USER", ""),
		RTorrentPassword: getEnv("RTORRENT_PASSWORD", ""),
		TautulliURL:      getEnv("TAUTULLI_URL", ""),
		TautulliAPIKey:   getEnv("TAUTULLI_API_KEY", ""),
		CompletedDir:     getEnv("COMPLETED_DIR", "/media/media/Downloads/completed"),
		UnwatchedDays:    getEnvInt("UNWATCHED_DAYS", 180),
		JSONOutput:       getEnv("JSON_OUTPUT", "false") == "true",
	}

	movieDirs := getEnv("MOVIE_DIRS", "/media/media/Movies")
	cfg.MovieDirs = strings.Split(movieDirs, ",")

	tvDirs := getEnv("TV_DIRS", "/media/media/TV Shows,/media/media/Anime")
	cfg.TVDirs = strings.Split(tvDirs, ",")

	// Parse orphan labels filter
	if labels := getEnv("ORPHAN_LABELS", ""); labels != "" {
		for _, l := range strings.Split(labels, ",") {
			l = strings.TrimSpace(l)
			if l != "" {
				cfg.OrphanLabels = append(cfg.OrphanLabels, l)
			}
		}
	}

	cfg.UnwatchedSort = strings.ToLower(getEnv("UNWATCHED_SORT", "size"))
	if cfg.UnwatchedSort != "size" && cfg.UnwatchedSort != "date" {
		cfg.UnwatchedSort = "size"
	}

	cfg.MaxPlaysMovies, _ = strconv.Atoi(getEnv("MAX_PLAYS_MOVIES", "0"))
	cfg.MaxPlaysShows, _ = strconv.Atoi(getEnv("MAX_PLAYS_SHOWS", "0"))

	// Parse path mappings: "from=to,from2=to2"
	// Example: PATH_MAP="/downloads=/media/media,/movies=/media/media/Movies,/tv=/media/media/TV Shows"
	if pathMap := getEnv("PATH_MAP", ""); pathMap != "" {
		for _, mapping := range strings.Split(pathMap, ",") {
			parts := strings.SplitN(mapping, "=", 2)
			if len(parts) == 2 && parts[0] != "" && parts[1] != "" {
				cfg.PathMappings = append(cfg.PathMappings, PathMapping{
					From: strings.TrimSpace(parts[0]),
					To:   strings.TrimSpace(parts[1]),
				})
			}
		}
	}

	// Validate required fields
	var missing []string
	if cfg.SonarrURL == "" {
		missing = append(missing, "SONARR_URL")
	}
	if cfg.SonarrAPIKey == "" {
		missing = append(missing, "SONARR_API_KEY")
	}
	if cfg.RadarrURL == "" {
		missing = append(missing, "RADARR_URL")
	}
	if cfg.RadarrAPIKey == "" {
		missing = append(missing, "RADARR_API_KEY")
	}
	if cfg.TautulliURL == "" {
		missing = append(missing, "TAUTULLI_URL")
	}
	if cfg.TautulliAPIKey == "" {
		missing = append(missing, "TAUTULLI_API_KEY")
	}

	if len(missing) > 0 {
		return nil, fmt.Errorf("missing required environment variables: %s", strings.Join(missing, ", "))
	}

	return cfg, nil
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func getEnvInt(key string, fallback int) int {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	var i int
	if _, err := fmt.Sscanf(v, "%d", &i); err != nil {
		return fallback
	}
	return i
}
