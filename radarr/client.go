package radarr

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

// Client talks to the Radarr API.
type Client struct {
	baseURL    string
	apiKey     string
	httpClient *http.Client
}

// Movie represents a Radarr movie.
type Movie struct {
	ID         int        `json:"id"`
	Title      string     `json:"title"`
	Path       string     `json:"path"`
	SizeOnDisk int64      `json:"sizeOnDisk"`
	HasFile    bool       `json:"hasFile"`
	Status     string     `json:"status"`
	TMDBID     int        `json:"tmdbId"`
	IMDBID     string     `json:"imdbId"`
	Year       int        `json:"year"`
	MovieFile  *MovieFile `json:"movieFile"`
}

// MovieFile represents the actual file on disk for a movie.
type MovieFile struct {
	ID           int        `json:"id"`
	MovieID      int        `json:"movieId"`
	RelativePath string     `json:"relativePath"`
	Path         string     `json:"path"`
	Size         int64      `json:"size"`
	Quality      Quality    `json:"quality"`
	DateAdded    string     `json:"dateAdded"`
	SceneName    string     `json:"sceneName"`
	MediaInfo    *MediaInfo `json:"mediaInfo"`
}

type Quality struct {
	Quality  QualityDetail `json:"quality"`
	Revision Revision      `json:"revision"`
}

type QualityDetail struct {
	ID         int    `json:"id"`
	Name       string `json:"name"`
	Resolution int    `json:"resolution"`
}

type Revision struct {
	Version  int  `json:"version"`
	Real     int  `json:"real"`
	IsRepack bool `json:"isRepack"`
}

type MediaInfo struct {
	VideoCodec string `json:"videoCodec"`
	AudioCodec string `json:"audioCodec"`
	Resolution string `json:"resolution"`
}

func NewClient(baseURL, apiKey string) *Client {
	return &Client{
		baseURL: baseURL,
		apiKey:  apiKey,
		httpClient: &http.Client{
			Timeout: 30 * time.Second,
		},
	}
}

func (c *Client) doRequest(endpoint string, result interface{}) error {
	url := fmt.Sprintf("%s/api/v3/%s", c.baseURL, endpoint)
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return fmt.Errorf("creating request: %w", err)
	}
	req.Header.Set("X-Api-Key", c.apiKey)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("executing request to %s: %w", endpoint, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("radarr %s returned %d: %s", endpoint, resp.StatusCode, string(body))
	}

	return json.NewDecoder(resp.Body).Decode(result)
}

// GetMovies returns all movies in Radarr.
func (c *Client) GetMovies() ([]Movie, error) {
	var movies []Movie
	if err := c.doRequest("movie", &movies); err != nil {
		return nil, err
	}
	return movies, nil
}
