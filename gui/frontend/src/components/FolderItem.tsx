import type { Folder } from "../lib/api";
import { baseName } from "../lib/format";
import { useJobBusy } from "../lib/job-context";

export interface FolderItemProps {
  folder: Folder;
  active: boolean;
  onOpen: (path: string) => void;
  onRemove: (path: string) => void;
}

export default function FolderItem({ folder, active, onOpen, onRemove }: FolderItemProps) {
  const busy = useJobBusy();
  const tone = folder.missing ? "text-neutral-400" : active ? "text-neutral-900" : "text-neutral-700";
  return (
    <li className="group relative">
      <button
        type="button"
        onClick={() => onOpen(folder.path)}
        title={folder.missing ? `${folder.path} (missing)` : folder.path}
        className={`flex w-full flex-col rounded-md px-2 py-1.5 pr-7 text-left ${
          active ? "bg-neutral-200/80" : "hover:bg-neutral-200/50"
        }`}
      >
        <span className={`flex items-center gap-1.5 truncate text-[13px] ${tone} ${folder.missing ? "line-through" : ""}`}>
          <span className="truncate">{baseName(folder.path)}</span>
        </span>
        <span className="flex items-center gap-1.5 truncate text-[11px] text-neutral-400">
          {folder.registered && <span className="shrink-0 text-blue-600/80">registered</span>}
          {folder.missing && folder.problem === null && <span className="shrink-0 text-red-600/80">missing</span>}
          <span className="truncate">{folder.path}</span>
        </span>
        {folder.problem !== null && (
          <span className="truncate text-[11px] text-red-700" title={`${folder.problem.category}: ${folder.problem.message}`}>
            {folder.problem.category}: {folder.problem.message}
          </span>
        )}
      </button>
      {folder.recent && (
        <button
          type="button"
          onClick={() => onRemove(folder.path)}
          // The recent list is a write; opening a folder still works during a job.
          disabled={busy}
          title="Remove from recent"
          aria-label={`Remove ${folder.path} from recent`}
          className="absolute right-1 top-1.5 hidden size-5 items-center justify-center rounded text-neutral-400 hover:bg-neutral-300/60 hover:text-neutral-700 focus-visible:outline-2 focus-visible:outline-blue-500 disabled:cursor-not-allowed disabled:opacity-40 group-hover:flex group-focus-within:flex"
        >
          ×
        </button>
      )}
    </li>
  );
}
