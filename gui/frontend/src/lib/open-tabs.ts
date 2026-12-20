// The title bar's tabs: This machine, then each opened folder by the root the
// backend returned, so a subdirectory of an open repo does not add a tab.
// Kept in localStorage so a restart opens the same tabs. A pure module apart
// from the Storage passed in; tested by compiling it alone and asserting in node.

import { activeSession } from "./host-session";

/** The tab of This machine; folder tabs are keyed by their absolute root. */
export const MACHINE_TAB = "machine";

export interface OpenTabs {
  /** Folder roots, in tab order; This machine always comes first and is not listed. */
  roots: readonly string[];
  /** MACHINE_TAB or one of roots. */
  active: string;
}

export const INITIAL_TABS: OpenTabs = { roots: [], active: MACHINE_TAB };

function storageKey(target: string): string {
  return target === "" ? "open-tabs" : `open-tabs:${target}`;
}

// Roots come from git; only a trailing slash can differ between two reads.
// The GUI runs on macOS only, where a backslash is part of a file name.
export function sameRoot(a: string, b: string): boolean {
  return a.replace(/\/+$/, "") === b.replace(/\/+$/, "");
}

function indexOf(roots: readonly string[], root: string): number {
  return roots.findIndex((item) => sameRoot(item, root));
}

/** Adds root at the end unless it is open, and makes it active. */
export function openTab(tabs: OpenTabs, root: string): OpenTabs {
  const at = indexOf(tabs.roots, root);
  if (at >= 0) return { roots: tabs.roots, active: tabs.roots[at] };
  return { roots: [...tabs.roots, root], active: root };
}

/** Makes key active; a key that is not open leaves tabs as they are. */
export function activateTab(tabs: OpenTabs, key: string): OpenTabs {
  if (key === MACHINE_TAB) return { roots: tabs.roots, active: MACHINE_TAB };
  const at = indexOf(tabs.roots, key);
  return at < 0 ? tabs : { roots: tabs.roots, active: tabs.roots[at] };
}

/**
 * Closes a folder tab; This machine cannot be closed. Closing the active tab
 * moves to the tab on its right, else the one on its left, else This machine.
 */
export function closeTab(tabs: OpenTabs, root: string): OpenTabs {
  const at = indexOf(tabs.roots, root);
  if (at < 0) return tabs;
  const roots = tabs.roots.filter((_, i) => i !== at);
  if (!sameRoot(tabs.active, root)) return { roots, active: tabs.active };
  const next = roots[at] ?? roots[at - 1] ?? MACHINE_TAB;
  return { roots, active: next };
}

/** Replaces a tab's root, such as after a read found the folder at another root. */
export function renameTab(tabs: OpenTabs, from: string, to: string): OpenTabs {
  const at = indexOf(tabs.roots, from);
  if (at < 0) return openTab(tabs, to);
  if (indexOf(tabs.roots, to) >= 0) return activateTab(closeTab(tabs, from), to);
  const roots = tabs.roots.map((item, i) => (i === at ? to : item));
  return { roots, active: sameRoot(tabs.active, from) ? to : tabs.active };
}

/** The tab ⌘1–9 picks: 1 is This machine. null when there is none. */
export function tabAt(tabs: OpenTabs, position: number): string | null {
  if (position === 1) return MACHINE_TAB;
  return tabs.roots[position - 2] ?? null;
}

/** Reads the saved tabs; anything missing or malformed gives only This machine. */
export function loadTabs(storage: () => Pick<Storage, "getItem">, target = activeSession().target): OpenTabs {
  let raw: string | null;
  try {
    // Reading window.localStorage itself can throw (SecurityError).
    raw = storage().getItem(storageKey(target));
  } catch {
    // Storage disabled: start with This machine, as on a first run.
    return INITIAL_TABS;
  }
  if (raw === null) return INITIAL_TABS;
  let parsed: unknown;
  try {
    parsed = JSON.parse(raw);
  } catch {
    // A value this version did not write: start over.
    return INITIAL_TABS;
  }
  if (typeof parsed !== "object" || parsed === null) return INITIAL_TABS;
  const { roots, active } = parsed as { roots?: unknown; active?: unknown };
  if (!Array.isArray(roots)) return INITIAL_TABS;
  let tabs: OpenTabs = INITIAL_TABS;
  for (const root of roots) {
    if (typeof root === "string" && root !== "") tabs = openTab(tabs, root);
  }
  return activateTab({ roots: tabs.roots, active: MACHINE_TAB }, typeof active === "string" ? active : MACHINE_TAB);
}

/** Saves tabs; a storage that refuses (full, disabled) only loses them for the next start. */
export function saveTabs(storage: () => Pick<Storage, "setItem">, tabs: OpenTabs, target = activeSession().target): void {
  try {
    storage().setItem(storageKey(target), JSON.stringify({ roots: tabs.roots, active: tabs.active }));
  } catch {
    // Not saved: the next start opens only This machine; nothing else depends on it.
  }
}
