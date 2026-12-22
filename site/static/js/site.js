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

  const shots = [...document.querySelectorAll(".shot")].map((shot) => {
    const source = shot.querySelector("source");
    return { shot, source, img: shot.querySelector("img"), followMedia: source.media };
  });

  // Mark a picture once the image for the current theme has loaded, so the
  // CSS that hides a mismatched picture lets it show.
  function markShot({ shot, img }) {
    const theme = root.dataset.theme;
    if (theme && img.complete && img.naturalWidth && img.currentSrc.includes(`-${theme}-`)) {
      shot.dataset.shown = theme;
    }
  }

  // A stored theme pins each <source> so the picture matches it, not the system.
  function syncShots() {
    const theme = root.dataset.theme;
    for (const entry of shots) {
      delete entry.shot.dataset.shown;
      entry.source.media = theme ? (theme === "dark" ? "all" : "not all") : entry.followMedia;
      markShot(entry);
    }
  }

  function apply(theme) {
    if (theme === "light" || theme === "dark") root.dataset.theme = theme;
    else delete root.dataset.theme;
    syncShots();
  }

  for (const entry of shots) entry.img.addEventListener("load", () => markShot(entry));
  syncShots();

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

// Hero carousel: scroll snap moves the slides. This adds the tabs, rotation and
// status text; every word comes from the markup.
(() => {
  const carousel = document.querySelector("[data-carousel]");
  const track = carousel.querySelector(".slides");
  const slides = [...track.children];
  const tabs = [...carousel.querySelectorAll(".slide-tab")];
  const rotate = carousel.querySelector(".rotate");
  const status = carousel.querySelector("[role=status]");
  const inView = new Set();

  let current = 0; // shown by the tabs
  let settled = 0; // where the last scroll stopped
  let target = null; // where a scripted scroll is heading
  let byUser = false; // the visitor started the scroll
  let playing = false;
  let chosen = false; // after the button is used, hover and focus no longer stop it
  let width = track.clientWidth;
  let timer, settling, touch;

  // clientWidth is rounded; snapping absorbs the rest.
  const left = (i) => i * track.clientWidth;
  const nearest = () => Math.round(track.scrollLeft / track.clientWidth);

  function mark(i) {
    if (i === current) return;
    tabs[current].removeAttribute("aria-current");
    tabs[i].setAttribute("aria-current", "true");
    current = i;
  }

  // Every call starts a full interval.
  function schedule() {
    clearTimeout(timer);
    if (!playing || !inView.size || document.hidden) return;
    timer = setTimeout(() => {
      byUser = false;
      go((current + 1) % slides.length);
      schedule();
    }, 6000);
  }

  function setPlaying(on) {
    playing = on;
    rotate.toggleAttribute("data-on", on);
    rotate.setAttribute("aria-label", rotate.dataset[on ? "pause" : "play"]);
    schedule();
  }

  function go(i) {
    target = i;
    mark(i);
    track.scrollTo(left(i), 0);
    // No scroll event follows when the track is already there.
    if (Math.abs(track.scrollLeft - left(i)) < 2) settle();
  }

  function settle() {
    target = null;
    mark(nearest());
    if (byUser && current !== settled) status.textContent = slides[current].dataset.name;
    settled = current;
  }

  function takeOver() {
    target = null;
    byUser = true;
    setPlaying(false);
  }

  track.addEventListener("scroll", () => {
    // After a resize the browser may glide back to the current slide.
    if (width !== track.clientWidth) {
      width = track.clientWidth;
      target = current;
    }
    // Any other unscripted scroll is the visitor's.
    if (target === null && Math.abs(track.scrollLeft - left(current)) > 2) {
      takeOver();
      mark(nearest());
    }
    // Safari before 26.2 has no scrollend.
    if (!("onscrollend" in window)) {
      clearTimeout(settling);
      settling = setTimeout(settle, 150);
    }
  });
  track.addEventListener("scrollend", settle);

  // Catches a swipe during a scripted scroll, which the handler above cannot.
  const passive = { passive: true };
  const sideways = (x, y) => Math.abs(x) > Math.abs(y) && takeOver();
  track.addEventListener("wheel", (event) => sideways(event.deltaX, event.deltaY), passive);
  track.addEventListener("touchstart", (event) => { touch = event.touches[0]; }, passive);
  track.addEventListener("touchmove", (event) => {
    const { clientX, clientY } = event.touches[0];
    sideways(clientX - touch.clientX, clientY - touch.clientY);
  }, passive);

  tabs.forEach((tab, i) => tab.addEventListener("click", () => {
    takeOver();
    go(i);
  }));
  rotate.addEventListener("click", () => {
    chosen = true;
    setPlaying(!playing);
  });

  // Ignore taps: stopping first would turn a tap on the pause button into play.
  const yieldTo = (event) => {
    if (!chosen && (event.pointerType === "mouse" || event.target.matches(":focus-visible"))) setPlaying(false);
  };
  carousel.addEventListener("pointerenter", yieldTo);
  carousel.addEventListener("focusin", yieldTo);

  const observer = new IntersectionObserver((entries) => {
    for (const entry of entries) inView[entry.intersectionRatio >= 0.5 ? "add" : "delete"](entry.target);
    schedule();
  }, { threshold: 0.5 });
  for (const slide of slides) observer.observe(slide.querySelector(".shot"));
  document.addEventListener("visibilitychange", schedule);

  carousel.querySelector(".slide-bar").hidden = false;
  setPlaying(!matchMedia("(prefers-reduced-motion: reduce)").matches);
})();
