"use strict";

// Theme: no stored value follows the system. The toggle switches to the
// opposite of what is shown and stores that choice, so it holds even after
// the system theme changes.
// The inline script in <head> applies a stored theme before first paint.
(() => {
  const root = document.documentElement;
  const system = matchMedia("(prefers-color-scheme: dark)");
  const systemTheme = () => (system.matches ? "dark" : "light");
  const shown = () => root.dataset.theme || systemTheme();

  const shot = document.querySelector(".shot");
  const source = shot?.querySelector("source");
  const img = shot?.querySelector("img");
  const followMedia = source?.media;

  // Mark the picture once the image for the current theme has loaded, so the
  // CSS that hides a mismatched picture lets it show.
  function markShot() {
    const theme = root.dataset.theme;
    if (theme && img.complete && img.naturalWidth && img.currentSrc.includes(`-${theme}-`)) {
      shot.dataset.shown = theme;
    }
  }

  // A stored theme pins the <source> so the picture matches it, not the system.
  function syncShot() {
    if (!shot) return;
    delete shot.dataset.shown;
    const theme = root.dataset.theme;
    source.media = theme ? (theme === "dark" ? "all" : "not all") : followMedia;
    markShot();
  }

  function apply(theme) {
    if (theme === "light" || theme === "dark") root.dataset.theme = theme;
    else delete root.dataset.theme;
    syncShot();
  }

  img?.addEventListener("load", markShot);
  syncShot();

  for (const button of document.querySelectorAll("[data-theme-toggle]")) {
    button.addEventListener("click", () => {
      const next = shown() === "dark" ? "light" : "dark";
      apply(next);
      try {
        localStorage.setItem("theme", next);
      } catch {
        // Storage is blocked: the theme still applies to this page view.
      }
    });
  }

  // Keep other open tabs in step.
  addEventListener("storage", (event) => {
    if (event.key === "theme") apply(event.newValue);
  });
})();

// Copy buttons: data-copy names the element whose text is copied. Labels come
// from data-* attributes on <body> so each language supplies its own words.
(() => {
  const text = document.body.dataset;
  const timers = new WeakMap();

  function report(button, ok) {
    const status = button.nextElementSibling;
    const original = button.dataset.label || button.textContent;
    button.dataset.label = original;
    clearTimeout(timers.get(button));
    button.textContent = ok ? text.copied : text.copyFailed;
    status.textContent = ok ? text.copiedStatus : text.copyFailedStatus;
    timers.set(button, setTimeout(() => {
      button.textContent = original;
      status.textContent = "";
    }, 1800));
  }

  async function copy(button) {
    const target = document.getElementById(button.dataset.copy);
    const value = target.textContent.replace(/^\$ /gm, "").trim();
    try {
      await navigator.clipboard.writeText(value);
      report(button, true);
    } catch {
      // No clipboard access (insecure page or denied): select the text so
      // the user can copy it by hand.
      const range = document.createRange();
      range.selectNodeContents(target);
      getSelection().removeAllRanges();
      getSelection().addRange(range);
      report(button, false);
    }
  }

  for (const button of document.querySelectorAll("[data-copy]")) {
    button.addEventListener("click", () => copy(button));
  }
})();
