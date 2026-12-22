import { REMIX_UPDATES } from "./pse/RemixUpdates";
import "@testing-library/jest-dom/vitest";
import { cleanup, configure } from "@testing-library/react";
import { afterEach, beforeEach, vi } from "vitest";
import { resetSettingsView, setShowAll } from "./lib/settings-view";

// Page tests render lazy routes against the mock backend. On a loaded
// machine (parallel builds, CI runners) that can take longer than Testing
// Library's 1 s default, so findBy/waitFor wait up to 5 s. Real failures
// still fail; slow-but-correct renders no longer flake.
configure({ asyncUtilTimeout: 5000 });

// Node 25+ defines its own (file-backed, here unconfigured) Web Storage
// globals, which stop vitest from installing jsdom's. Use jsdom's.
const dom = (globalThis as { jsdom?: { window: Window } }).jsdom;
if (dom) {
  for (const key of ["localStorage", "sessionStorage"] as const) {
    Object.defineProperty(globalThis, key, {
      configurable: true,
      writable: true,
      value: dom.window[key],
    });
  }
}

// jsdom 31.3 uses a fixed 1024px screen even when innerWidth is overridden.
// Start with the wide desktop layout. Responsive tests can override innerWidth.
Object.defineProperty(window, "innerWidth", { configurable: true, writable: true, value: 1440 });
const nativeMatchMedia = window.matchMedia.bind(window);
window.matchMedia = (query: string) => {
  const media = nativeMatchMedia(query);
  const width = /^\((min|max)-width:\s*(\d+)px\)$/.exec(query);
  if (width) {
    const limit = Number(width[2]);
    Object.defineProperty(media, "matches", {
      get: () => (width[1] === "min" ? window.innerWidth >= limit : window.innerWidth <= limit),
    });
  }
  return media;
};

class NoopObserver {
  observe() {}
  unobserve() {}
  disconnect() {}
  takeRecords() {
    return [];
  }
}
if (!("ResizeObserver" in window))
  Object.defineProperty(window, "ResizeObserver", {
    configurable: true,
    writable: true,
    value: NoopObserver,
  });
if (!("IntersectionObserver" in window))
  Object.defineProperty(window, "IntersectionObserver", {
    configurable: true,
    writable: true,
    value: NoopObserver,
  });
if (!Element.prototype.scrollIntoView) Element.prototype.scrollIntoView = () => {};
if (!Element.prototype.scrollBy) Element.prototype.scrollBy = () => {};
if (!window.scrollTo) window.scrollTo = () => {};

// Page tests drive rows of every tier, so they start with "show every setting" on.
// src/test/setting-tiers.test.tsx turns it off to test the essentials view.
beforeEach(() => {
  resetSettingsView();
  setShowAll(true);
});

afterEach(() => {
  cleanup();
  vi.useRealTimers();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
  localStorage.clear();
});

// Les tests de pages démarrent après lecture des nouveautés. Le popup possède ses propres tests.
beforeEach(() => {
  localStorage.setItem("ether-remix.updates.seen", REMIX_UPDATES[0].id);
});
