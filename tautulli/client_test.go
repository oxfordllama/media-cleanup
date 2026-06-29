package tautulli

import (
	"encoding/json"
	"testing"
)

func TestLibraryItemUnmarshal_NullFields(t *testing.T) {
	// Real Tautulli response: unwatched item has null last_played and play_count,
	// and added_at is a string, section_id is an int.
	raw := `{
		"section_id": 1,
		"section_type": "movie",
		"added_at": "1508021803",
		"media_type": "movie",
		"rating_key": "145",
		"title": "Zootopia",
		"year": "2016",
		"last_played": null,
		"play_count": null,
		"file_size": "5867488699"
	}`

	var item LibraryItem
	if err := json.Unmarshal([]byte(raw), &item); err != nil {
		t.Fatalf("unmarshal failed: %v", err)
	}

	if item.Title != "Zootopia" {
		t.Errorf("title = %q, want Zootopia", item.Title)
	}
	if item.LastPlayed != nil {
		t.Errorf("last_played should be nil, got %v", *item.LastPlayed)
	}
	if item.PlayCount != nil {
		t.Errorf("play_count should be nil, got %v", *item.PlayCount)
	}
	if int64(item.AddedAt) != 1508021803 {
		t.Errorf("added_at = %d, want 1508021803", int64(item.AddedAt))
	}
	if int64(item.FileSize) != 5867488699 {
		t.Errorf("file_size = %d, want 5867488699", int64(item.FileSize))
	}
	if item.SectionID.String() != "1" {
		t.Errorf("section_id = %q, want '1'", item.SectionID.String())
	}
	if item.Year != "2016" {
		t.Errorf("year = %q, want 2016", item.Year)
	}
}

func TestLibraryItemUnmarshal_WatchedItem(t *testing.T) {
	// Watched item: last_played is int, play_count is int
	raw := `{
		"title": "Your Name.",
		"year": "2016",
		"last_played": 1529460601,
		"play_count": 1,
		"added_at": "1529187506",
		"rating_key": "1234",
		"section_id": "1",
		"file_size": "0"
	}`

	var item LibraryItem
	if err := json.Unmarshal([]byte(raw), &item); err != nil {
		t.Fatalf("unmarshal failed: %v", err)
	}

	if item.LastPlayed == nil || *item.LastPlayed != 1529460601 {
		t.Errorf("last_played = %v, want 1529460601", item.LastPlayed)
	}
	if item.PlayCount == nil || *item.PlayCount != 1 {
		t.Errorf("play_count = %v, want 1", item.PlayCount)
	}
	if int64(item.AddedAt) != 1529187506 {
		t.Errorf("added_at = %d, want 1529187506", int64(item.AddedAt))
	}
}

func TestLibraryUnmarshal_StringSectionID(t *testing.T) {
	// get_libraries returns section_id as string
	raw := `{
		"section_id": "2",
		"section_name": "TV Shows",
		"section_type": "show",
		"count": "535"
	}`

	var lib Library
	if err := json.Unmarshal([]byte(raw), &lib); err != nil {
		t.Fatalf("unmarshal failed: %v", err)
	}

	if lib.SectionID.String() != "2" {
		t.Errorf("section_id = %q, want '2'", lib.SectionID.String())
	}
	if lib.SectionType != "show" {
		t.Errorf("section_type = %q, want 'show'", lib.SectionType)
	}
}

func TestMetadataUnmarshal(t *testing.T) {
	raw := `{
		"rating_key": "145",
		"title": "Zootopia",
		"year": "2016",
		"media_type": "movie",
		"last_played": null,
		"play_count": "0",
		"file": "/movies/Zootopia (2016)/movie.mkv",
		"file_size": "5867488699",
		"guids": ["imdb://tt2948356", "tmdb://269149"],
		"imdb_id": "tt2948356",
		"tmdb_id": "269149"
	}`

	var meta Metadata
	if err := json.Unmarshal([]byte(raw), &meta); err != nil {
		t.Fatalf("unmarshal failed: %v", err)
	}

	if meta.IMDBID != "tt2948356" {
		t.Errorf("imdb_id = %q, want tt2948356", meta.IMDBID)
	}
	if int64(meta.TMDBID) != 269149 {
		t.Errorf("tmdb_id = %d, want 269149", int64(meta.TMDBID))
	}
	if int64(meta.FileSize) != 5867488699 {
		t.Errorf("file_size = %d, want 5867488699", int64(meta.FileSize))
	}
	if len(meta.GUIDs) != 2 {
		t.Errorf("guids len = %d, want 2", len(meta.GUIDs))
	}
}
