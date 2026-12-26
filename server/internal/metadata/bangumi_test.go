package metadata

import (
	"encoding/json"
	"os"
	"testing"
)

func TestEnrichSubjectFixture(t *testing.T) {
	b, err := os.ReadFile("../../../fixtures/bangumi/subject-530725.json")
	if err != nil {
		t.Skip(err)
	}
	var s Subject
	if err := json.Unmarshal(b, &s); err != nil {
		t.Fatal(err)
	}
	enrichSubject(&s)
	if s.ID != 530725 {
		t.Errorf("id = %d", s.ID)
	}
	if s.TotalEpisodes != 10 {
		t.Errorf("total = %d", s.TotalEpisodes)
	}
	if s.WeekdayJST != 6 {
		t.Errorf("weekday = %d", s.WeekdayJST)
	}
	if s.EndDate != "2026-10-26" {
		t.Errorf("end = %q", s.EndDate)
	}
	if len(s.Aliases) == 0 {
		t.Error("aliases missing")
	}
}

func TestNormalizeBGMDate(t *testing.T) {
	if got := normalizeBGMDate("2026年7月25日"); got != "2026-07-25" {
		t.Fatalf("got %q", got)
	}
}

func TestSeasonCountExcludesCreditSequences(t *testing.T) {
	for _, s := range []Subject{
		{Eps: 12, TotalEpisodes: 14},
		{Eps: 14, TotalEpisodes: 14, Infobox: []InfoBox{{Key: "话数", Value: "12"}}},
		{TotalEpisodes: 12},
	} {
		enrichSubject(&s)
		if s.TotalEpisodes != 12 {
			t.Fatal(s)
		}
	}
}
