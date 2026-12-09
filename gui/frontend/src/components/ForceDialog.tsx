import Badge from "./Badge";
import ConfirmDialog from "./ConfirmDialog";
import DataTable from "./DataTable";
import JobRoot from "./JobRoot";
import { JOB_SYNC_HOME, startSyncJob } from "../lib/api";
import type { ForceTarget, Problem } from "../lib/api";
import { APP_NAME } from "../lib/brand";
import { useJobTracker } from "../lib/job-context";
import type { Tone } from "../lib/format";

// ForceTarget.action values (gui/backend/sync.go).
const ACTION_TONES: Record<string, Tone> = { overwrite: "warn", delete: "error", replace: "warn" };

export interface ForceDialogProps {
  /** The sync job kind to run again. */
  kind: string;
  /** Its folder; "" for sync all projects. */
  path: string;
  targets: ForceTarget[];
  onClose: () => void;
}

/** Lists what a forced sync changes; only a confirm starts it. */
export default function ForceDialog({ kind, path, targets, onClose }: ForceDialogProps) {
  const tracker = useJobTracker();

  const confirm = async (): Promise<Problem | null> => {
    // The job forces only if the current targets are still exactly these.
    const outcome = await tracker.start(() => startSyncJob(kind, path, targets), { kind, path, forceRequested: true });
    return outcome.ok ? null : outcome.error;
  };

  return (
    <ConfirmDialog title="Sync again with force?" confirmLabel="Force sync" danger wide onConfirm={confirm} onClose={onClose}>
      <JobRoot path={path} />
      <p>Force re-runs the whole sync and changes these paths:</p>
      <DataTable
        headers={["Action", "Path"]}
        rows={targets.map((target) => ({
          key: `${target.action}:${target.path}`,
          cells: [
            <Badge tone={ACTION_TONES[target.action] ?? "warn"}>{target.action}</Badge>,
            <span className="break-all font-mono text-xs">{target.path}</span>,
          ],
        }))}
      />
      {kind === JOB_SYNC_HOME ? (
        <p className="text-neutral-600">Hand-written files never managed by {APP_NAME} will also be overwritten.</p>
      ) : (
        <p className="text-neutral-600">
          The listed store checkouts are replaced entirely; links and files of other tools in the worktree are not
          touched.
        </p>
      )}
    </ConfirmDialog>
  );
}
