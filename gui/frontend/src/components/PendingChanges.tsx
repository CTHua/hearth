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
    <div className="rounded-md border border-amber-200 bg-amber-50 px-3 py-2 text-amber-900">
      <span className="font-medium">
        hearth.toml: {changes.length} {noun} since HEAD
      </span>
      {removed.length > 0 && (
        <span>
          {" "}
          · removed: <span className="font-medium text-red-700">{removed.join(", ")}</span>
        </span>
      )}
      <span className="text-amber-800/80"> · commit and open a PR</span>
    </div>
  );
}
