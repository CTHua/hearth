import { createContext, useContext, useMemo, useSyncExternalStore } from "react";
import { JobTracker } from "./job-tracker";
import type { JobView } from "./job-tracker";
import { modifiedCheckouts } from "./view-health";

/** The app's job tracker. The default is an idle one, for controls rendered outside App. */
export const JobContext = createContext<JobTracker>(new JobTracker());

export function useJobTracker(): JobTracker {
  return useContext(JobContext);
}

/** The current or last job; re-renders on every change, so only the panel uses it. */
export function useJobView(): JobView {
  const tracker = useJobTracker();
  return useSyncExternalStore(tracker.subscribe, tracker.getView);
}

/**
 * Skills of the project at root whose store checkout the newest job (a sync
 * of that project) found changed by hand, with the failure message. Reads only
 * the result, which stays the same object until a job ends, so log lines do
 * not re-render the caller.
 */
export function useModifiedCheckouts(root: string): ReadonlyMap<string, string> {
  const tracker = useJobTracker();
  const result = useSyncExternalStore(tracker.subscribe, () => tracker.getView().result);
  return useMemo(() => modifiedCheckouts(result, root), [result, root]);
}

/**
 * A job of one of kinds runs for path ("" matches any path), for a button's
 * "…ing" label. With target, only the job started for that target matches.
 */
export function useJobRunning(kinds: readonly string[], path: string, target?: string): boolean {
  const tracker = useJobTracker();
  return useSyncExternalStore(tracker.subscribe, () => {
    const view = tracker.getView();
    const forTarget = target === undefined || view.target === target;
    return view.running && kinds.includes(view.kind) && (path === "" || view.path === path) && forTarget;
  });
}

/** A job runs: write controls are disabled. Re-renders only when that flips. */
export function useJobBusy(): boolean {
  const tracker = useJobTracker();
  return useSyncExternalStore(tracker.subscribe, tracker.isBusy);
}
