"use strict";
// Library views (home, movies, TV, detail, search) and the router. Shares
// $, el and api with app.js.

const lib = $("#view-library");
let lastStatus = null;
let playLock = false;

// ---- helpers ----------------------------------------------------------------

function img(ref, w, h) {
  if (!ref) return "";
  const q = new URLSearchParams();
  if (ref.tag) q.set("tag", ref.tag);
  if (w) q.set("w", w);
  if (h) q.set("h", h);
  return `api/library/image/${encodeURIComponent(ref.item_id)}/${ref.kind}?${q}`;
}

function bg(node, url) {
  if (url) node.style.backgroundImage = `url("${url}")`;
  return node;
}

function ticksToMin(t) { return Math.round(t / 600000000); }

function fmtRuntime(ticks) {
  const m = ticksToMin(ticks);
  if (!m) return "";
  return m >= 60 ? t("{0} 小时 {1} 分钟", Math.floor(m / 60), m % 60) : t("{0} 分钟", m);
}

function fmtClock(sec) {
  sec = Math.max(0, Math.floor(sec || 0));
  const h = Math.floor(sec / 3600), m = Math.floor(sec % 3600 / 60), s = sec % 60;
  const p = (n) => String(n).padStart(2, "0");
  return h ? `${h}:${p(m)}:${p(s)}` : `${m}:${p(s)}`;
}

function epLabel(it) {
  if (it.type !== "Episode") return "";
  const s = it.season_number ? `S${it.season_number}` : "";
  const e = it.episode_number ? `E${it.episode_number}` : "";
  return s + e;
}

function toast(text, isErr) {
  const t = el("div", { class: "toast" + (isErr ? " err" : "") }, text);
  document.body.append(t);
  setTimeout(() => t.remove(), 3500);
}

function message(html) {
  const box = el("div", { class: "lib-msg" });
  box.append(...html);
  lib.replaceChildren(box);
}

function notConnected(err) {
  message([el("p", {}, err.message || t("无法读取媒体库。")),
    el("p", {}, el("a", { href: "#/settings" }, t("前往设置检查服务器连接")))]);
}

async function play(itemId, fromStart) {
  if (playLock) return;
  playLock = true;
  try {
    const s = await api("POST", "api/play", { item_id: itemId, from_start: !!fromStart });
    toast(t("已在本机播放器中开始播放"));
    renderNow(s.now_playing);
  } catch (e) {
    toast(t("播放失败：") + e.message, true);
  } finally {
    setTimeout(() => { playLock = false; }, 1500);
  }
}

// ---- cards ------------------------------------------------------------------

// card renders a poster (portrait) or wide (landscape) card.
function card(it, wide) {
  const art = el("div", { class: "art" });
  let url;
  if (wide) {
    url = img(it.type === "Episode" ? it.primary : (it.thumb || it.backdrop || it.primary), 560);
  } else {
    url = img(it.primary, 300);
  }
  if (url) bg(art, url);
  else art.append(el("div", { class: "fallback" }, it.name));
  if (it.played_percentage > 0 && !it.played) art.append(progressBar(it.played_percentage));
  if (it.type === "Series" && it.unplayed_count > 0) art.append(el("span", { class: "badge-corner" }, String(it.unplayed_count)));
  else if (it.played) art.append(el("span", { class: "badge-corner done" }, "✓"));
  art.append(el("div", { class: "play-overlay" }, "▶"));

  let title = it.name, sub = it.year ? String(it.year) : "";
  if (it.type === "Episode") {
    title = it.series_name || it.name;
    sub = [epLabel(it), it.name].filter(Boolean).join(" · ");
  }
  const target = it.type === "Episode" ? (it.series_id || it.id) : it.id;
  const a = el("a", { class: "card-item" + (wide ? " wide" : ""), href: `#/item/${encodeURIComponent(target)}`, title: it.name },
    art, el("div", { class: "title" }, title), el("div", { class: "sub" }, sub || " "));
  // The overlay plays directly; the rest of the card opens the detail page.
  art.querySelector(".play-overlay").addEventListener("click", (ev) => {
    ev.preventDefault();
    play(it.id);
  });
  return a;
}

function progressBar(pct) {
  const fill = el("div");
  fill.style.width = Math.min(100, pct) + "%";
  return el("div", { class: "progress" }, fill);
}

// strip builds a horizontally scrolling row with arrow buttons and no
// visible scrollbar: the arrows page by ~80% of the width, the mouse wheel
// scrolls it sideways, and they hide at either end (or when nothing overflows).
function strip(...children) {
  const sc = el("div", { class: "scroller" }, ...children);
  const prev = el("button", { type: "button", class: "strip-btn prev", "aria-label": t("向左翻页"), title: t("向左翻页") }, "‹");
  const next = el("button", { type: "button", class: "strip-btn next", "aria-label": t("向右翻页"), title: t("向右翻页") }, "›");
  const wrap = el("div", { class: "strip" }, prev, sc, next);
  const step = () => Math.max(240, Math.round(sc.clientWidth * 0.8));
  const update = () => {
    const max = sc.scrollWidth - sc.clientWidth;
    wrap.classList.toggle("static", max <= 1);
    prev.hidden = sc.scrollLeft <= 1;
    next.hidden = sc.scrollLeft >= max - 1;
  };
  prev.addEventListener("click", () => sc.scrollBy({ left: -step(), behavior: "smooth" }));
  next.addEventListener("click", () => sc.scrollBy({ left: step(), behavior: "smooth" }));
  sc.addEventListener("scroll", update, { passive: true });
  sc.addEventListener("wheel", (e) => {
    if (Math.abs(e.deltaY) > Math.abs(e.deltaX)) {   // vertical wheel scrolls sideways
      sc.scrollLeft += e.deltaY;
      e.preventDefault();
      update();
    }
  }, { passive: false });
  if (window.ResizeObserver) new ResizeObserver(update).observe(sc);
  requestAnimationFrame(update);
  return wrap;
}

function row(title, items, wide, moreHref) {
  const h = el("h2", {}, title);
  if (moreHref) h.append(el("a", { href: moreHref }, t("查看全部 ›")));
  return el("section", { class: "row" }, h, strip(...items.map((it) => card(it, wide))));
}

function hero(it, { detail = false } = {}) {
  const bgNode = el("div", { class: "hero-bg" });
  bg(bgNode, img(it.backdrop || it.thumb, 1920));
  const body = el("div");
  if (it.logo) body.append(el("img", { class: "hero-logo", src: img(it.logo, 800), alt: it.name }));
  else body.append(el("h1", {}, it.type === "Episode" ? (it.series_name || it.name) : it.name));

  const meta = el("div", { class: "meta" });
  if (it.type === "Episode") meta.append(el("span", {}, [epLabel(it), it.name].filter(Boolean).join(" · ")));
  if (it.year) meta.append(el("span", {}, String(it.year)));
  if (it.rating) meta.append(el("span", { class: "star" }, "★ " + it.rating.toFixed(1)));
  if (it.official_rating) meta.append(el("span", {}, it.official_rating));
  if (it.runtime_ticks && it.type !== "Series") meta.append(el("span", {}, fmtRuntime(it.runtime_ticks)));
  if (it.type === "Series" && it.status) meta.append(el("span", {}, it.status === "Ended" ? t("已完结") : t("连载中")));
  body.append(meta);
  if (detail && it.genres?.length) body.append(el("div", { class: "genres" }, ...it.genres.map((g) => el("span", {}, g))));
  if (it.overview) body.append(el("p", { class: "overview" }, it.overview));

  const actions = el("div", { class: "actions" });
  const resumable = it.position_ticks > 0 && !it.played;
  actions.append(el("button", { type: "button", class: "btn-play", onclick: () => play(it.id) },
    resumable ? t("▶ 继续播放（{0}）", fmtClock(it.position_ticks / 1e7)) : t("▶ 播放")));
  if (resumable) actions.append(el("button", { type: "button", class: "btn-ghost", onclick: () => play(it.id, true) }, t("从头播放")));
  if (!detail) {
    const target = it.type === "Episode" ? (it.series_id || it.id) : it.id;
    actions.append(el("a", { class: "btn-ghost", href: `#/item/${encodeURIComponent(target)}` }, t("详情")));
  }
  body.append(actions);
  let content = el("div", { class: "hero-body" }, body);
  if (detail && it.primary && it.type !== "Episode") {
    content = el("div", { class: "hero-body detail-top" },
      el("img", { class: "detail-poster", src: img(it.primary, 400), alt: "" }), body);
  }
  return el("section", { class: "hero" }, bgNode, content);
}

// ---- views ------------------------------------------------------------------

let homeCache = null;

async function viewHome() {
  message([el("p", {}, t("正在加载媒体库…"))]);
  let doc;
  try { doc = await api("GET", "api/library/home"); } catch (e) { return notConnected(e); }
  homeCache = doc;
  const rows = doc.rows || [];
  const nodes = [];
  const featured = rows.find((r) => r.kind === "resume")?.items?.[0]
    || rows.find((r) => r.kind === "latest")?.items?.find((i) => i.backdrop);
  if (featured) nodes.push(hero(featured));
  for (const r of rows) {
    const wide = r.kind === "resume" || r.kind === "nextup";
    let more;
    if (r.view) more = r.view.collection_type === "tvshows" ? `#/tv?parent=${r.view.id}` : `#/movies?parent=${r.view.id}`;
    nodes.push(row(r.title, r.items, wide, more));
  }
  if (!nodes.length) return message([el("p", {}, t("媒体库里还没有电影或剧集。"))]);
  lib.replaceChildren(...nodes);
}

const SORTS = [
  ["DateCreated:Descending", t("最新添加")],
  ["PremiereDate:Descending", t("最新上映")],
  ["SortName:Ascending", t("名称")],
  ["CommunityRating:Descending", t("评分最高")],
  ["ProductionYear:Descending", t("年份")],
];

async function viewGrid(kind, params) {
  const isTV = kind === "tv";
  const type = isTV ? "Series" : "Movie";
  const collection = isTV ? "tvshows" : "movies";
  const state = {
    parent: params.get("parent") || "",
    sort: params.get("sort") || SORTS[0][0],
    start: 0,
    total: 0,
  };
  message([el("p", {}, t("正在加载…"))]);

  let views = homeCache?.views;
  if (!views) {
    try { views = (await api("GET", "api/library/home")).views; } catch (e) { return notConnected(e); }
  }
  const libs = views.filter((v) => v.collection_type === collection);
  const libSel = el("select", { "aria-label": t("媒体库") },
    el("option", { value: "" }, t("全部媒体库")),
    ...libs.map((v) => el("option", { value: v.id, selected: v.id === state.parent }, v.name)));
  const sortSel = el("select", { "aria-label": t("排序") },
    ...SORTS.map(([v, t]) => el("option", { value: v, selected: v === state.sort }, t)));
  const count = el("span", { class: "muted small" });
  const grid = el("div", { class: "grid" });
  const more = el("button", { type: "button", class: "btn-ghost more", hidden: true }, t("加载更多"));

  const update = () => {
    const q = new URLSearchParams();
    if (libSel.value) q.set("parent", libSel.value);
    if (sortSel.value !== SORTS[0][0]) q.set("sort", sortSel.value);
    location.hash = `#/${kind}` + (q.toString() ? "?" + q : "");
  };
  libSel.onchange = update;
  sortSel.onchange = update;

  const load = async () => {
    const [sort, order] = state.sort.split(":");
    const q = new URLSearchParams({ type, sort, order, start: state.start, limit: 60 });
    if (state.parent) q.set("parent", state.parent);
    more.disabled = true;
    try {
      const page = await api("GET", "api/library/items?" + q);
      state.total = page.total;
      state.start += page.items.length;
      grid.append(...page.items.map((it) => card(it, false)));
      count.textContent = t("共 {0} 部", page.total);
      more.hidden = state.start >= state.total;
    } catch (e) {
      toast(t("加载失败：") + e.message, true);
    } finally {
      more.disabled = false;
    }
  };
  more.onclick = load;

  lib.replaceChildren(
    el("div", { class: "grid-head" }, el("h1", {}, isTV ? t("剧集") : t("电影")), libSel, sortSel, count),
    grid, more);
  await load();
}

async function viewSearch(params) {
  const term = (params.get("q") || "").trim();
  $("#search-input").value = term;
  if (!term) return message([el("p", {}, t("输入关键字搜索电影和剧集。"))]);
  message([el("p", {}, t("搜索中…"))]);
  let page;
  try {
    page = await api("GET", "api/library/items?" + new URLSearchParams({ type: "Movie,Series,Episode", search: term, limit: 60, sort: "SortName" }));
  } catch (e) { return notConnected(e); }
  if (!page.items.length) return message([el("p", {}, t("没有找到「{0}」相关的内容。", term))]);
  lib.replaceChildren(
    el("div", { class: "grid-head" }, el("h1", {}, t("搜索：{0}", term)), el("span", { class: "muted small" }, t("共 {0} 项", page.total))),
    el("div", { class: "grid" }, ...page.items.map((it) => card(it, false))));
}

async function viewItem(id) {
  message([el("p", {}, t("正在加载…"))]);
  let doc;
  try { doc = await api("GET", "api/library/item/" + encodeURIComponent(id)); } catch (e) { return notConnected(e); }
  const it = doc.item;
  setTitle(it.name);
  const nodes = [hero(it, { detail: true })];

  if (doc.seasons?.length || doc.episodes?.length) {
    const seasonBar = el("div", { class: "seasons" });
    const list = el("div", { class: "episodes" });
    const showEpisodes = (eps) => list.replaceChildren(...eps.map(episodeRow));
    for (const s of doc.seasons || []) {
      const b = el("button", { type: "button", class: s.id === doc.season_id ? "active" : "" },
        s.name + (s.unplayed_count ? t(" · {0} 集未看", s.unplayed_count) : ""));
      b.onclick = async () => {
        seasonBar.querySelectorAll("button").forEach((x) => x.classList.toggle("active", x === b));
        try {
          const r = await api("GET", `api/library/episodes/${encodeURIComponent(it.id)}?season=${encodeURIComponent(s.id)}`);
          showEpisodes(r.episodes);
        } catch (e) { toast(t("加载失败：") + e.message, true); }
      };
      seasonBar.append(b);
    }
    showEpisodes(doc.episodes || []);
    nodes.push(el("section", { class: "row" }, el("h2", {}, t("剧集")), seasonBar, list));
  }

  const cast = (it.people || []).filter((p) => p.type === "Actor").slice(0, 24);
  if (cast.length) {
    const cards = cast.map((p) => {
      const art = el("div", { class: "art" });
      if (p.has_image) bg(art, img({ item_id: p.id, kind: "Primary" }, 200, 200));
      else art.append(el("div", { class: "fallback" }, p.name.slice(0, 1)));
      return el("div", { class: "card-item" }, art, el("div", { class: "title" }, p.name), el("div", { class: "sub" }, p.role || " "));
    });
    nodes.push(el("section", { class: "row people" }, el("h2", {}, t("演职人员")), strip(...cards)));
  }
  if (it.studios?.length) nodes.push(el("p", { class: "lib-pad muted small" }, t("出品：") + it.studios.join(" / ")));
  lib.replaceChildren(...nodes);
  window.scrollTo(0, 0);
}

function episodeRow(ep) {
  const art = el("div", { class: "art" });
  bg(art, img(ep.primary, 440));
  if (ep.played_percentage > 0 && !ep.played) art.append(progressBar(ep.played_percentage));
  art.append(el("div", { class: "play-overlay" }, "▶"));
  const side = el("div", { class: "side" });
  if (ep.runtime_ticks) side.append(el("div", {}, fmtRuntime(ep.runtime_ticks)));
  if (ep.played) side.append(el("div", { class: "check" }, t("✓ 已看")));
  else if (ep.position_ticks > 0) side.append(el("div", {}, t("看到 ") + fmtClock(ep.position_ticks / 1e7)));
  const row = el("div", { class: "episode", role: "button", tabindex: "0", title: t("播放") },
    art,
    el("div", {}, el("h3", {}, `${ep.episode_number ? ep.episode_number + ". " : ""}${ep.name}`), el("p", {}, ep.overview || "")),
    side);
  row.onclick = () => play(ep.id);
  row.onkeydown = (e) => { if (e.key === "Enter") play(ep.id); };
  return row;
}

// ---- now playing --------------------------------------------------------------

function renderNow(np) {
  const bar = $("#nowbar");
  bar.hidden = !np;
  if (!np) return;
  $("#now-title").textContent = np.title || "";
  const queue = np.queue_len > 1 ? t("第 {0}/{1} 项 · ", np.queue_index + 1, np.queue_len) : "";
  $("#now-time").textContent = queue + (np.duration ? `${fmtClock(np.position)} / ${fmtClock(np.duration)}` : (np.player || ""));
  $("#now-fill").style.width = np.duration ? Math.min(100, np.position / np.duration * 100) + "%" : "0";
}

for (const b of document.querySelectorAll("#nowbar [data-cmd]")) {
  b.addEventListener("click", async () => {
    try { renderNow((await api("POST", "api/playstate", { command: b.dataset.cmd })).now_playing); }
    catch (e) { toast(e.message, true); }
  });
}

// ---- router -------------------------------------------------------------------

// setTitle names the window ("九门 · MeowFlix").
function setTitle(page) {
  document.title = page ? `${page} · MeowFlix` : "MeowFlix";
  window.meowTheme?.titleChanged();
}

let firstRoute = true;

async function route() {
  const hash = location.hash.slice(1) || "/home";
  const [path, query] = hash.split("?");
  const params = new URLSearchParams(query || "");
  const parts = path.split("/").filter(Boolean);
  const name = parts[0] || "home";
  document.querySelectorAll(".mainnav a").forEach((a) => a.classList.toggle("active", a.dataset.route === name));
  setTitle({ home: t("主页"), movies: t("电影"), tv: t("剧集"), settings: t("设置"), search: t("搜索") }[name] || "");
  const settings = name === "settings";
  $("#view-settings").hidden = !settings;
  lib.hidden = settings;
  if (settings) return;
  switch (name) {
    case "movies": return viewGrid("movies", params);
    case "tv": return viewGrid("tv", params);
    case "item": return viewItem(decodeURIComponent(parts[1] || ""));
    case "search": return viewSearch(params);
    default: return viewHome();
  }
}

window.onStatus = (s) => {
  lastStatus = s;
  renderNow(s.now_playing);
  // Land on the settings page when there is nothing to browse yet.
  if (firstRoute) {
    firstRoute = false;
    if (!location.hash && (s.state === "config_error" || !s.connected)) location.hash = "#/settings";
    else route();
  }
};

$("#search-form").addEventListener("submit", (ev) => {
  ev.preventDefault();
  const q = $("#search-input").value.trim();
  location.hash = "#/search?" + new URLSearchParams({ q });
});

window.addEventListener("hashchange", route);
// If the first status request fails, still show something.
setTimeout(() => { if (firstRoute) { firstRoute = false; route(); } }, 4000);
// Poll faster while something plays so the progress bar moves.
setInterval(async () => {
  if (!lastStatus?.now_playing) return;
  try { renderNow((await api("GET", "api/status")).now_playing); } catch { /* ignore */ }
}, 2000);
