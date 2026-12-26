package model

import "encoding/json"

// Anime is the entity behind a season show. Internal IDs are stable; the
// Bangumi subject ID and Mikan ID are optional external identifiers.
type Anime struct {
	ID                int64    `json:"id"`
	BGMSubjectID      int64    `json:"bgm_subject_id,omitempty"`
	MikanBangumiID    int64    `json:"mikan_bangumi_id,omitempty"`
	MoeTagID          string   `json:"moe_tag_id,omitempty"`
	Title             string   `json:"title"`
	TitleCN           string   `json:"title_cn,omitempty"`
	TitleJP           string   `json:"title_jp,omitempty"`
	AliasesJSON       string   `json:"-"`
	Aliases           []string `json:"aliases,omitempty"`
	SeasonLabel       string   `json:"season_label,omitempty"`
	WeekdayJST        int      `json:"weekday_jst"` // 0=Sunday ... 6=Saturday, -1 unknown
	AirStart          string   `json:"air_start,omitempty"`
	EndDate           string   `json:"end_date,omitempty"`
	TotalEpisodes     int      `json:"total_episodes,omitempty"`
	Status            string   `json:"status"`         // airing, hiatus, finished, archived
	Kind              string   `json:"kind,omitempty"` // tv, movie, ova, sp
	CoverFile         string   `json:"cover_file,omitempty"`
	CoverURL          string   `json:"cover_url,omitempty"`
	Summary           string   `json:"summary,omitempty"`
	OfficialSite      string   `json:"official_site,omitempty"`
	MetadataFetchedAt string   `json:"metadata_fetched_at,omitempty"`
	LastMikanUpdate   string   `json:"last_mikan_update,omitempty"`
	CreatedAt         string   `json:"created_at,omitempty"`
	UpdatedAt         string   `json:"updated_at,omitempty"`

	Subgroups       []Subgroup `json:"subgroups,omitempty"`
	Subscribed      bool       `json:"subscribed"`
	InArchive       bool       `json:"in_archive"`
	NextAir         string     `json:"next_air,omitempty"`
	MetadataPending bool       `json:"metadata_pending,omitempty"`
}

type Subgroup struct {
	ID            int64     `json:"id"`
	AnimeID       int64     `json:"anime_id"`
	Source        string    `json:"source"`
	SubgroupKey   string    `json:"subgroup_key"`
	Name          string    `json:"name"`
	SourceGroupID string    `json:"source_group_id,omitempty"`
	Priority      int       `json:"priority"`
	LatestDate    string    `json:"latest_date,omitempty"`
	ItemCount     int       `json:"item_count,omitempty"`
	Items         []RSSItem `json:"items,omitempty"`
}

type Subscription struct {
	SeasonNote          string         `json:"season_note,omitempty"`
	ID                  int64          `json:"id"`
	AnimeID             *int64         `json:"anime_id,omitempty"`
	Title               string         `json:"title"`
	Mode                string         `json:"mode"` // bangumi_subgroup, keyword, custom_url
	SourceID            string         `json:"source_id"`
	BackupSourceIDsJSON string         `json:"-"`
	BackupSourceIDs     []string       `json:"backup_source_ids"`
	ParamsJSON          string         `json:"-"`
	Params              map[string]any `json:"params"`
	DownloaderID        *int64         `json:"downloader_id,omitempty"`
	TagsJSON            string         `json:"-"`
	Tags                []string       `json:"tags"`
	FiltersJSON         string         `json:"-"`
	Filters             Filters        `json:"filters"`
	SaveTemplate        string         `json:"save_template"`
	MovieRoot           string         `json:"movie_root,omitempty"`
	BackfillPolicy      string         `json:"backfill_policy"`
	Enabled             bool           `json:"enabled"`
	NotifyEnabled       bool           `json:"notify_enabled"`
	CreatedAt           string         `json:"created_at"`
	StatusChangedAt     string         `json:"status_changed_at,omitempty"`

	// Joined / computed fields.
	AnimeTitle      string     `json:"anime_title,omitempty"`
	AnimeStatus     string     `json:"anime_status,omitempty"`
	WeekdayJST      int        `json:"weekday_jst"`
	Subgroups       []Subgroup `json:"subgroups,omitempty"`
	Schedule        *Schedule  `json:"schedule,omitempty"`
	DownloadedCount int        `json:"downloaded_count"`
	AvailableCount  int        `json:"available_count"`
	FinalePending   bool       `json:"finale_pending,omitempty"`
	MissingEpisodes []int      `json:"missing_episodes,omitempty"`
	TotalEpisodes   int        `json:"total_episodes,omitempty"`
	LastDownloadAt  string     `json:"last_download_at,omitempty"`
}

type Filters struct {
	ExcludeBatch      bool           `json:"exclude_batch"`
	AllowBatch        bool           `json:"allow_batch"`
	Resolutions       []string       `json:"resolutions"`
	Language          string         `json:"language"`
	Include           []string       `json:"include"`
	Exclude           []string       `json:"exclude"`
	SubgroupRules     []string       `json:"subgroup_rules"`
	GlobalExclude     []string       `json:"global_exclude"`
	SkipHalfEpisode   bool           `json:"skip_half_episode"`
	StartEpisode      *float64       `json:"start_episode,omitempty"`
	LatestOnly        bool           `json:"latest_only"`
	EpisodeOffset     int            `json:"episode_offset"`
	EpisodeOffsetAuto string         `json:"episode_offset_auto,omitempty"` // "", "from_one", "bangumi"
	FishDays          int            `json:"fish_days,omitempty"`
	Extra             map[string]any `json:"-"`
}

type Schedule struct {
	SubscriptionID      int64    `json:"subscription_id"`
	WeekdayCST          int      `json:"weekday_cst"` // 0=Sunday ... 6=Saturday, -1 fixed interval
	TCST                string   `json:"t_cst"`
	TLocked             bool     `json:"t_locked"`
	LearnedSamplesJSON  string   `json:"-"`
	LearnedSamples      []string `json:"learned_samples,omitempty"`
	State               string   `json:"state"` // DAILY, ARMED, MISSED, FOUND, HIATUS
	WeekKey             string   `json:"week_key,omitempty"`
	FoundThisWeek       bool     `json:"found_this_week"`
	MissedWeeks         int      `json:"missed_weeks"`
	MissedWeekKey       string   `json:"missed_week_key,omitempty"`
	NextPollAt          string   `json:"next_poll_at"`
	PauseUntil          string   `json:"pause_until,omitempty"`
	ConsecutiveFailures int      `json:"consecutive_failures"`
	LastOKAt            string   `json:"last_ok_at,omitempty"`
	LastError           string   `json:"last_error,omitempty"`
}

type RSSItem struct {
	ID             int64    `json:"id"`
	SourceID       string   `json:"source_id"`
	InfoHash       string   `json:"infohash,omitempty"`
	DedupeKey      string   `json:"-"`
	GUID           string   `json:"guid,omitempty"`
	SubscriptionID *int64   `json:"subscription_id,omitempty"`
	BangumiID      *int64   `json:"bangumi_id,omitempty"`
	SubgroupKey    string   `json:"subgroup_key,omitempty"`
	SubgroupName   string   `json:"subgroup_name,omitempty"`
	RawTitle       string   `json:"raw_title"`
	Episode        *float64 `json:"episode,omitempty"`
	EpisodeAbs     *float64 `json:"episode_abs,omitempty"`
	Version        int      `json:"version,omitempty"`
	Season         int      `json:"season,omitempty"`
	Resolution     string   `json:"resolution,omitempty"`
	Lang           string   `json:"lang,omitempty"`
	Codec          string   `json:"codec,omitempty"`
	Kind           string   `json:"kind,omitempty"`
	IsBatch        bool     `json:"is_batch"`
	BatchStart     *float64 `json:"batch_start,omitempty"`
	BatchEnd       *float64 `json:"batch_end,omitempty"`
	TorrentURL     string   `json:"torrent_url,omitempty"`
	SizeBytes      int64    `json:"size_bytes,omitempty"`
	PublishedAtCST string   `json:"published_at_cst,omitempty"`
	FirstSeenAt    string   `json:"first_seen_at,omitempty"`
	MoeTeamID      string   `json:"moe_team_id,omitempty"`
	MoeTorrentID   string   `json:"moe_torrent_id,omitempty"`
	Matched        bool     `json:"matched"`
	Pushed         bool     `json:"pushed"`
	ParseFailed    bool     `json:"parse_failed"`
}

type DownloadRecord struct {
	ID                int64    `json:"id"`
	SubscriptionID    *int64   `json:"subscription_id,omitempty"`
	AnimeID           *int64   `json:"anime_id,omitempty"`
	SourceID          string   `json:"source_id,omitempty"`
	InfoHash          string   `json:"infohash,omitempty"`
	RSSItemID         *int64   `json:"rss_item_id,omitempty"`
	Episode           *float64 `json:"episode,omitempty"`
	Status            string   `json:"status"` // pending, sent, failed, skipped, duplicate, completed
	Reason            string   `json:"reason,omitempty"`
	SavePath          string   `json:"savepath,omitempty"`
	DownloaderID      *int64   `json:"downloader_id,omitempty"`
	RemoteID          string   `json:"remote_id,omitempty"`
	Error             string   `json:"error,omitempty"`
	CreatedAt         string   `json:"created_at"`
	UpdatedAt         string   `json:"updated_at"`
	CompletedAt       string   `json:"completed_at,omitempty"`
	LocalPath         string   `json:"local_path,omitempty"`
	PostprocessStatus string   `json:"postprocess_status,omitempty"`
	PostprocessError  string   `json:"postprocess_error,omitempty"`
	NotBefore         string   `json:"not_before,omitempty"`

	AnimeTitle     string `json:"anime_title,omitempty"`
	DownloaderName string `json:"downloader_name,omitempty"`
	RawTitle       string `json:"raw_title,omitempty"`
}

type Downloader struct {
	ID                  int64  `json:"id"`
	Kind                string `json:"kind"` // qbittorrent, qbittorrent_enhanced, transmission, aria2
	Name                string `json:"name"`
	URL                 string `json:"url"`
	Username            string `json:"username,omitempty"`
	PasswordEnc         string `json:"-"`
	HasPassword         bool   `json:"has_password"`
	SaveRoot            string `json:"save_root,omitempty"`
	MaxConcurrent       int    `json:"max_concurrent,omitempty"`
	DelaySeconds        int    `json:"delay_seconds,omitempty"`
	AutoDeleteCompleted bool   `json:"auto_delete_completed"`
	FirstPriority       bool   `json:"first_priority"`
	Enabled             bool   `json:"enabled"`
	IsDefault           bool   `json:"is_default"`
	CreatedAt           string `json:"created_at"`
	UpdatedAt           string `json:"updated_at"`
	Status              string `json:"status,omitempty"`
	Version             string `json:"version,omitempty"`
	LastError           string `json:"last_error,omitempty"`
}

type Source struct {
	ID           string   `json:"id"`
	Kind         string   `json:"kind"`
	Name         string   `json:"name"`
	BaseURL      string   `json:"base_url"`
	Mirrors      []string `json:"mirrors"`
	Enabled      bool     `json:"enabled"`
	IsDefault    bool     `json:"is_default"`
	ProxyMode    string   `json:"proxy_mode"` // direct, proxy
	Parser       string   `json:"parser"`
	IntervalMin  int      `json:"interval_min"`
	TimeoutSec   int      `json:"timeout_sec"`
	Health       string   `json:"health"` // ok, degraded, unknown
	LastOKAt     string   `json:"last_ok_at,omitempty"`
	LastError    string   `json:"last_error,omitempty"`
	FailureCount int      `json:"failure_count"`
}

type SearchSource struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	URLTemplate string `json:"url_template"`
	Enabled     bool   `json:"enabled"`
	Sort        int    `json:"sort"`
	Builtin     bool   `json:"builtin"`
}

type Settings struct {
	SaveRoot            string `json:"save_root"`
	MovieRoot           string `json:"movie_root"`
	DefaultTemplate     string `json:"default_template"`
	DailyCheck          string `json:"daily_check"`
	DefaultT            string `json:"default_t"`
	HighIntervalMin     int    `json:"high_interval_min"`
	HiatusWeeks         int    `json:"hiatus_weeks"`
	RequestTimeoutSec   int    `json:"request_timeout_sec"`
	TorrentRatePerMin   int    `json:"torrent_rate_per_min"`
	LogLevel            string `json:"log_level"`
	Theme               string `json:"theme"`
	AutoSwitchMirrors   bool   `json:"auto_switch_mirrors"`
	OnboardingDone      bool   `json:"onboarding_done"`
	MetadataPriority    string `json:"metadata_priority"`
	ProxyEnabled        bool   `json:"proxy_enabled"`
	ProxyPort           int    `json:"proxy_port"`
	ProxyControllerPort int    `json:"proxy_controller_port"`
	TMDBNotice          string `json:"tmdb_notice"`
	PostProcessEnabled  bool   `json:"postprocess_enabled"`
	RenameMode          string `json:"rename_mode"`
	RenameTemplate      string `json:"rename_template"`
	EmbyURL             string `json:"emby_url"`
	EmbyAPIKey          string `json:"emby_api_key,omitempty"`
	EmbyLibraryIDs      string `json:"emby_library_ids"`
	EmbyDelaySec        int    `json:"emby_delay_sec"`
	CompletedRoot       string `json:"completed_root"`
	CompletedTemplate   string `json:"completed_template"`
	AutoMigrateFinished bool   `json:"auto_migrate_finished"`
	AutoReplace         bool   `json:"auto_replace"`
	NotifyTemplate      string `json:"notify_template"`
}

func (a *Anime) UnmarshalAliases() {
	a.Aliases = nil
	if a.AliasesJSON != "" {
		_ = json.Unmarshal([]byte(a.AliasesJSON), &a.Aliases)
	}
}

func (s *Subscription) UnmarshalJSONFields() {
	s.BackupSourceIDs = nil
	if s.BackupSourceIDsJSON != "" {
		_ = json.Unmarshal([]byte(s.BackupSourceIDsJSON), &s.BackupSourceIDs)
	}
	if s.ParamsJSON != "" {
		_ = json.Unmarshal([]byte(s.ParamsJSON), &s.Params)
	}
	if s.Params == nil {
		s.Params = map[string]any{}
	}
	s.Tags = nil
	if s.TagsJSON != "" {
		_ = json.Unmarshal([]byte(s.TagsJSON), &s.Tags)
	}
	if s.FiltersJSON != "" {
		_ = json.Unmarshal([]byte(s.FiltersJSON), &s.Filters)
	}
	if s.Filters.Resolutions == nil {
		s.Filters.Resolutions = []string{"1080p"}
	}
	if s.Filters.Language == "" {
		s.Filters.Language = "any"
	}
}

func (s *Schedule) UnmarshalLearned() {
	s.LearnedSamples = nil
	if s.LearnedSamplesJSON != "" {
		_ = json.Unmarshal([]byte(s.LearnedSamplesJSON), &s.LearnedSamples)
	}
}

type Notification struct {
	ID         int64          `json:"id"`
	Name       string         `json:"name"`
	Channel    string         `json:"channel"`
	ConfigJSON string         `json:"-"`
	Config     map[string]any `json:"config"`
	EventsJSON string         `json:"-"`
	Events     []string       `json:"events"`
	Enabled    bool           `json:"enabled"`
	Sort       int            `json:"sort"`
	Retry      int            `json:"retry"`
	Template   string         `json:"template"`
	CreatedAt  string         `json:"created_at,omitempty"`
	UpdatedAt  string         `json:"updated_at,omitempty"`
}

func (n *Notification) UnmarshalFields() {
	n.Config = map[string]any{}
	if n.ConfigJSON != "" {
		_ = json.Unmarshal([]byte(n.ConfigJSON), &n.Config)
	}
	n.Events = nil
	if n.EventsJSON != "" {
		_ = json.Unmarshal([]byte(n.EventsJSON), &n.Events)
	}
}

type NotificationLog struct {
	ID             int64  `json:"id"`
	NotificationID int64  `json:"notification_id"`
	SubscriptionID *int64 `json:"subscription_id,omitempty"`
	Event          string `json:"event"`
	Title          string `json:"title"`
	Success        bool   `json:"success"`
	Error          string `json:"error,omitempty"`
	CreatedAt      string `json:"created_at"`
}

type CheckLog struct {
	ID             int64  `json:"id"`
	SubscriptionID int64  `json:"subscription_id"`
	Title          string `json:"title"`
	Trigger        string `json:"trigger"`
	Status         string `json:"status"`
	Success        bool   `json:"success"`
	Fetched        int    `json:"fetched"`
	Filtered       int    `json:"filtered"`
	Pushed         int    `json:"pushed"`
	Failed         int    `json:"failed"`
	NewEpisode     bool   `json:"new_episode"`
	State          string `json:"state,omitempty"`
	NextPollAt     string `json:"next_poll_at,omitempty"`
	DurationMS     int64  `json:"duration_ms"`
	Message        string `json:"message,omitempty"`
	Error          string `json:"error,omitempty"`
	CreatedAt      string `json:"created_at"`
}
