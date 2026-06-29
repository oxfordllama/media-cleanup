package analysis

import (
	"fmt"
	"sort"
	"strings"

	"github.com/oxfordllama/media-cleanup/scanner"
)

// writeUnwatchedList writes a sorted list of unwatched items to the builder.
func writeUnwatchedList(b *strings.Builder, items []Unwatched, emptyMsg string, sortBy string, showPlays bool) {
	if len(items) == 0 {
		b.WriteString(fmt.Sprintf("  ✅ %s\n", emptyMsg))
		return
	}
	sorted := make([]Unwatched, len(items))
	copy(sorted, items)
	if sortBy == "date" {
		sort.Slice(sorted, func(i, j int) bool { return sorted[i].AddedDays > sorted[j].AddedDays })
	} else {
		sort.Slice(sorted, func(i, j int) bool { return sorted[i].Size > sorted[j].Size })
	}
	for _, u := range sorted {
		sizeStr := "unknown size"
		if u.Size > 0 {
			sizeStr = scanner.FormatSize(u.Size)
		}
		if showPlays {
			b.WriteString(fmt.Sprintf("  • %s (%s, %d plays, added %d days ago)\n", u.Title, sizeStr, u.PlayCount, u.AddedDays))
		} else {
			b.WriteString(fmt.Sprintf("  • %s (%s, added %d days ago)\n", u.Title, sizeStr, u.AddedDays))
		}
	}
}

// FormatReport produces a human-readable report string.
func FormatReport(r *Report) string {
	var b strings.Builder

	b.WriteString("═══════════════════════════════════════════════════════════════\n")
	b.WriteString("  MEDIA CLEANUP REPORT\n")
	b.WriteString(fmt.Sprintf("  Generated: %s\n", r.GeneratedAt))
	b.WriteString("═══════════════════════════════════════════════════════════════\n\n")

	// Summary
	b.WriteString("📊 SUMMARY\n")
	b.WriteString(fmt.Sprintf("  Total movies in Radarr:    %d\n", r.Stats.TotalMovies))
	b.WriteString(fmt.Sprintf("  Total series in Sonarr:    %d\n", r.Stats.TotalSeries))
	b.WriteString(fmt.Sprintf("  Total torrents in rTorrent: %d\n", r.Stats.TotalTorrents))
	b.WriteString(fmt.Sprintf("  Estimated reclaimable:     %s\n", r.Stats.FormattedReclaim))
	b.WriteString("\n")

	// Download orphans
	b.WriteString(fmt.Sprintf("📁 DOWNLOAD ORPHANS (%d items, %s)\n",
		r.Stats.DownloadOrphans, scanner.FormatSize(r.Stats.DownloadOrphanSize)))
	b.WriteString("  Files in completed dir NOT hardlinked to Movies/TV Shows library:\n")
	if len(r.DownloadOrphans) == 0 {
		b.WriteString("  ✅ None found!\n")
	} else {
		// Sort by size descending
		sorted := make([]Orphan, len(r.DownloadOrphans))
		copy(sorted, r.DownloadOrphans)
		sort.Slice(sorted, func(i, j int) bool { return sorted[i].Size > sorted[j].Size })
		for _, o := range sorted {
			b.WriteString(fmt.Sprintf("  • [%s] %s (%s)\n", o.Type, o.Name, scanner.FormatSize(o.Size)))
		}
	}
	b.WriteString("\n")

	// Abandoned downloads (not in rTorrent at all)
	b.WriteString(fmt.Sprintf("👻 ABANDONED DOWNLOADS (%d items, %s)\n",
		r.Stats.AbandonedDownloads, scanner.FormatSize(r.Stats.AbandonedDownloadSize)))
	b.WriteString("  Files in completed dir NOT tracked by rTorrent (truly abandoned):\n")
	if len(r.AbandonedDownloads) == 0 {
		b.WriteString("  ✅ None found!\n")
	} else {
		sorted := make([]Orphan, len(r.AbandonedDownloads))
		copy(sorted, r.AbandonedDownloads)
		sort.Slice(sorted, func(i, j int) bool { return sorted[i].Size > sorted[j].Size })
		for _, o := range sorted {
			b.WriteString(fmt.Sprintf("  • [%s] %s (%s)\n", o.Type, o.Name, scanner.FormatSize(o.Size)))
		}
	}
	b.WriteString("\n")

	// Library orphans
	b.WriteString(fmt.Sprintf("📚 LIBRARY ORPHANS (%d items, %s)\n",
		r.Stats.LibraryOrphans, scanner.FormatSize(r.Stats.LibraryOrphanSize)))
	b.WriteString("  Folders in Movies/TV dirs NOT tracked by Sonarr/Radarr:\n")
	if len(r.LibraryOrphans) == 0 {
		b.WriteString("  ✅ None found!\n")
	} else {
		sorted := make([]Orphan, len(r.LibraryOrphans))
		copy(sorted, r.LibraryOrphans)
		sort.Slice(sorted, func(i, j int) bool { return sorted[i].Size > sorted[j].Size })
		for _, o := range sorted {
			b.WriteString(fmt.Sprintf("  • [%s] %s (%s)\n", o.Type, o.Name, scanner.FormatSize(o.Size)))
		}
	}
	b.WriteString("\n")

	// Missing files
	b.WriteString(fmt.Sprintf("❌ MISSING FILES (%d)\n", r.Stats.MissingFiles))
	b.WriteString("  Sonarr/Radarr entries whose files don't exist on disk:\n")
	if len(r.MissingFiles) == 0 {
		b.WriteString("  ✅ None found!\n")
	} else {
		for _, m := range r.MissingFiles {
			b.WriteString(fmt.Sprintf("  • [%s] %s\n    Path: %s\n", m.Source, m.Title, m.Path))
		}
	}
	b.WriteString("\n")

	// Stale torrents
	b.WriteString(fmt.Sprintf("🧟 STALE TORRENTS (%d)\n", r.Stats.StaleTorrents))
	b.WriteString("  Torrents in rTorrent whose files no longer exist:\n")
	if len(r.StaleTorrents) == 0 {
		b.WriteString("  ✅ None found!\n")
	} else {
		for _, t := range r.StaleTorrents {
			b.WriteString(fmt.Sprintf("  • %s (%s)\n    Hash: %s\n    Path: %s\n",
				t.Name, scanner.FormatSize(t.Size), t.Hash, t.Path))
		}
	}
	b.WriteString("\n")

	// Movie duplicates
	b.WriteString(fmt.Sprintf("🎬 MOVIE DUPLICATES (%d)\n", r.Stats.MovieDuplicates))
	if len(r.MovieDuplicates) == 0 {
		b.WriteString("  ✅ None found!\n")
	} else {
		for _, d := range r.MovieDuplicates {
			b.WriteString(fmt.Sprintf("  • %s (%d copies):\n", d.Title, len(d.Copies)))
			for _, c := range d.Copies {
				b.WriteString(fmt.Sprintf("    - %s [%s] %s\n", scanner.FormatSize(c.Size), c.Quality, c.Path))
			}
		}
	}
	b.WriteString("\n")

	// TV duplicates
	b.WriteString(fmt.Sprintf("📺 TV DUPLICATES (%d)\n", r.Stats.TVDuplicates))
	if len(r.TVDuplicates) == 0 {
		b.WriteString("  ✅ None found!\n")
	} else {
		for _, d := range r.TVDuplicates {
			b.WriteString(fmt.Sprintf("  • %s (%d copies):\n", d.Title, len(d.Copies)))
			for _, c := range d.Copies {
				b.WriteString(fmt.Sprintf("    - %s [%s] %s\n", scanner.FormatSize(c.Size), c.Quality, c.Path))
			}
		}
	}
	b.WriteString("\n")

	// Non-hardlinked
	b.WriteString(fmt.Sprintf("🔗 NON-HARDLINKED FILES (%d items, %s wasted)\n",
		r.Stats.NonHardlinked, scanner.FormatSize(r.Stats.NonHardlinkedSize)))
	b.WriteString("  Files in completed dir that ALSO exist in library but aren't hardlinked:\n")
	if len(r.NonHardlinked) == 0 {
		b.WriteString("  ✅ None found!\n")
	} else {
		sorted := make([]NonHardlink, len(r.NonHardlinked))
		copy(sorted, r.NonHardlinked)
		sort.Slice(sorted, func(i, j int) bool { return sorted[i].Size > sorted[j].Size })
		for _, nh := range sorted {
			b.WriteString(fmt.Sprintf("  • %s (%s)\n    Completed: %s\n    Library:   %s\n",
				nh.Name, scanner.FormatSize(nh.Size), nh.CompletedPath, nh.LibraryPath))
		}
	}
	b.WriteString("\n")

	// Never watched movies
	b.WriteString(fmt.Sprintf("🚫 UNDER-WATCHED MOVIES (%d items, %s)\n",
		r.Stats.NeverWatchedMovies, scanner.FormatSize(r.Stats.NeverWatchedMovieSize)))
	if r.MaxPlaysMovies > 0 {
		b.WriteString(fmt.Sprintf("  Movies with %d or fewer plays:\n", r.MaxPlaysMovies))
	} else {
		b.WriteString("  Movies that have NEVER been played:\n")
	}
	writeUnwatchedList(&b, r.NeverWatchedMovies, "All movies have been watched at least once!", r.UnwatchedSort, r.MaxPlaysMovies > 0)
	b.WriteString("\n")

	// Never watched shows
	b.WriteString(fmt.Sprintf("🚫 UNDER-WATCHED SHOWS (%d items, %s)\n",
		r.Stats.NeverWatchedShows, scanner.FormatSize(r.Stats.NeverWatchedShowSize)))
	if r.MaxPlaysShows > 0 {
		b.WriteString(fmt.Sprintf("  Shows with %d or fewer plays:\n", r.MaxPlaysShows))
	} else {
		b.WriteString("  Shows that have NEVER been played:\n")
	}
	writeUnwatchedList(&b, r.NeverWatchedShows, "All shows have been watched at least once!", r.UnwatchedSort, r.MaxPlaysShows > 0)
	b.WriteString("\n")

	// Stale movies
	b.WriteString(fmt.Sprintf("💤 STALE MOVIES (%d items, %s)\n",
		r.Stats.StaleMovies, scanner.FormatSize(r.Stats.StaleMovieSize)))
	b.WriteString("  Movies watched but not in the configured window:\n")
	writeUnwatchedList(&b, r.StaleMovies, "No stale movies!", r.UnwatchedSort, true)
	b.WriteString("\n")

	// Stale shows
	b.WriteString(fmt.Sprintf("💤 STALE SHOWS (%d items, %s)\n",
		r.Stats.StaleShows, scanner.FormatSize(r.Stats.StaleShowSize)))
	b.WriteString("  Shows watched but not in the configured window:\n")
	writeUnwatchedList(&b, r.StaleShows, "No stale shows!", r.UnwatchedSort, true)
	b.WriteString("\n")

	b.WriteString("═══════════════════════════════════════════════════════════════\n")
	b.WriteString(fmt.Sprintf("  💾 Estimated reclaimable space: %s\n", r.Stats.FormattedReclaim))
	b.WriteString("  (orphans + non-hardlinked + smaller duplicates)\n")
	b.WriteString("═══════════════════════════════════════════════════════════════\n")

	return b.String()
}
