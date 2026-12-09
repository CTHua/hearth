import { useRef, useState } from "react";
import Badge from "./Badge";
import Button from "./Button";
import DataTable from "./DataTable";
import Modal from "./Modal";
import Spinner from "./Spinner";
import WriteProblem from "./WriteProblem";
import { JOB_INTERRUPTED, JOB_SYNC_HOME, JOB_SYNC_PROJECT, MODE_HOME, SYNC_OK, closeWindow, startSync } from "../lib/api";
import type { JobResult, Problem } from "../lib/api";
import { requestCancel } from "../lib/cancel";
import { useJobBusy, useJobTracker } from "../lib/job-context";
import type { JobTracker } from "../lib/job-tracker";

/** A folder with saved choices that no sync applied. */
export interface UnsyncedFolder {
  root: string;
  mode: string;
}

interface Failure {
  root: string;
  reason: string;
}

export interface ClosePromptProps {
  /** Every marked folder, not only the one on screen. */
  folders: UnsyncedFolder[];
  onCancel: () => void;
}

function reason(result: JobResult): string {
  if (result.status === JOB_INTERRUPTED) return "stopped before it finished";
  const failure = result.sync?.failures?.[0];
  if (failure !== undefined) return failure.message;
  if (result.problem !== null) return result.problem.message;
  return `sync ${result.status}`;
}

interface Run {
  stopped: () => boolean;
  /** Cancels a job whose start was already on its way when Stop was pressed. */
  cancel: (id: number) => Promise<void>;
}

// One folder after another, each as a job; the app's job:done handler clears
// the mark of each one that synced ok (the tracker notifies every job once).
// stopped() ends the run before the next folder.
async function syncAll(tracker: JobTracker, folders: UnsyncedFolder[], run: Run): Promise<Failure[]> {
  const { stopped } = run;
  const failures: Failure[] = [];
  for (const folder of folders) {
    if (stopped()) break;
    const kind = folder.mode === MODE_HOME ? JOB_SYNC_HOME : JOB_SYNC_PROJECT;
    const outcome = await tracker.start(() => startSync(folder.mode, folder.root, []), {
      kind,
      path: folder.root,
      quiet: true,
    });
    if (!outcome.ok) {
      failures.push({ root: folder.root, reason: outcome.error.message });
      continue;
    }
    const id = outcome.data.jobId;
    if (stopped()) await run.cancel(id);
    const result = await tracker.waitFor(id);
    if (result.sync?.status !== SYNC_OK) failures.push({ root: folder.root, reason: reason(result) });
  }
  return failures;
}

/** Asked when the window is closed with changes not synced: Sync now, close anyway, or stay. */
export default function ClosePrompt({ folders, onCancel }: ClosePromptProps) {
  const tracker = useJobTracker();
  const busy = useJobBusy();
  const [syncing, setSyncing] = useState(false);
  const [stopping, setStopping] = useState(false);
  const [stopped, setStopped] = useState(false);
  const [failures, setFailures] = useState<Failure[]>([]);
  const [stopProblem, setStopProblem] = useState<Problem | null>(null);
  const stop = useRef(false);
  // A job that was running before the prompt opened; ours set syncing.
  const otherJob = busy && !syncing;

  // A request that never arrived leaves that folder syncing; Stop works again.
  // No later folder starts either way.
  const cancel = async (id: number) => {
    setStopProblem(null);
    const failed = await requestCancel(tracker, id);
    if (failed === null) return;
    setStopping(false);
    setStopProblem(failed);
  };

  const syncNow = async () => {
    stop.current = false;
    setSyncing(true);
    setStopped(false);
    setStopProblem(null);
    setFailures([]);
    const failed = await syncAll(tracker, folders, { stopped: () => stop.current, cancel });
    setSyncing(false);
    setStopping(false);
    if (failed.length === 0 && !stop.current) {
      void closeWindow();
      return;
    }
    setStopped(stop.current);
    setFailures(failed);
  };

  // Cancels the running sync and starts no other folder; the window stays open.
  const stopSync = () => {
    stop.current = true;
    setStopping(true);
    const view = tracker.getView();
    if (!view.running) return;
    void cancel(view.jobId);
  };

  return (
    <Modal
      title="Close with changes not synced?"
      onClose={onCancel}
      dismissible={!syncing}
      wide
      footer={
        syncing ? (
          <>
            <Spinner label={stopping ? "Stopping…" : "Syncing…"} />
            <Button onClick={stopSync} disabled={stopping} autoFocus>
              Stop sync
            </Button>
          </>
        ) : (
          <>
            <Button onClick={onCancel} autoFocus>
              Cancel
            </Button>
            <Button variant="danger" onClick={() => void closeWindow()}>
              Close without syncing
            </Button>
            <Button variant="primary" onClick={() => void syncNow()} disabled={otherJob}>
              Sync now
            </Button>
          </>
        )
      }
    >
      {stopProblem !== null && (
        <div className="space-y-1">
          <p className="text-red-700">Could not stop the sync. It is still running; no further folder starts.</p>
          <WriteProblem problem={stopProblem} />
        </div>
      )}
      <p>Saved choices in these folders are not applied until they are synced:</p>
      <FolderTable folders={folders} failures={failures} />
      {otherJob && (
        <p className="text-amber-800">
          An action is still running. Closing without syncing cancels it and waits for it to stop; Sync now is
          available once it finishes.
        </p>
      )}
      {stopped && (
        <p className="text-amber-800">
          Sync stopped, so the window stays open. Folders still listed keep their changes not synced.
        </p>
      )}
      {!stopped && failures.length > 0 && (
        <p className="text-red-700">
          {failures.length === 1 ? "One folder" : `${failures.length} folders`} did not sync, so the window stays open.
          The others are synced.
        </p>
      )}
    </Modal>
  );
}

function FolderTable({ folders, failures }: { folders: UnsyncedFolder[]; failures: Failure[] }) {
  return (
    <DataTable
      headers={["Folder", "Kind", failures.length > 0 ? "Sync" : ""]}
      rows={folders.map((folder) => {
        const failure = failures.find((entry) => entry.root === folder.root);
        return {
          key: folder.root,
          cells: [
            <span className="break-all font-mono text-xs">{folder.root}</span>,
            <Badge tone="muted">{folder.mode === MODE_HOME ? "Home Repo" : "Personal project"}</Badge>,
            failure === undefined ? null : <span className="whitespace-pre-wrap break-words text-red-700">{failure.reason}</span>,
          ],
        };
      })}
    />
  );
}
