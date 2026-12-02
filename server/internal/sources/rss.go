package sources

import (
	"encoding/xml"
	"fmt"
	"io"
	"net/url"
	"path"
	"regexp"
	"strconv"
	"strings"

	"github.com/Enfana5780/anime-rss/internal/model"
	"github.com/Enfana5780/anime-rss/internal/titleparser"
	"github.com/Enfana5780/anime-rss/internal/util"
)

type rssXML struct {
	Channel struct {
		Title string       `xml:"title"`
		Items []rssXMLItem `xml:"item"`
	} `xml:"channel"`
}

type rssXMLItem struct {
	Title     string `xml:"title"`
	Link      string `xml:"link"`
	GUID      string `xml:"guid"`
	PubDate   string `xml:"pubDate"`
	Enclosure struct {
		URL    string `xml:"url,attr"`
		Length string `xml:"length,attr"`
		Type   string `xml:"type,attr"`
	} `xml:"enclosure"`
	Torrent struct {
		Link          string `xml:"link"`
		ContentLength string `xml:"contentLength"`
		PubDate       string `xml:"pubDate"`
	} `xml:"torrent"`
	Size     string `xml:"size"`
	InfoHash string `xml:"infoHash"`
}

var (
	hash40 = regexp.MustCompile(`(?i)\b([0-9a-f]{40})\b`)
	human  = regexp.MustCompile(`(?i)([\d.]+)\s*(B|KB|KIB|MB|MIB|GB|GIB|TB|TIB)`)
)

func parseRSS(body []byte, sourceID, baseURL string) ([]model.RSSItem, error) {
	var doc rssXML
	dec := xml.NewDecoder(strings.NewReader(string(body)))
	dec.Strict = false
	dec.CharsetReader = func(charset string, input io.Reader) (io.Reader, error) {
		return input, nil
	}
	if err := dec.Decode(&doc); err != nil {
		return nil, fmt.Errorf("RSS 解析失败: %w", err)
	}
	out := make([]model.RSSItem, 0, len(doc.Channel.Items))
	for _, raw := range doc.Channel.Items {
		title := strings.TrimSpace(raw.Title)
		if title == "" {
			continue
		}
		p := titleparser.Parse(title)
		torrentURL := strings.TrimSpace(raw.Enclosure.URL)
		if torrentURL == "" {
			torrentURL = strings.TrimSpace(raw.Torrent.Link)
		}
		torrentURL = resolveURL(baseURL, torrentURL)
		infoHash := strings.ToLower(strings.TrimSpace(raw.InfoHash))
		if infoHash == "" {
			for _, candidate := range []string{raw.Link, torrentURL, raw.GUID} {
				if m := hash40.FindStringSubmatch(candidate); m != nil {
					infoHash = strings.ToLower(m[1])
					break
				}
			}
		}
		guid := strings.TrimSpace(raw.GUID)
		dedupe := infoHash
		if dedupe == "" {
			dedupe = guid
		}
		if dedupe == "" {
			dedupe = title
		}
		size := int64(0)
		if !strings.HasPrefix(strings.ToLower(torrentURL), "magnet:") {
			if n, err := strconv.ParseInt(strings.TrimSpace(raw.Enclosure.Length), 10, 64); err == nil && n > 1024 {
				size = n
			}
		}
		if size == 0 {
			if n, err := strconv.ParseInt(strings.TrimSpace(raw.Torrent.ContentLength), 10, 64); err == nil {
				size = n
			}
		}
		if size == 0 {
			size = parseHumanSize(raw.Size)
		}
		published := ""
		if raw.Torrent.PubDate != "" {
			if t := util.ParseFlexibleTime(raw.Torrent.PubDate); !t.IsZero() {
				published = util.FormatTime(t)
			}
		}
		if published == "" && raw.PubDate != "" {
			if t := util.ParseFlexibleTime(raw.PubDate); !t.IsZero() {
				published = util.FormatTime(t)
			}
		}
		it := model.RSSItem{
			SourceID:       sourceID,
			InfoHash:       infoHash,
			DedupeKey:      dedupe,
			GUID:           guid,
			SubgroupKey:    titleparser.NormalizeName(p.Subgroup),
			RawTitle:       title,
			Episode:        p.Episode,
			EpisodeAbs:     p.EpisodeAbs,
			Version:        p.Version,
			Season:         p.Season,
			Resolution:     p.Resolution,
			Lang:           p.Lang,
			Codec:          p.Codec,
			Kind:           p.Kind,
			IsBatch:        p.IsBatch,
			BatchStart:     p.BatchStart,
			BatchEnd:       p.BatchEnd,
			TorrentURL:     torrentURL,
			SizeBytes:      size,
			PublishedAtCST: published,
			ParseFailed:    !p.Parsed,
		}
		out = append(out, it)
	}
	return out, nil
}

func resolveURL(baseURL, ref string) string {
	if ref == "" {
		return ""
	}
	u, err := url.Parse(ref)
	if err != nil {
		return ref
	}
	if u.IsAbs() {
		return u.String()
	}
	b, err := url.Parse(baseURL)
	if err != nil {
		return ref
	}
	return b.ResolveReference(u).String()
}

func parseHumanSize(s string) int64 {
	m := human.FindStringSubmatch(strings.TrimSpace(s))
	if m == nil {
		return 0
	}
	f, _ := strconv.ParseFloat(m[1], 64)
	unit := strings.ToUpper(m[2])
	mult := float64(1)
	switch unit {
	case "KB":
		mult = 1000
	case "KIB":
		mult = 1024
	case "MB":
		mult = 1000 * 1000
	case "MIB":
		mult = 1024 * 1024
	case "GB":
		mult = 1000 * 1000 * 1000
	case "GIB":
		mult = 1024 * 1024 * 1024
	case "TB":
		mult = 1000 * 1000 * 1000 * 1000
	case "TIB":
		mult = 1024 * 1024 * 1024 * 1024
	}
	return int64(f * mult)
}

// ParseRSS is exported for generic/custom feeds.
func ParseRSS(body []byte, sourceID, baseURL string) ([]model.RSSItem, error) {
	return parseRSS(body, sourceID, baseURL)
}

// GuessTorrentURL is used when an RSS enclosure is missing.
func GuessTorrentURL(itemLink string, id string, title string) string {
	u, err := url.Parse(itemLink)
	if err != nil {
		return itemLink
	}
	u.Path = path.Join(path.Dir(u.Path), id+".torrent")
	return u.String()
}
