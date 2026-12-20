import { useId, useState } from "react";
import type { FormEvent } from "react";
import Button from "./Button";
import Modal from "./Modal";
import TextField from "./TextField";
import type { Folder } from "../lib/api";
import { baseName } from "../lib/format";

export interface RemoteFolderDialogProps {
  /** The SSH target the path is on. */
  target: string;
  /** The remote user's home directory, as its hello reported it. */
  home: string;
  /** The remote's recent folders and registered projects, as the "+" menu lists them. */
  folders: Folder[];
  /** Opens a path on the remote; the dialog closes first. */
  onOpen: (path: string) => void;
  onClose: () => void;
}

/**
 * Open a folder on a remote host, which has no native folder dialog: type a
 * path or pick one the remote already knows. A path starting with ~/ is sent
 * as typed; the remote resolves it.
 */
export default function RemoteFolderDialog({ target, home, folders, onOpen, onClose }: RemoteFolderDialogProps) {
  const formId = useId();
  const [path, setPath] = useState("");
  const recent = folders.filter((folder) => folder.recent);
  const registered = folders.filter((folder) => !folder.recent);
  const typed = path.trim();

  const open = (value: string) => {
    onClose();
    onOpen(value);
  };
  const submit = (event: FormEvent) => {
    event.preventDefault();
    if (typed !== "") open(typed);
  };

  return (
    <Modal
      title={`Open a folder on ${target}`}
      onClose={onClose}
      wide
      footer={
        <>
          <Button onClick={onClose}>Cancel</Button>
          <Button type="submit" form={formId} variant="primary" disabled={typed === ""}>
            Open
          </Button>
        </>
      }
    >
      <p className="text-xs text-muted">
        An absolute path, or one starting with ~/.{" "}
        {home !== "" && (
          <>
            Home on this host is <span className="font-mono">{home}</span>.
          </>
        )}
      </p>
      <form id={formId} onSubmit={submit}>
        <TextField label="Path" value={path} onChange={setPath} placeholder="~/work/repo" mono autoFocus />
      </form>
      <FolderList title="Recent" folders={recent} empty="No recent folders on this host." onOpen={open} />
      {registered.length > 0 && <FolderList title="Registered projects" folders={registered} onOpen={open} />}
    </Modal>
  );
}

interface FolderListProps {
  title: string;
  folders: Folder[];
  empty?: string;
  onOpen: (path: string) => void;
}

function FolderList({ title, folders, empty, onOpen }: FolderListProps) {
  return (
    <div>
      <h3 className="pb-1 text-[12px] font-semibold text-muted">{title}</h3>
      {folders.length === 0 ? (
        <p className="text-xs text-muted">{empty}</p>
      ) : (
        <ul className="space-y-0.5">
          {folders.map((folder) => (
            <li key={folder.path}>
              <button
                type="button"
                onClick={() => onOpen(folder.path)}
                title={folder.missing ? `${folder.path} (missing)` : folder.path}
                className="flex w-full flex-col rounded-[10px] px-2.5 py-1.5 text-left hover:bg-surface focus-visible:outline-2 focus-visible:outline-accent"
              >
                <span className={`truncate font-semibold ${folder.missing ? "text-muted line-through" : "text-ink"}`}>
                  {baseName(folder.path)}
                </span>
                <span className="truncate font-mono text-[11.5px] text-muted">{folder.path}</span>
              </button>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}
