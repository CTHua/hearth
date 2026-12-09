import { useState } from "react";
import FormDialog from "./FormDialog";
import TextField from "./TextField";
import type { Outcome, SkillForm } from "../lib/api";
import { checkSkill } from "../lib/forms";
import {
  HINT_FIND_SKILLS,
  HINT_FROM_SKILLS,
  HINT_REMOTE_HEAD,
  HINT_URL,
  NETWORK_PENDING,
  NOTE_SKILL,
  usageProblem,
} from "../lib/form-text";
import { useAction } from "../lib/use-action";

const EMPTY: SkillForm = { url: "", name: "", subdir: "", commit: "" };

export interface AddSkillDialogProps<T> {
  title: string;
  /** Adds to the team file or to the personal catalog. */
  save: (form: SkillForm) => Promise<Outcome<T>>;
  onSaved: (snapshot: T) => void;
  onClose: () => void;
}

/** Same fields as the TUI's Add external skill form; it asks the remote, so it can take a while. */
export default function AddSkillDialog<T>({ title, save, onSaved, onClose }: AddSkillDialogProps<T>) {
  const action = useAction();
  const [form, setForm] = useState<SkillForm>(EMPTY);
  const [invalid, setInvalid] = useState<string | null>(null);
  const set = (field: keyof SkillForm) => (value: string) => setForm((current) => ({ ...current, [field]: value }));

  const submit = async () => {
    const reason = checkSkill(form);
    setInvalid(reason);
    if (reason !== null) return;
    const result = await action.run(() => save(form), onSaved);
    // A saved write closes the form too; resending it would repeat the change.
    if (result !== "failed") onClose();
  };

  return (
    <FormDialog
      title={title}
      note={NOTE_SKILL}
      submitLabel="Add"
      pending={action.pending}
      pendingLabel={NETWORK_PENDING}
      problem={invalid !== null ? usageProblem(invalid) : action.problem}
      onSubmit={() => void submit()}
      onClose={onClose}
    >
      <TextField label="URL" value={form.url} onChange={set("url")} placeholder={HINT_URL} mono autoFocus />
      <TextField label="Name" value={form.name} onChange={set("name")} placeholder={HINT_FROM_SKILLS} />
      <TextField label="Subdir" value={form.subdir} onChange={set("subdir")} placeholder={HINT_FIND_SKILLS} mono />
      <TextField label="Commit" value={form.commit} onChange={set("commit")} placeholder={HINT_REMOTE_HEAD} mono />
    </FormDialog>
  );
}
