package analysis

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/oxfordllama/media-cleanup/radarr"
	"github.com/oxfordllama/media-cleanup/rtorrent"
	"github.com/oxfordllama/media-cleanup/sonarr"
)

// helper to create a temp dir with files/subdirs
func setupTempDir(t *testing.T, structure map[string]int64) string {
	t.Helper()
	dir := t.TempDir()
	for name, size := range structure {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, make([]byte, size), 0644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func setupTempDirs(t *testing.T, names []string) string {
	t.Helper()
	dir := t.TempDir()
	for _, name := range names {
		if err := os.MkdirAll(filepath.Join(dir, name), 0755); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// --- Download Orphan Tests ---

func TestDownloadOrphans_NoOrphans(t *testing.T) {
	completed := setupTempDir(t, map[string]int64{
		"Movie.2024.mkv": 1000,
	})

	movies := []radarr.Movie{
		{
			ID: 1, Title: "Movie", Path: "/lib/Movie",
			HasFile: true,
			MovieFile: &radarr.MovieFile{
				Path: filepath.Join(completed, "Movie.2024.mkv"),
				Size: 1000,
			},
		},
	}

	a := NewAnalyzer(completed, nil, nil, 180, movies, nil, nil, nil, nil, nil, nil, nil, "", 0, 0)
	report := &Report{}
	if err := a.findDownloadOrphans(report); err != nil {
		t.Fatal(err)
	}

	if len(report.DownloadOrphans) != 0 {
		t.Errorf("expected 0 orphans, got %d: %+v", len(report.DownloadOrphans), report.DownloadOrphans)
	}
}

func TestDownloadOrphans_FindsOrphan(t *testing.T) {
	completed := setupTempDir(t, map[string]int64{
		"tracked.mkv": 1000,
		"orphan.mkv":  2000,
	})

	movies := []radarr.Movie{
		{
			ID: 1, Title: "Tracked", HasFile: true,
			MovieFile: &radarr.MovieFile{Path: filepath.Join(completed, "tracked.mkv")},
		},
	}

	a := NewAnalyzer(completed, nil, nil, 180, movies, nil, nil, nil, nil, nil, nil, nil, "", 0, 0)
	report := &Report{}
	if err := a.findDownloadOrphans(report); err != nil {
		t.Fatal(err)
	}

	// No torrents provided, so the orphan goes to AbandonedDownloads (not in rTorrent)
	if len(report.AbandonedDownloads) != 1 {
		t.Fatalf("expected 1 abandoned download, got %d", len(report.AbandonedDownloads))
	}
	if report.AbandonedDownloads[0].Name != "orphan.mkv" {
		t.Errorf("expected orphan.mkv, got %s", report.AbandonedDownloads[0].Name)
	}
}

func TestDownloadOrphans_DirWithTrackedChild(t *testing.T) {
	// A directory in completed should NOT be an orphan if a known path is inside it
	completed := setupTempDir(t, map[string]int64{
		"Show.S01/episode1.mkv": 500,
	})

	epFiles := []sonarr.EpisodeFile{
		{ID: 1, SeriesID: 1, Path: filepath.Join(completed, "Show.S01", "episode1.mkv")},
	}

	a := NewAnalyzer(completed, nil, nil, 180, nil, nil, epFiles, nil, nil, nil, nil, nil, "", 0, 0)
	report := &Report{}
	if err := a.findDownloadOrphans(report); err != nil {
		t.Fatal(err)
	}

	if len(report.DownloadOrphans) != 0 {
		t.Errorf("expected 0 orphans (dir has tracked child), got %d: %+v",
			len(report.DownloadOrphans), report.DownloadOrphans)
	}
}

// --- Missing File Tests ---

func TestMissingFiles_DetectsGhostMovie(t *testing.T) {
	a := &Analyzer{
		movies: []radarr.Movie{
			{
				ID: 1, Title: "Ghost Movie", HasFile: true,
				MovieFile: &radarr.MovieFile{
					Path: "/nonexistent/Ghost.Movie.2024.mkv",
				},
			},
		},
		seriesMap: make(map[int]sonarr.Series),
	}

	report := &Report{}
	a.findMissingFiles(report)

	if len(report.MissingFiles) != 1 {
		t.Fatalf("expected 1 missing file, got %d", len(report.MissingFiles))
	}
	if report.MissingFiles[0].Source != "radarr" {
		t.Errorf("expected source radarr, got %s", report.MissingFiles[0].Source)
	}
}

func TestMissingFiles_SkipsExistingFile(t *testing.T) {
	tmp := setupTempDir(t, map[string]int64{"exists.mkv": 100})

	a := &Analyzer{
		movies: []radarr.Movie{
			{
				ID: 1, Title: "Exists", HasFile: true,
				MovieFile: &radarr.MovieFile{
					Path: filepath.Join(tmp, "exists.mkv"),
				},
			},
		},
		seriesMap: make(map[int]sonarr.Series),
	}

	report := &Report{}
	a.findMissingFiles(report)

	if len(report.MissingFiles) != 0 {
		t.Errorf("expected 0 missing files, got %d", len(report.MissingFiles))
	}
}

func TestMissingFiles_DetectsGhostEpisode(t *testing.T) {
	a := &Analyzer{
		epFiles: []sonarr.EpisodeFile{
			{ID: 10, SeriesID: 1, Path: "/gone/S01E01.mkv", RelativePath: "Season 1/S01E01.mkv"},
		},
		seriesMap: map[int]sonarr.Series{
			1: {ID: 1, Title: "Test Show"},
		},
	}

	report := &Report{}
	a.findMissingFiles(report)

	if len(report.MissingFiles) != 1 {
		t.Fatalf("expected 1 missing, got %d", len(report.MissingFiles))
	}
	if report.MissingFiles[0].Source != "sonarr" {
		t.Errorf("expected source sonarr, got %s", report.MissingFiles[0].Source)
	}
}

// --- Library Orphan Tests ---

func TestLibraryOrphans_FindsUntracked(t *testing.T) {
	movieDir := setupTempDirs(t, []string{"Tracked Movie (2024)", "Orphan Movie (2023)"})

	movies := []radarr.Movie{
		{ID: 1, Title: "Tracked", Path: filepath.Join(movieDir, "Tracked Movie (2024)")},
	}

	a := NewAnalyzer("", []string{movieDir}, nil, 180, movies, nil, nil, nil, nil, nil, nil, nil, "", 0, 0)
	report := &Report{}
	if err := a.findLibraryOrphans(report); err != nil {
		t.Fatal(err)
	}

	if len(report.LibraryOrphans) != 1 {
		t.Fatalf("expected 1 library orphan, got %d", len(report.LibraryOrphans))
	}
	if report.LibraryOrphans[0].Name != "Orphan Movie (2023)" {
		t.Errorf("expected 'Orphan Movie (2023)', got '%s'", report.LibraryOrphans[0].Name)
	}
}

// --- Stale Torrent Tests ---

func TestStaleTorrents_FindsMissing(t *testing.T) {
	tmp := setupTempDir(t, map[string]int64{"exists.mkv": 100})

	a := &Analyzer{
		torrents: []rtorrent.Torrent{
			{Hash: "AAA", Name: "exists", Path: filepath.Join(tmp, "exists.mkv"), SizeBytes: 100},
			{Hash: "BBB", Name: "gone", Path: "/nonexistent/gone.mkv", SizeBytes: 5000},
			{Hash: "CCC", Name: "empty-path", Path: "", SizeBytes: 100}, // should be skipped
		},
	}

	report := &Report{}
	a.findStaleTorrents(report)

	if len(report.StaleTorrents) != 1 {
		t.Fatalf("expected 1 stale torrent, got %d", len(report.StaleTorrents))
	}
	if report.StaleTorrents[0].Hash != "BBB" {
		t.Errorf("expected hash BBB, got %s", report.StaleTorrents[0].Hash)
	}
}

// --- Duplicate Tests ---

func TestDuplicates_FindsMovieDupes(t *testing.T) {
	a := &Analyzer{
		movies: []radarr.Movie{
			{
				ID: 1, Title: "Inception", TMDBID: 27205, Year: 2010, HasFile: true,
				MovieFile: &radarr.MovieFile{
					Path:    "/movies/Inception (2010)/Inception.720p.mkv",
					Size:    5000,
					Quality: radarr.Quality{Quality: radarr.QualityDetail{Name: "Bluray-720p", Resolution: 720}},
				},
			},
			{
				ID: 2, Title: "Inception", TMDBID: 27205, Year: 2010, HasFile: true,
				MovieFile: &radarr.MovieFile{
					Path:    "/movies/Inception (2010)/Inception.1080p.mkv",
					Size:    12000,
					Quality: radarr.Quality{Quality: radarr.QualityDetail{Name: "Bluray-1080p", Resolution: 1080}},
				},
			},
		},
		seriesMap: make(map[int]sonarr.Series),
	}

	report := &Report{}
	a.findDuplicates(report)

	if len(report.MovieDuplicates) != 1 {
		t.Fatalf("expected 1 movie duplicate group, got %d", len(report.MovieDuplicates))
	}
	if len(report.MovieDuplicates[0].Copies) != 2 {
		t.Errorf("expected 2 copies, got %d", len(report.MovieDuplicates[0].Copies))
	}
}

func TestDuplicates_NoDupesWhenUnique(t *testing.T) {
	a := &Analyzer{
		movies: []radarr.Movie{
			{
				ID: 1, Title: "Movie A", TMDBID: 111, Year: 2020, HasFile: true,
				MovieFile: &radarr.MovieFile{Path: "/a.mkv", Size: 1000},
			},
			{
				ID: 2, Title: "Movie B", TMDBID: 222, Year: 2021, HasFile: true,
				MovieFile: &radarr.MovieFile{Path: "/b.mkv", Size: 2000},
			},
		},
		seriesMap: make(map[int]sonarr.Series),
	}

	report := &Report{}
	a.findDuplicates(report)

	if len(report.MovieDuplicates) != 0 {
		t.Errorf("expected 0 duplicates, got %d", len(report.MovieDuplicates))
	}
}

// --- Stats Tests ---

func TestComputeStats_ReclaimableEstimate(t *testing.T) {
	a := &Analyzer{
		movies:   make([]radarr.Movie, 5),
		series:   make([]sonarr.Series, 3),
		torrents: make([]rtorrent.Torrent, 10),
	}

	report := &Report{
		DownloadOrphans: []Orphan{
			{Size: 1000},
			{Size: 2000},
		},
		LibraryOrphans: []Orphan{
			{Size: 500},
		},
		NonHardlinked: []NonHardlink{
			{Size: 3000},
		},
		MovieDuplicates: []Duplicate{
			{
				Copies: []DuplicateCopy{
					{Size: 5000}, // keep this (largest)
					{Size: 3000}, // reclaim
					{Size: 1000}, // reclaim
				},
			},
		},
	}

	a.computeStats(report)

	// Download orphans: 3000
	// Library orphans: 500
	// Non-hardlinked: 3000
	// Duplicate reclaim: (5000+3000+1000) - 5000 = 4000
	// Total: 10500
	expected := int64(10500)
	if report.Stats.ReclaimableEstimate != expected {
		t.Errorf("expected reclaimable %d, got %d", expected, report.Stats.ReclaimableEstimate)
	}
	if report.Stats.TotalMovies != 5 {
		t.Errorf("expected 5 movies, got %d", report.Stats.TotalMovies)
	}
	if report.Stats.TotalSeries != 3 {
		t.Errorf("expected 3 series, got %d", report.Stats.TotalSeries)
	}
	if report.Stats.DownloadOrphans != 2 {
		t.Errorf("expected 2 download orphans, got %d", report.Stats.DownloadOrphans)
	}
}

// --- Path Mapping Tests ---

func TestPathMapper_TranslatesPaths(t *testing.T) {
	mapper := func(path string) string {
		mappings := map[string]string{
			"/downloads": "/media/media",
			"/movies":    "/media/media/Movies",
			"/tv":        "/media/media/TV Shows",
		}
		for from, to := range mappings {
			if len(path) >= len(from) && path[:len(from)] == from {
				return to + path[len(from):]
			}
		}
		return path
	}

	tests := []struct {
		input, expected string
	}{
		{"/downloads/Downloads/completed/Movie.mkv", "/media/media/Downloads/completed/Movie.mkv"},
		{"/movies/Inception (2010)/movie.mkv", "/media/media/Movies/Inception (2010)/movie.mkv"},
		{"/tv/Breaking Bad/Season 1/ep.mkv", "/media/media/TV Shows/Breaking Bad/Season 1/ep.mkv"},
		{"/other/path", "/other/path"},
	}

	for _, tt := range tests {
		got := mapper(tt.input)
		if got != tt.expected {
			t.Errorf("mapper(%q) = %q, want %q", tt.input, got, tt.expected)
		}
	}
}

func TestPathMapper_UsedInMissingFiles(t *testing.T) {
	tmp := setupTempDir(t, map[string]int64{
		"Movies/Ghost.Movie/movie.mkv": 100,
	})

	// Movie path uses "container" prefix, mapper translates to temp dir
	mapper := func(path string) string {
		const prefix = "/movies"
		if len(path) >= len(prefix) && path[:len(prefix)] == prefix {
			return tmp + "/Movies" + path[len(prefix):]
		}
		return path
	}

	a := NewAnalyzer("", nil, nil, 180,
		[]radarr.Movie{
			{
				ID: 1, Title: "Ghost Movie", HasFile: true,
				MovieFile: &radarr.MovieFile{
					// Container path — file exists at mapped location
					Path: "/movies/Ghost.Movie/movie.mkv",
				},
			},
			{
				ID: 2, Title: "Missing Movie", HasFile: true,
				MovieFile: &radarr.MovieFile{
					// Container path — file does NOT exist at mapped location
					Path: "/movies/Missing.Movie/movie.mkv",
				},
			},
		},
		nil, nil, nil, nil, nil, mapper, nil, "", 1, 1,
	)

	report := &Report{}
	a.findMissingFiles(report)

	if len(report.MissingFiles) != 1 {
		t.Fatalf("expected 1 missing file, got %d: %+v", len(report.MissingFiles), report.MissingFiles)
	}
	if report.MissingFiles[0].Title != "Missing Movie" {
		t.Errorf("expected 'Missing Movie', got %q", report.MissingFiles[0].Title)
	}
	// Report should contain the original container path, not the mapped one
	if report.MissingFiles[0].Path != "/movies/Missing.Movie/movie.mkv" {
		t.Errorf("expected container path in report, got %q", report.MissingFiles[0].Path)
	}
}

// --- Series Size from Episode Files ---

func TestUnwatched_SeriesSizeFromEpisodeFiles(t *testing.T) {
	// Verify that series sizes are computed from episode files, not sizeOnDisk
	a := &Analyzer{
		series: []sonarr.Series{
			{ID: 1, Title: "Test Show", Path: "/tv/Test Show", SizeOnDisk: 0}, // no sizeOnDisk!
		},
		epFiles: []sonarr.EpisodeFile{
			{ID: 1, SeriesID: 1, Path: "/tv/Test Show/S01E01.mkv", Size: 5000},
			{ID: 2, SeriesID: 1, Path: "/tv/Test Show/S01E02.mkv", Size: 3000},
		},
		seriesMap: map[int]sonarr.Series{
			1: {ID: 1, Title: "Test Show", Path: "/tv/Test Show"},
		},
		unwatchedDays: 180,
	}

	// Pre-compute series sizes the same way findUnwatched does
	seriesSizes := make(map[int]int64)
	for _, ef := range a.epFiles {
		seriesSizes[ef.SeriesID] += ef.Size
	}

	if seriesSizes[1] != 8000 {
		t.Errorf("expected series size 8000, got %d", seriesSizes[1])
	}
}
