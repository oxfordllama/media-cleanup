package scanner

import (
	"os"
	"path/filepath"
	"testing"
)

func TestScanDir(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "movie.mkv"), make([]byte, 1000), 0644)
	os.WriteFile(filepath.Join(dir, "sub.srt"), make([]byte, 50), 0644)
	os.Mkdir(filepath.Join(dir, "subdir"), 0755)
	os.WriteFile(filepath.Join(dir, "subdir", "inner.mp4"), make([]byte, 500), 0644)

	entries, err := ScanDir(dir)
	if err != nil {
		t.Fatal(err)
	}

	if len(entries) != 3 {
		t.Fatalf("expected 3 entries, got %d", len(entries))
	}

	// Find the subdir entry and check its size includes inner file
	for _, e := range entries {
		if e.Name == "subdir" {
			if !e.IsDir {
				t.Error("subdir should be IsDir")
			}
			if e.Size != 500 {
				t.Errorf("subdir size: got %d, want 500", e.Size)
			}
		}
	}
}

func TestScanMediaFiles(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "movie.mkv"), []byte("video"), 0644)
	os.WriteFile(filepath.Join(dir, "show.mp4"), []byte("video"), 0644)
	os.WriteFile(filepath.Join(dir, "readme.txt"), []byte("text"), 0644)
	os.WriteFile(filepath.Join(dir, "poster.jpg"), []byte("img"), 0644)
	os.MkdirAll(filepath.Join(dir, "nested"), 0755)
	os.WriteFile(filepath.Join(dir, "nested", "deep.avi"), []byte("deep"), 0644)

	files, err := ScanMediaFiles(dir)
	if err != nil {
		t.Fatal(err)
	}

	// Should find mkv, mp4, avi but NOT txt or jpg
	if len(files) != 3 {
		t.Errorf("expected 3 media files, got %d", len(files))
		for _, f := range files {
			t.Logf("  found: %s", f.Name)
		}
	}
}

func TestIsMediaFile(t *testing.T) {
	tests := map[string]bool{
		".mkv":  true,
		".mp4":  true,
		".avi":  true,
		".srt":  false,
		".txt":  false,
		".jpg":  false,
		".nfo":  false,
		".webm": true,
	}

	for ext, want := range tests {
		if got := IsMediaFile(ext); got != want {
			t.Errorf("IsMediaFile(%q) = %v, want %v", ext, got, want)
		}
	}
}

func TestFormatSize(t *testing.T) {
	tests := []struct {
		bytes int64
		want  string
	}{
		{0, "0 B"},
		{500, "500 B"},
		{1024, "1.00 KB"},
		{1536, "1.50 KB"},
		{1048576, "1.00 MB"},
		{1073741824, "1.00 GB"},
		{1099511627776, "1.00 TB"},
		{5368709120, "5.00 GB"},
	}

	for _, tt := range tests {
		got := FormatSize(tt.bytes)
		if got != tt.want {
			t.Errorf("FormatSize(%d) = %q, want %q", tt.bytes, got, tt.want)
		}
	}
}
