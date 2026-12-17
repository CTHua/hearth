// Which skill groups are expanded, per folder. Kept in memory only, so it
// survives switching tabs and folders and is gone after a reload. Entries are
// never dropped: one short string per group ever opened in this session.

import { useSyncExternalStore } from "react";

const opened = new Set<string>();
const listeners = new Set<() => void>();
// Bumped on every change, so useSyncExternalStore sees a new snapshot.
let version = 0;

function key(root: string, group: string): string {
  return JSON.stringify([root, group]);
}

function subscribe(listener: () => void): () => void {
  listeners.add(listener);
  return () => {
    listeners.delete(listener);
  };
}

function snapshot(): number {
  return version;
}

export function isGroupOpen(root: string, group: string): boolean {
  return opened.has(key(root, group));
}

export function setGroupOpen(root: string, group: string, open: boolean): void {
  if (open === isGroupOpen(root, group)) return;
  if (open) {
    opened.add(key(root, group));
  } else {
    opened.delete(key(root, group));
  }
  version++;
  for (const listener of listeners) listener();
}

/** The open state of one folder's groups. */
export interface GroupOpen {
  isOpen: (group: string) => boolean;
  setOpen: (group: string, open: boolean) => void;
}

/** Re-renders the caller when any group opens or closes. */
export function useGroupOpen(root: string): GroupOpen {
  useSyncExternalStore(subscribe, snapshot);
  return {
    isOpen: (group) => isGroupOpen(root, group),
    setOpen: (group, open) => setGroupOpen(root, group, open),
  };
}
