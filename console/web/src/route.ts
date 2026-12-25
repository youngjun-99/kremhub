// Minimal history-API routing: the URL holds the tab, the sub-tab and the
// selected repository, so every view can be bookmarked, shared and reloaded.
import { createElement, useSyncExternalStore, type ComponentProps, type MouseEvent } from "react";

const EVENT = "kremistry:navigate";

function subscribe(onChange: () => void) {
  window.addEventListener("popstate", onChange);
  window.addEventListener(EVENT, onChange);
  return () => {
    window.removeEventListener("popstate", onChange);
    window.removeEventListener(EVENT, onChange);
  };
}

function snapshot() {
  return window.location.pathname;
}

function searchSnapshot() {
  return window.location.search;
}

/** The URL query (?actor=…&outcome=…) as a string; parse it with URLSearchParams. */
export function useSearch(): string {
  return useSyncExternalStore(subscribe, searchSnapshot);
}

/** Path segments of the current URL, decoded: /settings/robots → ["settings", "robots"]. */
export function useSegments(): string[] {
  const path = useSyncExternalStore(subscribe, snapshot);
  return path
    .split("/")
    .filter(Boolean)
    .map((part) => {
      try {
        return decodeURIComponent(part);
      } catch {
        return part;
      }
    });
}

export function navigate(path: string, { replace = false } = {}) {
  if (path === window.location.pathname + window.location.search) return;
  if (replace) window.history.replaceState(null, "", path);
  else window.history.pushState(null, "", path);
  window.dispatchEvent(new Event(EVENT));
}

/** Encode a repository name for the URL while keeping its slashes readable. */
export function repoPath(repository: string): string {
  return repository.split("/").map(encodeURIComponent).join("/");
}

/**
 * onClick for an in-app <a href>: a plain click navigates in place, while
 * modified clicks (new tab, new window) fall through to the browser.
 */
export function linkClick(path: string) {
  return (event: MouseEvent<HTMLAnchorElement>) => {
    if (
      event.defaultPrevented ||
      event.button !== 0 ||
      event.metaKey ||
      event.ctrlKey ||
      event.shiftKey ||
      event.altKey
    )
      return;
    event.preventDefault();
    navigate(path);
  };
}

/**
 * The anchor every Astryx link renders (see LinkProvider in main.tsx): in-app
 * paths navigate in place, everything else is a normal link.
 */
export function AppLink({ href = "", onClick, ...props }: ComponentProps<"a">) {
  const inApp = href.startsWith("/") && !props.target && !props.download;
  return createElement("a", {
    ...props,
    href,
    onClick: (event: MouseEvent<HTMLAnchorElement>) => {
      onClick?.(event);
      if (inApp) linkClick(href)(event);
    },
  });
}
