import { useState } from "react";
import FormDialog from "./FormDialog";
import TextField from "./TextField";
import type { Outcome } from "../lib/api";
import { useAction } from "../lib/use-action";

export interface FieldDialogProps<T> {
  title: string;
  note?: string;
  label: string;
  initial?: string;
  placeholder?: string;
  submitLabel: string;
  /** Set for calls that may wait on the network. */
  pendingLabel?: string;
  mono?: boolean;
  save: (value: string) => Promise<Outcome<T>>;
  onSaved: (snapshot: T) => void;
  onClose: () => void;
}

/** A one-field form: a pin's commit or a repo's description. */
export default function FieldDialog<T>({
  title,
  note,
  label,
  initial = "",
  placeholder,
  submitLabel,
  pendingLabel,
  mono = false,
  save,
  onSaved,
  onClose,
}: FieldDialogProps<T>) {
  const action = useAction();
  const [value, setValue] = useState(initial);

  const submit = async () => {
    const result = await action.run(() => save(value), onSaved);
    // A saved write closes the form too; resending it would repeat the change.
    if (result !== "failed") onClose();
  };

  return (
    <FormDialog
      title={title}
      note={note}
      submitLabel={submitLabel}
      pending={action.pending}
      pendingLabel={pendingLabel}
      problem={action.problem}
      onSubmit={() => void submit()}
      onClose={onClose}
    >
      <TextField label={label} value={value} onChange={setValue} placeholder={placeholder} mono={mono} autoFocus />
    </FormDialog>
  );
}
