import { useState } from "react";
import FormDialog from "./FormDialog";
import TextField from "./TextField";
import { addRepo } from "../lib/api";
import type { RepoForm } from "../lib/api";
import { useFolder } from "../lib/folder-context";
import { checkRepo } from "../lib/forms";
import { HINT_URL, NETWORK_PENDING, usageProblem } from "../lib/form-text";
import { useAction } from "../lib/use-action";

const EMPTY: RepoForm = { url: "", name: "", group: "", path: "", branch: "", description: "" };
// internal/tui/form.go hintGroup. Group with Path is core's usage error, shown as it comes back.
const HINT_GROUP = "optional folder under products/; not with Path";

/** Where core puts the repo when Path is blank, like the TUI's Path hint. */
function pathHint(group: string): string {
  const folder = group.trim();
  return folder === "" ? "products/<name>" : `products/${folder}/<name>`;
}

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
      <TextField label="Group" value={form.group} onChange={set("group")} placeholder={HINT_GROUP} mono />
      <TextField label="Path" value={form.path} onChange={set("path")} placeholder={pathHint(form.group)} mono />
      <TextField label="Branch" value={form.branch} onChange={set("branch")} placeholder="ask the remote" />
      <TextField label="Description" value={form.description} onChange={set("description")} placeholder="optional" />
    </FormDialog>
  );
}
