import { useState } from "react";
import FormDialog from "./FormDialog";
import TextField from "./TextField";
import { addRepo } from "../lib/api";
import type { RepoForm } from "../lib/api";
import { useFolder } from "../lib/folder-context";
import { checkRepo } from "../lib/forms";
import { HINT_URL, NETWORK_PENDING, usageProblem } from "../lib/form-text";
import { useAction } from "../lib/use-action";

const EMPTY: RepoForm = { url: "", name: "", path: "", branch: "", description: "" };

export interface AddRepoDialogProps {
  onClose: () => void;
}

/** Same fields and defaults as the TUI's Add repo form. */
export default function AddRepoDialog({ onClose }: AddRepoDialogProps) {
  const folder = useFolder();
  const action = useAction();
  const [form, setForm] = useState<RepoForm>(EMPTY);
  const [invalid, setInvalid] = useState<string | null>(null);
  const set = (field: keyof RepoForm) => (value: string) => setForm((current) => ({ ...current, [field]: value }));

  const submit = async () => {
    const reason = checkRepo(form);
    setInvalid(reason);
    if (reason !== null) return;
    const result = await action.run(() => addRepo(folder.root, form), folder.apply);
    // A saved write closes the form too; resending it would repeat the change.
    if (result !== "failed") onClose();
  };

  return (
    <FormDialog
      title="Add repo"
      note="Clone it later with Sync."
      submitLabel="Add"
      pending={action.pending}
      pendingLabel={NETWORK_PENDING}
      problem={invalid !== null ? usageProblem(invalid) : action.problem}
      onSubmit={() => void submit()}
      onClose={onClose}
    >
      <TextField label="URL" value={form.url} onChange={set("url")} placeholder={HINT_URL} mono autoFocus />
      <TextField label="Name" value={form.name} onChange={set("name")} placeholder="from the URL" />
      <TextField label="Path" value={form.path} onChange={set("path")} placeholder="products/<name>" mono />
      <TextField label="Branch" value={form.branch} onChange={set("branch")} placeholder="ask the remote" />
      <TextField label="Description" value={form.description} onChange={set("description")} placeholder="optional" />
    </FormDialog>
  );
}
