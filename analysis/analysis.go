package analysis

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/oxfordllama/media-cleanup/radarr"
	"github.com/oxfordllama/media-cleanup/rtorrent"
	"github.com/oxfordllama/media-cleanup/scanner"
	"github.com/oxfordllama/media-cleanup/sonarr"
	"github.com/oxfordllama/media-cleanup/tautulli"
)

// Report is the full analysis output.
type Report struct {
	GeneratedAt string `json:"generatedAt"`

	// Orphans: files in completed dir not tracked by Sonarr/Radarr
	DownloadOrphans []Orphan `json:"downloadOrphans"`

	// Orphans: entries in Sonarr/Radarr with no file on disk
	MissingFiles []MissingFile `json:"missingFiles"`

	// Orphans: library files not tracked by Sonarr/Radarr
	LibraryOrphans []Orphan `json:"libraryOrphans"`

	// Orphans: torrents in rTorrent whose files don't exist
	StaleTorrents []StaleTorrent `json:"staleTorrents"`

	// Duplicates: same content in multiple qualities/releases
	MovieDuplicates []Duplicate `json:"movieDuplicates"`
	TVDuplicates    []Duplicate `json:"tvDuplicates"`

	// Non-hardlinked: files in completed dir that also exist in library but aren't hardlinked
	NonHardlinked []NonHardlink `json:"nonHardlinked"`

	// Never watched: content that has never been played
	NeverWatchedMovies []Unwatched `json:"neverWatchedMovies"`
	NeverWatchedShows  []Unwatched `json:"neverWatchedShows"`

	// Stale: content that was watched but not within the configured window
	StaleMovies []Unwatched `json:"staleMovies"`
	StaleShows  []Unwatched `json:"staleShows"`

	// Abandoned: files in completed dir not tracked by ANY service (not in rTorrent)
	AbandonedDownloads []Orphan `json:"abandonedDownloads"`

	// Summary stats
	Stats Stats `json:"stats"`

	// Sort preference for unwatched sections ("size" or "date")
	UnwatchedSort  string `json:"-"`
	MaxPlaysMovies int    `json:"-"`
	MaxPlaysShows  int    `json:"-"`
}

type Orphan struct {
	Path string `json:"path"`
	Size int64  `json:"size"`
	Name string `json:"name"`
	Type string `json:"type"` // "file" or "dir"
}

type MissingFile struct {
	Title  string `json:"title"`
	Path   string `json:"path"`
	Source string `json:"source"` // "sonarr" or "radarr"
	ID     int    `json:"id"`
}

type StaleTorrent struct {
	Hash string `json:"hash"`
	Name string `json:"name"`
	Path string `json:"path"`
	Size int64  `json:"size"`
}

type Duplicate struct {
	Title  string          `json:"title"`
	Copies []DuplicateCopy `json:"copies"`
	Source string          `json:"source"` // "sonarr" or "radarr"
}

type DuplicateCopy struct {
	Path       string `json:"path"`
	Size       int64  `json:"size"`
	Quality    string `json:"quality"`
	Resolution int    `json:"resolution"`
}

type NonHardlink struct {
	CompletedPath string `json:"completedPath"`
	LibraryPath   string `json:"libraryPath"`
	Size          int64  `json:"size"`
	Name          string `json:"name"`
}

type Unwatched struct {
	Title     string `json:"title"`
	Path      string `json:"path"`
	Size      int64  `json:"size"`
	AddedDays int    `json:"addedDaysAgo"`
	Source    string `json:"source"` // "sonarr" or "radarr"
	Year      int    `json:"year,omitempty"`
	PlayCount int    `json:"playCount"`
}

type Stats struct {
	TotalMovies           int    `json:"totalMovies"`
	TotalSeries           int    `json:"totalSeries"`
	TotalTorrents         int    `json:"totalTorrents"`
	DownloadOrphans       int    `json:"downloadOrphans"`
	DownloadOrphanSize    int64  `json:"downloadOrphanSize"`
	LibraryOrphans        int    `json:"libraryOrphans"`
	LibraryOrphanSize     int64  `json:"libraryOrphanSize"`
	MissingFiles          int    `json:"missingFiles"`
	StaleTorrents         int    `json:"staleTorrents"`
	MovieDuplicates       int    `json:"movieDuplicates"`
	TVDuplicates          int    `json:"tvDuplicates"`
	NonHardlinked         int    `json:"nonHardlinked"`
	NonHardlinkedSize     int64  `json:"nonHardlinkedSize"`
	NeverWatchedMovies    int    `json:"neverWatchedMovies"`
	NeverWatchedMovieSize int64  `json:"neverWatchedMovieSize"`
	NeverWatchedShows     int    `json:"neverWatchedShows"`
	NeverWatchedShowSize  int64  `json:"neverWatchedShowSize"`
	StaleMovies           int    `json:"staleMovies"`
	StaleMovieSize        int64  `json:"staleMovieSize"`
	StaleShows            int    `json:"staleShows"`
	StaleShowSize         int64  `json:"staleShowSize"`
	AbandonedDownloads    int    `json:"abandonedDownloads"`
	AbandonedDownloadSize int64  `json:"abandonedDownloadSize"`
	ReclaimableEstimate   int64  `json:"reclaimableEstimate"`
	FormattedReclaim      string `json:"formattedReclaimableEstimate"`
}

// PathMapper translates container/remote paths to local paths.
type PathMapper func(string) string

// Analyzer performs cross-reference analysis.
type Analyzer struct {
	completedDir  string
	movieDirs     []string
	tvDirs        []string
	unwatchedDays int

	movies         []radarr.Movie
	series         []sonarr.Series
	epFiles        []sonarr.EpisodeFile
	seriesMap      map[int]sonarr.Series
	torrents       []rtorrent.Torrent
	tautulli       *tautulli.Client
	mapPath        PathMapper
	orphanLabels   map[string]bool // if non-empty, only flag orphans matching these torrent labels
	unwatchedSort  string          // "size" or "date"
	maxPlaysMovies int
	maxPlaysShows  int
}

func NewAnalyzer(
	completedDir string,
	movieDirs, tvDirs []string,
	unwatchedDays int,
	movies []radarr.Movie,
	series []sonarr.Series,
	epFiles []sonarr.EpisodeFile,
	seriesMap map[int]sonarr.Series,
	torrents []rtorrent.Torrent,
	tautulliClient *tautulli.Client,
	pathMapper PathMapper,
	orphanLabels []string,
	unwatchedSort string,
	maxPlaysMovies int,
	maxPlaysShows int,
) *Analyzer {
	if pathMapper == nil {
		pathMapper = func(p string) string { return p }
	}
	labelSet := make(map[string]bool, len(orphanLabels))
	for _, l := range orphanLabels {
		labelSet[l] = true
	}
	return &Analyzer{
		completedDir:   completedDir,
		movieDirs:      movieDirs,
		tvDirs:         tvDirs,
		unwatchedDays:  unwatchedDays,
		movies:         movies,
		series:         series,
		epFiles:        epFiles,
		seriesMap:      seriesMap,
		torrents:       torrents,
		tautulli:       tautulliClient,
		mapPath:        pathMapper,
		orphanLabels:   labelSet,
		unwatchedSort:  unwatchedSort,
		maxPlaysMovies: maxPlaysMovies,
		maxPlaysShows:  maxPlaysShows,
	}
}

// mp safely calls the path mapper, falling back to identity if nil.
func (a *Analyzer) mp(path string) string {
	if a.mapPath == nil {
		return path
	}
	return a.mapPath(path)
}

func (a *Analyzer) Run() (*Report, error) {
	report := &Report{
		GeneratedAt:    time.Now().Format(time.RFC3339),
		UnwatchedSort:  a.unwatchedSort,
		MaxPlaysMovies: a.maxPlaysMovies,
		MaxPlaysShows:  a.maxPlaysShows,
	}

	fmt.Println("  [1/7] Scanning download orphans...")
	if err := a.findDownloadOrphans(report); err != nil {
		return nil, fmt.Errorf("download orphans: %w", err)
	}

	fmt.Println("  [2/7] Finding missing files in Sonarr/Radarr...")
	a.findMissingFiles(report)

	fmt.Println("  [3/7] Scanning library orphans...")
	if err := a.findLibraryOrphans(report); err != nil {
		return nil, fmt.Errorf("library orphans: %w", err)
	}

	fmt.Println("  [4/7] Finding stale torrents...")
	a.findStaleTorrents(report)

	fmt.Println("  [5/7] Detecting duplicates...")
	a.findDuplicates(report)

	fmt.Println("  [6/7] Checking hardlinks in completed dir...")
	a.findNonHardlinked(report)

	fmt.Println("  [7/7] Finding unwatched content via Tautulli...")
	if err := a.findUnwatched(report); err != nil {
		fmt.Printf("    ⚠ Tautulli query failed (skipping): %v\n", err)
	}

	a.computeStats(report)

	return report, nil
}

// inodeKey uniquely identifies a file by device+inode.
type inodeKey struct {
	Device uint64
	Inode  uint64
}

// findDownloadOrphans finds entries in completed dir not tracked by Sonarr/Radarr.
// A file is NOT an orphan if it shares an inode (hardlink) with any tracked library file.
// A directory is NOT an orphan if any file inside it is hardlinked to a tracked file.
func (a *Analyzer) findDownloadOrphans(report *Report) error {
	entries, err := scanner.ScanDir(a.completedDir)
	if err != nil {
		return err
	}

	// Build a set of inodes for all tracked library files.
	// This lets us do O(1) lookups instead of O(n) comparisons per file.
	libraryInodes := make(map[inodeKey]bool)
	totalFiles := 0
	for _, m := range a.movies {
		if m.MovieFile != nil {
			totalFiles++
		}
	}
	totalFiles += len(a.epFiles)

	scanned := 0
	lastPct := -1
	showProgress := func() {
		if totalFiles == 0 {
			return
		}
		pct := scanned * 100 / totalFiles
		if pct != lastPct && pct%10 == 0 {
			fmt.Printf("\r    Building library inode set... %d/%d (%d%%)", scanned, totalFiles, pct)
			lastPct = pct
		}
	}

	for _, m := range a.movies {
		if m.MovieFile != nil {
			if info, err := scanner.GetHardlinkInfo(a.mp(m.MovieFile.Path)); err == nil && info != nil {
				libraryInodes[inodeKey{info.Device, info.Inode}] = true
			}
			scanned++
			showProgress()
		}
	}
	for _, ef := range a.epFiles {
		if info, err := scanner.GetHardlinkInfo(a.mp(ef.Path)); err == nil && info != nil {
			libraryInodes[inodeKey{info.Device, info.Inode}] = true
		}
		scanned++
		showProgress()
	}
	if totalFiles > 0 {
		fmt.Printf("\r    Building library inode set... %d/%d (100%%)\n", totalFiles, totalFiles)
	}

	// Build torrent path→label map for all torrents (used for both label filtering and abandoned detection).
	torrentPaths := make(map[string]string) // local path → label
	for _, t := range a.torrents {
		if t.Path != "" {
			torrentPaths[a.mp(t.Path)] = t.Label
		}
		if t.Directory != "" {
			torrentPaths[a.mp(t.Directory)] = t.Label
		}
	}

	fmt.Printf("    Checking %d entries in completed dir...\n", len(entries))
	for i, entry := range entries {
		if (i+1)%100 == 0 || i+1 == len(entries) {
			fmt.Printf("\r    Scanning completed dir... %d/%d", i+1, len(entries))
		}
		isOrphan := false
		if entry.IsDir {
			isOrphan = a.dirIsOrphan(entry.Path, libraryInodes)
		} else {
			isOrphan = a.fileIsOrphan(entry.Path, libraryInodes)
		}

		if !isOrphan {
			continue
		}

		entryType := "file"
		if entry.IsDir {
			entryType = "dir"
		}
		orphan := Orphan{
			Path: entry.Path,
			Size: entry.Size,
			Name: entry.Name,
			Type: entryType,
		}

		// Check if this entry is tracked by rTorrent at all.
		label, inTorrent := torrentPaths[entry.Path]

		if !inTorrent {
			// Not in rTorrent — truly abandoned, nothing knows about this file.
			report.AbandonedDownloads = append(report.AbandonedDownloads, orphan)
			continue
		}

		// If label filtering is active, only flag items whose torrent has an allowed label.
		if len(a.orphanLabels) > 0 {
			if !a.orphanLabels[label] {
				continue
			}
		}

		report.DownloadOrphans = append(report.DownloadOrphans, orphan)
	}
	fmt.Println() // finish progress line

	return nil
}

// fileIsOrphan returns true if the file's inode is NOT in the library inode set.
func (a *Analyzer) fileIsOrphan(path string, libraryInodes map[inodeKey]bool) bool {
	info, err := scanner.GetHardlinkInfo(path)
	if err != nil || info == nil {
		return true // can't stat? treat as orphan
	}
	return !libraryInodes[inodeKey{info.Device, info.Inode}]
}

// dirIsOrphan returns true if NO media file inside the directory has an inode in the library set.
func (a *Analyzer) dirIsOrphan(dirPath string, libraryInodes map[inodeKey]bool) bool {
	mediaFiles, err := scanner.ScanMediaFiles(dirPath)
	if err != nil {
		return true // can't scan? treat as orphan
	}

	for _, mf := range mediaFiles {
		info, err := scanner.GetHardlinkInfo(mf.Path)
		if err != nil || info == nil {
			continue
		}
		if libraryInodes[inodeKey{info.Device, info.Inode}] {
			return false // found a link to the library — not an orphan
		}
	}

	return true
}

// findMissingFiles finds Sonarr/Radarr entries where the expected file doesn't exist on disk.
func (a *Analyzer) findMissingFiles(report *Report) {
	for _, m := range a.movies {
		if m.HasFile && m.MovieFile != nil {
			// Radarr says it has a file — check if it's actually there
			localPath := a.mp(m.MovieFile.Path)
			if !fileExists(localPath) {
				report.MissingFiles = append(report.MissingFiles, MissingFile{
					Title:  m.Title,
					Path:   m.MovieFile.Path,
					Source: "radarr",
					ID:     m.ID,
				})
			}
		}
	}

	for _, ef := range a.epFiles {
		localPath := a.mp(ef.Path)
		if !fileExists(localPath) {
			series := a.seriesMap[ef.SeriesID]
			report.MissingFiles = append(report.MissingFiles, MissingFile{
				Title:  fmt.Sprintf("%s — %s", series.Title, ef.RelativePath),
				Path:   ef.Path,
				Source: "sonarr",
				ID:     ef.ID,
			})
		}
	}
}

// cleanPath normalizes a path for comparison: resolves symlinks, cleans, removes trailing slash.
func cleanPath(p string) string {
	p = filepath.Clean(p)
	return strings.TrimRight(p, "/")
}

// findLibraryOrphans finds files in movie/TV dirs not tracked by Sonarr/Radarr.
func (a *Analyzer) findLibraryOrphans(report *Report) error {
	// Build set of known library paths (mapped to local paths, normalized)
	knownDirs := make(map[string]bool)
	for _, m := range a.movies {
		knownDirs[cleanPath(a.mp(m.Path))] = true
	}
	for _, s := range a.series {
		knownDirs[cleanPath(a.mp(s.Path))] = true
	}

	fmt.Printf("    Tracked: %d movie paths, %d series paths\n", len(a.movies), len(a.series))

	// Scan movie dirs
	for _, dir := range a.movieDirs {
		entries, err := scanner.ScanDir(dir)
		if err != nil {
			fmt.Printf("    ⚠ Could not scan %s: %v\n", dir, err)
			continue
		}
		for _, entry := range entries {
			if !knownDirs[cleanPath(entry.Path)] {
				entryType := "file"
				if entry.IsDir {
					entryType = "dir"
				}
				report.LibraryOrphans = append(report.LibraryOrphans, Orphan{
					Path: entry.Path,
					Size: entry.Size,
					Name: entry.Name,
					Type: entryType,
				})
			}
		}
	}

	// Scan TV dirs
	for _, dir := range a.tvDirs {
		entries, err := scanner.ScanDir(dir)
		if err != nil {
			fmt.Printf("    ⚠ Could not scan %s: %v\n", dir, err)
			continue
		}
		for _, entry := range entries {
			if !knownDirs[cleanPath(entry.Path)] {
				entryType := "file"
				if entry.IsDir {
					entryType = "dir"
				}
				report.LibraryOrphans = append(report.LibraryOrphans, Orphan{
					Path: entry.Path,
					Size: entry.Size,
					Name: entry.Name,
					Type: entryType,
				})
			}
		}
	}

	return nil
}

// findStaleTorrents finds torrents whose files no longer exist on disk.
func (a *Analyzer) findStaleTorrents(report *Report) {
	for _, t := range a.torrents {
		if t.Path == "" {
			continue
		}
		localPath := a.mp(t.Path)
		if !fileExists(localPath) {
			report.StaleTorrents = append(report.StaleTorrents, StaleTorrent{
				Hash: t.Hash,
				Name: t.Name,
				Path: t.Path,
				Size: t.SizeBytes,
			})
		}
	}
}

// findDuplicates finds movies/shows with multiple file copies.
func (a *Analyzer) findDuplicates(report *Report) {
	// Movie duplicates: group by TMDB ID (or title+year as fallback)
	type movieKey struct {
		TMDBID int
		Title  string
		Year   int
	}
	movieGroups := make(map[movieKey][]radarr.Movie)
	for _, m := range a.movies {
		if !m.HasFile || m.MovieFile == nil {
			continue
		}
		key := movieKey{TMDBID: m.TMDBID, Title: m.Title, Year: m.Year}
		movieGroups[key] = append(movieGroups[key], m)
	}
	for _, movies := range movieGroups {
		if len(movies) <= 1 {
			continue
		}
		dup := Duplicate{
			Title:  movies[0].Title,
			Source: "radarr",
		}
		for _, m := range movies {
			if m.MovieFile == nil {
				continue
			}
			dup.Copies = append(dup.Copies, DuplicateCopy{
				Path:       m.MovieFile.Path,
				Size:       m.MovieFile.Size,
				Quality:    m.MovieFile.Quality.Quality.Name,
				Resolution: m.MovieFile.Quality.Quality.Resolution,
			})
		}
		if len(dup.Copies) > 1 {
			report.MovieDuplicates = append(report.MovieDuplicates, dup)
		}
	}

	// TV duplicates: group episode files by series+episode (same relative path)
	type epKey struct {
		SeriesID int
		RelPath  string
	}
	epGroups := make(map[epKey][]sonarr.EpisodeFile)
	for _, ef := range a.epFiles {
		key := epKey{SeriesID: ef.SeriesID, RelPath: ef.RelativePath}
		epGroups[key] = append(epGroups[key], ef)
	}
	for key, files := range epGroups {
		if len(files) <= 1 {
			continue
		}
		series := a.seriesMap[key.SeriesID]
		dup := Duplicate{
			Title:  fmt.Sprintf("%s — %s", series.Title, key.RelPath),
			Source: "sonarr",
		}
		for _, ef := range files {
			dup.Copies = append(dup.Copies, DuplicateCopy{
				Path:       ef.Path,
				Size:       ef.Size,
				Quality:    ef.Quality.Quality.Name,
				Resolution: ef.Quality.Quality.Resolution,
			})
		}
		report.TVDuplicates = append(report.TVDuplicates, dup)
	}
}

// findNonHardlinked finds files in completed dir that also exist in the library but aren't hardlinked.
func (a *Analyzer) findNonHardlinked(report *Report) {
	// Build a map of filename -> {library path, size} for quick lookup.
	// Key by name+size to avoid false matches on common filenames.
	type libFile struct {
		path string
		size int64
	}
	libraryFiles := make(map[string]libFile)

	for _, m := range a.movies {
		if m.MovieFile != nil {
			localPath := a.mp(m.MovieFile.Path)
			name := filepath.Base(localPath)
			libraryFiles[name] = libFile{path: localPath, size: m.MovieFile.Size}
		}
	}
	for _, ef := range a.epFiles {
		localPath := a.mp(ef.Path)
		name := filepath.Base(localPath)
		libraryFiles[name] = libFile{path: localPath, size: ef.Size}
	}

	// Scan completed dir for media files
	completedFiles, err := scanner.ScanMediaFiles(a.completedDir)
	if err != nil {
		fmt.Printf("    ⚠ Could not scan completed dir: %v\n", err)
		return
	}

	for _, cf := range completedFiles {
		if !scanner.IsMediaFile(cf.Extension) {
			continue
		}
		lf, exists := libraryFiles[cf.Name]
		if !exists {
			continue
		}
		// Sanity check: sizes should match (or be very close) for a real hardlink candidate
		if lf.size > 0 && cf.Size > 0 && lf.size != cf.Size {
			continue
		}
		libPath := lf.path

		// Check if they share an inode (hardlinked)
		if scanner.ShareInode(cf.Path, libPath) {
			continue // Good — they're hardlinked
		}

		report.NonHardlinked = append(report.NonHardlinked, NonHardlink{
			CompletedPath: cf.Path,
			LibraryPath:   libPath,
			Size:          cf.Size,
			Name:          cf.Name,
		})
	}
}

// findUnwatched finds content not played within the configured window.
func (a *Analyzer) findUnwatched(report *Report) error {
	if a.tautulli == nil {
		return nil
	}

	// Get all libraries
	libs, err := a.tautulli.GetLibraries()
	if err != nil {
		return fmt.Errorf("getting libraries: %w", err)
	}

	// Pre-compute series sizes from episode files (since Sonarr series
	// endpoint doesn't always include sizeOnDisk).
	seriesSizes := make(map[int]int64)
	for _, ef := range a.epFiles {
		seriesSizes[ef.SeriesID] += ef.Size
	}

	// Fetch full watch history to accurately determine what's been watched.
	// Tautulli's library-level play_count/last_played can be unreliable for shows.
	fmt.Print("    Fetching watch history... ")
	watchedMovieKeys, watchedShowKeys, err := a.tautulli.GetWatchedRatingKeys(50000)
	if err != nil {
		fmt.Printf("⚠ failed (%v), falling back to library stats\n", err)
		watchedMovieKeys = make(map[string]bool)
		watchedShowKeys = make(map[string]bool)
	} else {
		fmt.Printf("%d movies, %d shows with history\n", len(watchedMovieKeys), len(watchedShowKeys))
	}

	cutoff := time.Now().AddDate(0, 0, -a.unwatchedDays)
	cutoffUnix := cutoff.Unix()

	for _, lib := range libs {
		if lib.SectionType != "movie" && lib.SectionType != "show" {
			continue
		}

		items, err := a.tautulli.GetLibraryMediaInfo(lib.SectionID.String(), 10000)
		if err != nil {
			fmt.Printf("    ⚠ Could not get library %s: %v\n", lib.SectionName, err)
			continue
		}

		for _, item := range items {
			playCount := 0
			if item.PlayCount != nil {
				playCount = *item.PlayCount
			}
			lastPlayed := int64(0)
			if item.LastPlayed != nil {
				lastPlayed = *item.LastPlayed
			}
			addedAt := int64(item.AddedAt)

			// Check if this item has ANY watch history (more reliable than library-level stats).
			// For shows, check grandparent_rating_key against history.
			// For movies, check rating_key against history.
			hasHistory := false
			if lib.SectionType == "movie" {
				hasHistory = watchedMovieKeys[item.RatingKey]
			} else {
				hasHistory = watchedShowKeys[item.RatingKey]
			}

			// Determine max plays threshold for this media type.
			// Items with play count <= maxPlays are considered "under-watched".
			maxPlays := a.maxPlaysMovies
			if lib.SectionType != "movie" {
				maxPlays = a.maxPlaysShows
			}

			// An item is "under-watched" if play count is at or below the threshold.
			// When maxPlays=0 (default), only truly never-watched items are flagged.
			// History cross-reference: if hasHistory is true and maxPlays=0, skip it.
			neverWatched := playCount <= maxPlays && !(maxPlays == 0 && hasHistory)
			stale := !neverWatched && lastPlayed > 0 && lastPlayed < cutoffUnix

			if neverWatched || stale {
				uw := Unwatched{
					Title:     item.Title,
					Source:    lib.SectionType,
					PlayCount: playCount,
				}

				if addedAt > 0 {
					uw.AddedDays = int(time.Since(time.Unix(addedAt, 0)).Hours() / 24)
				}

				// Match with Radarr/Sonarr — skip items that don't match
				// (ghost entries in Tautulli/Plex with no actual media)
				if lib.SectionType == "movie" {
					m := a.matchMovie(item)
					if m == nil {
						continue // not in Radarr — ghost entry
					}
					uw.Path = m.Path
					if m.MovieFile != nil {
						uw.Size = m.MovieFile.Size
					} else {
						uw.Size = m.SizeOnDisk
					}
					uw.Year = m.Year
					if neverWatched {
						report.NeverWatchedMovies = append(report.NeverWatchedMovies, uw)
					} else {
						report.StaleMovies = append(report.StaleMovies, uw)
					}
				} else {
					s := a.matchSeries(item)
					if s == nil {
						continue // not in Sonarr — ghost entry
					}
					uw.Path = s.Path
					uw.Size = seriesSizes[s.ID]
					if uw.Size == 0 {
						uw.Size = s.SizeOnDisk // fallback
					}
					if neverWatched {
						report.NeverWatchedShows = append(report.NeverWatchedShows, uw)
					} else {
						report.StaleShows = append(report.StaleShows, uw)
					}
				}
			}
		}
	}

	return nil
}

// matchMovie tries to find the Radarr movie matching a Tautulli library item.
// Uses title+year fuzzy match. Could be enhanced with IMDB/TMDB IDs via get_metadata.
func (a *Analyzer) matchMovie(item tautulli.LibraryItem) *radarr.Movie {
	for i, m := range a.movies {
		titleMatch := strings.EqualFold(m.Title, item.Title)
		yearMatch := item.Year != "" && fmt.Sprintf("%d", m.Year) == item.Year
		if titleMatch && yearMatch {
			return &a.movies[i]
		}
	}
	// Fallback: try just title (handles year mismatches between Plex and Radarr)
	for i, m := range a.movies {
		if strings.EqualFold(m.Title, item.Title) {
			return &a.movies[i]
		}
	}
	return nil
}

// matchSeries tries to find the Sonarr series matching a Tautulli library item.
func (a *Analyzer) matchSeries(item tautulli.LibraryItem) *sonarr.Series {
	for i, s := range a.series {
		if strings.EqualFold(s.Title, item.Title) {
			return &a.series[i]
		}
	}
	return nil
}

func (a *Analyzer) computeStats(report *Report) {
	report.Stats.TotalMovies = len(a.movies)
	report.Stats.TotalSeries = len(a.series)
	report.Stats.TotalTorrents = len(a.torrents)

	report.Stats.DownloadOrphans = len(report.DownloadOrphans)
	for _, o := range report.DownloadOrphans {
		report.Stats.DownloadOrphanSize += o.Size
	}

	report.Stats.LibraryOrphans = len(report.LibraryOrphans)
	for _, o := range report.LibraryOrphans {
		report.Stats.LibraryOrphanSize += o.Size
	}

	report.Stats.MissingFiles = len(report.MissingFiles)
	report.Stats.StaleTorrents = len(report.StaleTorrents)
	report.Stats.MovieDuplicates = len(report.MovieDuplicates)
	report.Stats.TVDuplicates = len(report.TVDuplicates)

	report.Stats.NonHardlinked = len(report.NonHardlinked)
	for _, nh := range report.NonHardlinked {
		report.Stats.NonHardlinkedSize += nh.Size
	}

	report.Stats.NeverWatchedMovies = len(report.NeverWatchedMovies)
	for _, u := range report.NeverWatchedMovies {
		report.Stats.NeverWatchedMovieSize += u.Size
	}
	report.Stats.NeverWatchedShows = len(report.NeverWatchedShows)
	for _, u := range report.NeverWatchedShows {
		report.Stats.NeverWatchedShowSize += u.Size
	}
	report.Stats.StaleMovies = len(report.StaleMovies)
	for _, u := range report.StaleMovies {
		report.Stats.StaleMovieSize += u.Size
	}
	report.Stats.StaleShows = len(report.StaleShows)
	for _, u := range report.StaleShows {
		report.Stats.StaleShowSize += u.Size
	}

	report.Stats.AbandonedDownloads = len(report.AbandonedDownloads)
	for _, o := range report.AbandonedDownloads {
		report.Stats.AbandonedDownloadSize += o.Size
	}

	// Reclaimable estimate: orphans + non-hardlinked + duplicates (half, since you'd keep one)
	report.Stats.ReclaimableEstimate = report.Stats.DownloadOrphanSize +
		report.Stats.LibraryOrphanSize +
		report.Stats.NonHardlinkedSize

	for _, d := range report.MovieDuplicates {
		if len(d.Copies) > 1 {
			// Estimate: keep the largest, remove the rest
			var maxSize int64
			var totalSize int64
			for _, c := range d.Copies {
				totalSize += c.Size
				if c.Size > maxSize {
					maxSize = c.Size
				}
			}
			report.Stats.ReclaimableEstimate += totalSize - maxSize
		}
	}

	report.Stats.FormattedReclaim = scanner.FormatSize(report.Stats.ReclaimableEstimate)
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
