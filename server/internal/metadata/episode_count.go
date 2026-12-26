package metadata

import (
	"bytes"
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/Enfana5780/anime-rss/internal/httpclient"
	"golang.org/x/net/html"
)

// Only the explicit episode count of the requested subject is authoritative.
// Counting chapter links would include OP, ED, specials or incomplete listings.
func (b *Bangumi) webEpisodeCount(ctx context.Context, id int64, host string) (int, error) {
	path := fmt.Sprintf("/subject/%d", id)
	resp, err := b.request(ctx, host+path, httpclient.RequestOptions{
		SourceID: "bangumi_web", Timeout: 6 * time.Second,
		Headers: map[string]string{"User-Agent": b.UserAgentValue(), "Accept": "text/html"},
	})
	if err != nil {
		return 0, err
	}
	doc, err := html.Parse(bytes.NewReader(resp.Body))
	if err != nil {
		return 0, err
	}
	matched := false
	total := 0
	for node := range doc.Descendants() {
		if node.Type != html.ElementNode {
			continue
		}
		if node.Data == "h1" {
			for link := range node.Descendants() {
				if link.Type != html.ElementNode || link.Data != "a" {
					continue
				}
				for _, attr := range link.Attr {
					if attr.Key == "href" && (attr.Val == path || attr.Val == "https://bangumi.tv"+path || attr.Val == "https://bgm.tv"+path) {
						matched = true
					}
				}
			}
		}
		if node.Data != "ul" {
			continue
		}
		for _, attr := range node.Attr {
			if attr.Key != "id" || attr.Val != "infobox" {
				continue
			}
			for li := node.FirstChild; li != nil; li = li.NextSibling {
				if li.Type != html.ElementNode || li.Data != "li" {
					continue
				}
				var line strings.Builder
				for text := range li.Descendants() {
					if text.Type == html.TextNode {
						line.WriteString(text.Data)
					}
				}
				label, value, ok := strings.Cut(strings.ReplaceAll(line.String(), "：", ":"), ":")
				if ok && strings.TrimSpace(label) == "话数" {
					total = toInt(value)
				}
			}
		}
	}
	if !matched || total <= 0 {
		return 0, fmt.Errorf("无法确认条目 %d 的正片话数", id)
	}
	return total, nil
}
