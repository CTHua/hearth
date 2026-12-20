import { useEffect, useState } from "react";
import FormDialog from "./FormDialog";
import TextField from "./TextField";
import { saveHost, suggestHosts } from "../lib/api";
import type { Host } from "../lib/api";
import { APP_NAME } from "../lib/brand";
import { usageProblem } from "../lib/form-text";
import { useAction } from "../lib/use-action";

const MSG_TARGET_REQUIRED = "the host is required";
// gui/remote/ssh.go tries the login shell's PATH, then these fixed paths.
const HINT_PATH = "blank finds it on the remote's PATH";

export interface AddHostDialogProps {
  /** Hosts already saved, so a suggestion that is one of them is not listed. */
  hosts: Host[];
  /** The saved list as the backend returned it. */
  onSaved: (hosts: Host[]) => void;
  onClose: () => void;
}

/** Saves an SSH host: a name from ~/.ssh/config or a typed user@host, and an optional path to hearth there. */
export default function AddHostDialog({ hosts, onSaved, onClose }: AddHostDialogProps) {
  const action = useAction();
  const [target, setTarget] = useState("");
  const [path, setPath] = useState("");
  const [invalid, setInvalid] = useState<string | null>(null);
  const [suggestions, setSuggestions] = useState<string[]>([]);

  // Suggestions are only a shortcut: when ~/.ssh/config cannot be read, typing still works.
  useEffect(() => {
    let live = true;
    void suggestHosts().then((outcome) => {
      if (live && outcome.ok) setSuggestions(outcome.data);
    });
    return () => {
      live = false;
    };
  }, []);

  const typed = target.trim().toLowerCase();
  const shown = suggestions.filter(
    (name) => !hosts.some((host) => host.target === name) && name.toLowerCase().includes(typed) && name !== target.trim(),
  );

  const submit = async () => {
    const reason = target.trim() === "" ? MSG_TARGET_REQUIRED : null;
    setInvalid(reason);
    if (reason !== null) return;
    const result = await action.run(() => saveHost({ target: target.trim(), path: path.trim() }), onSaved);
    if (result !== "failed") onClose();
  };

  return (
    <FormDialog
      title="Add host"
      note="Connects with your ssh settings. Only hosts that log in without a password or prompt work."
      submitLabel="Add"
      pending={action.pending}
      problem={invalid !== null ? usageProblem(invalid) : action.problem}
      onSubmit={() => void submit()}
      onClose={onClose}
    >
      <TextField label="Host" value={target} onChange={setTarget} placeholder="name from ~/.ssh/config or user@host" mono autoFocus />
      {shown.length > 0 && (
        <div className="grid grid-cols-[6rem_1fr] gap-3">
          <span className="pt-1 text-xs font-medium text-muted">From ssh config</span>
          <ul className="flex max-h-28 flex-wrap gap-1.5 overflow-y-auto" aria-label="Hosts from ssh config">
            {shown.map((name) => (
              <li key={name}>
                <button
                  type="button"
                  onClick={() => setTarget(name)}
                  className="rounded-full border border-line-2 bg-surface px-2.5 py-0.5 font-mono text-xs text-ink hover:border-ink focus-visible:outline-2 focus-visible:outline-accent"
                >
                  {name}
                </button>
              </li>
            ))}
          </ul>
        </div>
      )}
      <TextField label={`${APP_NAME} path`} value={path} onChange={setPath} placeholder={HINT_PATH} mono />
    </FormDialog>
  );
}
