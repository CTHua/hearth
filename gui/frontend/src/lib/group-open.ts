// Which skill and repo groups are expanded, per folder. Kept in memory only, so it
// survives switching tabs and folders and is gone after a reload. Entries are
// never dropped: one short string per group ever opened in this session.

import { useSyncExternalStore } from "react";
import { activeSession } from "./host-session";

const opened = new Set<string>();
const listeners = new Set<() => void>();
// Bumped on every change, so useSyncExternalStore sees a new snapshot.
let version = 0;

/** Which list a group is in, so a repo group and a skill group of the same name open apart. */
export type GroupList = "skills" | "repos";

function key(root: string, list: GroupList, group: string): string {
  return JSON.stringify([activeSession().target, root, list, group]);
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

export function isGroupOpen(root: string, list: GroupList, group: string): boolean {
  return opened.has(key(root, list, group));
}

export function setGroupOpen(root: string, list: GroupList, group: string, open: boolean): void {
  if (open === isGroupOpen(root, list, group)) return;
  if (open) {
    opened.add(key(root, list, group));
  } else {
    opened.delete(key(root, list, group));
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
export function useGroupOpen(root: string, list: GroupList = "skills"): GroupOpen {
  useSyncExternalStore(subscribe, snapshot);
  return {
    isOpen: (group) => isGroupOpen(root, list, group),
    setOpen: (group, open) => setGroupOpen(root, list, group, open),
  };
}
