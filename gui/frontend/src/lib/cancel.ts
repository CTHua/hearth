import { cancelJob, jobState } from "./api";
import type { Problem } from "./api";
import type { JobTracker } from "./job-tracker";

/**
 * Asks the backend to cancel job id, for every Cancel and Stop control.
 * Resolves with the problem to show, or null. A request that never arrived
 * leaves the job running, so the control works again; a job that already
 * ended (or is no longer current) is reconciled with JobState instead of
 * staying at "cancelling".
 */
export async function requestCancel(tracker: JobTracker, id: number): Promise<Problem | null> {
  tracker.markCancelling(id);
  const outcome = await cancelJob(id);
  if (!outcome.ok) {
    tracker.markCancelling(id, false);
    return outcome.error;
  }
  if (outcome.data) return null;
  const state = await jobState();
  if (state.ok) {
    tracker.backfill(state.data);
    return null;
  }
  tracker.markCancelling(id, false);
  return state.error;
}
