package sonarr

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

// Client talks to the Sonarr API.
type Client struct {
	baseURL    string
	apiKey     string
	httpClient *http.Client
}

// Series represents a Sonarr series.
type Series struct {
	ID         int    `json:"id"`
	Title      string `json:"title"`
	Path       string `json:"path"`
	SizeOnDisk int64  `json:"sizeOnDisk"`
	Status     string `json:"status"`
	TVDBID     int    `json:"tvdbId"`
}

// Episode represents a Sonarr episode file.
type EpisodeFile struct {
	ID           int        `json:"id"`
	SeriesID     int        `json:"seriesId"`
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
		return fmt.Errorf("sonarr %s returned %d: %s", endpoint, resp.StatusCode, string(body))
	}

	return json.NewDecoder(resp.Body).Decode(result)
}

// GetSeries returns all series in Sonarr.
func (c *Client) GetSeries() ([]Series, error) {
	var series []Series
	if err := c.doRequest("series", &series); err != nil {
		return nil, err
	}
	return series, nil
}

// GetEpisodeFiles returns all episode files for a series.
func (c *Client) GetEpisodeFiles(seriesID int) ([]EpisodeFile, error) {
	var files []EpisodeFile
	if err := c.doRequest(fmt.Sprintf("episodefile?seriesId=%d", seriesID), &files); err != nil {
		return nil, err
	}
	return files, nil
}

// GetAllEpisodeFiles returns every episode file across all series.
func (c *Client) GetAllEpisodeFiles() ([]EpisodeFile, map[int]Series, error) {
	series, err := c.GetSeries()
	if err != nil {
		return nil, nil, fmt.Errorf("getting series: %w", err)
	}

	seriesMap := make(map[int]Series, len(series))
	var allFiles []EpisodeFile

	for _, s := range series {
		seriesMap[s.ID] = s
		files, err := c.GetEpisodeFiles(s.ID)
		if err != nil {
			return nil, nil, fmt.Errorf("getting episode files for %q: %w", s.Title, err)
		}
		allFiles = append(allFiles, files...)
	}

	return allFiles, seriesMap, nil
}
