import type { JobLine, JobResult, JobStarted, JobState, Outcome } from "./api";
import type { Session } from "./host-session";

// The backend keeps the last 5000 lines of a job (gui/backend/jobs.go); the
// panel keeps the same number.
export const MAX_LINES = 5000;

/** What the output panel and the write controls see of the current or last job. */
export interface JobView {
  /** 0 before the first job of this backend. */
  jobId: number;
  kind: string;
  path: string;
  /** What within path the job acts on, such as the repo of Fix remote; "" when not known here. */
  target: string;
  running: boolean;
  cancelling: boolean;
  /** Ordered by seq. */
  lines: JobLine[];
  /** Earlier lines were dropped; lines[0].seq - 1 of them. */
  truncated: boolean;
  result: JobResult | null;
  /**
   * result finished while this page watched it, and no job has started and
   * no write has gone through since: its force targets still describe what
   * a forced run would replace. Never true for a result only a backfill
   * showed finished (a reload). The backend checks the confirmed list again
   * before forcing (planChanged), so this only decides what to offer.
   */
  fresh: boolean;
}

const IDLE: JobView = {
  jobId: 0,
  kind: "",
  path: "",
  target: "",
  running: false,
  cancelling: false,
  lines: [],
  truncated: false,
  result: null,
  fresh: false,
};

export interface StartInfo {
  kind: string;
  path: string;
  /**
   * What within path it acts on, such as a repo name. Only this page knows
   * it: after a reload the backfill leaves it "".
   */
  target?: string;
  /** A job whose result needs no dialog of its own, such as a sync before closing. */
  quiet?: boolean;
  /**
   * A sync started from the Force dialog. Whether its forced pass ran is
   * sync.forced; this says only that Force was asked for, which a result
   * with forceBlocked and no forced pass cannot tell apart from a plain sync.
   */
  forceRequested?: boolean;
}

type Listener = () => void;
/** quiet and forceRequested are what the start call of this page said; false for other jobs. */
type DoneListener = (result: JobResult, quiet: boolean, forceRequested: boolean) => void;
/** What the output panel asks of a finished job's dialog. */
export type ResultRequest = "show" | "force";
type ResultListener = (result: JobResult, request: ResultRequest) => void;

/**
 * The one place that follows jobs. Live job:line and job:done events and the
 * JobState backfill all go through it; components read it through
 * useSyncExternalStore (see job-context.ts).
 *
 * A line is identified by its seq within a job: a seq seen before replaces
 * that line (git's \r progress). Live lines and the backfill are merged by
 * seq; for the same seq the live line wins (the backfill may be older), and
 * only then are the last MAX_LINES kept.
 */
export class JobTracker {
  constructor(private readonly previous?: JobView) {}

  private view: JobView = IDLE;
  // The kept lines are buf[head..], in seq order. A line past MAX_LINES
  // drops the oldest by moving head; buf is compacted once head reaches
  // MAX_LINES, so an in-order line costs O(1) amortized.
  private buf: JobLine[] = [];
  private head = 0;
  // seq -> position in buf plus base; compacting adds to base, so the stored
  // positions stay valid.
  private index = new Map<number, number>();
  private base = 0;
  // view.lines is copied from buf only when read: once per render, not per line.
  private stale = false;
  // Start calls on their way: writes are already refused by the backend.
  private starting = 0;
  // job:done events that arrived while a start call was on its way: the
  // reply may still mark that job quiet, so they wait for it.
  private held: JobResult[] = [];
  private readonly quiet = new Set<number>();
  private readonly forceRequested = new Set<number>();
  // Done listeners run once per job id, whatever job the panel shows; that
  // is separate from view.result, which only follows the newest job.
  // pending: jobs this page saw unfinished (started here, or lines or a
  // running backfill came in) and not yet notified. notified: jobs whose
  // listeners ran. Both grow by one small number per job of the session.
  private readonly pending = new Set<number>();
  private readonly notified = new Set<number>();
  private readonly listeners = new Set<Listener>();
  private readonly doneListeners = new Set<DoneListener>();
  private readonly resultListeners = new Set<ResultListener>();
  private readonly waiters = new Map<number, ((result: JobResult) => void)[]>();
  private frame = 0;

  subscribe = (listener: Listener): (() => void) => {
    this.listeners.add(listener);
    return () => this.listeners.delete(listener);
  };

  getView = (): JobView => {
    if (this.stale) {
      this.stale = false;
      this.view = { ...this.view, lines: this.buf.slice(this.head) };
    }
    if (this.view.jobId === 0 && this.previous) return this.previous;
    return this.view;
  };

  /** A job runs or is being started; every write control is disabled. */
  isBusy = (): boolean => this.view.running || this.starting > 0;

  /**
   * Called exactly once per job id, whichever job the panel shows: on its
   * first live job:done, or on a backfill with its result when this page saw
   * it unfinished. Never for a job that only a backfill showed finished:
   * it ended before this page subscribed (a reload), so its dialog may
   * already have been seen; the panel's View result still shows it.
   */
  onDone(listener: DoneListener): () => void {
    this.doneListeners.add(listener);
    return () => this.doneListeners.delete(listener);
  }

  /** Called when the user asks to see a finished job's result again, or to force it. */
  onShowResult(listener: ResultListener): () => void {
    this.resultListeners.add(listener);
    return () => this.resultListeners.delete(listener);
  }

  showResult(result: JobResult, request: ResultRequest = "show"): void {
    for (const listener of this.resultListeners) listener(result, request);
  }

  /** Whether result is the newest job's and still fresh (see JobView.fresh). */
  isFresh(result: JobResult): boolean {
    const view = this.view;
    return view.fresh && view.result !== null && view.result.jobId === result.jobId;
  }

  /** A write went through: the shown result's force targets may be out of date. */
  expireFresh = (): void => {
    if (!this.view.fresh) return;
    this.view = { ...this.view, fresh: false };
    this.notify();
  };

  /** Starts a job through call; the outcome is the backend's reply. */
  async start(call: () => Promise<Outcome<JobStarted>>, info: StartInfo): Promise<Outcome<JobStarted>> {
    this.starting++;
    this.notify();
    const outcome = await call();
    this.starting--;
    // A call that started nothing (refused, or a prune whose plan changed)
    // leaves the shown result fresh; a new job's first line also resets it.
    if (outcome.ok && outcome.data.jobId > 0) {
      const id = outcome.data.jobId;
      if (this.view.fresh) this.view = { ...this.view, fresh: false };
      if (info.quiet === true) this.quiet.add(id);
      if (info.forceRequested === true) this.forceRequested.add(id);
      this.seenUnfinished(id);
      // Lines of this job may already have arrived and opened it.
      if (id > this.view.jobId) this.reset(id, true);
      if (id === this.view.jobId) {
        this.view = { ...this.view, kind: info.kind, path: info.path, target: info.target ?? "" };
      }
    }
    this.notify();
    if (this.starting === 0) this.releaseHeld();
    // A backfill during the call may already have brought this job's result,
    // before the id was known here; notify it now, through the same per-id
    // path (done() holds it while another start call is on its way).
    const known = this.view.result;
    if (outcome.ok && known !== null && known.jobId === outcome.data.jobId && !this.notified.has(known.jobId)) {
      this.done(known);
    }
    return outcome;
  }

  /** Resolves with the job's result, at once when it has already finished. */
  waitFor(id: number): Promise<JobResult> {
    const result = this.view.result;
    if (result !== null && result.jobId === id) return Promise.resolve(result);
    return new Promise((resolve) => {
      this.waiters.set(id, [...(this.waiters.get(id) ?? []), resolve]);
    });
  }

  /** cancelling: a cancel request is on its way (true) or never reached the backend (false). */
  markCancelling(id: number, cancelling = true): void {
    if (id !== this.view.jobId || !this.view.running) return;
    this.view = { ...this.view, cancelling };
    this.notify();
  }

  line = (line: JobLine): void => {
    if (line.jobId < this.view.jobId) return;
    this.seenUnfinished(line.jobId);
    if (line.jobId > this.view.jobId) this.reset(line.jobId, true);
    this.upsert([line], false);
    this.scheduleNotify();
  };

  done = (result: JobResult): void => {
    if (this.starting > 0) {
      this.held.push(result);
      return;
    }
    this.complete(result);
  };

  /** Merges JobState, read after subscribing, so no line falls between the two. */
  backfill = (state: JobState): void => {
    if (state.jobId === 0) return;
    if (state.running) this.seenUnfinished(state.jobId);
    // A job seen unfinished here ended: its dialog cannot have been seen, so
    // it notifies now even if its live job:done is late or lost. done() also
    // waits for a start call on its way, which may still mark it quiet or a force request.
    if (state.result !== null && this.pending.has(state.jobId)) this.done(state.result);
    if (state.jobId < this.view.jobId) return;
    if (state.jobId > this.view.jobId) {
      this.reset(state.jobId, state.running);
    }
    this.view = {
      ...this.view,
      kind: state.kind,
      path: state.path,
      truncated: this.view.truncated || state.truncated,
    };
    this.upsert(state.lines ?? [], true);
    // A job:done already received is newer than this state.
    if (this.view.result === null) {
      this.view = { ...this.view, running: state.running, cancelling: state.cancelling };
      if (state.result !== null) this.finish(state.result);
    }
    this.notify();
    const result = this.view.result;
    if (result !== null) this.settle(result);
  };

  private releaseHeld(): void {
    const held = this.held;
    this.held = [];
    for (const result of held) this.complete(result);
  }

  private seenUnfinished(id: number): void {
    if (!this.notified.has(id)) this.pending.add(id);
  }

  private complete(result: JobResult): void {
    const id = result.jobId;
    // The panel follows only the newest job; an older job's result does not
    // replace it, but still notifies and settles its waiters.
    if (id >= this.view.jobId) {
      if (id > this.view.jobId) this.reset(id, false);
      this.finish(result);
      // Only the first job:done of a job this page saw unfinished; a result
      // known only from a backfill after a reload is never fresh.
      if (!this.notified.has(id) && this.pending.has(id)) this.view = { ...this.view, fresh: true };
      this.notify();
    }
    // A result already known from the backfill still notifies here; only a
    // second job:done of the same job does not.
    if (!this.notified.has(id)) {
      this.notified.add(id);
      this.pending.delete(id);
      const quiet = this.quiet.delete(id);
      const forceRequested = this.forceRequested.delete(id);
      for (const listener of this.doneListeners) listener(result, quiet, forceRequested);
    }
    this.settle(result);
  }

  // A start whose job:done was missed is still settled by the backfill.
  private settle(result: JobResult): void {
    const waiting = this.waiters.get(result.jobId) ?? [];
    this.waiters.delete(result.jobId);
    for (const resolve of waiting) resolve(result);
  }

  private reset(id: number, running: boolean): void {
    this.view = { ...IDLE, jobId: id, running };
    this.buf = [];
    this.head = 0;
    this.base = 0;
    this.index = new Map();
    this.stale = false;
  }

  private finish(result: JobResult): void {
    this.view = { ...this.view, kind: result.kind, path: result.path, running: false, cancelling: false, result };
  }

  // keepPresent: lines already held win (the backfill may be older than them).
  private upsert(incoming: JobLine[], keepPresent: boolean): void {
    if (incoming.length === 0) return;
    // The live case: one line that replaces a kept one or comes next.
    if (incoming.length === 1 && !keepPresent) {
      const line = incoming[0];
      const at = this.index.get(line.seq);
      if (at !== undefined) {
        this.buf[at - this.base] = line;
        this.stale = true;
        return;
      }
      const last = this.buf.length > this.head ? this.buf[this.buf.length - 1].seq : 0;
      if (line.seq > last) {
        this.append(line);
        return;
      }
    }
    // The backfill, or a line out of order: merge by seq and sort.
    const merged = new Map<number, JobLine>(this.buf.slice(this.head).map((line) => [line.seq, line]));
    for (const line of incoming) {
      if (keepPresent && merged.has(line.seq)) continue;
      merged.set(line.seq, line);
    }
    this.keepLast([...merged.values()].sort((a, b) => a.seq - b.seq));
  }

  private append(line: JobLine): void {
    this.buf.push(line);
    this.index.set(line.seq, this.base + this.buf.length - 1);
    this.stale = true;
    if (this.buf.length - this.head <= MAX_LINES) return;
    this.index.delete(this.buf[this.head].seq);
    this.head++;
    if (!this.view.truncated) this.view = { ...this.view, truncated: true };
    if (this.head < MAX_LINES) return;
    this.buf = this.buf.slice(this.head);
    this.base += this.head;
    this.head = 0;
  }

  // lines is ordered by seq.
  private keepLast(lines: JobLine[]): void {
    const dropped = Math.max(0, lines.length - MAX_LINES);
    this.buf = dropped > 0 ? lines.slice(dropped) : lines;
    this.head = 0;
    this.base = 0;
    this.index = new Map(this.buf.map((line, i) => [line.seq, i]));
    this.stale = true;
    if (dropped > 0 && !this.view.truncated) this.view = { ...this.view, truncated: true };
  }

  // Lines can arrive hundreds a second; one render per frame is enough.
  private scheduleNotify(): void {
    if (this.frame !== 0) return;
    this.frame = requestAnimationFrame(() => {
      this.frame = 0;
      this.notify();
    });
  }

  private notify(): void {
    if (this.frame !== 0) {
      cancelAnimationFrame(this.frame);
      this.frame = 0;
    }
    for (const listener of this.listeners) listener();
  }
}

// Keep one panel per target. A new server starts numbering jobs at 1, so
// carry over only the finished display, never ids, waiters or force offers.
const panels = new Map<string, { sequence: number; tracker: JobTracker }>();

export function trackerFor({ target, sequence }: Session): JobTracker {
  const existing = panels.get(target);
  if (existing?.sequence === sequence) return existing.tracker;
  const last = existing?.tracker.getView();
  const previous = last?.result ? { ...last, fresh: false } : undefined;
  const tracker = new JobTracker(previous);
  panels.set(target, { sequence, tracker });
  return tracker;
}
