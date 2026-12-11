import { useEffect, useRef, useState, useSyncExternalStore } from "react";
import ForceDialog from "./ForceDialog";
import SyncResultDialog from "./SyncResultDialog";
import { JOB_INTERRUPTED, SYNC_OK, startSyncJob } from "../lib/api";
import type { ForceTarget, JobResult, Problem, SyncResult } from "../lib/api";
import { usePalette } from "../lib/command-context";
import { forceOffer } from "../lib/force-offer";
import { useJobTracker } from "../lib/job-context";

interface Shown {
  result: JobResult;
  sync: SyncResult;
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

function shown(result: JobResult, forceRequested = false): Shown | null {
  if (result.sync === null) return null;
  return { result, sync: result.sync, forceRequested };
}

/**
 * The result dialog of each finished sync, Clone or Fix remote, and the Force
 * re-run. It lives at the app level, so a job started in one folder still
 * reports after the user moved to another one. Only a partial or failed
 * result opens by itself; a cancelled or fully successful one does not. The
 * panel's View result shows any result again, and its Force… opens the Force
 * dialog while the result is fresh (see JobView.fresh).
 */
export default function JobResults() {
  const tracker = useJobTracker();
  const palette = usePalette();
  const [open, setOpen] = useState<Shown | null>(null);
  const [forcing, setForcing] = useState<Forcing | null>(null);
  const [problem, setProblem] = useState<Problem | null>(null);
  // The last job whose dialog opened by itself; a job never opens twice.
  const opened = useRef(0);
  // Re-renders when the shown result stops being fresh (a job starts, a write goes through).
  const fresh = useSyncExternalStore(tracker.subscribe, () => open !== null && tracker.isFresh(open.result));

  useEffect(() => {
    // A result can open by itself while the command palette is up; it
    // replaces the palette, so two modal dialogs never stack.
    const show = (next: Shown | null) => {
      if (next !== null) palette.close();
      setForcing(null);
      setProblem(null);
      setOpen(next);
    };
    const offDone = tracker.onDone((result, quiet, forceRequested) => {
      if (quiet || result.status === JOB_INTERRUPTED || result.jobId <= opened.current) return;
      if (result.sync === null || result.sync.status === SYNC_OK) return;
      opened.current = result.jobId;
      show(shown(result, forceRequested));
    });
    const offShow = tracker.onShowResult((result, request) => {
      const offer = request === "force" ? forceOffer(result, tracker.isFresh(result)) : null;
      if (offer?.kind === "force") {
        palette.close();
        setOpen(null);
        setProblem(null);
        setForcing({ kind: result.kind, path: result.path, targets: offer.targets });
        return;
      }
      show(shown(result));
    });
    return () => {
      offDone();
      offShow();
    };
  }, [tracker, palette]);

  if (forcing !== null) {
    return (
      <ForceDialog kind={forcing.kind} path={forcing.path} targets={forcing.targets} onClose={() => setForcing(null)} />
    );
  }
  if (open === null) return null;

  const { kind, path } = open.result;
  const offer = forceOffer(open.result, fresh);
  const force = () => {
    if (offer?.kind !== "force") return;
    setOpen(null);
    setForcing({ kind, path, targets: offer.targets });
  };
  // Its fresh result opens by itself and offers Force with the current targets.
  const syncAgain = async () => {
    setProblem(null);
    const outcome = await tracker.start(() => startSyncJob(kind, path, []), { kind, path });
    // The fresh result may already have replaced this one (job:done held until
    // the reply is released inside start); close only the result that asked.
    if (outcome.ok) setOpen((current) => (current === open ? null : current));
    else setProblem(outcome.error);
  };

  return (
    <SyncResultDialog
      result={open.sync}
      kind={kind}
      path={path}
      forceRequested={open.forceRequested}
      onForce={offer?.kind === "force" ? force : undefined}
      onSyncAgain={offer?.kind === "sync-again" ? () => void syncAgain() : undefined}
      problem={problem}
      onClose={() => setOpen(null)}
    />
  );
}
