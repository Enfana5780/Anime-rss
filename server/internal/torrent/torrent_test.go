package torrent

import (
	"os"
	"strings"
	"testing"
)

func TestInspectFixture(t *testing.T) {
	data, err := os.ReadFile("../../../fixtures/mikan/ep50.torrent")
	if err != nil {
		t.Skip(err)
	}
	info, err := Inspect(data)
	if err != nil {
		t.Fatal(err)
	}
	if info.Name == "" || len(info.InfoHash) != 40 || len(info.Files) == 0 {
		t.Fatalf("unexpected info: %+v", info)
	}
	if info.Total <= 0 {
		t.Fatalf("total = %d", info.Total)
	}
}

func TestInspectRejectsDeepNesting(t *testing.T) {
	data := []byte(strings.Repeat("l", maxDecodeDepth+5) + strings.Repeat("e", maxDecodeDepth+5))
	if _, err := Inspect(data); err == nil {
		t.Fatal("expected deep nesting to be rejected")
	}
}
