package rtorrent

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestGetTorrents_ParsesResponse(t *testing.T) {
	// Simulated rTorrent XMLRPC response with 1 torrent
	xmlResp := `<?xml version="1.0" encoding="UTF-8"?>
<methodResponse>
<params>
<param><value><array><data>
<value><array><data>
  <value><string>AABBCCDD11223344</string></value>
  <value><string>Ubuntu.22.04.iso</string></value>
  <value><string>/downloads/Ubuntu.22.04.iso</string></value>
  <value><string>/downloads</string></value>
  <value><i8>4700000000</i8></value>
  <value><i8>1</i8></value>
  <value><i8>1500</i8></value>
  <value><string>linux</string></value>
  <value><i8>1</i8></value>
</data></array></value>
</data></array></value></param>
</params>
</methodResponse>`

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Verify basic auth
		user, pass, ok := r.BasicAuth()
		if !ok || user != "testuser" || pass != "testpass" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "text/xml")
		w.Write([]byte(xmlResp))
	}))
	defer srv.Close()

	client := NewClient(srv.URL, "testuser", "testpass")
	torrents, err := client.GetTorrents()
	if err != nil {
		t.Fatal(err)
	}

	if len(torrents) != 1 {
		t.Fatalf("expected 1 torrent, got %d", len(torrents))
	}

	tor := torrents[0]
	if tor.Hash != "AABBCCDD11223344" {
		t.Errorf("hash: got %q", tor.Hash)
	}
	if tor.Name != "Ubuntu.22.04.iso" {
		t.Errorf("name: got %q", tor.Name)
	}
	if tor.Path != "/downloads/Ubuntu.22.04.iso" {
		t.Errorf("path: got %q", tor.Path)
	}
	if tor.Directory != "/downloads" {
		t.Errorf("directory: got %q", tor.Directory)
	}
	if tor.SizeBytes != 4700000000 {
		t.Errorf("size: got %d", tor.SizeBytes)
	}
	if !tor.Complete {
		t.Error("expected complete=true")
	}
	if tor.Ratio != 1.5 {
		t.Errorf("ratio: got %f, want 1.5", tor.Ratio)
	}
	if tor.Label != "linux" {
		t.Errorf("label: got %q, want 'linux'", tor.Label)
	}
	if !tor.IsActive {
		t.Error("expected isActive=true")
	}
}

func TestGetTorrents_HandlesFault(t *testing.T) {
	xmlResp := `<?xml version="1.0"?>
<methodResponse>
<fault><value><struct>
<member><name>faultCode</name><value><int>-503</int></value></member>
<member><name>faultString</name><value><string>Method not found</string></value></member>
</struct></value></fault>
</methodResponse>`

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(xmlResp))
	}))
	defer srv.Close()

	client := NewClient(srv.URL, "", "")
	_, err := client.GetTorrents()
	if err == nil {
		t.Fatal("expected error for fault response")
	}
}

func TestGetTorrents_HandlesEmptyList(t *testing.T) {
	xmlResp := `<?xml version="1.0"?>
<methodResponse>
<params><param><value><array><data>
</data></array></value></param></params>
</methodResponse>`

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(xmlResp))
	}))
	defer srv.Close()

	client := NewClient(srv.URL, "", "")
	torrents, err := client.GetTorrents()
	if err != nil {
		t.Fatal(err)
	}
	if len(torrents) != 0 {
		t.Errorf("expected 0 torrents, got %d", len(torrents))
	}
}

func TestParseInt64(t *testing.T) {
	tests := []struct {
		name string
		val  xmlValue
		want int64
	}{
		{"i8", xmlValue{I8: "42"}, 42},
		{"int", xmlValue{Int: "100"}, 100},
		{"string fallback", xmlValue{String: "999"}, 999},
		{"i8 priority", xmlValue{I8: "1", Int: "2", String: "3"}, 1},
		{"empty", xmlValue{}, 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := parseInt64(tt.val)
			if got != tt.want {
				t.Errorf("got %d, want %d", got, tt.want)
			}
		})
	}
}
