import JobButton from "./JobButton";
import { JOB_SYNC_HOME, JOB_SYNC_PROJECT, MODE_HOME, startSync } from "../lib/api";
import { useFolder } from "../lib/folder-context";

export interface SyncControlProps {
  /** MODE_HOME or MODE_PROJECT; picks the Home Repo or the personal project sync. */
  mode: string;
}

/**
 * The Sync button of an open folder. The result dialog and the Force re-run
 * belong to the app (JobResults), so they survive moving to another folder.
 */
export default function SyncControl({ mode }: SyncControlProps) {
  const folder = useFolder();
  return (
    <JobButton
      variant="primary"
      kind={mode === MODE_HOME ? JOB_SYNC_HOME : JOB_SYNC_PROJECT}
      path={folder.root}
      start={() => startSync(mode, folder.root, [])}
      runningLabel="Syncing…"
    >
      Sync
    </JobButton>
  );
}
