import { useState } from "react";
import type { ReactNode } from "react";
import Button from "./Button";
import Modal from "./Modal";
import WriteProblem from "./WriteProblem";
import Spinner from "./Spinner";
import type { Problem } from "../lib/api";

export interface ConfirmDialogProps {
  title: string;
  children: ReactNode;
  confirmLabel: string;
  danger?: boolean;
  wide?: boolean;
  /**
   * Runs on confirm. A returned problem keeps the dialog open and shows it;
   * null closes the dialog.
   */
  onConfirm: () => Promise<Problem | null>;
  onClose: () => void;
}

/** Asks before an action; Cancel has the focus so Enter never confirms by accident. */
export default function ConfirmDialog({
  title,
  children,
  confirmLabel,
  danger = false,
  wide = false,
  onConfirm,
  onClose,
}: ConfirmDialogProps) {
  const [pending, setPending] = useState(false);
  const [problem, setProblem] = useState<Problem | null>(null);

  const confirm = async () => {
    setPending(true);
    setProblem(null);
    const failure = await onConfirm();
    setPending(false);
    if (failure === null) {
      onClose();
      return;
    }
    setProblem(failure);
  };

  return (
    <Modal
      title={title}
      onClose={onClose}
      dismissible={!pending}
      wide={wide}
      footer={
        <>
          {pending && <Spinner />}
          <Button onClick={onClose} disabled={pending} autoFocus>
            Cancel
          </Button>
          <Button variant={danger ? "danger" : "primary"} onClick={() => void confirm()} disabled={pending} write>
            {confirmLabel}
          </Button>
        </>
      }
    >
      {children}
      {problem !== null && <WriteProblem problem={problem} />}
    </Modal>
  );
}
