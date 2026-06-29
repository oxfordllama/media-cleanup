package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/oxfordllama/media-cleanup/analysis"
	"github.com/oxfordllama/media-cleanup/radarr"
	"github.com/oxfordllama/media-cleanup/rtorrent"
	"github.com/oxfordllama/media-cleanup/scanner"
	"github.com/oxfordllama/media-cleanup/sonarr"
	"github.com/oxfordllama/media-cleanup/tautulli"
)

func main() {
	jsonOutput := flag.Bool("json", false, "Output JSON instead of human-readable report")
	outputFile := flag.String("o", "", "Write report to file instead of stdout")
	checkConfig := flag.Bool("check-config", false, "Verify configuration and service connectivity, then exit")
	dryRun := flag.Bool("dry-run", false, "Fetch all data and show what would be analyzed, but skip filesystem checks")
	fix := flag.Bool("fix", false, "Generate a shell script with fix commands (use -fix-output to write to file)")
	fixOutput := flag.String("fix-output", "", "Write fix script to file instead of stdout (e.g. -fix-output fix.sh)")
	flag.Parse()

	fmt.Println("🧹 Media Cleanup Tool")
	fmt.Println()

	// Load config from environment
	cfg, err := ConfigFromEnv()
	if err != nil {
		fmt.Fprintf(os.Stderr, "❌ Configuration error: %v\n\n", err)
		printUsage()
		os.Exit(1)
	}

	if *jsonOutput {
		cfg.JSONOutput = true
	}

	// --check-config: verify config + connectivity only
	if *checkConfig {
		runCheckConfig(cfg)
		return
	}

	// --- Fetch data from all services ---
	movies, series, epFiles, seriesMap, torrents, tautulliClient := fetchAll(cfg)

	// --dry-run: show summary of fetched data + config, skip analysis
	if *dryRun {
		runDryRun(cfg, movies, series, epFiles, torrents)
		return
	}

	// Show path mappings if configured
	if len(cfg.PathMappings) > 0 {
		fmt.Println("\n🗺️  Path mappings:")
		for _, m := range cfg.PathMappings {
			fmt.Printf("  %s → %s\n", m.From, m.To)
		}
	}

	// --- Run analysis ---
	fmt.Println("\n🔍 Analyzing...")
	analyzer := analysis.NewAnalyzer(
		cfg.CompletedDir,
		cfg.MovieDirs,
		cfg.TVDirs,
		cfg.UnwatchedDays,
		movies,
		series,
		epFiles,
		seriesMap,
		torrents,
		tautulliClient,
		cfg.MapPath,
		cfg.OrphanLabels,
		cfg.UnwatchedSort,
		cfg.MaxPlaysMovies,
		cfg.MaxPlaysShows,
	)

	report, err := analyzer.Run()
	if err != nil {
		fmt.Fprintf(os.Stderr, "❌ Analysis error: %v\n", err)
		os.Exit(1)
	}

	// --- Output ---
	var output string
	if cfg.JSONOutput {
		jsonBytes, err := json.MarshalIndent(report, "", "  ")
		if err != nil {
			fmt.Fprintf(os.Stderr, "❌ JSON error: %v\n", err)
			os.Exit(1)
		}
		output = string(jsonBytes)
	} else {
		output = analysis.FormatReport(report)
	}

	if *outputFile != "" {
		if err := os.WriteFile(*outputFile, []byte(output), 0644); err != nil {
			fmt.Fprintf(os.Stderr, "❌ Error writing to %s: %v\n", *outputFile, err)
			os.Exit(1)
		}
		fmt.Printf("\n📄 Report written to %s\n", *outputFile)
	} else {
		fmt.Println()
		fmt.Print(output)
	}

	// --- Fix mode ---
	if *fix {
		fmt.Println()
		applyFixes(report, *fixOutput)
	}
}

// applyFixes outputs a shell script with fix commands.
func applyFixes(report *analysis.Report, outputFile string) {
	var b strings.Builder

	b.WriteString("#!/bin/bash\n")
	b.WriteString("# media-cleanup fix script\n")
	b.WriteString(fmt.Sprintf("# Generated: %s\n", report.GeneratedAt))
	b.WriteString("# Review carefully before running!\n")
	b.WriteString("set -euo pipefail\n\n")

	// Resolution 1: Delete abandoned downloads (not in rTorrent at all)
	b.WriteString(fmt.Sprintf("# === Abandoned Downloads (%d items, %s) ===\n",
		len(report.AbandonedDownloads), scanner.FormatSize(report.Stats.AbandonedDownloadSize)))
	b.WriteString("# Files in completed dir not tracked by rTorrent (safe to delete)\n\n")

	writeOrphanRm(&b, report.AbandonedDownloads)

	b.WriteString("\n")

	// Resolution 2: Delete download orphans (in rTorrent but not hardlinked to library)
	b.WriteString(fmt.Sprintf("# === Download Orphans (%d items, %s) ===\n",
		len(report.DownloadOrphans), scanner.FormatSize(report.Stats.DownloadOrphanSize)))
	b.WriteString("# Files in completed dir NOT hardlinked to Movies/TV Shows library\n")
	b.WriteString("# ⚠️  These may still be seeding in rTorrent — check before deleting!\n\n")

	writeOrphanRm(&b, report.DownloadOrphans)

	script := b.String()

	if outputFile != "" {
		if err := os.WriteFile(outputFile, []byte(script), 0755); err != nil {
			fmt.Fprintf(os.Stderr, "❌ Error writing fix script to %s: %v\n", outputFile, err)
			os.Exit(1)
		}
		fmt.Printf("📜 Fix script written to %s\n", outputFile)
		fmt.Println("   Review it, then run: bash", outputFile)
	} else {
		fmt.Print(script)
	}
}

func writeOrphanRm(b *strings.Builder, items []analysis.Orphan) {
	if len(items) == 0 {
		b.WriteString("# Nothing to clean up!\n")
		return
	}
	for _, item := range items {
		if item.Type == "dir" {
			b.WriteString(fmt.Sprintf("rm -rf %q  # %s\n", item.Path, scanner.FormatSize(item.Size)))
		} else {
			b.WriteString(fmt.Sprintf("rm %q  # %s\n", item.Path, scanner.FormatSize(item.Size)))
		}
	}
}

// fetchAll connects to all services and fetches data.
func fetchAll(cfg *Config) ([]radarr.Movie, []sonarr.Series, []sonarr.EpisodeFile, map[int]sonarr.Series, []rtorrent.Torrent, *tautulli.Client) {
	fmt.Println("📡 Fetching data from services...")

	// Sonarr
	fmt.Print("  Sonarr... ")
	sonarrClient := sonarr.NewClient(cfg.SonarrURL, cfg.SonarrAPIKey)
	epFiles, seriesMap, err := sonarrClient.GetAllEpisodeFiles()
	if err != nil {
		fmt.Fprintf(os.Stderr, "\n❌ Sonarr error: %v\n", err)
		os.Exit(1)
	}
	series, err := sonarrClient.GetSeries()
	if err != nil {
		fmt.Fprintf(os.Stderr, "\n❌ Sonarr series error: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("%d series, %d episode files\n", len(series), len(epFiles))

	// Radarr
	fmt.Print("  Radarr... ")
	radarrClient := radarr.NewClient(cfg.RadarrURL, cfg.RadarrAPIKey)
	movies, err := radarrClient.GetMovies()
	if err != nil {
		fmt.Fprintf(os.Stderr, "\n❌ Radarr error: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("%d movies\n", len(movies))

	// rTorrent (optional)
	var torrents []rtorrent.Torrent
	if cfg.RTorrentURL != "" {
		fmt.Print("  rTorrent... ")
		rtClient := rtorrent.NewClient(cfg.RTorrentURL, cfg.RTorrentUser, cfg.RTorrentPassword)
		torrents, err = rtClient.GetTorrents()
		if err != nil {
			fmt.Printf("⚠ rTorrent error (skipping): %v\n", err)
		} else {
			fmt.Printf("%d torrents\n", len(torrents))
		}
	} else {
		fmt.Println("  rTorrent... skipped (RTORRENT_URL not set)")
	}

	// Tautulli
	fmt.Println("  Tautulli... connected")
	tautulliClient := tautulli.NewClient(cfg.TautulliURL, cfg.TautulliAPIKey)

	return movies, series, epFiles, seriesMap, torrents, tautulliClient
}

// runCheckConfig validates configuration and tests connectivity to all services.
func runCheckConfig(cfg *Config) {
	fmt.Println("🔧 Configuration Check")
	fmt.Println()

	allOK := true

	// Show config
	fmt.Println("📋 Configuration:")
	fmt.Printf("  Sonarr URL:      %s\n", cfg.SonarrURL)
	fmt.Printf("  Radarr URL:      %s\n", cfg.RadarrURL)
	fmt.Printf("  Tautulli URL:    %s\n", cfg.TautulliURL)
	if cfg.RTorrentURL != "" {
		fmt.Printf("  rTorrent URL:    %s (user: %s)\n", cfg.RTorrentURL, cfg.RTorrentUser)
	} else {
		fmt.Println("  rTorrent URL:    (not configured)")
	}
	fmt.Printf("  Completed dir:   %s\n", cfg.CompletedDir)
	fmt.Printf("  Movie dirs:      %s\n", strings.Join(cfg.MovieDirs, ", "))
	fmt.Printf("  TV dirs:         %s\n", strings.Join(cfg.TVDirs, ", "))
	fmt.Printf("  Unwatched days:  %d\n", cfg.UnwatchedDays)
	if len(cfg.PathMappings) > 0 {
		fmt.Println("  Path mappings:")
		for _, m := range cfg.PathMappings {
			fmt.Printf("    %s → %s\n", m.From, m.To)
		}
	} else {
		fmt.Println("  Path mappings:   (none — container paths must match host)")
	}
	if len(cfg.OrphanLabels) > 0 {
		fmt.Printf("  Orphan labels:   %s\n", strings.Join(cfg.OrphanLabels, ", "))
	} else {
		fmt.Println("  Orphan labels:   (all — no filtering)")
	}
	fmt.Printf("  Unwatched sort:  %s\n", cfg.UnwatchedSort)
	fmt.Printf("  Min plays:       movies=%d, shows=%d\n", cfg.MaxPlaysMovies, cfg.MaxPlaysShows)
	fmt.Println()

	// Test filesystem
	fmt.Println("📂 Filesystem:")
	for _, dir := range append(append([]string{cfg.CompletedDir}, cfg.MovieDirs...), cfg.TVDirs...) {
		if info, err := os.Stat(dir); err != nil {
			fmt.Printf("  ❌ %s — %v\n", dir, err)
			allOK = false
		} else if !info.IsDir() {
			fmt.Printf("  ❌ %s — not a directory\n", dir)
			allOK = false
		} else {
			fmt.Printf("  ✅ %s\n", dir)
		}
	}
	fmt.Println()

	// Test Sonarr
	fmt.Print("🔌 Sonarr... ")
	sonarrClient := sonarr.NewClient(cfg.SonarrURL, cfg.SonarrAPIKey)
	if series, err := sonarrClient.GetSeries(); err != nil {
		fmt.Printf("❌ %v\n", err)
		allOK = false
	} else {
		fmt.Printf("✅ %d series\n", len(series))
	}

	// Test Radarr
	fmt.Print("🔌 Radarr... ")
	radarrClient := radarr.NewClient(cfg.RadarrURL, cfg.RadarrAPIKey)
	if movies, err := radarrClient.GetMovies(); err != nil {
		fmt.Printf("❌ %v\n", err)
		allOK = false
	} else {
		fmt.Printf("✅ %d movies\n", len(movies))
	}

	// Test Tautulli
	fmt.Print("🔌 Tautulli... ")
	tautulliClient := tautulli.NewClient(cfg.TautulliURL, cfg.TautulliAPIKey)
	if libs, err := tautulliClient.GetLibraries(); err != nil {
		fmt.Printf("❌ %v\n", err)
		allOK = false
	} else {
		fmt.Printf("✅ %d libraries\n", len(libs))
	}

	// Test rTorrent
	if cfg.RTorrentURL != "" {
		fmt.Print("🔌 rTorrent... ")
		rtClient := rtorrent.NewClient(cfg.RTorrentURL, cfg.RTorrentUser, cfg.RTorrentPassword)
		if torrents, err := rtClient.GetTorrents(); err != nil {
			fmt.Printf("❌ %v\n", err)
			allOK = false
		} else {
			fmt.Printf("✅ %d torrents\n", len(torrents))
		}
	}

	fmt.Println()
	if allOK {
		fmt.Println("✅ All checks passed!")
	} else {
		fmt.Println("⚠️  Some checks failed — see above.")
		os.Exit(1)
	}
}

// runDryRun fetches all data and shows what would be analyzed without touching the filesystem.
func runDryRun(cfg *Config, movies []radarr.Movie, series []sonarr.Series, epFiles []sonarr.EpisodeFile, torrents []rtorrent.Torrent) {
	fmt.Println("\n🏜️  Dry Run — no filesystem checks performed")
	fmt.Println()

	fmt.Println("📊 Data Summary:")
	fmt.Printf("  Movies (Radarr):          %d\n", len(movies))
	moviesWithFile := 0
	for _, m := range movies {
		if m.HasFile {
			moviesWithFile++
		}
	}
	fmt.Printf("    with files:             %d\n", moviesWithFile)
	fmt.Printf("    without files:          %d\n", len(movies)-moviesWithFile)

	fmt.Printf("  Series (Sonarr):          %d\n", len(series))
	fmt.Printf("  Episode files (Sonarr):   %d\n", len(epFiles))
	fmt.Printf("  Torrents (rTorrent):      %d\n", len(torrents))

	if len(torrents) > 0 {
		complete := 0
		active := 0
		labels := make(map[string]int)
		for _, t := range torrents {
			if t.Complete {
				complete++
			}
			if t.IsActive {
				active++
			}
			if t.Label != "" {
				labels[t.Label]++
			}
		}
		fmt.Printf("    complete:               %d\n", complete)
		fmt.Printf("    active:                 %d\n", active)
		if len(labels) > 0 {
			fmt.Println("    by label:")
			for label, count := range labels {
				fmt.Printf("      %-20s %d\n", label, count)
			}
		}
	}
	fmt.Println()

	// Show path examples
	fmt.Println("📁 Sample Paths (first 3 from each source):")
	fmt.Println("  Radarr movies:")
	for i, m := range movies {
		if i >= 3 {
			break
		}
		mapped := cfg.MapPath(m.Path)
		if mapped != m.Path {
			fmt.Printf("    %s → %s\n", m.Path, mapped)
		} else {
			fmt.Printf("    %s\n", m.Path)
		}
	}
	fmt.Println("  Sonarr series:")
	for i, s := range series {
		if i >= 3 {
			break
		}
		mapped := cfg.MapPath(s.Path)
		if mapped != s.Path {
			fmt.Printf("    %s → %s\n", s.Path, mapped)
		} else {
			fmt.Printf("    %s\n", s.Path)
		}
	}
	if len(torrents) > 0 {
		fmt.Println("  rTorrent paths:")
		for i, t := range torrents {
			if i >= 3 {
				break
			}
			mapped := cfg.MapPath(t.Path)
			if mapped != t.Path {
				fmt.Printf("    %s → %s\n", t.Path, mapped)
			} else {
				fmt.Printf("    %s\n", t.Path)
			}
		}
	}
	fmt.Println()

	// Show configured analysis dirs
	fmt.Println("🔍 Analysis would check:")
	fmt.Printf("  Completed dir: %s\n", cfg.CompletedDir)
	fmt.Printf("  Movie dirs:    %s\n", strings.Join(cfg.MovieDirs, ", "))
	fmt.Printf("  TV dirs:       %s\n", strings.Join(cfg.TVDirs, ", "))
	fmt.Printf("  Unwatched threshold: %d days\n", cfg.UnwatchedDays)
	fmt.Println()
	fmt.Println("✅ Dry run complete. Remove --dry-run to perform full analysis.")
}

func printUsage() {
	fmt.Fprintln(os.Stderr, "Required environment variables:")
	fmt.Fprintln(os.Stderr, "  SONARR_URL        - Sonarr base URL (e.g. http://localhost:8989)")
	fmt.Fprintln(os.Stderr, "  SONARR_API_KEY    - Sonarr API key")
	fmt.Fprintln(os.Stderr, "  RADARR_URL        - Radarr base URL (e.g. http://localhost:7878)")
	fmt.Fprintln(os.Stderr, "  RADARR_API_KEY    - Radarr API key")
	fmt.Fprintln(os.Stderr, "  TAUTULLI_URL      - Tautulli base URL (e.g. http://localhost:8181)")
	fmt.Fprintln(os.Stderr, "  TAUTULLI_API_KEY  - Tautulli API key")
	fmt.Fprintln(os.Stderr, "")
	fmt.Fprintln(os.Stderr, "Optional:")
	fmt.Fprintln(os.Stderr, "  RTORRENT_URL      - rTorrent XMLRPC URL (e.g. https://host/RPC2)")
	fmt.Fprintln(os.Stderr, "  RTORRENT_USER     - rTorrent basic auth user")
	fmt.Fprintln(os.Stderr, "  RTORRENT_PASSWORD - rTorrent basic auth password")
	fmt.Fprintln(os.Stderr, "  COMPLETED_DIR     - Downloads completed dir (default: /media/media/Downloads/completed)")
	fmt.Fprintln(os.Stderr, "  MOVIE_DIRS        - Comma-separated movie dirs (default: /media/media/Movies)")
	fmt.Fprintln(os.Stderr, "  TV_DIRS           - Comma-separated TV dirs (default: /media/media/TV Shows,/media/media/Anime)")
	fmt.Fprintln(os.Stderr, "  UNWATCHED_DAYS    - Days threshold for unwatched content (default: 180)")
	fmt.Fprintln(os.Stderr, "  PATH_MAP          - Container→host path mappings (e.g. /downloads=/media/media,/movies=/mnt/Movies)")
	fmt.Fprintln(os.Stderr, "  ORPHAN_LABELS     - Only flag orphans with these torrent labels (e.g. sonarr,radarr)")
	fmt.Fprintln(os.Stderr, "  UNWATCHED_SORT    - Sort unwatched/stale by 'size' (default) or 'date'")
	fmt.Fprintln(os.Stderr, "  MAX_PLAYS_MOVIES  - Max plays to flag as under-watched (default: 0 = never watched only)")
	fmt.Fprintln(os.Stderr, "  MAX_PLAYS_SHOWS   - Max plays to flag as under-watched (default: 0 = never watched only)")
}
