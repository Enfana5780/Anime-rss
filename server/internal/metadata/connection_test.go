package metadata

import (
	"slices"
	"testing"

	"github.com/Enfana5780/anime-rss/internal/httpclient"
	"github.com/Enfana5780/anime-rss/internal/util"
)

func TestBangumiRoutes(t *testing.T) {
	c := httpclient.New(util.DiscardLogger())
	b := NewBangumi("https://api.bgm.tv", c, nil, nil)
	if !slices.Equal(b.routes(b.APIBaseURL()), []string{"direct"}) {
		t.Fatal("no running proxy")
	}
	if err := c.SetProxyURL("http://127.0.0.1:7890"); err != nil {
		t.Fatal(err)
	}
	for _, host := range []string{"api.bgm.tv", "bangumi.tv", "bgm.tv"} {
		if !slices.Equal(b.routes("https://"+host+"/subject/1"), []string{"proxy", "direct"}) {
			t.Fatal(host)
		}
	}
	if !slices.Equal(b.routes("https://custom.invalid"), []string{"direct"}) {
		t.Fatal("custom API leaked to proxy")
	}
	for _, mode := range []string{"direct", "proxy"} {
		b.SetConnectionMode(mode)
		if !slices.Equal(b.routes(b.APIBaseURL()), []string{mode}) {
			t.Fatal(mode)
		}
	}
}
