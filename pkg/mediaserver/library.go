package mediaserver

import (
	"context"
	"io"
)

// LibraryView is a top-level library (a "view" in Emby/Jellyfin).
type LibraryView struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	CollectionType string `json:"collection_type"` // movies | tvshows | boxsets | music | homevideos | ...
	HasImage       bool   `json:"has_image"`
}

// Person is a cast or crew member.
type Person struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Role     string `json:"role,omitempty"`
	Type     string `json:"type"` // Actor | Director | Writer | ...
	HasImage bool   `json:"has_image"`
}

// LibraryItem is a browsable item: movie, series, season or episode.
type LibraryItem struct {
	ID             string   `json:"id"`
	Name           string   `json:"name"`
	Type           string   `json:"type"` // Movie | Series | Season | Episode | BoxSet | ...
	Overview       string   `json:"overview,omitempty"`
	Year           int      `json:"year,omitempty"`
	PremiereDate   string   `json:"premiere_date,omitempty"`
	Rating         float64  `json:"rating,omitempty"`          // community rating, 0-10
	CriticRating   float64  `json:"critic_rating,omitempty"`   // 0-100
	OfficialRating string   `json:"official_rating,omitempty"` // e.g. PG-13
	RunTimeTicks   int64    `json:"runtime_ticks,omitempty"`
	Genres         []string `json:"genres,omitempty"`
	Studios        []string `json:"studios,omitempty"`
	People         []Person `json:"people,omitempty"`
	Status         string   `json:"status,omitempty"` // series: Continuing | Ended
	ChildCount     int      `json:"child_count,omitempty"`

	SeriesID      string `json:"series_id,omitempty"`
	SeriesName    string `json:"series_name,omitempty"`
	SeasonID      string `json:"season_id,omitempty"`
	SeasonNumber  int    `json:"season_number,omitempty"`
	EpisodeNumber int    `json:"episode_number,omitempty"`

	Played           bool    `json:"played"`
	PlayedPercentage float64 `json:"played_percentage,omitempty"`
	PositionTicks    int64   `json:"position_ticks,omitempty"`
	UnplayedCount    int     `json:"unplayed_count,omitempty"`
	Favorite         bool    `json:"favorite,omitempty"`

	// Images, already resolved to the item that owns them (an episode
	// without its own artwork borrows the series poster, etc.).
	Primary  *ImageRef `json:"primary,omitempty"`  // poster (portrait) or episode still
	Thumb    *ImageRef `json:"thumb,omitempty"`    // landscape card
	Backdrop *ImageRef `json:"backdrop,omitempty"` // wide background
	Logo     *ImageRef `json:"logo,omitempty"`     // title logo
}

// ImageRef points at one image of one item.
type ImageRef struct {
	ItemID string `json:"item_id"`
	Kind   string `json:"kind"` // Primary | Thumb | Backdrop | Logo
	Tag    string `json:"tag,omitempty"`
}

// ItemPage is one page of a listing.
type ItemPage struct {
	Items []LibraryItem `json:"items"`
	Total int           `json:"total"`
}

// ItemQuery filters and pages a listing.
type ItemQuery struct {
	ParentID  string   // library or folder; empty = whole server
	Types     []string // Movie, Series, ...
	Search    string
	SortBy    string // DateCreated | SortName | ProductionYear | CommunityRating | PremiereDate
	SortOrder string // Ascending | Descending
	Start     int
	Limit     int
	Genre     string
}

// Image is an image response body; the caller closes it.
type Image struct {
	Body        io.ReadCloser
	ContentType string
	Length      int64
}

// Browser reads the user's libraries for the local browsing UI.
type Browser interface {
	Views(ctx context.Context) ([]LibraryView, error)
	Resume(ctx context.Context, limit int) ([]LibraryItem, error)
	NextUp(ctx context.Context, limit int) ([]LibraryItem, error)
	Latest(ctx context.Context, parentID string, limit int) ([]LibraryItem, error)
	Items(ctx context.Context, q ItemQuery) (*ItemPage, error)
	Item(ctx context.Context, id string) (*LibraryItem, error)
	Seasons(ctx context.Context, seriesID string) ([]LibraryItem, error)
	Episodes(ctx context.Context, seriesID, seasonID string) ([]LibraryItem, error)
	// Image fetches an image scaled to fit maxWidth x maxHeight (0 = any).
	Image(ctx context.Context, ref ImageRef, index, maxWidth, maxHeight int) (*Image, error)
}
