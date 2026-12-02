package api

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestAdminAuth(t *testing.T) {
	called := false
	h := (&Server{Dev: false}).requireAdmin(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		w.WriteHeader(200)
	}))
	req := httptest.NewRequest("GET", Prefix+"/health", nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != 403 || called {
		t.Fatalf("without header: code=%d called=%v", w.Code, called)
	}
	req = httptest.NewRequest("GET", Prefix+"/health", nil)
	req.Header.Set("X-Trim-Isadmin", "true")
	w = httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != 200 || !called {
		t.Fatalf("with header: code=%d called=%v", w.Code, called)
	}
}

func TestOriginCheck(t *testing.T) {
	h := (&Server{Dev: false, StrictOrigin: true}).requireAdmin(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(200)
	}))
	req := httptest.NewRequest("POST", Prefix+"/settings", nil)
	req.Host = "nas.local:5666"
	req.Header.Set("X-Trim-Isadmin", "true")
	req.Header.Set("X-Requested-With", "XMLHttpRequest")
	req.Header.Set("Origin", "http://evil.example")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != 403 {
		t.Fatalf("mismatched origin code=%d", w.Code)
	}
	req = httptest.NewRequest("POST", Prefix+"/settings", nil)
	req.Host = "nas.local:5666"
	req.Header.Set("X-Trim-Isadmin", "true")
	req.Header.Set("X-Requested-With", "XMLHttpRequest")
	req.Header.Set("Origin", "http://nas.local:5666")
	w = httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != 200 {
		t.Fatalf("matching origin code=%d", w.Code)
	}
}

func TestStateChangeRequiresRequestedWith(t *testing.T) {
	h := (&Server{Dev: false}).requireAdmin(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(200)
	}))
	req := httptest.NewRequest("POST", Prefix+"/settings", nil)
	req.Host = "nas.local:5666"
	req.Header.Set("X-Trim-Isadmin", "true")
	req.Header.Set("Origin", "http://nas.local:5666")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != 403 {
		t.Fatalf("missing request marker code=%d", w.Code)
	}
}

func TestGatewayOriginFallback(t *testing.T) {
	h := (&Server{Dev: false}).requireAdmin(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(200)
	}))
	req := httptest.NewRequest("POST", Prefix+"/settings", nil)
	req.Host = "app.sock"
	req.Header.Set("X-Trim-Isadmin", "true")
	req.Header.Set("X-Trim-Userid", "1000")
	req.Header.Set("X-Requested-With", "XMLHttpRequest")
	req.Header.Set("Origin", "http://nas.local:5666")
	req.Header.Set("Sec-Fetch-Site", "same-origin")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != 200 {
		t.Fatalf("gateway same-origin code=%d", w.Code)
	}
	req = httptest.NewRequest("POST", Prefix+"/settings", nil)
	req.Host = "app.sock"
	req.Header.Set("X-Trim-Isadmin", "true")
	req.Header.Set("X-Trim-Userid", "1000")
	req.Header.Set("X-Requested-With", "XMLHttpRequest")
	req.Header.Set("Origin", "http://evil.example")
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	w = httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != 403 {
		t.Fatalf("gateway cross-site code=%d", w.Code)
	}
}
