package emby

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/EasyTidy/MeowFlixEmby/pkg/mediaserver"
)

// Browsing (mediaserver.Browser) for the local library UI. Every listing is
// scoped to the authenticated user, so it needs username/password login.

var _ mediaserver.Browser = (*Client)(nil)

// ErrNoUser means the client authenticated with an API key only.
var ErrNoUser = errors.New("browsing the library needs username + password login (api_key has no user)")

// listFields are requested for every listing.
const listFields = "Overview,Genres,ProductionYear,PremiereDate,CommunityRating,OfficialRating,ChildCount,Status"

// baseItem is the BaseItemDto subset we read.
type baseItem struct {
	ID              string            `json:"Id"`
	Name            string            `json:"Name"`
	Type            string            `json:"Type"`
	CollectionType  string            `json:"CollectionType"`
	Overview        string            `json:"Overview"`
	ProductionYear  int               `json:"ProductionYear"`
	PremiereDate    string            `json:"PremiereDate"`
	CommunityRating float64           `json:"CommunityRating"`
	CriticRating    float64           `json:"CriticRating"`
	OfficialRating  string            `json:"OfficialRating"`
	RunTimeTicks    int64             `json:"RunTimeTicks"`
	Genres          []string          `json:"Genres"`
	Status          string            `json:"Status"`
	ChildCount      int               `json:"ChildCount"`
	ImageTags       map[string]string `json:"ImageTags"`
	BackdropTags    []string          `json:"BackdropImageTags"`
	Studios         []struct {
		Name string `json:"Name"`
	} `json:"Studios"`
	People []struct {
		ID              string `json:"Id"`
		Name            string `json:"Name"`
		Role            string `json:"Role"`
		Type            string `json:"Type"`
		PrimaryImageTag string `json:"PrimaryImageTag"`
	} `json:"People"`

	SeriesID          string `json:"SeriesId"`
	SeriesName        string `json:"SeriesName"`
	SeasonID          string `json:"SeasonId"`
	ParentIndexNumber int    `json:"ParentIndexNumber"`
	IndexNumber       int    `json:"IndexNumber"`

	SeriesPrimaryImageTag   string   `json:"SeriesPrimaryImageTag"`
	ParentBackdropItemID    string   `json:"ParentBackdropItemId"`
	ParentBackdropImageTags []string `json:"ParentBackdropImageTags"`
	ParentThumbItemID       string   `json:"ParentThumbItemId"`
	ParentThumbImageTag     string   `json:"ParentThumbImageTag"`
	ParentLogoItemID        string   `json:"ParentLogoItemId"`
	ParentLogoImageTag      string   `json:"ParentLogoImageTag"`

	UserData struct {
		Played                bool    `json:"Played"`
		PlayedPercentage      float64 `json:"PlayedPercentage"`
		PlaybackPositionTicks int64   `json:"PlaybackPositionTicks"`
		UnplayedItemCount     int     `json:"UnplayedItemCount"`
		IsFavorite            bool    `json:"IsFavorite"`
	} `json:"UserData"`
}

type itemsResult struct {
	Items            []baseItem `json:"Items"`
	TotalRecordCount int        `json:"TotalRecordCount"`
}

func (b *baseItem) toDomain() mediaserver.LibraryItem {
	it := mediaserver.LibraryItem{
		ID:               b.ID,
		Name:             strings.TrimSpace(b.Name),
		Type:             b.Type,
		Overview:         b.Overview,
		Year:             b.ProductionYear,
		PremiereDate:     b.PremiereDate,
		Rating:           b.CommunityRating,
		CriticRating:     b.CriticRating,
		OfficialRating:   b.OfficialRating,
		RunTimeTicks:     b.RunTimeTicks,
		Genres:           b.Genres,
		Status:           b.Status,
		ChildCount:       b.ChildCount,
		SeriesID:         b.SeriesID,
		SeriesName:       b.SeriesName,
		SeasonID:         b.SeasonID,
		SeasonNumber:     b.ParentIndexNumber,
		EpisodeNumber:    b.IndexNumber,
		Played:           b.UserData.Played,
		PlayedPercentage: b.UserData.PlayedPercentage,
		PositionTicks:    b.UserData.PlaybackPositionTicks,
		UnplayedCount:    b.UserData.UnplayedItemCount,
		Favorite:         b.UserData.IsFavorite,
	}
	if b.Type == "Season" {
		it.SeasonNumber = b.IndexNumber
		it.EpisodeNumber = 0
	}
	for _, s := range b.Studios {
		it.Studios = append(it.Studios, s.Name)
	}
	for _, p := range b.People {
		it.People = append(it.People, mediaserver.Person{
			ID: p.ID, Name: p.Name, Role: p.Role, Type: p.Type, HasImage: p.PrimaryImageTag != "",
		})
	}
	ref := func(id, kind, tag string) *mediaserver.ImageRef {
		if id == "" || tag == "" {
			return nil
		}
		return &mediaserver.ImageRef{ItemID: id, Kind: kind, Tag: tag}
	}
	first := func(tags []string) string {
		if len(tags) > 0 {
			return tags[0]
		}
		return ""
	}
	it.Primary = ref(b.ID, "Primary", b.ImageTags["Primary"])
	if it.Primary == nil {
		it.Primary = ref(b.SeriesID, "Primary", b.SeriesPrimaryImageTag)
	}
	it.Thumb = ref(b.ID, "Thumb", b.ImageTags["Thumb"])
	if it.Thumb == nil {
		it.Thumb = ref(b.ParentThumbItemID, "Thumb", b.ParentThumbImageTag)
	}
	it.Backdrop = ref(b.ID, "Backdrop", first(b.BackdropTags))
	if it.Backdrop == nil {
		it.Backdrop = ref(b.ParentBackdropItemID, "Backdrop", first(b.ParentBackdropImageTags))
	}
	it.Logo = ref(b.ID, "Logo", b.ImageTags["Logo"])
	if it.Logo == nil {
		it.Logo = ref(b.ParentLogoItemID, "Logo", b.ParentLogoImageTag)
	}
	return it
}

func toDomainList(items []baseItem) []mediaserver.LibraryItem {
	out := make([]mediaserver.LibraryItem, 0, len(items))
	for i := range items {
		out = append(out, items[i].toDomain())
	}
	return out
}

// UserID is the authenticated user's id ("" in API-key mode).
func (c *Client) UserID() string { return c.userID }

func (c *Client) user() (string, error) {
	if c.userID == "" {
		return "", ErrNoUser
	}
	return url.PathEscape(c.userID), nil
}

// Views lists the user's libraries.
func (c *Client) Views(ctx context.Context) ([]mediaserver.LibraryView, error) {
	u, err := c.user()
	if err != nil {
		return nil, err
	}
	var res itemsResult
	if err := c.doJSON(ctx, "GET", "/Users/"+u+"/Views", nil, &res); err != nil {
		return nil, fmt.Errorf("views: %w", err)
	}
	views := make([]mediaserver.LibraryView, 0, len(res.Items))
	for _, it := range res.Items {
		views = append(views, mediaserver.LibraryView{
			ID: it.ID, Name: it.Name, CollectionType: it.CollectionType, HasImage: it.ImageTags["Primary"] != "",
		})
	}
	return views, nil
}

// Resume lists partially watched items ("continue watching").
func (c *Client) Resume(ctx context.Context, limit int) ([]mediaserver.LibraryItem, error) {
	u, err := c.user()
	if err != nil {
		return nil, err
	}
	q := url.Values{"Limit": {strconv.Itoa(limit)}, "MediaTypes": {"Video"}, "Fields": {listFields}}
	var res itemsResult
	if err := c.doJSON(ctx, "GET", "/Users/"+u+"/Items/Resume?"+q.Encode(), nil, &res); err != nil {
		return nil, fmt.Errorf("resume: %w", err)
	}
	return toDomainList(res.Items), nil
}

// NextUp lists the next unwatched episode of series in progress.
func (c *Client) NextUp(ctx context.Context, limit int) ([]mediaserver.LibraryItem, error) {
	if _, err := c.user(); err != nil {
		return nil, err
	}
	q := url.Values{"UserId": {c.userID}, "Limit": {strconv.Itoa(limit)}, "Fields": {listFields}}
	var res itemsResult
	if err := c.doJSON(ctx, "GET", "/Shows/NextUp?"+q.Encode(), nil, &res); err != nil {
		return nil, fmt.Errorf("next up: %w", err)
	}
	return toDomainList(res.Items), nil
}

// Latest lists recently added items of a library (series, not episodes,
// for TV libraries).
func (c *Client) Latest(ctx context.Context, parentID string, limit int) ([]mediaserver.LibraryItem, error) {
	u, err := c.user()
	if err != nil {
		return nil, err
	}
	q := url.Values{"Limit": {strconv.Itoa(limit)}, "Fields": {listFields}}
	if parentID != "" {
		q.Set("ParentId", parentID)
	}
	var items []baseItem // this endpoint returns a bare array
	if err := c.doJSON(ctx, "GET", "/Users/"+u+"/Items/Latest?"+q.Encode(), nil, &items); err != nil {
		return nil, fmt.Errorf("latest: %w", err)
	}
	return toDomainList(items), nil
}

// Items lists items matching q.
func (c *Client) Items(ctx context.Context, iq mediaserver.ItemQuery) (*mediaserver.ItemPage, error) {
	u, err := c.user()
	if err != nil {
		return nil, err
	}
	q := url.Values{
		"Recursive":  {"true"},
		"Fields":     {listFields},
		"StartIndex": {strconv.Itoa(max(iq.Start, 0))},
		"Limit":      {strconv.Itoa(clampLimit(iq.Limit))},
		"SortBy":     {orDefault(iq.SortBy, "SortName")},
		"SortOrder":  {orDefault(iq.SortOrder, "Ascending")},
	}
	if iq.ParentID != "" {
		q.Set("ParentId", iq.ParentID)
	}
	if len(iq.Types) > 0 {
		q.Set("IncludeItemTypes", strings.Join(iq.Types, ","))
	}
	if iq.Search != "" {
		q.Set("SearchTerm", iq.Search)
	}
	if iq.Genre != "" {
		q.Set("Genres", iq.Genre)
	}
	var res itemsResult
	if err := c.doJSON(ctx, "GET", "/Users/"+u+"/Items?"+q.Encode(), nil, &res); err != nil {
		return nil, fmt.Errorf("items: %w", err)
	}
	total := res.TotalRecordCount
	if total < iq.Start+len(res.Items) {
		total = iq.Start + len(res.Items) // search responses omit the count
	}
	return &mediaserver.ItemPage{Items: toDomainList(res.Items), Total: total}, nil
}

// Item fetches one item with full details (cast, studios, ...).
func (c *Client) Item(ctx context.Context, id string) (*mediaserver.LibraryItem, error) {
	u, err := c.user()
	if err != nil {
		return nil, err
	}
	var b baseItem
	if err := c.doJSON(ctx, "GET", "/Users/"+u+"/Items/"+url.PathEscape(id), nil, &b); err != nil {
		return nil, fmt.Errorf("item %s: %w", id, err)
	}
	it := b.toDomain()
	return &it, nil
}

// Seasons lists a series' seasons.
func (c *Client) Seasons(ctx context.Context, seriesID string) ([]mediaserver.LibraryItem, error) {
	if _, err := c.user(); err != nil {
		return nil, err
	}
	q := url.Values{"UserId": {c.userID}, "Fields": {listFields}}
	var res itemsResult
	if err := c.doJSON(ctx, "GET", "/Shows/"+url.PathEscape(seriesID)+"/Seasons?"+q.Encode(), nil, &res); err != nil {
		return nil, fmt.Errorf("seasons: %w", err)
	}
	return toDomainList(res.Items), nil
}

// Episodes lists a season's episodes (all episodes when seasonID is "").
func (c *Client) Episodes(ctx context.Context, seriesID, seasonID string) ([]mediaserver.LibraryItem, error) {
	if _, err := c.user(); err != nil {
		return nil, err
	}
	q := url.Values{"UserId": {c.userID}, "Fields": {listFields}}
	if seasonID != "" {
		q.Set("SeasonId", seasonID)
	}
	var res itemsResult
	if err := c.doJSON(ctx, "GET", "/Shows/"+url.PathEscape(seriesID)+"/Episodes?"+q.Encode(), nil, &res); err != nil {
		return nil, fmt.Errorf("episodes: %w", err)
	}
	return toDomainList(res.Items), nil
}

var imageKinds = map[string]bool{"Primary": true, "Thumb": true, "Backdrop": true, "Logo": true, "Banner": true, "Art": true}

// Image fetches an item image, scaled down by the server.
func (c *Client) Image(ctx context.Context, ref mediaserver.ImageRef, index, maxWidth, maxHeight int) (*mediaserver.Image, error) {
	if !imageKinds[ref.Kind] {
		return nil, fmt.Errorf("image: unknown kind %q", ref.Kind)
	}
	path := "/Items/" + url.PathEscape(ref.ItemID) + "/Images/" + ref.Kind
	if index > 0 {
		path += "/" + strconv.Itoa(index)
	}
	q := url.Values{"quality": {"90"}}
	if maxWidth > 0 {
		q.Set("maxWidth", strconv.Itoa(maxWidth))
	}
	if maxHeight > 0 {
		q.Set("maxHeight", strconv.Itoa(maxHeight))
	}
	if ref.Tag != "" {
		q.Set("tag", ref.Tag)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base+path+"?"+q.Encode(), nil)
	if err != nil {
		return nil, err
	}
	if c.token != "" {
		req.Header.Set("X-Emby-Token", c.token)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("image: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, fmt.Errorf("image %s/%s: status %d", ref.ItemID, ref.Kind, resp.StatusCode)
	}
	ct := resp.Header.Get("Content-Type")
	if !strings.HasPrefix(ct, "image/") {
		resp.Body.Close()
		return nil, fmt.Errorf("image %s/%s: unexpected content type %q", ref.ItemID, ref.Kind, ct)
	}
	return &mediaserver.Image{Body: resp.Body, ContentType: ct, Length: resp.ContentLength}, nil
}

func clampLimit(n int) int {
	if n <= 0 {
		return 50
	}
	return min(n, 200)
}

func orDefault(s, def string) string {
	if s == "" {
		return def
	}
	return s
}
