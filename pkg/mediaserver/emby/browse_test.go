package emby

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/EasyTidy/MeowFlixEmby/pkg/mediaserver"
)

// Responses trimmed from a live Emby 4.9 server.
const (
	resumeJSON = `{"Items":[{"Id":"83372","Name":"第二十一集","Type":"Episode","SeriesName":"九门","SeriesId":"82827",
		"SeasonId":"82876","ParentIndexNumber":1,"IndexNumber":21,"ImageTags":{"Primary":"94ae"},
		"SeriesPrimaryImageTag":"f736","ParentBackdropItemId":"82827","ParentBackdropImageTags":["c79a"],
		"UserData":{"PlayedPercentage":71.0,"PlaybackPositionTicks":21796833330,"Played":false},"RunTimeTicks":30689600000}],
		"TotalRecordCount":21}`
	latestJSON = `[{"Id":"85439","Name":"飞驰人生3","Type":"Movie","ProductionYear":2026,"CommunityRating":6.9,
		"ImageTags":{"Primary":"aa","Logo":"bb"},"BackdropImageTags":["cc"]}]`
	seasonJSON = `{"Items":[{"Id":"82876","Name":"第 1 季","Type":"Season","IndexNumber":1,"ImageTags":{"Primary":"3969"},
		"UserData":{"UnplayedItemCount":10}}]}`
)

func newBrowseServer(t *testing.T) (*Client, *[]string) {
	t.Helper()
	var paths []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.Path+"?"+r.URL.RawQuery)
		switch {
		case r.URL.Path == "/Users/AuthenticateByName":
			io.WriteString(w, `{"AccessToken":"tok","User":{"Id":"u1","Name":"Rick"}}`)
		case r.URL.Path == "/Users/u1/Items/Resume":
			io.WriteString(w, resumeJSON)
		case r.URL.Path == "/Users/u1/Items/Latest":
			io.WriteString(w, latestJSON)
		case r.URL.Path == "/Shows/82827/Seasons":
			io.WriteString(w, seasonJSON)
		case strings.HasPrefix(r.URL.Path, "/Items/85439/Images/Primary"):
			if r.Header.Get("X-Emby-Token") != "tok" {
				http.Error(w, "no token", 401)
				return
			}
			w.Header().Set("Content-Type", "image/jpeg")
			io.WriteString(w, "JPEG")
		case strings.HasPrefix(r.URL.Path, "/Items/1/Images/"):
			w.Header().Set("Content-Type", "text/html")
			io.WriteString(w, "<html>")
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	c := New(Options{Address: srv.URL, Username: "rick", Password: "pw", DeviceID: "d"})
	if err := c.Authenticate(context.Background()); err != nil {
		t.Fatal(err)
	}
	return c, &paths
}

func TestResumeEpisodeBorrowsSeriesArt(t *testing.T) {
	c, _ := newBrowseServer(t)
	items, err := c.Resume(context.Background(), 5)
	if err != nil || len(items) != 1 {
		t.Fatalf("resume: %v %v", items, err)
	}
	ep := items[0]
	if ep.Type != "Episode" || ep.SeriesID != "82827" || ep.SeasonNumber != 1 || ep.EpisodeNumber != 21 {
		t.Fatalf("episode fields: %+v", ep)
	}
	if ep.Primary == nil || ep.Primary.ItemID != "83372" {
		t.Fatalf("episode keeps its own still: %+v", ep.Primary)
	}
	if ep.Backdrop == nil || ep.Backdrop.ItemID != "82827" || ep.Backdrop.Tag != "c79a" {
		t.Fatalf("backdrop should come from the series: %+v", ep.Backdrop)
	}
	if ep.PositionTicks != 21796833330 || ep.Played {
		t.Fatalf("user data: %+v", ep)
	}
}

func TestLatestBareArrayAndSeasons(t *testing.T) {
	c, paths := newBrowseServer(t)
	items, err := c.Latest(context.Background(), "5", 10)
	if err != nil || len(items) != 1 || items[0].Year != 2026 || items[0].Logo == nil {
		t.Fatalf("latest: %+v %v", items, err)
	}
	if !strings.Contains((*paths)[len(*paths)-1], "ParentId=5") {
		t.Fatalf("latest should pass ParentId: %v", *paths)
	}
	seasons, err := c.Seasons(context.Background(), "82827")
	if err != nil || len(seasons) != 1 || seasons[0].SeasonNumber != 1 || seasons[0].UnplayedCount != 10 {
		t.Fatalf("seasons: %+v %v", seasons, err)
	}
}

func TestImage(t *testing.T) {
	c, _ := newBrowseServer(t)
	img, err := c.Image(context.Background(), mediaserver.ImageRef{ItemID: "85439", Kind: "Primary", Tag: "aa"}, 0, 300, 0)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(img.Body)
	img.Body.Close()
	if string(body) != "JPEG" || img.ContentType != "image/jpeg" {
		t.Fatalf("image: %q %q", body, img.ContentType)
	}
	if _, err := c.Image(context.Background(), mediaserver.ImageRef{ItemID: "1", Kind: "Primary"}, 0, 0, 0); err == nil {
		t.Fatal("a non-image response must be rejected")
	}
	if _, err := c.Image(context.Background(), mediaserver.ImageRef{ItemID: "1", Kind: "../x"}, 0, 0, 0); err == nil {
		t.Fatal("unknown image kind must be rejected")
	}
}

func TestBrowseNeedsUser(t *testing.T) {
	c := New(Options{Address: "http://127.0.0.1:1", APIKey: "k"})
	if _, err := c.Views(context.Background()); !errors.Is(err, ErrNoUser) {
		t.Fatalf("api-key client: %v", err)
	}
}
