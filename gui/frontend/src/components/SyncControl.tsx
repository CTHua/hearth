import { useRef, useState } from "react";
import Badge from "./Badge";
import Button from "./Button";
import ConfirmDialog from "./ConfirmDialog";
import DataTable from "./DataTable";
import Spinner from "./Spinner";
import SyncResultDialog from "./SyncResultDialog";
import { MODE_HOME, SYNC_OK, sync } from "../lib/api";
import type { ForceTarget, Problem, SyncResult } from "../lib/api";
import { APP_NAME } from "../lib/brand";
import { useApp, useFolder } from "../lib/folder-context";
import type { Tone } from "../lib/format";

// ForceTarget.action values (gui/backend/sync.go).
const ACTION_TONES: Record<string, Tone> = { overwrite: "warn", delete: "error", replace: "warn" };

export interface SyncControlProps {
  /** MODE_HOME or MODE_PROJECT; picks SyncHome or SyncProject. */
  mode: string;
}

/** The Sync button, its result and the Force re-run. */
export default function SyncControl({ mode }: SyncControlProps) {
  const folder = useFolder();
  const app = useApp();
  const [running, setRunning] = useState(false);
  const [result, setResult] = useState<SyncResult | null>(null);
  const [force, setForce] = useState<ForceTarget[] | null>(null);

  // State updates are async; the ref blocks a second click in the same frame.
  const busy = useRef(false);
  // The folder could not be read after the last sync (the backend then sends
  // no snapshot). Once the dialogs close it is read again the normal way, so
  // a config that no longer loads shows the error and Upgrade screen. That
  // read remounts this control, which is why it waits for the dialogs.
  const reread = useRef(false);

  const run = async (forced: boolean) => {
    if (busy.current) return;
    busy.current = true;
    setRunning(true);
    const next = await sync(mode, folder.root, forced);
    busy.current = false;
    setRunning(false);
    if (next.snapshot !== null) folder.apply(next.snapshot);
    reread.current = next.snapshot === null && next.snapshotProblem !== null;
    // A failed or partial sync keeps the mark: some choices are not applied.
    if (next.status === SYNC_OK) folder.markSynced();
    setResult(next);
  };

  const rereadIfNeeded = () => {
    if (!reread.current) return;
    reread.current = false;
    app.refresh();
  };

  const startForce = async (): Promise<Problem | null> => {
    // The header spinner shows the run; the dialog closes right away. The
    // forced run decides again whether a reread is needed.
    reread.current = false;
    void run(true);
    return null;
  };

  const targets = result?.forceTargets ?? [];

  return (
    <>
      <Button variant="primary" onClick={() => void run(false)} disabled={running}>
        {running ? <Spinner /> : null}
        {running ? "Syncing…" : "Sync"}
      </Button>
      {result !== null && (
        <SyncResultDialog
          result={result}
          onForce={
            targets.length > 0
              ? () => {
                  setResult(null);
                  setForce(targets);
                }
              : undefined
          }
          onClose={() => {
            setResult(null);
            rereadIfNeeded();
          }}
        />
      )}
      {force !== null && (
        <ConfirmDialog
          title="Sync again with force?"
          confirmLabel="Force sync"
          danger
          wide
          onConfirm={startForce}
          onClose={() => {
            setForce(null);
            // Cancelled: nothing re-ran, so a pending reread is still due.
            rereadIfNeeded();
          }}
        >
          <p>Force re-runs the whole sync and changes these paths:</p>
          <DataTable
            headers={["Action", "Path"]}
            rows={force.map((target) => ({
              key: `${target.action}:${target.path}`,
              cells: [
                <Badge tone={ACTION_TONES[target.action] ?? "warn"}>{target.action}</Badge>,
                <span className="break-all font-mono text-xs">{target.path}</span>,
              ],
            }))}
          />
          {mode === MODE_HOME ? (
            <p className="text-neutral-600">
              Hand-written files never managed by {APP_NAME} will also be overwritten.
            </p>
          ) : (
            <p className="text-neutral-600">
              The listed store checkouts are replaced entirely; links and files of other tools in the worktree are not
              touched.
            </p>
          )}
        </ConfirmDialog>
      )}
    </>
  );
}
