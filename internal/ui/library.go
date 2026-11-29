package ui

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/EasyTidy/MeowFlixEmby/internal/i18n"
	"github.com/EasyTidy/MeowFlixEmby/internal/install"
	"github.com/EasyTidy/MeowFlixEmby/pkg/mediaserver"
	"github.com/EasyTidy/MeowFlixEmby/pkg/playback"
	"github.com/EasyTidy/MeowFlixEmby/pkg/remote"
)

// Player is the local playback the library page drives.
type Player interface {
	Play(itemIDs []string, startIndex int, startTicks int64) error
	Playstate(cmd remote.PlaystateCommand) error
	NowPlaying() *playback.NowPlaying
}

// errNotConnected is shown while the cast session is not authenticated.
var errNotConnected = i18n.Errorf("尚未连接到媒体服务器（检查服务器设置，或稍后重试）")

func (h *handler) library() (mediaserver.Browser, error) {
	if b := h.b.Library(); b != nil {
		return b, nil
	}
	return nil, errNotConnected
}

func (h *handler) libraryRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/library/home", h.libHome)
	mux.HandleFunc("GET /api/library/items", h.libItems)
	mux.HandleFunc("GET /api/library/item/{id}", h.libItem)
	mux.HandleFunc("GET /api/library/episodes/{series}", h.libEpisodes)
	mux.HandleFunc("GET /api/library/image/{item}/{kind}", h.libImage)
	mux.HandleFunc("POST /api/play", h.play)
	mux.HandleFunc("POST /api/playstate", h.playstate)
	mux.HandleFunc("GET /api/install", h.installStatus)
	mux.HandleFunc("POST /api/install", h.installAction)
}

type homeRow struct {
	ID    string                    `json:"id"`
	Title string                    `json:"title"`
	Kind  string                    `json:"kind"` // resume | nextup | latest
	View  *mediaserver.LibraryView  `json:"view,omitempty"`
	Items []mediaserver.LibraryItem `json:"items"`
}

type homeDoc struct {
	Views []mediaserver.LibraryView `json:"views"`
	Rows  []homeRow                 `json:"rows"`
}

// libHome assembles the home page: continue watching, next up, and the
// latest additions of each movie / TV library, fetched concurrently.
func (h *handler) libHome(w http.ResponseWriter, r *http.Request) {
	lib, err := h.library()
	if err != nil {
		writeErr(w, r, http.StatusServiceUnavailable, err)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	views, err := lib.Views(ctx)
	if err != nil {
		writeErr(w, r, http.StatusBadGateway, err)
		return
	}
	lang := reqLang(r)
	rows := []homeRow{{ID: "resume", Title: i18n.T(lang, "继续观看"), Kind: "resume"}, {ID: "nextup", Title: i18n.T(lang, "接下来"), Kind: "nextup"}}
	for i := range views {
		v := &views[i]
		if v.CollectionType == "movies" || v.CollectionType == "tvshows" {
			rows = append(rows, homeRow{ID: "latest-" + v.ID, Title: i18n.T(lang, "最新 · %s", v.Name), Kind: "latest", View: v})
		}
	}
	var wg sync.WaitGroup
	for i := range rows {
		wg.Add(1)
		go func(row *homeRow) {
			defer wg.Done()
			var items []mediaserver.LibraryItem
			var err error
			switch row.Kind {
			case "resume":
				items, err = lib.Resume(ctx, 16)
			case "nextup":
				items, err = lib.NextUp(ctx, 16)
			default:
				items, err = lib.Latest(ctx, row.View.ID, 20)
			}
			if err != nil {
				h.log.Warn("home row failed", "row", row.ID, "err", err.Error())
			}
			row.Items = items
		}(&rows[i])
	}
	wg.Wait()
	out := homeDoc{Views: views}
	for _, row := range rows {
		if len(row.Items) > 0 {
			out.Rows = append(out.Rows, row)
		}
	}
	writeJSON(w, http.StatusOK, out)
}

var allowedTypes = map[string]bool{"Movie": true, "Series": true, "BoxSet": true, "Episode": true, "Video": true}
var allowedSort = map[string]bool{"SortName": true, "DateCreated": true, "ProductionYear": true, "CommunityRating": true, "PremiereDate": true, "Random": true}

func (h *handler) libItems(w http.ResponseWriter, r *http.Request) {
	lib, err := h.library()
	if err != nil {
		writeErr(w, r, http.StatusServiceUnavailable, err)
		return
	}
	q := r.URL.Query()
	iq := mediaserver.ItemQuery{
		ParentID:  q.Get("parent"),
		Search:    strings.TrimSpace(q.Get("search")),
		Genre:     q.Get("genre"),
		SortBy:    q.Get("sort"),
		SortOrder: q.Get("order"),
	}
	iq.Start, _ = strconv.Atoi(q.Get("start"))
	iq.Limit, _ = strconv.Atoi(q.Get("limit"))
	for _, t := range strings.Split(q.Get("type"), ",") {
		if allowedTypes[t] {
			iq.Types = append(iq.Types, t)
		}
	}
	if iq.SortBy != "" && !allowedSort[iq.SortBy] {
		writeErr(w, r, http.StatusBadRequest, fmt.Errorf("unsupported sort %q", iq.SortBy))
		return
	}
	if iq.SortOrder != "" && iq.SortOrder != "Ascending" && iq.SortOrder != "Descending" {
		writeErr(w, r, http.StatusBadRequest, fmt.Errorf("unsupported order %q", iq.SortOrder))
		return
	}
	page, err := lib.Items(r.Context(), iq)
	if err != nil {
		writeErr(w, r, http.StatusBadGateway, err)
		return
	}
	writeJSON(w, http.StatusOK, page)
}

type itemDoc struct {
	Item    *mediaserver.LibraryItem  `json:"item"`
	Seasons []mediaserver.LibraryItem `json:"seasons,omitempty"`
	// Episodes of the season to show first (series: the one in progress).
	Episodes []mediaserver.LibraryItem `json:"episodes,omitempty"`
	SeasonID string                    `json:"season_id,omitempty"`
}

func (h *handler) libItem(w http.ResponseWriter, r *http.Request) {
	lib, err := h.library()
	if err != nil {
		writeErr(w, r, http.StatusServiceUnavailable, err)
		return
	}
	item, err := lib.Item(r.Context(), r.PathValue("id"))
	if err != nil {
		writeErr(w, r, http.StatusBadGateway, err)
		return
	}
	doc := itemDoc{Item: item}
	switch item.Type {
	case "Series":
		if doc.Seasons, err = lib.Seasons(r.Context(), item.ID); err == nil && len(doc.Seasons) > 0 {
			doc.SeasonID = pickSeason(doc.Seasons)
			doc.Episodes, err = lib.Episodes(r.Context(), item.ID, doc.SeasonID)
		}
	case "Season":
		doc.SeasonID = item.ID
		doc.Episodes, err = lib.Episodes(r.Context(), item.SeriesID, item.ID)
	}
	if err != nil {
		writeErr(w, r, http.StatusBadGateway, err)
		return
	}
	writeJSON(w, http.StatusOK, doc)
}

// pickSeason returns the first season with unwatched episodes, else the first.
func pickSeason(seasons []mediaserver.LibraryItem) string {
	for _, s := range seasons {
		if s.UnplayedCount > 0 && s.SeasonNumber > 0 {
			return s.ID
		}
	}
	return seasons[0].ID
}

func (h *handler) libEpisodes(w http.ResponseWriter, r *http.Request) {
	lib, err := h.library()
	if err != nil {
		writeErr(w, r, http.StatusServiceUnavailable, err)
		return
	}
	eps, err := lib.Episodes(r.Context(), r.PathValue("series"), r.URL.Query().Get("season"))
	if err != nil {
		writeErr(w, r, http.StatusBadGateway, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"episodes": eps})
}

// libImage proxies an image from the media server so the page never needs
// the server address or token (and CSP can stay 'self').
func (h *handler) libImage(w http.ResponseWriter, r *http.Request) {
	lib, err := h.library()
	if err != nil {
		http.Error(w, err.Error(), http.StatusServiceUnavailable)
		return
	}
	q := r.URL.Query()
	idx, _ := strconv.Atoi(q.Get("i"))
	mw, _ := strconv.Atoi(q.Get("w"))
	mh, _ := strconv.Atoi(q.Get("h"))
	img, err := lib.Image(r.Context(), mediaserver.ImageRef{ItemID: r.PathValue("item"), Kind: r.PathValue("kind"), Tag: q.Get("tag")},
		idx, min(mw, 3840), min(mh, 2160))
	if err != nil {
		http.Error(w, "image unavailable", http.StatusNotFound)
		return
	}
	defer img.Body.Close()
	w.Header().Set("Content-Type", img.ContentType)
	if img.Length > 0 {
		w.Header().Set("Content-Length", strconv.FormatInt(img.Length, 10))
	}
	if q.Get("tag") != "" {
		// The tag changes whenever the image does.
		w.Header().Set("Cache-Control", "private, max-age=604800, immutable")
	} else {
		w.Header().Set("Cache-Control", "private, max-age=3600")
	}
	_, _ = io.Copy(w, io.LimitReader(img.Body, 32<<20))
}

type playReq struct {
	ItemID    string `json:"item_id"`
	FromStart bool   `json:"from_start"`
}

// play builds the queue for an item and plays it locally: an episode plays
// with the rest of its season queued (so next/previous and auto-next work);
// a series or season starts at the first unwatched episode.
func (h *handler) play(w http.ResponseWriter, r *http.Request) {
	var req playReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.ItemID == "" {
		writeErr(w, r, http.StatusBadRequest, errors.New("item_id is required"))
		return
	}
	lib, err := h.library()
	if err != nil {
		writeErr(w, r, http.StatusServiceUnavailable, err)
		return
	}
	ctx := r.Context()
	item, err := lib.Item(ctx, req.ItemID)
	if err != nil {
		writeErr(w, r, http.StatusBadGateway, err)
		return
	}
	ids, start, ticks := []string{item.ID}, 0, item.PositionTicks
	var eps []mediaserver.LibraryItem
	switch item.Type {
	case "Episode":
		eps, err = lib.Episodes(ctx, item.SeriesID, item.SeasonID)
	case "Season":
		eps, err = lib.Episodes(ctx, item.SeriesID, item.ID)
	case "Series":
		eps, err = lib.Episodes(ctx, item.ID, "")
	}
	if err != nil {
		writeErr(w, r, http.StatusBadGateway, err)
		return
	}
	if len(eps) > 0 {
		ids = ids[:0]
		start = -1
		for i, e := range eps {
			ids = append(ids, e.ID)
			if item.Type == "Episode" && e.ID == item.ID {
				start = i
			}
		}
		if start < 0 { // series / season: resume or first unwatched
			start = firstUnwatched(eps)
			ticks = eps[start].PositionTicks
		}
	} else if item.Type == "Series" || item.Type == "Season" {
		writeErr(w, r, http.StatusNotFound, errors.New(i18n.T(reqLang(r), "没有可播放的剧集")))
		return
	}
	if req.FromStart {
		ticks = 0
	}
	if err := h.b.Player().Play(ids, start, ticks); err != nil {
		writeErr(w, r, http.StatusServiceUnavailable, err)
		return
	}
	h.log.Info("local play from library", "item", item.ID, "queue", len(ids), "start", start)
	writeJSON(w, http.StatusOK, h.b.Status(reqLang(r)))
}

func firstUnwatched(eps []mediaserver.LibraryItem) int {
	for i, e := range eps {
		if e.PositionTicks > 0 && !e.Played {
			return i
		}
	}
	for i, e := range eps {
		if !e.Played {
			return i
		}
	}
	return 0
}

var allowedPlaystate = map[string]remote.PlaystateCommand{
	"PlayPause":     remote.StatePlayPause,
	"Stop":          remote.StateStop,
	"NextTrack":     remote.StateNextTrack,
	"PreviousTrack": remote.StatePreviousTrack,
}

func (h *handler) playstate(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Command string `json:"command"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	cmd, ok := allowedPlaystate[req.Command]
	if !ok {
		writeErr(w, r, http.StatusBadRequest, fmt.Errorf("unsupported command %q", req.Command))
		return
	}
	if err := h.b.Player().Playstate(cmd); err != nil {
		writeErr(w, r, http.StatusServiceUnavailable, err)
		return
	}
	writeJSON(w, http.StatusOK, h.b.Status(reqLang(r)))
}

type installDoc struct {
	install.Status
	Service bool `json:"running_as_service"`
}

func (h *handler) installStatus(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, installDoc{Status: h.b.InstallStatus(), Service: h.b.IsService()})
}

var allowedInstall = map[string]bool{
	"autostart-install": true, "autostart-uninstall": true,
	"service-install": true, "service-uninstall": true, "service-start": true, "service-stop": true,
	"shortcut-create": true, "shortcut-remove": true,
}

func (h *handler) installAction(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Action string `json:"action"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	if !allowedInstall[req.Action] {
		writeErr(w, r, http.StatusBadRequest, fmt.Errorf("unsupported action %q", req.Action))
		return
	}
	// A UAC prompt can wait on the user; don't tie it to the request.
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	msg, err := h.b.InstallAction(ctx, req.Action, reqLang(r))
	if err != nil {
		writeErr(w, r, http.StatusUnprocessableEntity, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"message": msg, "status": installDoc{Status: h.b.InstallStatus(), Service: h.b.IsService()}})
}
