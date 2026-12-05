"use strict";
// Applies the color theme before first paint (loaded synchronously in
// <head>), so a dark page never flashes white. "auto" follows the system.
// The configured theme (ui.theme) arrives with the status; the header
// toggle saves an override in localStorage.
(function () {
  const KEY = "meowflix-theme";
  // Window title bar color of the Edge/Chrome app window; must equal
  // --header-bg in style.css so the title bar and header form one band.
  const TITLE_BAR = { light: "#ffffff", dark: "#18181d" };
  const media = window.matchMedia("(prefers-color-scheme: dark)");
  let configured = "auto";

  function effective() {
    const pref = localStorage.getItem(KEY) || configured;
    if (pref === "light" || pref === "dark") return pref;
    return media.matches ? "dark" : "light";
  }
  function apply() {
    const t = effective();
    document.documentElement.dataset.theme = t;
    let meta = document.querySelector('meta[name="theme-color"]');
    if (!meta) {
      meta = document.createElement("meta");
      meta.name = "theme-color";
      document.head.append(meta);
    }
    meta.content = TITLE_BAR[t];
    syncChrome();
  }
  // In MeowFlix's own window (WebView2), the native title bar is
  // recolored to match; window.meowChrome is injected by the host.
  let icon = "classic";
  function syncChrome() {
    if (typeof window.meowChrome !== "function") return;
    const t = document.documentElement.dataset.theme || "light";
    window.meowChrome({ color: TITLE_BAR[t], dark: t === "dark", title: document.title, icon });
  }
  window.meowTheme = {
    // setConfigured is called with ui.theme from the status.
    setConfigured(t) {
      if (t && t !== configured) { configured = t; apply(); }
    },
    // toggle flips light/dark and remembers it in this browser.
    toggle() {
      const next = effective() === "dark" ? "light" : "dark";
      // Matching the configured/system choice needs no override.
      const base = configured === "auto" ? (media.matches ? "dark" : "light") : configured;
      if (next === base) localStorage.removeItem(KEY); else localStorage.setItem(KEY, next);
      apply();
    },
    // clearOverride drops the toggle's choice (after saving ui.theme).
    clearOverride() { localStorage.removeItem(KEY); apply(); },
    // setIcon / titleChanged keep the native window icon and title in sync.
    setIcon(style) { if (style && style !== icon) { icon = style; syncChrome(); } },
    titleChanged: syncChrome,
    // relogin asks the host window for a fresh login link (the daemon
    // restarted and the session is gone). Returns false outside the window.
    relogin() {
      if (typeof window.meowRelogin !== "function") return false;
      // Guard against a loop if the daemon keeps rejecting us.
      const n = Number(sessionStorage.getItem("meowflix-relogin") || 0);
      const last = Number(sessionStorage.getItem("meowflix-relogin-at") || 0);
      if (Date.now() - last < 30000 && n >= 2) return false;
      sessionStorage.setItem("meowflix-relogin", String(Date.now() - last < 30000 ? n + 1 : 1));
      sessionStorage.setItem("meowflix-relogin-at", String(Date.now()));
      window.meowRelogin(location.hash || "#/home");
      return true;
    },
    current: effective,
  };
  // Auto-hiding scrollbars: show while scrolling the page (or a text box),
  // hide again shortly after the last scroll event.
  let hideTimer;
  function showScrollbars() {
    document.documentElement.classList.add("scrolling");
    clearTimeout(hideTimer);
    hideTimer = setTimeout(() => document.documentElement.classList.remove("scrolling"), 800);
  }
  document.addEventListener("scroll", (e) => {
    const el = e.target;
    if (el === document || el === document.documentElement || el === document.body ||
        (el && el.tagName === "TEXTAREA")) showScrollbars();
  }, { capture: true, passive: true });

  media.addEventListener("change", apply);
  apply();
  document.addEventListener("DOMContentLoaded", () => {
    syncChrome();
    // The "open from the program" page: in our own window, just log in again.
    if (document.body.dataset.locked !== undefined) window.meowTheme.relogin();
  });
})();
