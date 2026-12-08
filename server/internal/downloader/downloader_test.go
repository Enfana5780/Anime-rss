package downloader

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestQBittorrentLoginAndAdd(t *testing.T) {
	var added bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v2/auth/login":
			if r.FormValue("password") != "secret" {
				_, _ = w.Write([]byte("Fails."))
				return
			}
			http.SetCookie(w, &http.Cookie{Name: "SID", Value: "ok", Path: "/"})
			_, _ = w.Write([]byte("Ok."))
		case "/api/v2/app/version":
			if _, err := r.Cookie("SID"); err != nil {
				w.WriteHeader(403)
				return
			}
			_, _ = w.Write([]byte("v5.0.0"))
		case "/api/v2/torrents/add":
			if err := r.ParseMultipartForm(5 << 20); err != nil {
				w.WriteHeader(400)
				return
			}
			if r.FormValue("savepath") != "/downloads/Show" {
				w.WriteHeader(400)
				return
			}
			f, _, err := r.FormFile("torrents")
			if err != nil {
				w.WriteHeader(400)
				return
			}
			b, _ := io.ReadAll(f)
			added = len(b) > 0
			_, _ = w.Write([]byte("Ok."))
		default:
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()
	q := NewQBittorrent(srv.URL, "admin", "secret", 5*time.Second)
	v, err := q.Test(context.Background())
	if err != nil || v != "v5.0.0" {
		t.Fatalf("Test = %q, %v", v, err)
	}
	_, err = q.AddTorrent(context.Background(), []byte("d4:infod4:name4:testee"), AddOptions{InfoHash: "abc", SavePath: "/downloads/Show", Tags: []string{"anime"}})
	if err != nil {
		t.Fatal(err)
	}
	if !added {
		t.Fatal("torrent was not uploaded")
	}
}

func TestQBittorrentAuthFailure(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("Fails."))
	}))
	defer srv.Close()
	q := NewQBittorrent(srv.URL, "admin", "bad", 5*time.Second)
	if _, err := q.Test(context.Background()); err == nil || !strings.Contains(err.Error(), "用户名或密码") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestTransmissionHandshakeAndDuplicate(t *testing.T) {
	var calls int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Transmission-Session-Id") != "session-1" {
			w.Header().Set("X-Transmission-Session-Id", "session-1")
			w.Header().Set("X-Transmission-Rpc-Version", "17")
			w.WriteHeader(409)
			return
		}
		calls++
		var req struct {
			Method    string         `json:"method"`
			Arguments map[string]any `json:"arguments"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		switch req.Method {
		case "session-get", "session_get":
			_ = json.NewEncoder(w).Encode(map[string]any{"result": "success", "arguments": map[string]any{"version": "4.1.0"}})
		case "torrent-add", "torrent_add":
			_ = json.NewEncoder(w).Encode(map[string]any{"result": "success", "arguments": map[string]any{"torrent-duplicate": map[string]any{"id": 7, "hashString": "abc"}}})
		default:
			_ = json.NewEncoder(w).Encode(map[string]any{"result": "method not recognized"})
		}
	}))
	defer srv.Close()
	tr := NewTransmission(srv.URL, "", "", 5*time.Second)
	v, err := tr.Test(context.Background())
	if err != nil || !strings.Contains(v, "4.1.0") {
		t.Fatalf("Test = %q, %v", v, err)
	}
	id, err := tr.AddTorrent(context.Background(), []byte("torrent-bytes"), AddOptions{InfoHash: "abc", SavePath: "/x"})
	if err != nil {
		t.Fatal(err)
	}
	if id != "7" {
		t.Fatalf("remote id = %s", id)
	}
	if calls == 0 {
		t.Fatal("no RPC call after handshake")
	}
}

func TestAria2Params(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Method string `json:"method"`
			Params []any  `json:"params"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		if req.Method == "aria2.getVersion" {
			_ = json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": "animerss", "result": map[string]any{"version": "1.37.0"}})
			return
		}
		if req.Method == "aria2.addTorrent" {
			if len(req.Params) != 4 || req.Params[0] != "token:key" || req.Params[3].(map[string]any)["dir"] != "/downloads/Show" {
				w.WriteHeader(400)
				_, _ = w.Write([]byte(`{"error":{"message":"bad params"}}`))
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": "animerss", "result": "gid-1"})
			return
		}
		w.WriteHeader(400)
	}))
	defer srv.Close()
	a := NewAria2(srv.URL, "key", 5*time.Second)
	v, err := a.Test(context.Background())
	if err != nil || v != "1.37.0" {
		t.Fatalf("Test = %q, %v", v, err)
	}
	id, err := a.AddTorrent(context.Background(), []byte("torrent"), AddOptions{SavePath: "/downloads/Show"})
	if err != nil {
		t.Fatal(err)
	}
	if id != "gid-1" {
		t.Fatalf("remote id = %s", id)
	}
}

func TestQBittorrentStatusAndRemove(t *testing.T) {
	var deleted bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/api/v2/auth/login":
			_, _ = w.Write([]byte("Ok."))
		case r.URL.Path == "/api/v2/torrents/info":
			_, _ = w.Write([]byte(`[{"hash":"abc","name":"Show","progress":1,"state":"uploading","save_path":"/downloads","content_path":"/downloads/Show"}]`))
		case r.URL.Path == "/api/v2/torrents/delete":
			_ = r.ParseForm()
			deleted = r.FormValue("deleteFiles") == "false"
			_, _ = w.Write([]byte("OK"))
		default:
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()
	q := NewQBittorrent(srv.URL, "admin", "secret", 5*time.Second)
	st, err := q.Status(context.Background(), "abc", "abc")
	if err != nil || !st.Completed || st.ContentPath != "/downloads/Show" {
		t.Fatalf("status = %+v, %v", st, err)
	}
	if err := q.RemoveTask(context.Background(), "abc", "abc", false); err != nil {
		t.Fatal(err)
	}
	if !deleted {
		t.Fatal("deleteFiles should be false")
	}
}

func TestNewQBittorrentEnhancedEdition(t *testing.T) {
	a := New("qbittorrent_enhanced", "http://127.0.0.1:8080", "user", "pass", time.Second)
	if _, ok := a.(*QBittorrent); !ok {
		t.Fatalf("got %T, want *QBittorrent", a)
	}
}

func TestQBittorrentRetriesPostBodyAfter403(t *testing.T) {
	adds := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v2/auth/login":
			http.SetCookie(w, &http.Cookie{Name: "SID", Value: "ok", Path: "/"})
			_, _ = w.Write([]byte("Ok."))
		case "/api/v2/torrents/add":
			adds++
			if adds == 1 {
				w.WriteHeader(http.StatusForbidden)
				return
			}
			if err := r.ParseMultipartForm(5 << 20); err != nil {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			f, _, err := r.FormFile("torrents")
			if err != nil {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			b, _ := io.ReadAll(f)
			if len(b) == 0 {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			_, _ = w.Write([]byte("Ok."))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	q := NewQBittorrent(srv.URL, "admin", "secret", 5*time.Second)
	if _, err := q.AddTorrent(context.Background(), []byte("d4:infod4:name4:testee"), AddOptions{InfoHash: "abc", SavePath: "/downloads/Show"}); err != nil {
		t.Fatal(err)
	}
	if adds != 2 {
		t.Fatalf("add attempts = %d, want 2", adds)
	}
}

func TestQBittorrentLogin204WithPortCookie(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v2/auth/login":
			http.SetCookie(w, &http.Cookie{Name: "QBT_SID_8080", Value: "ok", Path: "/"})
			w.WriteHeader(http.StatusNoContent)
		case "/api/v2/app/version":
			if c, err := r.Cookie("QBT_SID_8080"); err != nil || c.Value != "ok" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			_, _ = w.Write([]byte("v5.3.1"))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	q := NewQBittorrent(srv.URL, "admin", "secret", 5*time.Second)
	v, err := q.Test(context.Background())
	if err != nil || v != "v5.3.1" {
		t.Fatalf("Test = %q, %v", v, err)
	}
}

func TestQBittorrentLogin401(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer srv.Close()
	q := NewQBittorrent(srv.URL, "admin", "wrong", 5*time.Second)
	if _, err := q.Test(context.Background()); err == nil || !strings.Contains(err.Error(), "用户名或密码错误") {
		t.Fatalf("Test error = %v, want credentials error", err)
	}
}

func TestQBittorrentRetriesAfter401(t *testing.T) {
	versionCalls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v2/auth/login":
			http.SetCookie(w, &http.Cookie{Name: "QBT_SID_8080", Value: "ok", Path: "/"})
			w.WriteHeader(http.StatusNoContent)
		case "/api/v2/app/version":
			versionCalls++
			if versionCalls == 1 {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			if c, err := r.Cookie("QBT_SID_8080"); err != nil || c.Value != "ok" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			_, _ = w.Write([]byte("v5.3.1"))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	q := NewQBittorrent(srv.URL, "admin", "secret", 5*time.Second)
	v, err := q.Test(context.Background())
	if err != nil || v != "v5.3.1" {
		t.Fatalf("Test = %q, %v", v, err)
	}
	if versionCalls != 2 {
		t.Fatalf("version calls = %d, want 2", versionCalls)
	}
}
