"use strict";
// Applies the color theme before first paint (loaded synchronously in
// <head>), so a dark page never flashes white. "auto" follows the system.
// The configured theme (ui.theme) arrives with the status; the header
// toggle saves an override in localStorage.
(function () {
  const KEY = "meowflix-theme";
  const media = window.matchMedia("(prefers-color-scheme: dark)");
  let configured = "auto";

  function effective() {
    const pref = localStorage.getItem(KEY) || configured;
    if (pref === "light" || pref === "dark") return pref;
    return media.matches ? "dark" : "light";
  }
  function apply() {
    document.documentElement.dataset.theme = effective();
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
    current: effective,
  };
  media.addEventListener("change", apply);
  apply();
})();
