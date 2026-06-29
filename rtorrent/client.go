package rtorrent

import (
	"bytes"
	"crypto/tls"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"time"
)

// Client talks to rTorrent via XMLRPC.
type Client struct {
	url        string
	user       string
	password   string
	httpClient *http.Client
}

// Torrent represents a torrent in rTorrent.
type Torrent struct {
	Hash      string
	Name      string
	Path      string // Base path (d.base_path)
	Directory string // Download directory (d.directory)
	SizeBytes int64
	Complete  bool
	Ratio     float64
	Label     string
	IsActive  bool
}

func NewClient(url, user, password string) *Client {
	return &Client{
		url:      url,
		user:     user,
		password: password,
		httpClient: &http.Client{
			Timeout: 30 * time.Second,
			Transport: &http.Transport{
				TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
			},
		},
	}
}

// xmlrpc response structures
type methodResponse struct {
	XMLName xml.Name `xml:"methodResponse"`
	Params  struct {
		Param struct {
			Value struct {
				Array *xmlArray `xml:"array"`
			} `xml:"value"`
		} `xml:"param"`
	} `xml:"params"`
	Fault *struct {
		Value struct {
			InnerXML string `xml:",innerxml"`
		} `xml:"value"`
	} `xml:"fault"`
}

type xmlArray struct {
	Data struct {
		Values []xmlValue `xml:"value"`
	} `xml:"data"`
}

type xmlValue struct {
	String string    `xml:"string"`
	I8     string    `xml:"i8"`
	Int    string    `xml:"int"`
	Array  *xmlArray `xml:"array"`
}

// GetTorrents returns all torrents from rTorrent using d.multicall2.
func (c *Client) GetTorrents() ([]Torrent, error) {
	// d.multicall2 with "" as the first param (view), "main" as the second
	// returns an array of arrays, where each inner array has the requested fields
	var buf bytes.Buffer
	buf.WriteString(`<?xml version='1.0'?>
<methodCall>
<methodName>d.multicall2</methodName>
<params>
<param><value><string></string></value></param>
<param><value><string>main</string></value></param>
<param><value><string>d.hash=</string></value></param>
<param><value><string>d.name=</string></value></param>
<param><value><string>d.base_path=</string></value></param>
<param><value><string>d.directory=</string></value></param>
<param><value><string>d.size_bytes=</string></value></param>
<param><value><string>d.complete=</string></value></param>
<param><value><string>d.ratio=</string></value></param>
<param><value><string>d.custom1=</string></value></param>
<param><value><string>d.is_active=</string></value></param>
</params>
</methodCall>`)

	req, err := http.NewRequest("POST", c.url, &buf)
	if err != nil {
		return nil, fmt.Errorf("creating request: %w", err)
	}
	req.Header.Set("Content-Type", "text/xml")
	if c.user != "" {
		req.SetBasicAuth(c.user, c.password)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("d.multicall2: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("reading response: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("d.multicall2 returned %d: %s", resp.StatusCode, string(body))
	}

	var mResp methodResponse
	if err := xml.Unmarshal(body, &mResp); err != nil {
		return nil, fmt.Errorf("parsing xmlrpc response: %w", err)
	}

	if mResp.Fault != nil {
		return nil, fmt.Errorf("xmlrpc fault: %s", mResp.Fault.Value.InnerXML)
	}

	if mResp.Params.Param.Value.Array == nil {
		return nil, fmt.Errorf("unexpected response structure (no array)")
	}

	var torrents []Torrent
	for _, row := range mResp.Params.Param.Value.Array.Data.Values {
		if row.Array == nil || len(row.Array.Data.Values) < 9 {
			continue
		}
		vals := row.Array.Data.Values

		sizeBytes := parseInt64(vals[4])
		complete := parseInt64(vals[5]) == 1
		ratio := float64(parseInt64(vals[6])) / 1000.0
		label := vals[7].String              // d.custom1
		isActive := parseInt64(vals[8]) == 1 // d.is_active

		torrents = append(torrents, Torrent{
			Hash:      vals[0].String,
			Name:      vals[1].String,
			Path:      vals[2].String,
			Directory: vals[3].String,
			SizeBytes: sizeBytes,
			Complete:  complete,
			Ratio:     ratio,
			Label:     label,
			IsActive:  isActive,
		})
	}

	return torrents, nil
}

func parseInt64(v xmlValue) int64 {
	s := v.I8
	if s == "" {
		s = v.Int
	}
	if s == "" {
		s = v.String
	}
	var n int64
	fmt.Sscanf(s, "%d", &n)
	return n
}
