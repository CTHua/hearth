import { useId } from "react";
import type { FormEvent, ReactNode } from "react";
import Button from "./Button";
import Modal from "./Modal";
import WriteProblem from "./WriteProblem";
import Spinner from "./Spinner";
import type { Problem } from "../lib/api";
import { useJobBusy } from "../lib/job-context";

export interface FormDialogProps {
  title: string;
  /** Shown above the fields, like the TUI form's note. */
  note?: string;
  submitLabel: string;
  /** The call is running: submit is disabled and the form cannot be closed. */
  pending: boolean;
  /** Shown while pending, for calls that may wait on the network. */
  pendingLabel?: string;
  /** Why the last submit was refused; the fields keep their values. */
  problem: Problem | null;
  onSubmit: () => void;
  onClose: () => void;
  children: ReactNode;
}

export default function FormDialog({
  title,
  note,
  submitLabel,
  pending,
  pendingLabel,
  problem,
  onSubmit,
  onClose,
  children,
}: FormDialogProps) {
  const formId = useId();
  const busy = useJobBusy();
  const submit = (event: FormEvent) => {
    event.preventDefault();
    // Enter in a field submits even when the button is disabled by a job.
    if (!pending && !busy) onSubmit();
  };
  return (
    <Modal
      title={title}
      onClose={onClose}
      dismissible={!pending}
      footer={
        <>
          {pending && <Spinner label={pendingLabel} />}
          <Button onClick={onClose} disabled={pending}>
            Cancel
          </Button>
          {/* Outside the form element but owned by it, so Enter in a field submits. */}
          <Button type="submit" form={formId} variant="primary" disabled={pending} write>
            {submitLabel}
          </Button>
        </>
      }
    >
      {note !== undefined && <p className="text-xs text-neutral-500">{note}</p>}
      <form id={formId} onSubmit={submit} className="space-y-2">
        <fieldset disabled={pending} className="space-y-2">
          {children}
        </fieldset>
      </form>
      {problem !== null && <WriteProblem problem={problem} />}
    </Modal>
  );
}
