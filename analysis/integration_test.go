package analysis

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/oxfordllama/media-cleanup/radarr"
	"github.com/oxfordllama/media-cleanup/rtorrent"
	"github.com/oxfordllama/media-cleanup/sonarr"
	"github.com/oxfordllama/media-cleanup/tautulli"
)

// =============================================================================
// Test Filesystem Builder
// =============================================================================

// testFS builds a realistic media filesystem in a temp directory.
type testFS struct {
	root      string
	completed string
	movies    string
	tv        string
	anime     string
	t         *testing.T
}

func newTestFS(t *testing.T) *testFS {
	t.Helper()
	root := t.TempDir()
	fs := &testFS{
		root:      root,
		completed: filepath.Join(root, "Downloads", "completed"),
		movies:    filepath.Join(root, "Movies"),
		tv:        filepath.Join(root, "TV Shows"),
		anime:     filepath.Join(root, "Anime"),
		t:         t,
	}
	for _, dir := range []string{fs.completed, fs.movies, fs.tv, fs.anime} {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
	}
	return fs
}

// writeFile creates a file with the given size (zero-filled).
func (fs *testFS) writeFile(path string, size int64) string {
	fs.t.Helper()
	full := filepath.Join(fs.root, path)
	if err := os.MkdirAll(filepath.Dir(full), 0755); err != nil {
		fs.t.Fatal(err)
	}
	f, err := os.Create(full)
	if err != nil {
		fs.t.Fatal(err)
	}
	if size > 0 {
		if err := f.Truncate(size); err != nil {
			f.Close()
			fs.t.Fatal(err)
		}
	}
	f.Close()
	return full
}

// writeDir creates an empty directory.
func (fs *testFS) writeDir(path string) string {
	fs.t.Helper()
	full := filepath.Join(fs.root, path)
	if err := os.MkdirAll(full, 0755); err != nil {
		fs.t.Fatal(err)
	}
	return full
}

// hardlink creates a hard link from src to dst (both relative to root).
func (fs *testFS) hardlink(src, dst string) {
	fs.t.Helper()
	srcFull := filepath.Join(fs.root, src)
	dstFull := filepath.Join(fs.root, dst)
	if err := os.MkdirAll(filepath.Dir(dstFull), 0755); err != nil {
		fs.t.Fatal(err)
	}
	if err := os.Link(srcFull, dstFull); err != nil {
		fs.t.Fatal(err)
	}
}

// =============================================================================
// Fake API Servers
// =============================================================================

// fakeSonarr returns an httptest.Server that mimics Sonarr's /api/v3/ endpoints.
func fakeSonarr(series []sonarr.Series, episodeFiles map[int][]sonarr.EpisodeFile) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Check API key
		if r.Header.Get("X-Api-Key") != "test-sonarr-key" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}

		switch {
		case r.URL.Path == "/api/v3/series":
			json.NewEncoder(w).Encode(series)

		case r.URL.Path == "/api/v3/episodefile":
			sid := r.URL.Query().Get("seriesId")
			var id int
			fmt.Sscanf(sid, "%d", &id)
			files := episodeFiles[id]
			if files == nil {
				files = []sonarr.EpisodeFile{}
			}
			json.NewEncoder(w).Encode(files)

		default:
			http.NotFound(w, r)
		}
	}))
}

// fakeRadarr returns an httptest.Server that mimics Radarr's /api/v3/ endpoints.
func fakeRadarr(movies []radarr.Movie) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Api-Key") != "test-radarr-key" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		if r.URL.Path == "/api/v3/movie" {
			json.NewEncoder(w).Encode(movies)
		} else {
			http.NotFound(w, r)
		}
	}))
}

// fakeRTorrent returns an httptest.Server that mimics rTorrent's XMLRPC.
func fakeRTorrent(torrents []rtorrent.Torrent) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, pass, ok := r.BasicAuth()
		if !ok || user != "test-rt-user" || pass != "test-rt-pass" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}

		w.Header().Set("Content-Type", "text/xml")
		fmt.Fprint(w, `<?xml version="1.0" encoding="UTF-8"?><methodResponse><params><param><value><array><data>`)
		for _, t := range torrents {
			complete := int64(0)
			if t.Complete {
				complete = 1
			}
			active := int64(0)
			if t.IsActive {
				active = 1
			}
			ratioMillis := int64(t.Ratio * 1000)
			fmt.Fprintf(w, `<value><array><data>`+
				`<value><string>%s</string></value>`+
				`<value><string>%s</string></value>`+
				`<value><string>%s</string></value>`+
				`<value><string>%s</string></value>`+
				`<value><i8>%d</i8></value>`+
				`<value><i8>%d</i8></value>`+
				`<value><i8>%d</i8></value>`+
				`<value><string>%s</string></value>`+
				`<value><i8>%d</i8></value>`+
				`</data></array></value>`,
				t.Hash, t.Name, t.Path, t.Directory,
				t.SizeBytes, complete, ratioMillis, t.Label, active)
		}
		fmt.Fprint(w, `</data></array></value></param></params></methodResponse>`)
	}))
}

// fakeTautulli returns an httptest.Server that mimics Tautulli's API.
type fakeTautulliData struct {
	Libraries []tautulliLibrary
	// MediaInfo keyed by section_id
	MediaInfo map[string][]tautulliMediaItem
	// History records for get_history
	History []map[string]interface{}
}

type tautulliLibrary struct {
	SectionID   string `json:"section_id"`
	SectionName string `json:"section_name"`
	SectionType string `json:"section_type"`
	Count       string `json:"count"`
}

type tautulliMediaItem struct {
	RatingKey  string `json:"rating_key"`
	Title      string `json:"title"`
	Year       string `json:"year"`
	MediaType  string `json:"media_type"`
	SectionID  int    `json:"section_id"`
	LastPlayed *int64 `json:"last_played"`
	PlayCount  *int   `json:"play_count"`
	AddedAt    string `json:"added_at"`
	FileSize   string `json:"file_size"`
}

func fakeTautulliServer(data *fakeTautulliData) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		apiKey := r.URL.Query().Get("apikey")
		if apiKey != "test-tautulli-key" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}

		cmd := r.URL.Query().Get("cmd")
		switch cmd {
		case "get_libraries":
			resp := map[string]interface{}{
				"response": map[string]interface{}{
					"result":  "success",
					"message": nil,
					"data":    data.Libraries,
				},
			}
			json.NewEncoder(w).Encode(resp)

		case "get_library_media_info":
			sectionID := r.URL.Query().Get("section_id")
			items := data.MediaInfo[sectionID]
			if items == nil {
				items = []tautulliMediaItem{}
			}
			resp := map[string]interface{}{
				"response": map[string]interface{}{
					"result":  "success",
					"message": nil,
					"data": map[string]interface{}{
						"data": items,
					},
				},
			}
			json.NewEncoder(w).Encode(resp)

		case "get_history":
			history := data.History
			if history == nil {
				history = []map[string]interface{}{}
			}
			resp := map[string]interface{}{
				"response": map[string]interface{}{
					"result":  "success",
					"message": nil,
					"data": map[string]interface{}{
						"data":            history,
						"recordsTotal":    len(history),
						"recordsFiltered": len(history),
					},
				},
			}
			json.NewEncoder(w).Encode(resp)

		default:
			resp := map[string]interface{}{
				"response": map[string]interface{}{
					"result":  "error",
					"message": "Unknown command: " + cmd,
				},
			}
			json.NewEncoder(w).Encode(resp)
		}
	}))
}

// =============================================================================
// Path Mapper for Container→Host Translation
// =============================================================================

// containerMapper returns a PathMapper that translates /downloads, /movies, /tv
// container paths to the test filesystem root.
func containerMapper(fs *testFS) PathMapper {
	return func(path string) string {
		mappings := []struct{ from, to string }{
			{"/downloads/Downloads/completed", fs.completed},
			{"/downloads", filepath.Join(fs.root, "Downloads")},
			{"/movies", fs.movies},
			{"/tv", fs.tv},
			{"/anime", fs.anime},
		}
		for _, m := range mappings {
			if len(path) >= len(m.from) && path[:len(m.from)] == m.from {
				return m.to + path[len(m.from):]
			}
		}
		return path
	}
}

// =============================================================================
// Full Integration Tests
// =============================================================================

// TestIntegration_FullPipeline runs the entire analysis against fake servers
// and a mock filesystem, checking all 7 analysis categories.
func TestIntegration_FullPipeline(t *testing.T) {
	// --- Build test filesystem ---
	fs := newTestFS(t)

	// Completed downloads (some tracked, some orphans)
	fs.writeFile("Downloads/completed/Crimson.Tide.2020.1080p.mkv", 4000)
	fs.writeFile("Downloads/completed/Neon.Nights.S01E01.720p.mkv", 800)
	fs.writeFile("Downloads/completed/Neon.Nights.S01E02.720p.mkv", 850)
	fs.writeFile("Downloads/completed/totally.not.a.virus.exe", 100) // orphan
	fs.writeDir("Downloads/completed/Random.Stuff.2023")             // orphan dir
	fs.writeFile("Downloads/completed/Random.Stuff.2023/file1.mkv", 500)

	// Library: Movies
	fs.writeFile("Movies/Crimson Tide (2020)/Crimson.Tide.2020.1080p.mkv", 4000)
	fs.writeFile("Movies/Silent Horizon (2019)/Silent.Horizon.2019.2160p.mkv", 8000)
	fs.writeFile("Movies/Duplicate Dawn (2021)/Duplicate.Dawn.2021.720p.mkv", 2000)
	fs.writeFile("Movies/Duplicate Dawn (2021)/Duplicate.Dawn.2021.1080p.mkv", 5000)
	fs.writeDir("Movies/Abandoned Film (2015)") // library orphan — not in Radarr

	// Library: TV Shows
	fs.writeFile("TV Shows/Neon Nights/Season 1/Neon.Nights.S01E01.720p.mkv", 800)
	fs.writeFile("TV Shows/Neon Nights/Season 1/Neon.Nights.S01E02.720p.mkv", 850)
	fs.writeFile("TV Shows/Quantum Drift/Season 1/Quantum.Drift.S01E01.1080p.mkv", 1200)
	fs.writeDir("TV Shows/Lost Archives") // library orphan — not in Sonarr

	// Non-hardlinked: Crimson Tide is in both completed and library but NOT hardlinked
	// (we created separate files above, so they have different inodes)

	// --- Build API data ---

	// Container paths (as Sonarr/Radarr/rTorrent would report)
	movies := []radarr.Movie{
		{
			ID: 1, Title: "Crimson Tide", Year: 2020, TMDBID: 10001,
			Path: "/movies/Crimson Tide (2020)", HasFile: true, SizeOnDisk: 4000,
			MovieFile: &radarr.MovieFile{
				ID: 1, Path: "/movies/Crimson Tide (2020)/Crimson.Tide.2020.1080p.mkv",
				Size: 4000, Quality: radarr.Quality{Quality: radarr.QualityDetail{Name: "Bluray-1080p", Resolution: 1080}},
			},
		},
		{
			ID: 2, Title: "Silent Horizon", Year: 2019, TMDBID: 10002,
			Path: "/movies/Silent Horizon (2019)", HasFile: true, SizeOnDisk: 8000,
			MovieFile: &radarr.MovieFile{
				ID: 2, Path: "/movies/Silent Horizon (2019)/Silent.Horizon.2019.2160p.mkv",
				Size: 8000, Quality: radarr.Quality{Quality: radarr.QualityDetail{Name: "Remux-2160p", Resolution: 2160}},
			},
		},
		{
			// Duplicate: same TMDB ID, two entries with different qualities
			ID: 3, Title: "Duplicate Dawn", Year: 2021, TMDBID: 10003,
			Path: "/movies/Duplicate Dawn (2021)", HasFile: true, SizeOnDisk: 2000,
			MovieFile: &radarr.MovieFile{
				ID: 3, Path: "/movies/Duplicate Dawn (2021)/Duplicate.Dawn.2021.720p.mkv",
				Size: 2000, Quality: radarr.Quality{Quality: radarr.QualityDetail{Name: "Bluray-720p", Resolution: 720}},
			},
		},
		{
			ID: 4, Title: "Duplicate Dawn", Year: 2021, TMDBID: 10003,
			Path: "/movies/Duplicate Dawn (2021)", HasFile: true, SizeOnDisk: 5000,
			MovieFile: &radarr.MovieFile{
				ID: 4, Path: "/movies/Duplicate Dawn (2021)/Duplicate.Dawn.2021.1080p.mkv",
				Size: 5000, Quality: radarr.Quality{Quality: radarr.QualityDetail{Name: "Bluray-1080p", Resolution: 1080}},
			},
		},
		{
			// Ghost movie: Radarr says file exists, but it doesn't on disk
			ID: 5, Title: "Ghost Story", Year: 2022, TMDBID: 10004,
			Path: "/movies/Ghost Story (2022)", HasFile: true, SizeOnDisk: 3000,
			MovieFile: &radarr.MovieFile{
				ID: 5, Path: "/movies/Ghost Story (2022)/Ghost.Story.2022.1080p.mkv",
				Size: 3000,
			},
		},
	}

	series := []sonarr.Series{
		{ID: 1, Title: "Neon Nights", Path: "/tv/Neon Nights", TVDBID: 20001},
		{ID: 2, Title: "Quantum Drift", Path: "/tv/Quantum Drift", TVDBID: 20002},
		{ID: 3, Title: "Phantom Wire", Path: "/tv/Phantom Wire", TVDBID: 20003}, // has episodes but files missing
	}

	epFiles := []sonarr.EpisodeFile{
		{ID: 1, SeriesID: 1, Path: "/tv/Neon Nights/Season 1/Neon.Nights.S01E01.720p.mkv", RelativePath: "Season 1/Neon.Nights.S01E01.720p.mkv", Size: 800},
		{ID: 2, SeriesID: 1, Path: "/tv/Neon Nights/Season 1/Neon.Nights.S01E02.720p.mkv", RelativePath: "Season 1/Neon.Nights.S01E02.720p.mkv", Size: 850},
		{ID: 3, SeriesID: 2, Path: "/tv/Quantum Drift/Season 1/Quantum.Drift.S01E01.1080p.mkv", RelativePath: "Season 1/Quantum.Drift.S01E01.1080p.mkv", Size: 1200},
		// Missing episode file: path doesn't exist on disk
		{ID: 4, SeriesID: 3, Path: "/tv/Phantom Wire/Season 1/Phantom.Wire.S01E01.mkv", RelativePath: "Season 1/Phantom.Wire.S01E01.mkv", Size: 600},
	}

	seriesMap := map[int]sonarr.Series{
		1: series[0],
		2: series[1],
		3: series[2],
	}

	torrents := []rtorrent.Torrent{
		{Hash: "AA11BB22CC33DD44", Name: "Crimson.Tide.2020.1080p", Path: "/downloads/Downloads/completed/Crimson.Tide.2020.1080p.mkv", Directory: "/downloads/Downloads/completed", SizeBytes: 4000, Complete: true, Ratio: 2.5, Label: "radarr", IsActive: true},
		{Hash: "BB22CC33DD44EE55", Name: "Neon.Nights.S01", Path: "/downloads/Downloads/completed/Neon.Nights.S01E01.720p.mkv", Directory: "/downloads/Downloads/completed", SizeBytes: 800, Complete: true, Ratio: 1.0, Label: "sonarr", IsActive: true},
		// Stale torrent: path doesn't exist
		{Hash: "CC33DD44EE55FF66", Name: "Deleted.Show.S03", Path: "/downloads/Downloads/completed/Deleted.Show.S03.Complete", Directory: "/downloads/Downloads/completed", SizeBytes: 15000, Complete: true, Ratio: 0.5, Label: "sonarr", IsActive: false},
		// Torrent with empty path (should be skipped in stale check)
		{Hash: "DD44EE55FF66AA77", Name: "magnet-pending", Path: "", SizeBytes: 0, Complete: false},
	}

	// Tautulli data
	tautulliData := &fakeTautulliData{
		Libraries: []tautulliLibrary{
			{SectionID: "1", SectionName: "Movies", SectionType: "movie", Count: "5"},
			{SectionID: "2", SectionName: "TV Shows", SectionType: "show", Count: "3"},
			{SectionID: "3", SectionName: "Music", SectionType: "artist", Count: "10"}, // should be skipped
		},
		MediaInfo: map[string][]tautulliMediaItem{
			"1": {
				// Watched recently
				{RatingKey: "100", Title: "Crimson Tide", Year: "2020", MediaType: "movie", SectionID: 1,
					LastPlayed: intPtr(9999999999), PlayCount: intValPtr(3), AddedAt: "1600000000", FileSize: "4000"},
				// Never watched (null play_count, null last_played)
				{RatingKey: "101", Title: "Silent Horizon", Year: "2019", MediaType: "movie", SectionID: 1,
					LastPlayed: nil, PlayCount: nil, AddedAt: "1500000000", FileSize: "8000"},
				// Watched long ago (before cutoff)
				{RatingKey: "102", Title: "Duplicate Dawn", Year: "2021", MediaType: "movie", SectionID: 1,
					LastPlayed: intPtr(1000000000), PlayCount: intValPtr(1), AddedAt: "1600000000", FileSize: "5000"},
			},
			"2": {
				// Watched show
				{RatingKey: "200", Title: "Neon Nights", Year: "2023", MediaType: "show", SectionID: 2,
					LastPlayed: intPtr(9999999999), PlayCount: intValPtr(5), AddedAt: "1600000000"},
				// Never watched show
				{RatingKey: "201", Title: "Quantum Drift", Year: "2024", MediaType: "show", SectionID: 2,
					LastPlayed: nil, PlayCount: nil, AddedAt: "1500000000"},
			},
		},
		History: []map[string]interface{}{
			// Crimson Tide watched recently
			{"rating_key": "100", "grandparent_rating_key": "", "media_type": "movie", "date": 9999999999},
			// Duplicate Dawn watched long ago
			{"rating_key": "102", "grandparent_rating_key": "", "media_type": "movie", "date": 1000000000},
			// Neon Nights episode watched
			{"rating_key": "300", "grandparent_rating_key": "200", "media_type": "episode", "date": 9999999999},
		},
	}

	// --- Start fake servers ---
	tautulliSrv := fakeTautulliServer(tautulliData)
	defer tautulliSrv.Close()

	tautulliClient := tautulli.NewClient(tautulliSrv.URL, "test-tautulli-key")

	// --- Run analysis ---
	mapper := containerMapper(fs)
	analyzer := NewAnalyzer(
		fs.completed,
		[]string{fs.movies},
		[]string{fs.tv, fs.anime},
		180, // unwatchedDays
		movies,
		series,
		epFiles,
		seriesMap,
		torrents,
		tautulliClient,
		mapper, nil, "", 0, 0,
	)

	report, err := analyzer.Run()
	if err != nil {
		t.Fatalf("analysis failed: %v", err)
	}

	// --- Verify results ---

	// 1. Download orphans: files in completed dir not tracked by library BUT tracked by rTorrent.
	t.Run("DownloadOrphans", func(t *testing.T) {
		names := orphanNames(report.DownloadOrphans)
		// These have matching torrents with radarr/sonarr labels
		assertContains(t, names, "Crimson.Tide.2020.1080p.mkv")
		assertContains(t, names, "Neon.Nights.S01E01.720p.mkv")
		// These should NOT be here — they have no matching torrent
		assertNotContains(t, names, "totally.not.a.virus.exe")
		assertNotContains(t, names, "Random.Stuff.2023")
		assertNotContains(t, names, "Neon.Nights.S01E02.720p.mkv")
	})

	// 1b. Abandoned downloads: files not tracked by rTorrent at all.
	t.Run("AbandonedDownloads", func(t *testing.T) {
		names := orphanNames(report.AbandonedDownloads)
		assertContains(t, names, "totally.not.a.virus.exe")
		assertContains(t, names, "Random.Stuff.2023")
		assertContains(t, names, "Neon.Nights.S01E02.720p.mkv")
	})

	// 2. Missing files: Ghost Story + Phantom Wire episode
	t.Run("MissingFiles", func(t *testing.T) {
		if len(report.MissingFiles) < 2 {
			t.Fatalf("expected at least 2 missing files, got %d: %+v", len(report.MissingFiles), report.MissingFiles)
		}
		titles := make([]string, len(report.MissingFiles))
		for i, m := range report.MissingFiles {
			titles[i] = m.Title
		}
		found := false
		for _, title := range titles {
			if title == "Ghost Story" {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("expected 'Ghost Story' in missing files, got %v", titles)
		}
		// Phantom Wire episode
		foundPhantom := false
		for _, m := range report.MissingFiles {
			if m.Source == "sonarr" && m.ID == 4 {
				foundPhantom = true
			}
		}
		if !foundPhantom {
			t.Error("expected Phantom Wire episode (ID 4) in missing files")
		}
	})

	// 3. Library orphans: "Abandoned Film" dir in Movies, "Lost Archives" in TV
	t.Run("LibraryOrphans", func(t *testing.T) {
		names := orphanNames(report.LibraryOrphans)
		assertContains(t, names, "Abandoned Film (2015)")
		assertContains(t, names, "Lost Archives")
		assertNotContains(t, names, "Crimson Tide (2020)")
		assertNotContains(t, names, "Neon Nights")
	})

	// 4. Stale torrents: "Deleted.Show.S03" (path doesn't exist)
	t.Run("StaleTorrents", func(t *testing.T) {
		if len(report.StaleTorrents) != 1 {
			t.Fatalf("expected 1 stale torrent, got %d: %+v", len(report.StaleTorrents), report.StaleTorrents)
		}
		if report.StaleTorrents[0].Hash != "CC33DD44EE55FF66" {
			t.Errorf("expected hash CC33DD44EE55FF66, got %s", report.StaleTorrents[0].Hash)
		}
		if report.StaleTorrents[0].Name != "Deleted.Show.S03" {
			t.Errorf("expected name 'Deleted.Show.S03', got %s", report.StaleTorrents[0].Name)
		}
	})

	// 5. Movie duplicates: Duplicate Dawn has two copies
	t.Run("MovieDuplicates", func(t *testing.T) {
		if len(report.MovieDuplicates) != 1 {
			t.Fatalf("expected 1 movie duplicate group, got %d", len(report.MovieDuplicates))
		}
		dup := report.MovieDuplicates[0]
		if dup.Title != "Duplicate Dawn" {
			t.Errorf("expected 'Duplicate Dawn', got %q", dup.Title)
		}
		if len(dup.Copies) != 2 {
			t.Errorf("expected 2 copies, got %d", len(dup.Copies))
		}
	})

	// 6. Non-hardlinked: Crimson Tide exists in both completed and library, not hardlinked
	t.Run("NonHardlinked", func(t *testing.T) {
		if len(report.NonHardlinked) < 1 {
			t.Fatalf("expected at least 1 non-hardlinked file, got %d", len(report.NonHardlinked))
		}
		found := false
		for _, nh := range report.NonHardlinked {
			if nh.Name == "Crimson.Tide.2020.1080p.mkv" {
				found = true
			}
		}
		if !found {
			names := make([]string, len(report.NonHardlinked))
			for i, nh := range report.NonHardlinked {
				names[i] = nh.Name
			}
			t.Errorf("expected Crimson.Tide.2020.1080p.mkv in non-hardlinked, got %v", names)
		}
	})

	// 7. Never watched movies: Silent Horizon (never played)
	t.Run("NeverWatchedMovies", func(t *testing.T) {
		titles := make(map[string]bool)
		for _, u := range report.NeverWatchedMovies {
			titles[u.Title] = true
		}
		if !titles["Silent Horizon"] {
			t.Errorf("expected 'Silent Horizon' in never watched movies, got %v", titles)
		}
		if titles["Duplicate Dawn"] {
			t.Error("'Duplicate Dawn' should be in stale, not never watched (it was played)")
		}
		if titles["Crimson Tide"] {
			t.Error("'Crimson Tide' should NOT be in never watched (recently played)")
		}
	})

	// 8. Stale movies: Duplicate Dawn (played long ago)
	t.Run("StaleMovies", func(t *testing.T) {
		titles := make(map[string]bool)
		for _, u := range report.StaleMovies {
			titles[u.Title] = true
		}
		if !titles["Duplicate Dawn"] {
			t.Errorf("expected 'Duplicate Dawn' in stale movies, got %v", titles)
		}
		if titles["Crimson Tide"] {
			t.Error("'Crimson Tide' should NOT be stale (recently played)")
		}
	})

	// 9. Never watched shows: Quantum Drift (never played)
	t.Run("NeverWatchedShows", func(t *testing.T) {
		titles := make(map[string]bool)
		for _, u := range report.NeverWatchedShows {
			titles[u.Title] = true
		}
		if !titles["Quantum Drift"] {
			t.Errorf("expected 'Quantum Drift' in never watched shows, got %v", titles)
		}
		if titles["Neon Nights"] {
			t.Error("'Neon Nights' should NOT be in never watched (recently played)")
		}
	})

	// 10. Never watched show sizes computed from episode files
	t.Run("NeverWatchedShowSizes", func(t *testing.T) {
		for _, u := range report.NeverWatchedShows {
			if u.Title == "Quantum Drift" {
				if u.Size != 1200 {
					t.Errorf("Quantum Drift size = %d, want 1200 (sum of episode files)", u.Size)
				}
			}
		}
	})

	// 10. Stats
	t.Run("Stats", func(t *testing.T) {
		if report.Stats.TotalMovies != 5 {
			t.Errorf("TotalMovies = %d, want 5", report.Stats.TotalMovies)
		}
		if report.Stats.TotalSeries != 3 {
			t.Errorf("TotalSeries = %d, want 3", report.Stats.TotalSeries)
		}
		if report.Stats.TotalTorrents != 4 {
			t.Errorf("TotalTorrents = %d, want 4", report.Stats.TotalTorrents)
		}
		if report.Stats.StaleTorrents != 1 {
			t.Errorf("StaleTorrents = %d, want 1", report.Stats.StaleTorrents)
		}
		if report.Stats.MovieDuplicates != 1 {
			t.Errorf("MovieDuplicates = %d, want 1", report.Stats.MovieDuplicates)
		}
		if report.Stats.ReclaimableEstimate <= 0 {
			t.Error("ReclaimableEstimate should be > 0")
		}
		if report.Stats.FormattedReclaim == "" {
			t.Error("FormattedReclaim should not be empty")
		}
	})
}

// TestIntegration_HardlinkedCompletedFilesNotOrphans verifies that files in
// the completed dir that are hardlinked to tracked library files are NOT orphans.
func TestIntegration_HardlinkedCompletedFilesNotOrphans(t *testing.T) {
	fs := newTestFS(t)

	// Create file in completed, hardlink to library (simulates normal Sonarr/Radarr import)
	fs.writeFile("Downloads/completed/Linked.Movie.2020.mkv", 3000)
	fs.hardlink(
		"Downloads/completed/Linked.Movie.2020.mkv",
		"Movies/Linked Movie (2020)/Linked.Movie.2020.mkv",
	)
	// Also an actual orphan
	fs.writeFile("Downloads/completed/true.orphan.mkv", 500)

	movies := []radarr.Movie{
		{
			ID: 1, Title: "Linked Movie", Year: 2020, HasFile: true,
			Path: "/movies/Linked Movie (2020)",
			MovieFile: &radarr.MovieFile{
				ID: 1, Path: "/movies/Linked Movie (2020)/Linked.Movie.2020.mkv", Size: 3000,
			},
		},
	}

	mapper := containerMapper(fs)
	analyzer := NewAnalyzer(
		fs.completed, nil, nil, 180,
		movies, nil, nil, nil, nil, nil, mapper, nil, "", 0, 0,
	)

	report := &Report{}
	if err := analyzer.findDownloadOrphans(report); err != nil {
		t.Fatal(err)
	}

	// No torrents provided, so orphans go to AbandonedDownloads
	names := orphanNames(report.AbandonedDownloads)
	assertNotContains(t, names, "Linked.Movie.2020.mkv")
	assertContains(t, names, "true.orphan.mkv")
	if len(report.AbandonedDownloads) != 1 {
		t.Errorf("expected 1 abandoned, got %d: %v", len(report.AbandonedDownloads), names)
	}
}

// TestIntegration_HardlinkedDirNotOrphan verifies that a directory in the
// completed dir is NOT an orphan if any media file inside is hardlinked to the library.
func TestIntegration_HardlinkedDirNotOrphan(t *testing.T) {
	fs := newTestFS(t)

	// Directory with a hardlinked file + extras
	fs.writeFile("Downloads/completed/Show.S01/episode1.mkv", 1000)
	fs.writeFile("Downloads/completed/Show.S01/episode1.nfo", 50)
	fs.hardlink(
		"Downloads/completed/Show.S01/episode1.mkv",
		"TV Shows/Show/Season 1/episode1.mkv",
	)

	// Orphan directory (no hardlinks to library)
	fs.writeFile("Downloads/completed/Orphan.Dir/random.mkv", 800)

	series := []sonarr.Series{
		{ID: 1, Title: "Show", Path: "/tv/Show"},
	}
	epFiles := []sonarr.EpisodeFile{
		{ID: 1, SeriesID: 1, Path: "/tv/Show/Season 1/episode1.mkv", Size: 1000},
	}

	mapper := containerMapper(fs)
	analyzer := NewAnalyzer(
		fs.completed, nil, nil, 180,
		nil, series, epFiles, nil, nil, nil, mapper, nil, "", 0, 0,
	)

	report := &Report{}
	if err := analyzer.findDownloadOrphans(report); err != nil {
		t.Fatal(err)
	}

	// No torrents provided, so orphans go to AbandonedDownloads
	names := orphanNames(report.AbandonedDownloads)
	assertNotContains(t, names, "Show.S01")
	assertContains(t, names, "Orphan.Dir")
}

// TestIntegration_HardlinkedFilesNotFlagged verifies that properly hardlinked
// files are NOT reported as non-hardlinked.
func TestIntegration_HardlinkedFilesNotFlagged(t *testing.T) {
	fs := newTestFS(t)

	// Create file in completed, hardlink to library
	fs.writeFile("Downloads/completed/Good.Movie.2020.mkv", 3000)
	fs.hardlink(
		"Downloads/completed/Good.Movie.2020.mkv",
		"Movies/Good Movie (2020)/Good.Movie.2020.mkv",
	)

	movies := []radarr.Movie{
		{
			ID: 1, Title: "Good Movie", Year: 2020, HasFile: true,
			Path: "/movies/Good Movie (2020)",
			MovieFile: &radarr.MovieFile{
				ID: 1, Path: "/movies/Good Movie (2020)/Good.Movie.2020.mkv",
				Size: 3000,
			},
		},
	}

	mapper := containerMapper(fs)
	analyzer := NewAnalyzer(
		fs.completed,
		[]string{fs.movies},
		nil,
		180, movies, nil, nil, nil, nil, nil, mapper, nil, "", 0, 0,
	)

	report := &Report{}
	analyzer.findNonHardlinked(report)

	if len(report.NonHardlinked) != 0 {
		t.Errorf("expected 0 non-hardlinked (file is properly hardlinked), got %d: %+v",
			len(report.NonHardlinked), report.NonHardlinked)
	}
}

// TestIntegration_AllClean verifies zero findings when everything is tidy.
func TestIntegration_AllClean(t *testing.T) {
	fs := newTestFS(t)

	// One movie in library only (no leftover in completed dir)
	fs.writeFile("Movies/Clean Movie (2023)/Clean.Movie.mkv", 2000)

	movies := []radarr.Movie{
		{
			ID: 1, Title: "Clean Movie", Year: 2023, TMDBID: 99999,
			Path: "/movies/Clean Movie (2023)", HasFile: true, SizeOnDisk: 2000,
			MovieFile: &radarr.MovieFile{
				ID: 1, Path: "/movies/Clean Movie (2023)/Clean.Movie.mkv", Size: 2000,
			},
		},
	}

	// Tautulli says it's been watched
	tautulliData := &fakeTautulliData{
		Libraries: []tautulliLibrary{
			{SectionID: "1", SectionName: "Movies", SectionType: "movie", Count: "1"},
		},
		MediaInfo: map[string][]tautulliMediaItem{
			"1": {
				{RatingKey: "100", Title: "Clean Movie", Year: "2023", MediaType: "movie",
					LastPlayed: intPtr(9999999999), PlayCount: intValPtr(1), AddedAt: "1600000000"},
			},
		},
	}
	tautulliSrv := fakeTautulliServer(tautulliData)
	defer tautulliSrv.Close()
	tautulliClient := tautulli.NewClient(tautulliSrv.URL, "test-tautulli-key")

	mapper := containerMapper(fs)
	analyzer := NewAnalyzer(
		fs.completed,
		[]string{fs.movies},
		[]string{fs.tv},
		180,
		movies, nil, nil, nil, nil, tautulliClient, mapper, nil, "", 0, 0,
	)

	report, err := analyzer.Run()
	if err != nil {
		t.Fatal(err)
	}

	if len(report.DownloadOrphans) != 0 {
		t.Errorf("DownloadOrphans: expected 0, got %d", len(report.DownloadOrphans))
	}
	if len(report.LibraryOrphans) != 0 {
		t.Errorf("LibraryOrphans: expected 0, got %d", len(report.LibraryOrphans))
	}
	if len(report.MissingFiles) != 0 {
		t.Errorf("MissingFiles: expected 0, got %d", len(report.MissingFiles))
	}
	if len(report.StaleTorrents) != 0 {
		t.Errorf("StaleTorrents: expected 0, got %d", len(report.StaleTorrents))
	}
	if len(report.MovieDuplicates) != 0 {
		t.Errorf("MovieDuplicates: expected 0, got %d", len(report.MovieDuplicates))
	}
	if len(report.TVDuplicates) != 0 {
		t.Errorf("TVDuplicates: expected 0, got %d", len(report.TVDuplicates))
	}
	if len(report.NonHardlinked) != 0 {
		t.Errorf("NonHardlinked: expected 0, got %d", len(report.NonHardlinked))
	}
	if len(report.NeverWatchedMovies) != 0 {
		t.Errorf("NeverWatchedMovies: expected 0, got %d", len(report.NeverWatchedMovies))
	}
	if len(report.NeverWatchedShows) != 0 {
		t.Errorf("NeverWatchedShows: expected 0, got %d", len(report.NeverWatchedShows))
	}
}

// TestIntegration_NoTautulli verifies analysis works when Tautulli is nil.
func TestIntegration_NoTautulli(t *testing.T) {
	fs := newTestFS(t)
	fs.writeFile("Downloads/completed/orphan.mkv", 100)

	analyzer := NewAnalyzer(
		fs.completed, []string{fs.movies}, []string{fs.tv}, 180,
		nil, nil, nil, nil, nil, nil, nil, nil, "", 0, 0,
	)

	report, err := analyzer.Run()
	if err != nil {
		t.Fatal(err)
	}

	// Should still find the orphan (no torrents → goes to AbandonedDownloads)
	if len(report.AbandonedDownloads) != 1 {
		t.Errorf("expected 1 abandoned, got %d", len(report.AbandonedDownloads))
	}
	// Unwatched should be empty (no Tautulli)
	if len(report.NeverWatchedMovies) != 0 || len(report.NeverWatchedShows) != 0 {
		t.Error("unwatched should be empty without Tautulli")
	}
}

// TestIntegration_ClientsAgainstFakeServers tests the actual HTTP clients
// against fake servers to verify end-to-end API parsing.
func TestIntegration_ClientsAgainstFakeServers(t *testing.T) {
	t.Run("Sonarr", func(t *testing.T) {
		series := []sonarr.Series{
			{ID: 1, Title: "Alpha Protocol", Path: "/tv/Alpha Protocol", TVDBID: 30001},
			{ID: 2, Title: "Beta Horizon", Path: "/tv/Beta Horizon", TVDBID: 30002},
		}
		epFiles := map[int][]sonarr.EpisodeFile{
			1: {
				{ID: 10, SeriesID: 1, Path: "/tv/Alpha Protocol/Season 1/ep1.mkv", RelativePath: "Season 1/ep1.mkv", Size: 500},
				{ID: 11, SeriesID: 1, Path: "/tv/Alpha Protocol/Season 1/ep2.mkv", RelativePath: "Season 1/ep2.mkv", Size: 600},
			},
			2: {
				{ID: 20, SeriesID: 2, Path: "/tv/Beta Horizon/Season 1/ep1.mkv", RelativePath: "Season 1/ep1.mkv", Size: 700},
			},
		}

		srv := fakeSonarr(series, epFiles)
		defer srv.Close()

		client := sonarr.NewClient(srv.URL, "test-sonarr-key")

		gotSeries, err := client.GetSeries()
		if err != nil {
			t.Fatal(err)
		}
		if len(gotSeries) != 2 {
			t.Fatalf("expected 2 series, got %d", len(gotSeries))
		}
		if gotSeries[0].Title != "Alpha Protocol" {
			t.Errorf("first series title = %q", gotSeries[0].Title)
		}

		gotEps, err := client.GetEpisodeFiles(1)
		if err != nil {
			t.Fatal(err)
		}
		if len(gotEps) != 2 {
			t.Fatalf("expected 2 episode files, got %d", len(gotEps))
		}

		allEps, sMap, err := client.GetAllEpisodeFiles()
		if err != nil {
			t.Fatal(err)
		}
		if len(allEps) != 3 {
			t.Errorf("expected 3 total episode files, got %d", len(allEps))
		}
		if len(sMap) != 2 {
			t.Errorf("expected 2 series in map, got %d", len(sMap))
		}
	})

	t.Run("Radarr", func(t *testing.T) {
		movies := []radarr.Movie{
			{ID: 1, Title: "Gamma Ray", Year: 2020, TMDBID: 40001, HasFile: true,
				MovieFile: &radarr.MovieFile{ID: 1, Size: 5000}},
			{ID: 2, Title: "Delta Force", Year: 2019, TMDBID: 40002, HasFile: false},
		}

		srv := fakeRadarr(movies)
		defer srv.Close()

		client := radarr.NewClient(srv.URL, "test-radarr-key")
		got, err := client.GetMovies()
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != 2 {
			t.Fatalf("expected 2 movies, got %d", len(got))
		}
		if got[0].Title != "Gamma Ray" {
			t.Errorf("first movie = %q", got[0].Title)
		}
		if got[1].HasFile {
			t.Error("Delta Force should not have a file")
		}
	})

	t.Run("rTorrent", func(t *testing.T) {
		torrents := []rtorrent.Torrent{
			{Hash: "AABB1122", Name: "Test.Torrent", Path: "/downloads/test", Directory: "/downloads", SizeBytes: 1000, Complete: true, Ratio: 2.0, Label: "test", IsActive: true},
			{Hash: "CCDD3344", Name: "Another.One", Path: "/downloads/another", Directory: "/downloads", SizeBytes: 2000, Complete: false, Ratio: 0.0, Label: "", IsActive: false},
		}

		srv := fakeRTorrent(torrents)
		defer srv.Close()

		client := rtorrent.NewClient(srv.URL, "test-rt-user", "test-rt-pass")
		got, err := client.GetTorrents()
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != 2 {
			t.Fatalf("expected 2 torrents, got %d", len(got))
		}
		if got[0].Hash != "AABB1122" {
			t.Errorf("first hash = %q", got[0].Hash)
		}
		if got[0].Ratio != 2.0 {
			t.Errorf("ratio = %f, want 2.0", got[0].Ratio)
		}
		if got[1].Complete {
			t.Error("second torrent should be incomplete")
		}
	})

	t.Run("Tautulli", func(t *testing.T) {
		played := int64(1700000000)
		count := 3
		data := &fakeTautulliData{
			Libraries: []tautulliLibrary{
				{SectionID: "1", SectionName: "Films", SectionType: "movie", Count: "2"},
			},
			MediaInfo: map[string][]tautulliMediaItem{
				"1": {
					{RatingKey: "50", Title: "Epsilon Edge", Year: "2023", MediaType: "movie",
						SectionID: 1, LastPlayed: &played, PlayCount: &count, AddedAt: "1600000000", FileSize: "9000"},
					{RatingKey: "51", Title: "Zeta Zone", Year: "2022", MediaType: "movie",
						SectionID: 1, LastPlayed: nil, PlayCount: nil, AddedAt: "1500000000", FileSize: "4000"},
				},
			},
		}

		srv := fakeTautulliServer(data)
		defer srv.Close()

		client := tautulli.NewClient(srv.URL, "test-tautulli-key")

		libs, err := client.GetLibraries()
		if err != nil {
			t.Fatal(err)
		}
		if len(libs) != 1 {
			t.Fatalf("expected 1 library, got %d", len(libs))
		}
		if libs[0].SectionName != "Films" {
			t.Errorf("library name = %q", libs[0].SectionName)
		}

		items, err := client.GetLibraryMediaInfo("1", 100)
		if err != nil {
			t.Fatal(err)
		}
		if len(items) != 2 {
			t.Fatalf("expected 2 items, got %d", len(items))
		}
		if items[0].Title != "Epsilon Edge" {
			t.Errorf("first item = %q", items[0].Title)
		}
		if items[0].LastPlayed == nil || *items[0].LastPlayed != 1700000000 {
			t.Errorf("first item last_played wrong: %v", items[0].LastPlayed)
		}
		if items[1].LastPlayed != nil {
			t.Error("second item last_played should be nil")
		}
		if items[1].PlayCount != nil {
			t.Error("second item play_count should be nil")
		}
		if int64(items[0].AddedAt) != 1600000000 {
			t.Errorf("added_at = %d, want 1600000000", int64(items[0].AddedAt))
		}
	})
}

// TestIntegration_PathMapperInOrphanDetection verifies that path mapping
// correctly translates container paths for inode lookups.
func TestIntegration_PathMapperInOrphanDetection(t *testing.T) {
	fs := newTestFS(t)

	// File in completed dir, hardlinked to library (via mapped paths)
	fs.writeFile("Downloads/completed/Mapped.Movie.mkv", 1000)
	fs.hardlink("Downloads/completed/Mapped.Movie.mkv", "Movies/Mapped Movie (2024)/Mapped.Movie.mkv")

	// Radarr reports container path — mapper translates to host path for inode lookup
	movies := []radarr.Movie{
		{
			ID: 1, Title: "Mapped Movie", HasFile: true,
			Path: "/movies/Mapped Movie (2024)",
			MovieFile: &radarr.MovieFile{
				Path: "/movies/Mapped Movie (2024)/Mapped.Movie.mkv",
				Size: 1000,
			},
		},
	}

	mapper := containerMapper(fs)
	analyzer := NewAnalyzer(
		fs.completed, nil, nil, 180,
		movies, nil, nil, nil, nil, nil, mapper, nil, "", 0, 0,
	)

	report := &Report{}
	if err := analyzer.findDownloadOrphans(report); err != nil {
		t.Fatal(err)
	}

	if len(report.DownloadOrphans) != 0 {
		t.Errorf("expected 0 orphans (hardlinked + mapped), got %d: %+v",
			len(report.DownloadOrphans), report.DownloadOrphans)
	}
}

// TestIntegration_TVDuplicates verifies duplicate episode detection.
func TestIntegration_TVDuplicates(t *testing.T) {
	series := []sonarr.Series{
		{ID: 1, Title: "Double Vision", Path: "/tv/Double Vision"},
	}
	// Same episode, two qualities
	epFiles := []sonarr.EpisodeFile{
		{ID: 10, SeriesID: 1, Path: "/tv/Double Vision/S01/ep1.720p.mkv",
			RelativePath: "S01/ep1.mkv", Size: 500,
			Quality: sonarr.Quality{Quality: sonarr.QualityDetail{Name: "HDTV-720p", Resolution: 720}}},
		{ID: 11, SeriesID: 1, Path: "/tv/Double Vision/S01/ep1.1080p.mkv",
			RelativePath: "S01/ep1.mkv", Size: 1200,
			Quality: sonarr.Quality{Quality: sonarr.QualityDetail{Name: "Bluray-1080p", Resolution: 1080}}},
	}
	seriesMap := map[int]sonarr.Series{1: series[0]}

	a := &Analyzer{
		movies:    nil,
		series:    series,
		epFiles:   epFiles,
		seriesMap: seriesMap,
	}

	report := &Report{}
	a.findDuplicates(report)

	if len(report.TVDuplicates) != 1 {
		t.Fatalf("expected 1 TV duplicate group, got %d", len(report.TVDuplicates))
	}
	if len(report.TVDuplicates[0].Copies) != 2 {
		t.Errorf("expected 2 copies, got %d", len(report.TVDuplicates[0].Copies))
	}
}

// =============================================================================
// Helpers
// =============================================================================

func intPtr(v int64) *int64 { return &v }
func intValPtr(v int) *int  { return &v }

func orphanNames(orphans []Orphan) []string {
	names := make([]string, len(orphans))
	for i, o := range orphans {
		names[i] = o.Name
	}
	return names
}

func assertContains(t *testing.T, haystack []string, needle string) {
	t.Helper()
	for _, s := range haystack {
		if s == needle {
			return
		}
	}
	t.Errorf("expected %q in %v", needle, haystack)
}

func assertNotContains(t *testing.T, haystack []string, needle string) {
	t.Helper()
	for _, s := range haystack {
		if s == needle {
			t.Errorf("did NOT expect %q in %v", needle, haystack)
			return
		}
	}
}

// TestIntegration_OrphanLabelFiltering verifies that ORPHAN_LABELS filters
// orphans by their matching torrent's label.
func TestIntegration_OrphanLabelFiltering(t *testing.T) {
	fs := newTestFS(t)

	// Three orphan files in completed dir (none hardlinked to library)
	fs.writeFile("Downloads/completed/TV.Show.S01E01.mkv", 1000)
	fs.writeFile("Downloads/completed/Music.Album.FLAC", 500)
	fs.writeFile("Downloads/completed/no.torrent.match.mkv", 200)

	// Torrents with labels
	torrents := []rtorrent.Torrent{
		{Hash: "AA", Name: "TV.Show", Path: fs.completed + "/TV.Show.S01E01.mkv",
			Directory: fs.completed, Label: "sonarr", Complete: true},
		{Hash: "BB", Name: "Music.Album", Path: fs.completed + "/Music.Album.FLAC",
			Directory: fs.completed, Label: "music", Complete: true},
	}

	// Only flag orphans from "sonarr" or "radarr" labels
	analyzer := NewAnalyzer(
		fs.completed, nil, nil, 180,
		nil, nil, nil, nil, torrents, nil, nil,
		[]string{"sonarr", "radarr"}, "", 0, 0,
	)

	report := &Report{}
	if err := analyzer.findDownloadOrphans(report); err != nil {
		t.Fatal(err)
	}

	names := orphanNames(report.DownloadOrphans)
	// TV show torrent (label=sonarr) → should be flagged
	assertContains(t, names, "TV.Show.S01E01.mkv")
	// Music torrent (label=music) → filtered out
	assertNotContains(t, names, "Music.Album.FLAC")
	// No matching torrent → also filtered out (not in scope when labels are set)
	assertNotContains(t, names, "no.torrent.match.mkv")
}

// TestIntegration_OrphanNoLabelFilter verifies that without ORPHAN_LABELS,
// all orphans are reported regardless of label.
func TestIntegration_OrphanNoLabelFilter(t *testing.T) {
	fs := newTestFS(t)

	fs.writeFile("Downloads/completed/TV.Show.S01E01.mkv", 1000)
	fs.writeFile("Downloads/completed/Music.Album.FLAC", 500)

	torrents := []rtorrent.Torrent{
		{Hash: "AA", Name: "TV.Show", Path: fs.completed + "/TV.Show.S01E01.mkv",
			Directory: fs.completed, Label: "sonarr", Complete: true},
		{Hash: "BB", Name: "Music.Album", Path: fs.completed + "/Music.Album.FLAC",
			Directory: fs.completed, Label: "music", Complete: true},
	}

	// No label filter — all orphans should appear
	analyzer := NewAnalyzer(
		fs.completed, nil, nil, 180,
		nil, nil, nil, nil, torrents, nil, nil, nil, "", 0, 0,
	)

	report := &Report{}
	if err := analyzer.findDownloadOrphans(report); err != nil {
		t.Fatal(err)
	}

	names := orphanNames(report.DownloadOrphans)
	assertContains(t, names, "TV.Show.S01E01.mkv")
	assertContains(t, names, "Music.Album.FLAC")
}
