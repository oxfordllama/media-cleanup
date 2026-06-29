package tautulli

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// jsonInt64 handles Tautulli fields that may be a JSON string, number, or null.
type jsonInt64 int64

func (j *jsonInt64) UnmarshalJSON(data []byte) error {
	s := strings.Trim(string(data), `"`)
	if s == "" || s == "null" {
		*j = 0
		return nil
	}
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return fmt.Errorf("jsonInt64: cannot parse %q: %w", s, err)
	}
	*j = jsonInt64(n)
	return nil
}

// jsonInt handles Tautulli fields that may be a JSON string or number.
type jsonInt string

func (j jsonInt) String() string { return string(j) }

func (j *jsonInt) UnmarshalJSON(data []byte) error {
	s := strings.Trim(string(data), `"`)
	if s == "null" {
		*j = ""
		return nil
	}
	*j = jsonInt(s)
	return nil
}

// Client talks to the Tautulli API.
type Client struct {
	baseURL    string
	apiKey     string
	httpClient *http.Client
}

// LibraryItem represents a media item from Tautulli.
// Note: Tautulli returns inconsistent types — some numeric fields come as
// strings, and null values appear for unwatched items. We use json.Number
// and *json.Number to handle this gracefully.
type LibraryItem struct {
	RatingKey            string    `json:"rating_key"`
	Title                string    `json:"title"`
	Year                 string    `json:"year"`
	MediaType            string    `json:"media_type"`
	SectionID            jsonInt   `json:"section_id"` // string in get_libraries, int in get_library_media_info
	SectionName          string    `json:"section_name"`
	LastPlayed           *int64    `json:"last_played"`       // null when never played
	PlayCount            *int      `json:"play_count"`        // null when never played
	AddedAt              jsonInt64 `json:"added_at"`          // string in get_library_media_info
	FileSize             jsonInt64 `json:"file_size"`         // string in get_library_media_info
	GrandparentTitle     string    `json:"grandparent_title"` // series name for episodes
	GrandparentRatingKey string    `json:"grandparent_rating_key"`
	ParentTitle          string    `json:"parent_title"` // season name for episodes
}

// jsonString handles Tautulli fields that may be a JSON string or number.
type jsonString string

func (j *jsonString) UnmarshalJSON(data []byte) error {
	s := strings.Trim(string(data), `"`)
	if s == "null" || s == "" {
		*j = ""
		return nil
	}
	*j = jsonString(s)
	return nil
}

// WatchHistory represents a history record from Tautulli.
type WatchHistory struct {
	RatingKey            jsonString `json:"rating_key"`
	GrandparentRatingKey jsonString `json:"grandparent_rating_key"`
	Title                string     `json:"title"`
	GrandparentTitle     string     `json:"grandparent_title"`
	Date                 int64      `json:"date"`
	User                 string     `json:"user"`
	WatchedStatus        int        `json:"watched_status"` // 0=unwatched, 0.5=partial, 1=watched
	MediaType            string     `json:"media_type"`
	FullTitle            string     `json:"full_title"`
	GUID                 string     `json:"guid"`
}

// apiResponse wraps all Tautulli responses.
type apiResponse struct {
	Response struct {
		Result  string          `json:"result"`
		Message string          `json:"message"`
		Data    json.RawMessage `json:"data"`
	} `json:"response"`
}

func NewClient(baseURL, apiKey string) *Client {
	return &Client{
		baseURL: baseURL,
		apiKey:  apiKey,
		httpClient: &http.Client{
			Timeout: 60 * time.Second,
		},
	}
}

func (c *Client) doRequest(cmd string, params map[string]string) (json.RawMessage, error) {
	u, err := url.Parse(fmt.Sprintf("%s/api/v2", c.baseURL))
	if err != nil {
		return nil, fmt.Errorf("parsing URL: %w", err)
	}

	q := u.Query()
	q.Set("apikey", c.apiKey)
	q.Set("cmd", cmd)
	for k, v := range params {
		q.Set(k, v)
	}
	u.RawQuery = q.Encode()

	resp, err := c.httpClient.Get(u.String())
	if err != nil {
		return nil, fmt.Errorf("tautulli %s: %w", cmd, err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("reading response: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("tautulli %s returned %d: %s", cmd, resp.StatusCode, string(body))
	}

	var apiResp apiResponse
	if err := json.Unmarshal(body, &apiResp); err != nil {
		return nil, fmt.Errorf("parsing tautulli response: %w", err)
	}

	if apiResp.Response.Result != "success" {
		return nil, fmt.Errorf("tautulli %s failed: %s", cmd, apiResp.Response.Message)
	}

	return apiResp.Response.Data, nil
}

// GetLibraryMediaInfo returns all items in a library section.
func (c *Client) GetLibraryMediaInfo(sectionID string, length int) ([]LibraryItem, error) {
	data, err := c.doRequest("get_library_media_info", map[string]string{
		"section_id": strings.TrimSpace(sectionID),
		"length":     fmt.Sprintf("%d", length),
	})
	if err != nil {
		return nil, err
	}

	var result struct {
		Data []LibraryItem `json:"data"`
	}
	if err := json.Unmarshal(data, &result); err != nil {
		return nil, fmt.Errorf("parsing library items: %w", err)
	}

	return result.Data, nil
}

// GetHistory returns watch history.
func (c *Client) GetHistory(length int) ([]WatchHistory, error) {
	data, err := c.doRequest("get_history", map[string]string{
		"length": fmt.Sprintf("%d", length),
	})
	if err != nil {
		return nil, err
	}

	var result struct {
		Data []WatchHistory `json:"data"`
	}
	if err := json.Unmarshal(data, &result); err != nil {
		return nil, fmt.Errorf("parsing history: %w", err)
	}

	return result.Data, nil
}

// GetWatchedRatingKeys returns sets of rating keys that have any watch history.
// Returns (movieRatingKeys, showGrandparentRatingKeys) for fast lookup.
func (c *Client) GetWatchedRatingKeys(maxRecords int) (movies map[string]bool, shows map[string]bool, err error) {
	history, err := c.GetHistory(maxRecords)
	if err != nil {
		return nil, nil, err
	}

	movies = make(map[string]bool)
	shows = make(map[string]bool)

	for _, h := range history {
		switch h.MediaType {
		case "movie":
			movies[string(h.RatingKey)] = true
		case "episode":
			// Use grandparent_rating_key to mark the show as watched
			if h.GrandparentRatingKey != "" {
				shows[string(h.GrandparentRatingKey)] = true
			}
		}
	}

	return movies, shows, nil
}

// GetLibraries returns all Plex libraries known to Tautulli.
type Library struct {
	SectionID   jsonInt `json:"section_id"` // always a string from this endpoint, but use jsonInt for safety
	SectionName string  `json:"section_name"`
	SectionType string  `json:"section_type"` // "movie", "show", "artist"
	Count       string  `json:"count"`
}

func (c *Client) GetLibraries() ([]Library, error) {
	data, err := c.doRequest("get_libraries", nil)
	if err != nil {
		return nil, err
	}

	var libs []Library
	if err := json.Unmarshal(data, &libs); err != nil {
		return nil, fmt.Errorf("parsing libraries: %w", err)
	}

	return libs, nil
}

// GetMetadata returns metadata for a specific rating key.
type Metadata struct {
	RatingKey  string    `json:"rating_key"`
	Title      string    `json:"title"`
	Year       string    `json:"year"`
	MediaType  string    `json:"media_type"`
	LastPlayed *int64    `json:"last_played"`
	PlayCount  jsonInt64 `json:"play_count"`
	FilePath   string    `json:"file"`
	FileSize   jsonInt64 `json:"file_size"`
	GUIDs      []string  `json:"guids"` // e.g. ["imdb://tt1234567", "tmdb://12345"]
	IMDBID     string    `json:"imdb_id,omitempty"`
	TMDBID     jsonInt64 `json:"tmdb_id,omitempty"`
}

func (c *Client) GetMetadata(ratingKey string) (*Metadata, error) {
	data, err := c.doRequest("get_metadata", map[string]string{
		"rating_key": ratingKey,
	})
	if err != nil {
		return nil, err
	}

	var meta Metadata
	if err := json.Unmarshal(data, &meta); err != nil {
		return nil, fmt.Errorf("parsing metadata: %w", err)
	}

	return &meta, nil
}
