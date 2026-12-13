import { useState } from "react";
import Button from "./Button";
import ConfirmDialog from "./ConfirmDialog";
import { upgrade } from "../lib/api";
import type { Problem, UpgradeChange, UpgradeResult } from "../lib/api";
import { COMMAND_GROUPS, useCommands } from "../lib/command-context";
import { useApp } from "../lib/folder-context";
import { usageProblem } from "../lib/form-text";
import { settleWrite } from "../lib/use-action";

const MSG_PLAN_CHANGED = "The upgrade plan changed. Review the new list and confirm again.";

export interface UpgradeControlProps {
  /** The folder to upgrade; any path inside the Home Repo. */
  path: string;
  /** What `upgrade --check` would change; the button shows only when there is something. */
  changes: UpgradeChange[];
  onUpgraded: (result: UpgradeResult) => void;
}

/** Upgrade button: lists every change and writes only after confirmation. */
export default function UpgradeControl({ path, changes, onUpgraded }: UpgradeControlProps) {
  const app = useApp();
  // The list in the open dialog, which is what the backend checks before writing.
  const [shown, setShown] = useState<UpgradeChange[] | null>(null);
  const review = () => setShown(changes);
  useCommands(
    "upgrade",
    changes.length === 0 ? [] : [{ id: "upgrade", title: "Upgrade…", group: COMMAND_GROUPS.actions, write: true, run: review }],
  );
  if (changes.length === 0) return null;

  const confirm = async (): Promise<Problem | null> => {
    const expected = shown ?? [];
    const outcome = await upgrade(path, expected);
    if (outcome.ok && outcome.data.planChanged) {
      // Nothing was written; the dialog stays open with the new plan.
      setShown(outcome.data.changes ?? []);
      return usageProblem(MSG_PLAN_CHANGED);
    }
    return settleWrite(outcome, onUpgraded, app.reportSaved);
  };

  return (
    <>
      <Button write onClick={review}>Upgrade…</Button>
      {shown !== null && (
        <ConfirmDialog
          title="Upgrade this Home Repo?"
          confirmLabel="Upgrade"
          wide
          onConfirm={confirm}
          onClose={() => setShown(null)}
        >
          <p>
            Files in <code className="break-all font-mono text-xs">{path}</code> that will change:
          </p>
          <ul className="space-y-1 rounded-md border border-line bg-raised px-3 py-2">
            {shown.length === 0 && <li className="text-muted">Nothing to change.</li>}
            {shown.map((change, i) => (
              <li key={i} className="break-words">
                <code className="font-mono text-xs font-medium">{change.file}</code> — {change.detail}
              </li>
            ))}
          </ul>
        </ConfirmDialog>
      )}
    </>
  );
}
