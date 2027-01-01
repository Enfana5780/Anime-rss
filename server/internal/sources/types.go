package sources

import (
	"context"

	"github.com/Enfana5780/anime-rss/internal/model"
)

type WeekAnime struct {
	MikanID  int64  `json:"mikan_id"`
	Title    string `json:"title"`
	CoverURL string `json:"cover_url"`
	DateText string `json:"date_text"`
	Weekday  int    `json:"weekday"` // 0=Sunday ... 8=OVA
	Kind     string `json:"kind"`    // tv, movie, ova
}

type AnimePage struct {
	APIID         int64          `json:"api_id,omitempty"`
	OriginalTitle string         `json:"original_title,omitempty"`
	Summary       string         `json:"summary,omitempty"`
	Kind          string         `json:"kind,omitempty"`
	TotalEpisodes int            `json:"total_episodes,omitempty"`
	Title         string         `json:"title"`
	CoverURL      string         `json:"cover_url"`
	WeekdayJST    int            `json:"weekday_jst"`
	AirStart      string         `json:"air_start"`
	OfficialSite  string         `json:"official_site"`
	BGMSubjectID  int64          `json:"bgm_subject_id"`
	Subgroups     []SubgroupInfo `json:"subgroups"`
	ItemsLoaded   bool           `json:"items_loaded"`
}

type SubgroupInfo struct {
	SubgroupID    string          `json:"subgroup_id"`
	SourceGroupID string          `json:"source_group_id"`
	Name          string          `json:"name"`
	Key           string          `json:"key"`
	LatestDate    string          `json:"latest_date"`
	ItemCount     int             `json:"item_count"`
	Items         []model.RSSItem `json:"items,omitempty"`
}

type SubgroupRef struct {
	Key           string
	Name          string
	SourceGroupID string
	SubgroupID    string
}

type FetchParams struct {
	AllGroups bool
	AnimeID   int64
	MikanID   int64
	MoeTagID  string
	Subgroups []SubgroupRef
	Keyword   string
	CustomURL string
	Title     string
	Names     []string
}

type Adapter interface {
	ID() string
	FetchItems(ctx context.Context, p FetchParams) ([]model.RSSItem, error)
	Search(ctx context.Context, keyword string) ([]model.RSSItem, error)
	ResolveTorrent(ctx context.Context, torrentURL string) ([]byte, error)
}

type WeekProvider interface {
	WeekTable(ctx context.Context, year int, season string) ([]WeekAnime, error)
}

type AnimePageProvider interface {
	AnimePage(ctx context.Context, mikanID int64) (*AnimePage, error)
}

type HealthChecker interface {
	Health(ctx context.Context) error
}
