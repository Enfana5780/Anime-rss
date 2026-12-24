package downloader

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestTransmissionSelectionAndCompletion(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Method    string         `json:"method"`
			Arguments map[string]any `json:"arguments"`
			RPC       string         `json:"jsonrpc"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Error(err)
		}
		if req.RPC != "" {
			t.Error("mixed RPC formats")
		}
		if req.Method == "torrent-add" {
			args := req.Arguments
			if args["download-dir"] != "/video" || args["files-wanted"] == nil || args["files-unwanted"] == nil {
				t.Error(args)
			}
			io.WriteString(w, `{"result":"success","arguments":{"torrent-added":{"id":4}}}`)
		} else {
			io.WriteString(w, `{"result":"success","arguments":{"torrents":[{"percentDone":0.9999}]}}`)
		}
	}))
	defer srv.Close()
	tr := NewTransmission(srv.URL, "", "", time.Second)
	if _, err := tr.AddTorrent(context.Background(), []byte("fixture"), AddOptions{SavePath: "/video", FilesWanted: []int{1}, FilesUnwanted: []int{0, 2}}); err != nil {
		t.Fatal(err)
	}
	st, err := tr.Status(context.Background(), "", "hash")
	if err != nil || st.Completed {
		t.Fatal(st, err)
	}
}
func TestQBittorrentSelectionFailsClosed(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v2/torrents/info":
			io.WriteString(w, `[{"hash":"hash","progress":0.99999,"state":"downloading"}]`)
		case "/api/v2/torrents/files":
			io.WriteString(w, `[{"index":0},{"index":1},{"index":2}]`)
		case "/api/v2/torrents/filePrio":
			if r.FormValue("id") != "0|2" || r.FormValue("priority") != "0" {
				t.Error("wrong selection")
			}
			w.WriteHeader(409)
		default:
			t.Error("unexpected request", r.URL.Path)
		}
	}))
	defer srv.Close()
	q := NewQBittorrent(srv.URL, "", "", time.Second)
	st, err := q.Status(context.Background(), "", "hash")
	if err != nil || st.Completed {
		t.Fatal(st, err)
	}
	if err := q.setFilePriorities(context.Background(), "hash", []int{1}, false); err == nil {
		t.Fatal("failed selection was accepted")
	}
}
