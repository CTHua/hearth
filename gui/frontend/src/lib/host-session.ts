// A reconnect replaces the job namespace. Folder preferences and pending
// syncs belong to the SSH target and survive that change.
export interface Session {
  readonly target: string;
  readonly sequence: number;
}

let current: Session = { target: "", sequence: 0 };
// The backend marks a dropped connection without a new sequence.
let lost = false;
const STATUS_LOST = "disconnected";

export function activeSession(): Session {
  return current;
}

export function isCurrent(session: Session): boolean {
  return current.target === session.target && current.sequence === session.sequence;
}

/**
 * Takes a host state from an event or a reply. Within one connection, a
 * connected state read before the drop (a late switch reply) must not hide it.
 */
export function acceptSession(session: Session & { status?: string }): boolean {
  if (session.sequence < current.sequence) return false;
  if (session.sequence === current.sequence) {
    if (!isCurrent(session)) return false;
    if (lost && session.status !== STATUS_LOST) return false;
  } else {
    current = { target: session.target, sequence: session.sequence };
  }
  lost = session.status === STATUS_LOST;
  return true;
}

let changing = 0;

/** A switch or reconnect started by this window is on its way. */
export function changingHost(): boolean {
  return changing > 0;
}

// Writes are refused meanwhile (lib/api.ts): the backend admits a write to
// whichever host is current when it arrives, and the window would still show
// the old host for a moment after the backend activated the new one.
export async function duringHostChange<T>(call: () => Promise<T>): Promise<T> {
  changing++;
  try {
    return await call();
  } finally {
    changing--;
  }
}

const marks = new Map<string, ReadonlyMap<string, string>>();
const empty = new Map<string, string>();
const restored = new Set<string>();

function marksKey(target: string): string {
  return target === "" ? "unsynced" : `unsynced:${target}`;
}

function readMarks(target: string): [string, string][] {
  try {
    // Reading window.localStorage itself can throw (SecurityError).
    const parsed: unknown = JSON.parse(localStorage.getItem(marksKey(target)) ?? "[]");
    if (!Array.isArray(parsed)) return [];
    return parsed.filter(
      (item): item is [string, string] =>
        Array.isArray(item) && item.length === 2 && item.every((part) => typeof part === "string" && part !== ""),
    );
  } catch {
    // Storage disabled, or a value this version did not write: start without marks.
    return [];
  }
}

function saveMarks(target: string, next: ReadonlyMap<string, string>): void {
  try {
    if (next.size === 0) localStorage.removeItem(marksKey(target));
    else localStorage.setItem(marksKey(target), JSON.stringify([...next]));
  } catch {
    // Not saved: the marks still work until the window reloads.
  }
}

/**
 * Reads the marks an earlier window saved for target, once per target. Only
 * folders keep accepts come back, and the others are forgotten: a mark of a
 * folder without a tab would ask to sync on every close, even after the
 * folder is gone, with nothing on screen to clear it from.
 */
export function restoreUnsynced(target: string, keep: (root: string, mode: string) => boolean): void {
  if (restored.has(target)) return;
  restored.add(target);
  setUnsyncedFor(target, new Map(readMarks(target).filter(([root, mode]) => keep(root, mode))));
}

export function unsyncedFor(target: string): ReadonlyMap<string, string> {
  return marks.get(target) ?? empty;
}

export function setUnsyncedFor(target: string, next: ReadonlyMap<string, string>): void {
  if (next.size === 0) marks.delete(target);
  else marks.set(target, next);
  saveMarks(target, next);
}

export interface FolderWriteTarget {
  root: string;
  mode: string;
}

// Record the original target even if a host change reached the webview
// between the backend releasing its write lock and delivery of the reply.
export const CATEGORY_UNKNOWN = "outcome-unknown";

export function writeStatus(
  session: Session,
  failure: { error: { category: string } | null; saved: boolean },
  folder?: FolderWriteTarget,
): boolean | "unknown" {
  if (failure.error?.category !== CATEGORY_UNKNOWN) return failure.saved;
  if (folder) {
    const next = new Map(unsyncedFor(session.target));
    next.set(folder.root, folder.mode);
    setUnsyncedFor(session.target, next);
  }
  return "unknown";
}

let pending = 0;
const listeners = new Set<() => void>();

export function writing(): boolean {
  return pending > 0;
}

export function onWritingChange(listener: () => void): () => void {
  listeners.add(listener);
  return () => listeners.delete(listener);
}

export async function duringWrite<T>(call: () => Promise<T>): Promise<T> {
  pending++;
  try {
    if (pending === 1) {
      for (const listener of listeners) listener();
    }
    return await call();
  } finally {
    pending--;
    if (pending === 0) {
      for (const listener of listeners) listener();
    }
  }
}
