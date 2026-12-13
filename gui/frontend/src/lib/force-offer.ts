import { JOB_SYNC_ALL, JOB_SYNC_HOME, JOB_SYNC_PROJECT } from "./api";
import type { ForceTarget, JobResult } from "./api";

// Only these can run again with force; Clone and Fix remote report no targets.
const FORCEABLE = new Set([JOB_SYNC_HOME, JOB_SYNC_PROJECT, JOB_SYNC_ALL]);

/**
 * What a finished job's result offers: Force with its targets while the
 * result is fresh (see JobView.fresh), Sync again once it is not, and
 * neither when nothing could be forced. A blocked result may list targets,
 * but Force could replace checkouts missing from them; it offers neither.
 */
export type ForceOffer = { kind: "force"; targets: ForceTarget[] } | { kind: "sync-again" } | null;

export function forceOffer(result: JobResult, fresh: boolean): ForceOffer {
  const sync = result.sync;
  if (sync === null || !FORCEABLE.has(result.kind) || sync.forceBlocked) return null;
  const targets = sync.forceTargets ?? [];
  if (targets.length === 0) return null;
  return fresh ? { kind: "force", targets } : { kind: "sync-again" };
}
