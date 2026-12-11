import type { TeamChange } from "../lib/api";
import { CHANGE_REMOVED } from "../lib/team-changes";

export interface PendingChangesProps {
  changes: TeamChange[];
}

/** Like the TUI's pending line: the team file differs from HEAD. */
export default function PendingChanges({ changes }: PendingChangesProps) {
  if (changes.length === 0) return null;
  const removed = changes.filter((change) => change.kind === CHANGE_REMOVED).map((change) => change.name);
  const noun = changes.length === 1 ? "change" : "changes";
  return (
    <div className="rounded-md border border-sync/25 bg-sync-bg px-3 py-2 text-sync">
      <span className="font-medium">
        hearth.toml: {changes.length} {noun} since HEAD
      </span>
      {removed.length > 0 && (
        <span>
          {" "}
          · removed: <span className="font-medium text-bad">{removed.join(", ")}</span>
        </span>
      )}
      <span className="text-sync"> · commit and open a PR</span>
    </div>
  );
}
