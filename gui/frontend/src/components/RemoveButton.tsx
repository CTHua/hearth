import { useState } from "react";
import type { ReactNode } from "react";
import Button from "./Button";
import ConfirmDialog from "./ConfirmDialog";
import type { Outcome, Problem } from "../lib/api";
import { useApp } from "../lib/folder-context";
import { settleWrite } from "../lib/use-action";

export interface RemoveButtonProps<T> {
  /** What is removed, for the button's accessible name and the dialog title. */
  name: string;
  /** The button text; "Remove" by default. */
  label?: string;
  /** Where it is removed from and what is not touched. */
  children: ReactNode;
  disabled?: boolean;
  remove: () => Promise<Outcome<T>>;
  onRemoved: (snapshot: T) => void;
}

/** A remove action that always asks first. */
export default function RemoveButton<T>({
  name,
  label = "Remove",
  children,
  disabled = false,
  remove,
  onRemoved,
}: RemoveButtonProps<T>) {
  const app = useApp();
  const [asking, setAsking] = useState(false);

  const confirm = async (): Promise<Problem | null> => settleWrite(await remove(), onRemoved, app.reportSaved);

  return (
    <>
      <Button small variant="quiet" disabled={disabled} write onClick={() => setAsking(true)} ariaLabel={`${label} ${name}`}>
        {label}
      </Button>
      {asking && (
        <ConfirmDialog
          title={`Remove ${name}?`}
          confirmLabel="Remove"
          danger
          onConfirm={confirm}
          onClose={() => setAsking(false)}
        >
          {children}
        </ConfirmDialog>
      )}
    </>
  );
}
