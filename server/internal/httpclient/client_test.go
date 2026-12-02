package httpclient

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestSetProxyURLBuildsFreshHTTP1Transport(t *testing.T) {
	c := New(nil)
	old := c.proxied
	if err := c.SetProxyURL("http://127.0.0.1:7890"); err != nil {
		t.Fatal(err)
	}
	if c.proxied == old {
		t.Fatal("proxy transport was reused")
	}
	if c.proxied.Proxy == nil {
		t.Fatal("proxy function was not set")
	}
	if c.proxied.ForceAttemptHTTP2 {
		t.Fatal("proxy transport should not force HTTP/2")
	}
	if c.proxied.TLSClientConfig == nil || len(c.proxied.TLSClientConfig.NextProtos) != 1 || c.proxied.TLSClientConfig.NextProtos[0] != "http/1.1" {
		t.Fatal("proxy transport should force HTTP/1.1 ALPN")
	}
	if !c.ProxyAvailable() {
		t.Fatal("proxy should be available")
	}
	if err := c.SetProxyURL(""); err != nil {
		t.Fatal(err)
	}
	if c.ProxyAvailable() || c.proxied.Proxy != nil {
		t.Fatal("empty proxy URL should clear proxy")
	}
}

func TestSetProxyURLRejectsInvalidScheme(t *testing.T) {
	c := New(nil)
	if err := c.SetProxyURL("socks5://127.0.0.1:7890"); err == nil {
		t.Fatal("expected invalid scheme error")
	}
}

func TestIsProtocolError(t *testing.T) {
	for _, msg := range []string{
		"net/http: HTTP/1.x transport connection broken: malformed HTTP response",
		"unexpected EOF",
		"server closed idle connection",
	} {
		if !isProtocolError(errors.New(msg)) {
			t.Fatalf("expected protocol error: %s", msg)
		}
	}
	if isProtocolError(errors.New("connection refused")) {
		t.Fatal("connection refused should not be treated as protocol error")
	}
}

func TestProxyRequestUsesConfiguredProxy(t *testing.T) {
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Host != "example.invalid" {
			t.Errorf("proxy saw host %q", r.URL.Host)
		}
		_, _ = w.Write([]byte("proxied-ok"))
	}))
	defer proxy.Close()
	c := New(nil)
	if err := c.SetProxyURL(proxy.URL); err != nil {
		t.Fatal(err)
	}
	resp, err := c.Do(context.Background(), "http://example.invalid/test", RequestOptions{SourceID: "test", ProxyMode: "proxy", Timeout: 5 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	if string(resp.Body) != "proxied-ok" {
		t.Fatalf("body = %q", resp.Body)
	}
}
