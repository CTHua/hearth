import { useCallback, useContext, useRef, useState } from "react";
import { CATEGORY_STALE } from "./api";
import type { Outcome, Problem } from "./api";
import { FolderContext, useApp } from "./folder-context";

/**
 * How a call ended. "saved": the write went through but the view could not
 * be read again; callers treat it like success (close the form, mark the
 * folder unsynced) and the window shows the refresh failure.
 */
export type RunResult = "ok" | "saved" | "failed";

export interface Action {
  /** A call is running; its trigger should be disabled. */
  pending: boolean;
  /** Why the last call failed, until the next one starts or clear() runs. */
  problem: Problem | null;
  /** Runs call unless one is already running. */
  run: <T>(call: () => Promise<Outcome<T>>, onOk: (data: T) => void) => Promise<RunResult>;
  clear: () => void;
}

/** One backend call at a time for a control, with its error kept for display. */
export function useAction(): Action {
  const app = useApp();
  const folder = useContext(FolderContext);
  const [pending, setPending] = useState(false);
  const [problem, setProblem] = useState<Problem | null>(null);
  // State updates are async; the ref blocks a second click in the same frame.
  const running = useRef(false);

  const run = useCallback(
    async <T,>(call: () => Promise<Outcome<T>>, onOk: (data: T) => void): Promise<RunResult> => {
      if (running.current) return "failed";
      running.current = true;
      setPending(true);
      setProblem(null);
      const outcome = await call();
      running.current = false;
      setPending(false);
      if (outcome.ok) {
        onOk(outcome.data);
        return "ok";
      }
      if (outcome.saved === true) {
        app.reportSaved(outcome.error);
        return "saved";
      }
      if (outcome.saved === "unknown") folder?.markUnsynced();
      // A reply for a host or connection no longer shown: its view is gone.
      if (outcome.error.category === CATEGORY_STALE) return "failed";
      setProblem(outcome.error);
      return "failed";
    },
    [app, folder],
  );

  const clear = useCallback(() => setProblem(null), []);

  return { pending, problem, run, clear };
}

/**
 * For calls made outside useAction (confirm dialogs): the problem to keep the
 * dialog open with, or null to close it after onOk or a saved write.
 */
export function settleWrite<T>(
  outcome: Outcome<T>,
  onOk: (data: T) => void,
  reportSaved: (problem: Problem) => void,
): Problem | null {
  if (outcome.ok) {
    onOk(outcome.data);
    return null;
  }
  if (outcome.saved === true) {
    reportSaved(outcome.error);
    return null;
  }
  // A reply for a host or connection no longer shown is never displayed.
  if (outcome.error.category === CATEGORY_STALE) return null;
  return outcome.error;
}
