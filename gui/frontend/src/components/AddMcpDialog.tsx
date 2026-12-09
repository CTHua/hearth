import { useState } from "react";
import FormDialog from "./FormDialog";
import TextField from "./TextField";
import { addMCP } from "../lib/api";
import type { MCPForm } from "../lib/api";
import { useFolder } from "../lib/folder-context";
import { checkMCP } from "../lib/forms";
import { usageProblem } from "../lib/form-text";
import { useAction } from "../lib/use-action";

const EMPTY: MCPForm = { name: "", command: "", url: "", env: "" };

export interface AddMcpDialogProps {
  onClose: () => void;
}

/** Same fields as the TUI's Add MCP server form, which follows `mcp add`. */
export default function AddMcpDialog({ onClose }: AddMcpDialogProps) {
  const folder = useFolder();
  const action = useAction();
  const [form, setForm] = useState<MCPForm>(EMPTY);
  const [invalid, setInvalid] = useState<string | null>(null);
  const set = (field: keyof MCPForm) => (value: string) => setForm((current) => ({ ...current, [field]: value }));

  const submit = async () => {
    const reason = checkMCP(form);
    setInvalid(reason);
    if (reason !== null) return;
    const result = await action.run(() => addMCP(folder.root, form), folder.apply);
    // A saved write closes the form too; resending it would repeat the change.
    if (result !== "failed") onClose();
  };

  return (
    <FormDialog
      title="Add MCP server"
      note="Fill command or URL, not both. Tokens and headers of an http server are set with the CLI."
      submitLabel="Add"
      pending={action.pending}
      problem={invalid !== null ? usageProblem(invalid) : action.problem}
      onSubmit={() => void submit()}
      onClose={onClose}
    >
      <TextField label="Name" value={form.name} onChange={set("name")} placeholder="letters, digits, - and _" autoFocus />
      <TextField label="Command" value={form.command} onChange={set("command")} placeholder="for a stdio server: command args" mono />
      <TextField label="URL" value={form.url} onChange={set("url")} placeholder="or an http server" mono />
      <TextField label="Env" value={form.env} onChange={set("env")} placeholder="VAR, VAR (names only; stdio only)" mono />
    </FormDialog>
  );
}
