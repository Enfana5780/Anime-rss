package service

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestParseMailFromAndRecipients(t *testing.T) {
	from, err := parseMailFrom("Anime RSS <bot@example.com>")
	if err != nil {
		t.Fatal(err)
	}
	if from.Address != "bot@example.com" || from.Name != "Anime RSS" {
		t.Fatalf("from = %#v", from)
	}
	addrs, err := parseMailRecipients("Me <me@example.com>，Other <other@example.com>")
	if err != nil {
		t.Fatal(err)
	}
	if len(addrs) != 2 || addrs[0].Address != "me@example.com" || addrs[1].Address != "other@example.com" {
		t.Fatalf("recipients = %#v", addrs)
	}
	if _, err := parseMailFrom("not-an-address"); err == nil {
		t.Fatal("expected invalid from address to fail")
	}
}

func TestServerChanEndpoint(t *testing.T) {
	if got, err := serverChanEndpoint("serverchan", "", "SCT123", ""); err != nil || got != "https://sctapi.ftqq.com/SCT123.send" {
		t.Fatalf("turbo endpoint = %q, %v", got, err)
	}
	if got, err := serverChanEndpoint("serverchan3", "", "sctp456tabc", ""); err != nil || got != "https://456.push.ft07.com/send/sctp456tabc.send" {
		t.Fatalf("serverchan3 endpoint = %q, %v", got, err)
	}
	if got, err := serverChanEndpoint("serverchan", "", "sctp789tabc", ""); err != nil || got != "https://789.push.ft07.com/send/sctp789tabc.send" {
		t.Fatalf("auto serverchan3 endpoint = %q, %v", got, err)
	}
	if got, err := serverChanEndpoint("serverchan3", "", "SCT123", ""); err != nil || got != "https://sctapi.ftqq.com/SCT123.send" {
		t.Fatalf("turbo key in serverchan3 = %q, %v", got, err)
	}
	if got, err := serverChanEndpoint("serverchan", "https://example.com/send", "", ""); err != nil || got != "https://example.com/send" {
		t.Fatalf("explicit endpoint = %q, %v", got, err)
	}
	if _, err := serverChanEndpoint("serverchan3", "", "sctpnotdigits", ""); err == nil {
		t.Fatal("expected invalid sctp key to fail")
	}
}

func TestTruncateNotifyTitle(t *testing.T) {
	got := truncateNotifyTitle("  12345678901234567890123456789012345\n", 32)
	if len([]rune(got)) != 32 {
		t.Fatalf("title length = %d, want 32", len([]rune(got)))
	}
	if strings.Contains(got, "\n") {
		t.Fatalf("title contains newline: %q", got)
	}
}

func TestSplitNotifyText(t *testing.T) {
	text := strings.Repeat("a", 10) + "\n" + strings.Repeat("b", 10)
	chunks := splitNotifyText(text, 12)
	if len(chunks) != 2 {
		t.Fatalf("chunks = %d, want 2", len(chunks))
	}
	if strings.Join(chunks, "") != text {
		t.Fatalf("chunks do not round-trip: %#v", chunks)
	}
	for _, chunk := range chunks {
		if len([]rune(chunk)) > 12 {
			t.Fatalf("chunk too long: %q", chunk)
		}
	}
}

func TestSendServerChanTruncatesTitle(t *testing.T) {
	var gotTitle, gotDesp string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		gotTitle, gotDesp = r.FormValue("title"), r.FormValue("desp")
		_, _ = w.Write([]byte(`{"code":0}`))
	}))
	defer srv.Close()
	a := testNotifyApp()
	if err := a.sendServerChan("serverchan", map[string]any{"endpoint": srv.URL}, strings.Repeat("标", 40), "body"); err != nil {
		t.Fatal(err)
	}
	if len([]rune(gotTitle)) != 32 || gotDesp != "body" {
		t.Fatalf("title=%q desp=%q", gotTitle, gotDesp)
	}
}

func TestSendBarkUsesPushEndpoint(t *testing.T) {
	var paths []string
	var deviceKey string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.Path)
		if r.URL.Path != "/push" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		deviceKey, _ = body["device_key"].(string)
		_, _ = w.Write([]byte(`{"code":200}`))
	}))
	defer srv.Close()
	a := testNotifyApp()
	if err := a.sendBark(map[string]any{"server": srv.URL, "device_key": "key1"}, "title", "body"); err != nil {
		t.Fatal(err)
	}
	if len(paths) != 1 || paths[0] != "/push" || deviceKey != "key1" {
		t.Fatalf("paths=%v deviceKey=%q", paths, deviceKey)
	}
}

func TestSendBarkFallsBackToKeyPath(t *testing.T) {
	var paths []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.Path)
		if r.URL.Path == "/push" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_, _ = w.Write([]byte(`{"code":200}`))
	}))
	defer srv.Close()
	a := testNotifyApp()
	if err := a.sendBark(map[string]any{"server": srv.URL, "device_key": "key1"}, "title", "body"); err != nil {
		t.Fatal(err)
	}
	if len(paths) != 2 || paths[0] != "/push" || paths[1] != "/key1" {
		t.Fatalf("paths = %v", paths)
	}
}

func TestChannelFailureDoesNotBlockNext(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/broken" {
			w.WriteHeader(500)
			return
		}
		w.WriteHeader(204)
	}))
	defer srv.Close()
	app := testNotifyApp()
	if app.sendWebhook(map[string]any{"url": srv.URL + "/broken"}, "", "", NotifyData{}) == nil {
		t.Fatal("500 was accepted")
	}
	if err := app.sendWebhook(map[string]any{"url": srv.URL + "/healthy"}, "", "", NotifyData{}); err != nil {
		t.Fatal(err)
	}
}
