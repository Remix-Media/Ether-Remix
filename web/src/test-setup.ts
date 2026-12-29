import { REMIX_UPDATES } from "./pse/RemixUpdates";
import "@testing-library/jest-dom/vitest";
import { cleanup, configure, getConfig } from "@testing-library/react";
import { afterEach, beforeEach, beforeAll, vi } from "vitest";
import { preloadLazyComponents } from "./lib/lazy";

// Page tests render whole screens against the mock backend. On a loaded
// machine (parallel builds, CI runners) that can take longer than Testing
// Library's 1 s default, so findBy/waitFor wait up to 5 s. Real failures
// still fail; slow-but-correct renders no longer flake.
configure({ asyncUtilTimeout: 5000 });

// A failed getBy builds its error from a print of the whole document. Inside
// findBy/waitFor that ran on every retry (each DOM change and every 50 ms),
// and on a large page the printing took most of the CPU the page under test
// needed, so on a busy machine a wait could starve the render it waited for.
// While a retry runs (Testing Library flags it as the time to skip expensive
// diagnostics) the error carries only its message; a wait that times out
// still prints the document once, and a plain getBy failure prints it as before.
const printDocumentError = getConfig().getElementError;
configure({
  getElementError(message, container) {
    if (
      !(getConfig() as { _disableExpensiveErrorDiagnostics?: boolean })
        ._disableExpensiveErrorDiagnostics
    )
      return printDocumentError(message, container);
    const error = new Error(message ?? "");
    error.name = "TestingLibraryElementError";
    return error;
  },
});

// Load every code-split module (routes, drawers, editor panes) the test file
// pulled in, after the file is collected and before its first test. A timeout
// of 0 means none: on a cold transform cache this can take tens of seconds,
// and no test's findBy or timeout budget may depend on that. Lazy components
// then render from loaded modules.
beforeAll(preloadLazyComponents, 0);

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
  // Keep the event API when responsive tests spread a MediaQueryList.
  return {
    media: media.media,
    get matches() {
      return media.matches;
    },
    onchange: null,
    addEventListener: media.addEventListener.bind(media),
    removeEventListener: media.removeEventListener.bind(media),
    addListener: media.addListener.bind(media),
    removeListener: media.removeListener.bind(media),
    dispatchEvent: media.dispatchEvent.bind(media),
  };
};

// jsdom does not expose browser blob URLs for images.
{
  let blobID = 0;
  URL.createObjectURL = () => "blob:fixture-" + ++blobID;
  URL.revokeObjectURL = () => {};
}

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
