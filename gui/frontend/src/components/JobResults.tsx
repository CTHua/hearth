import { useEffect, useRef, useState } from "react";
import ForceDialog from "./ForceDialog";
import SyncResultDialog from "./SyncResultDialog";
import { JOB_INTERRUPTED, JOB_SYNC_ALL, JOB_SYNC_HOME, JOB_SYNC_PROJECT, startSyncJob } from "../lib/api";
import type { ForceTarget, JobResult, Problem, SyncResult } from "../lib/api";
import { useJobTracker } from "../lib/job-context";

// Only these can run again with force; Clone and Fix remote report no targets.
const FORCEABLE = new Set([JOB_SYNC_HOME, JOB_SYNC_PROJECT, JOB_SYNC_ALL]);

interface Shown {
  kind: string;
  path: string;
  sync: SyncResult;
  /**
   * Opened by itself right after the job finished. Only then are its force
   * targets current; a result shown again later offers Sync again instead.
   */
  fresh: boolean;
  /**
   * Started from the Force dialog; known only for a result that opened by
   * itself. Whether the forced pass ran is sync.forced.
   */
  forceRequested: boolean;
}

interface Forcing {
  kind: string;
  path: string;
  targets: ForceTarget[];
}

function shown(result: JobResult, fresh: boolean, forceRequested = false): Shown | null {
  if (result.sync === null) return null;
  return { kind: result.kind, path: result.path, sync: result.sync, fresh, forceRequested };
}

/**
 * The result dialog of each finished sync, Clone or Fix remote, and the Force
 * re-run. It lives at the app level, so a job started in one folder still
 * reports after the user moved to another one. A cancelled job opens nothing
 * by itself; the panel's View result shows it, and any result again.
 */
export default function JobResults() {
  const tracker = useJobTracker();
  const [open, setOpen] = useState<Shown | null>(null);
  const [forcing, setForcing] = useState<Forcing | null>(null);
  const [problem, setProblem] = useState<Problem | null>(null);
  // The last job whose dialog opened by itself; a job never opens twice.
  const opened = useRef(0);

  const show = (next: Shown | null) => {
    setForcing(null);
    setProblem(null);
    setOpen(next);
  };

  useEffect(() => {
    const offDone = tracker.onDone((result, quiet, forceRequested) => {
      if (quiet || result.status === JOB_INTERRUPTED || result.jobId <= opened.current) return;
      const next = shown(result, true, forceRequested);
      if (next === null) return;
      opened.current = result.jobId;
      show(next);
    });
    const offShow = tracker.onShowResult((result) => show(shown(result, false)));
    return () => {
      offDone();
      offShow();
    };
  }, [tracker]);

  if (forcing !== null) {
    return (
      <ForceDialog kind={forcing.kind} path={forcing.path} targets={forcing.targets} onClose={() => setForcing(null)} />
    );
  }
  if (open === null) return null;

  // A blocked result may list targets, but Force could replace checkouts
  // missing from them; it offers neither Force nor Sync again.
  const forceable = FORCEABLE.has(open.kind) && !open.sync.forceBlocked;
  const targets = forceable ? open.sync.forceTargets ?? [] : [];
  const force = () => {
    setOpen(null);
    setForcing({ kind: open.kind, path: open.path, targets });
  };
  // Its fresh result opens by itself and offers Force with the current targets.
  const syncAgain = async () => {
    setProblem(null);
    const outcome = await tracker.start(() => startSyncJob(open.kind, open.path, []), {
      kind: open.kind,
      path: open.path,
    });
    // The fresh result may already have replaced this one (job:done held until
    // the reply is released inside start); close only the result that asked.
    if (outcome.ok) setOpen((current) => (current === open ? null : current));
    else setProblem(outcome.error);
  };

  return (
    <SyncResultDialog
      result={open.sync}
      kind={open.kind}
      path={open.path}
      forceRequested={open.forceRequested}
      onForce={targets.length > 0 && open.fresh ? force : undefined}
      onSyncAgain={targets.length > 0 && !open.fresh ? () => void syncAgain() : undefined}
      problem={problem}
      onClose={() => setOpen(null)}
    />
  );
}
