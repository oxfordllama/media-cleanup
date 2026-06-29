package scanner

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Entry represents a filesystem entry (file or directory).
type Entry struct {
	Path      string
	Name      string
	Size      int64
	IsDir     bool
	Extension string
}

// mediaExtensions are file extensions we consider media files.
var mediaExtensions = map[string]bool{
	".mkv":  true,
	".mp4":  true,
	".avi":  true,
	".m4v":  true,
	".wmv":  true,
	".flv":  true,
	".mov":  true,
	".ts":   true,
	".webm": true,
	".mpg":  true,
	".mpeg": true,
	".srt":  true,
	".sub":  true,
	".idx":  true,
	".ass":  true,
	".ssa":  true,
	".nfo":  true,
	".jpg":  true,
	".jpeg": true,
	".png":  true,
}

// ignoredExtensions are files we don't care about in orphan detection.
var ignoredExtensions = map[string]bool{
	".txt":     true,
	".nfo":     true,
	".jpg":     true,
	".jpeg":    true,
	".png":     true,
	".srt":     true,
	".sub":     true,
	".idx":     true,
	".ass":     true,
	".ssa":     true,
	".nzb":     true,
	".sfv":     true,
	".torrent": true,
}

// ScanDir returns all top-level entries in a directory.
func ScanDir(dir string) ([]Entry, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("reading directory %s: %w", dir, err)
	}

	var result []Entry
	for _, e := range entries {
		info, err := e.Info()
		if err != nil {
			continue
		}

		entry := Entry{
			Path:      filepath.Join(dir, e.Name()),
			Name:      e.Name(),
			IsDir:     e.IsDir(),
			Extension: strings.ToLower(filepath.Ext(e.Name())),
		}

		if e.IsDir() {
			// Calculate directory size recursively
			entry.Size = dirSize(entry.Path)
		} else {
			entry.Size = info.Size()
		}

		result = append(result, entry)
	}

	return result, nil
}

// ScanMediaFiles returns all media files recursively in a directory.
func ScanMediaFiles(dir string) ([]Entry, error) {
	var result []Entry

	err := filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil // skip errors
		}
		if info.IsDir() {
			return nil
		}

		ext := strings.ToLower(filepath.Ext(info.Name()))
		if isMediaFile(ext) {
			result = append(result, Entry{
				Path:      path,
				Name:      info.Name(),
				Size:      info.Size(),
				IsDir:     false,
				Extension: ext,
			})
		}
		return nil
	})

	if err != nil {
		return nil, fmt.Errorf("walking %s: %w", dir, err)
	}

	return result, nil
}

// IsMediaFile checks if a file extension is a video file.
func IsMediaFile(ext string) bool {
	return isMediaFile(ext)
}

func isMediaFile(ext string) bool {
	switch ext {
	case ".mkv", ".mp4", ".avi", ".m4v", ".wmv", ".flv", ".mov", ".ts", ".webm", ".mpg", ".mpeg":
		return true
	}
	return false
}

// IsIgnoredFile checks if a file extension should be ignored in orphan detection.
func IsIgnoredFile(ext string) bool {
	return ignoredExtensions[ext]
}

// dirSize calculates the total size of all files in a directory.
func dirSize(path string) int64 {
	var size int64
	filepath.Walk(path, func(_ string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return nil
		}
		size += info.Size()
		return nil
	})
	return size
}

// HardlinkInfo contains inode information for detecting hardlinks.
type HardlinkInfo struct {
	Inode  uint64
	Device uint64
	Nlinks uint64
}

// FormatSize formats bytes into human-readable size.
func FormatSize(bytes int64) string {
	const (
		KB = 1024
		MB = KB * 1024
		GB = MB * 1024
		TB = GB * 1024
	)

	switch {
	case bytes >= TB:
		return fmt.Sprintf("%.2f TB", float64(bytes)/float64(TB))
	case bytes >= GB:
		return fmt.Sprintf("%.2f GB", float64(bytes)/float64(GB))
	case bytes >= MB:
		return fmt.Sprintf("%.2f MB", float64(bytes)/float64(MB))
	case bytes >= KB:
		return fmt.Sprintf("%.2f KB", float64(bytes)/float64(KB))
	default:
		return fmt.Sprintf("%d B", bytes)
	}
}
