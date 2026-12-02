package proxy

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Enfana5780/anime-rss/internal/db"
	"github.com/Enfana5780/anime-rss/internal/util"
)

// TestStartDoesNotDeadlock guards the regression where Start held m.mu and
// WriteConfig tried to acquire it again, leaving the UI spinning forever.
func TestStartDoesNotDeadlock(t *testing.T) {
	dir := t.TempDir()
	dbh, err := db.Open(filepath.Join(dir, "app.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer dbh.Close()
	cipher, err := util.LoadOrCreateCipher(dir)
	if err != nil {
		t.Fatal(err)
	}
	binDir := filepath.Join(dir, "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(binDir, "mihomo"), []byte("#!/bin/sh\nexec sleep 30\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	enc, _ := cipher.Encrypt("https://example.com/subscribe")
	if err := dbh.SetSetting("proxy_subscription", enc); err != nil {
		t.Fatal(err)
	}
	_ = dbh.SetSetting("proxy_port", "18090")
	_ = dbh.SetSetting("proxy_controller_port", "18091")
	m := New(dbh, filepath.Join(dir, "mihomo"), binDir, util.DiscardLogger(), cipher)
	done := make(chan error, 1)
	go func() { done <- m.Start(context.Background()) }()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("start: %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("Start blocked (possible lock deadlock)")
	}
	m.Stop()
}
