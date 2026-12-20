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

export function unsyncedFor(target: string): ReadonlyMap<string, string> {
  return marks.get(target) ?? empty;
}

export function setUnsyncedFor(target: string, next: ReadonlyMap<string, string>): void {
  if (next.size === 0) marks.delete(target);
  else marks.set(target, next);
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
