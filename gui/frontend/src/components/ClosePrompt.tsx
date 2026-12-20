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

/** What the prompt guards when it is not the window close, such as a host switch. */
export interface LeaveAction {
  title: string;
  /** The danger button: go on without syncing. */
  skipLabel: string;
  /** Ends the sentence "…did not sync, so …" and "Sync stopped, so …". */
  stays: string;
  /** Runs instead of closing the window, after Sync now synced every folder or on the skip button. */
  proceed: () => void;
  /** Why Sync now cannot run here, such as a host that is disconnected; null when it can. */
  syncBlocked: string | null;
}

const CLOSE_WINDOW: LeaveAction = {
  title: "Close with changes not synced?",
  skipLabel: "Close without syncing",
  stays: "the window stays open",
  proceed: () => void closeWindow(),
  syncBlocked: null,
};

export interface ClosePromptProps {
  /** Every marked folder of the current host, not only the one on screen. */
  folders: UnsyncedFolder[];
  onCancel: () => void;
  /** Absent for the window close. */
  leave?: LeaveAction;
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

/**
 * Asked when the window is closed with changes not synced: Sync now, close
 * anyway, or stay. A host switch asks the same through leave.
 */
export default function ClosePrompt({ folders, onCancel, leave }: ClosePromptProps) {
  const action = leave ?? CLOSE_WINDOW;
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
      action.proceed();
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
      title={action.title}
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
            {/* The window close cancels a running job itself; a host switch would be refused. */}
            <Button variant="danger" onClick={action.proceed} disabled={leave !== undefined && otherJob}>
              {action.skipLabel}
            </Button>
            <Button variant="primary" onClick={() => void syncNow()} disabled={otherJob || action.syncBlocked !== null}>
              Sync now
            </Button>
          </>
        )
      }
    >
      {stopProblem !== null && (
        <div className="space-y-1">
          <p className="text-bad">Could not stop the sync. It is still running; no further folder starts.</p>
          <WriteProblem problem={stopProblem} />
        </div>
      )}
      <p>Saved choices in these folders are not applied until they are synced:</p>
      <FolderTable folders={folders} failures={failures} />
      {action.syncBlocked !== null && <p className="text-sync">{action.syncBlocked}</p>}
      {otherJob && leave === undefined && (
        <p className="text-sync">
          An action is still running. Closing without syncing cancels it and waits for it to stop; Sync now is
          available once it finishes.
        </p>
      )}
      {otherJob && leave !== undefined && (
        <p className="text-sync">An action is still running. Both choices are available once it finishes.</p>
      )}
      {stopped && (
        <p className="text-sync">
          Sync stopped, so {action.stays}. Folders still listed keep their changes not synced.
        </p>
      )}
      {!stopped && failures.length > 0 && (
        <p className="text-bad">
          {failures.length === 1 ? "One folder" : `${failures.length} folders`} did not sync, so {action.stays}.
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
            failure === undefined ? null : <span className="whitespace-pre-wrap break-words text-bad">{failure.reason}</span>,
          ],
        };
      })}
    />
  );
}
