package service

import (
	"reflect"
	"testing"
)

func TestMissingEpisodeNumbersUsesExistingFiles(t *testing.T) {
	existing := map[int]bool{1: true, 2: true, 3: true, 4: true, 5: true, 6: true, 7: true, 8: true}
	if got := missingEpisodeNumbers(existing, 8); len(got) != 0 {
		t.Fatalf("missing = %v, want none", got)
	}
	if got := availableEpisodeCount(existing, 8); got != 8 {
		t.Fatalf("available = %d, want 8", got)
	}
}

func TestMissingEpisodeNumbersWithTotal(t *testing.T) {
	existing := map[int]bool{1: true, 2: true, 4: true}
	got := missingEpisodeNumbers(existing, 5)
	want := []int{3, 5}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("missing = %v, want %v", got, want)
	}
	if got := availableEpisodeCount(existing, 5); got != 3 {
		t.Fatalf("available = %d, want 3", got)
	}
}

func TestMissingEpisodeNumbersWithoutTotal(t *testing.T) {
	existing := map[int]bool{1: true, 3: true, 5: true}
	got := missingEpisodeNumbers(existing, 0)
	want := []int{2, 4}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("missing = %v, want %v", got, want)
	}
}
