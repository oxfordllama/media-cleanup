package main

import (
	"testing"
)

func TestMapPath_WithMappings(t *testing.T) {
	cfg := &Config{
		PathMappings: []PathMapping{
			{From: "/downloads", To: "/media/media"},
			{From: "/movies", To: "/media/media/Movies"},
			{From: "/tv", To: "/media/media/TV Shows"},
		},
	}

	tests := []struct {
		input, expected string
	}{
		{"/downloads/Downloads/completed/Movie.mkv", "/media/media/Downloads/completed/Movie.mkv"},
		{"/movies/Inception (2010)/movie.mkv", "/media/media/Movies/Inception (2010)/movie.mkv"},
		{"/tv/Breaking Bad", "/media/media/TV Shows/Breaking Bad"},
		{"/other/path", "/other/path"},
	}

	for _, tt := range tests {
		got := cfg.MapPath(tt.input)
		if got != tt.expected {
			t.Errorf("MapPath(%q) = %q, want %q", tt.input, got, tt.expected)
		}
	}
}

func TestMapPath_NoMappings(t *testing.T) {
	cfg := &Config{}
	path := "/movies/test.mkv"
	if got := cfg.MapPath(path); got != path {
		t.Errorf("MapPath(%q) = %q, want %q (identity)", path, got, path)
	}
}
