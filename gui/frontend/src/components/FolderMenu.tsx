import { CloseIcon, FolderIcon } from "./Icons";
import ProblemBanner from "./ProblemBanner";
import type { Folder, Problem } from "../lib/api";
import { baseName } from "../lib/format";
import { useJobBusy } from "../lib/job-context";

export interface FolderMenuProps {
  folders: Folder[];
  /** The folder list could not be read, or a recent row could not be removed. */
  problem: Problem | null;
  /** The folder opened, but the recent list could not be updated. */
  historyProblem: Problem | null;
  /** Registered projects that could not be listed; the list still shows the rest. */
  listProblems: Problem[];
  onOpen: (path: string) => void;
  onRemove: (path: string) => void;
  onPick: () => void;
}

/** Whether the menu has a problem to show; the "+" button carries a dot then. */
export function menuHasProblems(props: Pick<FolderMenuProps, "problem" | "historyProblem" | "listProblems">): boolean {
  return props.problem !== null || props.historyProblem !== null || props.listProblems.length > 0;
}

/** The "+" menu of the title bar: problems, recent folders, registered projects, Open folder…. */
export default function FolderMenu({
  folders,
  problem,
  historyProblem,
  listProblems,
  onOpen,
  onRemove,
  onPick,
}: FolderMenuProps) {
  const recent = folders.filter((folder) => folder.recent);
  const registered = folders.filter((folder) => !folder.recent);
  const list = (items: Folder[]) => (
    <ul className="space-y-0.5">
      {items.map((folder) => (
        <MenuRow key={folder.path} folder={folder} onOpen={onOpen} onRemove={onRemove} />
      ))}
    </ul>
  );
  return (
    <div className="flex max-h-[min(560px,calc(100vh-72px))] w-[380px] flex-col text-[13px] text-ink">
      {(problem !== null || historyProblem !== null || listProblems.length > 0) && (
        <div className="space-y-2 border-b border-line p-3 text-xs">
          {problem !== null && <ProblemBanner problem={problem} />}
          {historyProblem !== null && (
            <div className="space-y-1">
              <p className="text-muted">The folder opened, but the recent list was not updated:</p>
              <ProblemBanner problem={historyProblem} tone="warn" />
            </div>
          )}
          {listProblems.length > 0 && (
            <ul className="space-y-0.5 rounded-xl border border-sync/25 bg-sync-bg px-3 py-2 text-sync">
              {listProblems.map((item, i) => (
                <li key={i} className="truncate" title={`${item.category}: ${item.message}`}>
                  <code className="font-mono font-medium">{item.category}</code> {item.message}
                </li>
              ))}
            </ul>
          )}
        </div>
      )}
      <div className="min-h-0 flex-1 space-y-3 overflow-y-auto p-2">
        <div>
          <h3 className="px-2.5 pb-1 pt-1 text-[12px] font-semibold text-muted">Recent</h3>
          {recent.length === 0 ? <p className="px-2.5 pb-1 text-xs text-muted">No recent folders.</p> : list(recent)}
        </div>
        {registered.length > 0 && (
          <div>
            <h3 className="px-2.5 pb-1 text-[12px] font-semibold text-muted">Registered projects</h3>
            {list(registered)}
          </div>
        )}
      </div>
      <div className="border-t border-line p-2">
        <button
          type="button"
          onClick={onPick}
          className="flex w-full items-center gap-2.5 rounded-[10px] px-2.5 py-2 text-left font-semibold text-accent hover:bg-surface focus-visible:outline-2 focus-visible:outline-accent"
        >
          <FolderIcon size={15} />
          Open folder…
        </button>
      </div>
    </div>
  );
}

interface MenuRowProps {
  folder: Folder;
  onOpen: (path: string) => void;
  onRemove: (path: string) => void;
}

function MenuRow({ folder, onOpen, onRemove }: MenuRowProps) {
  const busy = useJobBusy();
  return (
    <li className="relative">
      <button
        type="button"
        onClick={() => onOpen(folder.path)}
        title={folder.missing ? `${folder.path} (missing)` : folder.path}
        className={`flex w-full flex-col rounded-[10px] px-2.5 py-1.5 text-left hover:bg-surface focus-visible:outline-2 focus-visible:outline-accent ${
          folder.recent ? "pr-9" : ""
        }`}
      >
        <span className={`truncate font-semibold ${folder.missing ? "text-muted line-through" : "text-ink"}`}>
          {baseName(folder.path)}
        </span>
        <span className="flex items-center gap-1.5 truncate text-[11.5px] text-muted">
          {folder.registered && <span className="shrink-0 font-medium text-edit">registered</span>}
          {folder.missing && folder.problem === null && <span className="shrink-0 font-medium text-bad">missing</span>}
          <span className="truncate font-mono">{folder.path}</span>
        </span>
        {folder.problem !== null && (
          <span className="truncate text-[11.5px] text-bad" title={`${folder.problem.category}: ${folder.problem.message}`}>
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
          className="absolute right-1.5 top-2 flex size-6 items-center justify-center rounded-md text-muted hover:bg-sunken hover:text-ink focus-visible:outline-2 focus-visible:outline-accent disabled:cursor-not-allowed disabled:opacity-40"
        >
          <CloseIcon size={12} />
        </button>
      )}
    </li>
  );
}
