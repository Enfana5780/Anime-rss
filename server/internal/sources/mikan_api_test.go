package sources

import (
	"encoding/json"
	"testing"
)

func TestMikanPublicFields(t *testing.T) {
	for raw, want := range map[string]int{`"12"`: 12, "12": 12, `"0"`: 0, "null": 0, "12.5": 0, "-1": 0, `"12+SP"`: 0} {
		if got := apiTotal(json.RawMessage(raw)); got != want {
			t.Errorf("%s: %d", raw, got)
		}
	}
	for _, raw := range []string{"2026-12-25T16:15:00.000", "2026-12-25T16:15:00Z", "2026-12-26T01:15:00+09:00"} {
		if got := apiTime(raw); got != "2026-12-26T00:15:00+08:00" {
			t.Errorf("%s: %s", raw, got)
		}
	}
	if subjectID("https://unrelated.example/subject/99") != 0 || subjectID("https://bgm.tv/subject/99/ep") != 0 {
		t.Fatal("untrusted subject link")
	}
}

func TestMikanRedesignedHTML(t *testing.T) {
	const base = "https://mikanani.kas.pub"
	week, err := ParseMikanWeek([]byte(`<section class="yz-dow" data-dayofweek="4"><ul><li data-bangumiid="123"><img src="/cover.jpg"><a class="yz-card__title">FX战士久留美</a></li></ul></section>`), base)
	if err != nil || len(week) != 1 || week[0].Weekday != 4 || week[0].CoverURL != base+"/cover.jpg" {
		t.Fatal(week, err)
	}
	body := []byte(`<script type="application/json" id="mikan-data">{"id":123,"title":"FX战士久留美","totalEpisode":"12","bangumiUrl":"https://bangumi.tv/subject/622288"}</script>
<section class="yz-gsec" data-subtitle-group-id="202"><a class="yz-gsec__title" href="/Home/PublishGroup/999">Group</a>
<table><tr class="js-episode"><td><a href="/Home/Episode/1111111111111111111111111111111111111111">FX - 12 [1080p]</a></td><td class="yz-table__time">2026/12/23 20:37</td></tr></table></section>`)
	p, err := parseMikanDetail(body, base, 123)
	if err != nil || p.APIID != 0 || p.TotalEpisodes != 12 || p.BGMSubjectID != 622288 || !p.ItemsLoaded || len(p.Subgroups) != 1 {
		t.Fatal(p, err)
	}
	g := p.Subgroups[0]
	if g.SubgroupID != "202" || g.SourceGroupID != "999" || len(g.Items) != 1 || g.Items[0].Episode == nil || *g.Items[0].Episode != 12 {
		t.Fatal(g)
	}
	if _, err = parseMikanDetail(body, base, 124); err == nil {
		t.Fatal("accepted different anime")
	}
	if _, err = parseMikanDetail([]byte("<html>unavailable</html>"), base, 123); err == nil {
		t.Fatal("accepted empty HTML")
	}
}
