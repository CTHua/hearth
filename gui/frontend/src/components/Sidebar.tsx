import FolderItem from "./FolderItem";
import ProblemBanner from "./ProblemBanner";
import type { Folder, Problem } from "../lib/api";

export interface SidebarProps {
  folders: Folder[];
  /** The open folder's path, or null when This machine or nothing is open. */
  activePath: string | null;
  machineActive: boolean;
  problem: Problem | null;
  /** The folder opened, but the recent list could not be updated. */
  historyProblem: Problem | null;
  /** Registered projects that could not be listed; the list still shows the rest. */
  listProblems: Problem[];
  onPick: () => void;
  onOpen: (path: string) => void;
  onRemove: (path: string) => void;
  onMachine: () => void;
}

export default function Sidebar({
  folders,
  activePath,
  machineActive,
  problem,
  historyProblem,
  listProblems,
  onPick,
  onOpen,
  onRemove,
  onMachine,
}: SidebarProps) {
  const recent = folders.filter((folder) => folder.recent);
  const registered = folders.filter((folder) => !folder.recent);
  const list = (items: Folder[]) => (
    <ul className="space-y-0.5">
      {items.map((folder) => (
        <FolderItem
          key={folder.path}
          folder={folder}
          active={folder.path === activePath}
          onOpen={onOpen}
          onRemove={onRemove}
        />
      ))}
    </ul>
  );
  return (
    <aside className="flex w-64 shrink-0 flex-col border-r border-neutral-200 bg-neutral-100/80">
      <div className="px-3 pb-2 pt-3">
        <button
          type="button"
          onClick={onPick}
          className="w-full rounded-md border border-neutral-300 bg-white px-3 py-1.5 text-[13px] font-medium text-neutral-800 shadow-xs hover:bg-neutral-50 active:bg-neutral-100"
        >
          Open folder…
        </button>
      </div>
      {problem !== null && (
        <div className="px-3 pb-2 text-xs">
          <ProblemBanner problem={problem} />
        </div>
      )}
      {historyProblem !== null && (
        <div className="space-y-1 px-3 pb-2 text-xs">
          <p className="text-neutral-500">The folder opened, but the recent list was not updated:</p>
          <ProblemBanner problem={historyProblem} tone="warn" />
        </div>
      )}
      {listProblems.length > 0 && (
        <div className="px-3 pb-2 text-xs">
          <ul className="space-y-0.5 rounded-md border border-amber-200 bg-amber-50 px-2 py-1.5 text-amber-900">
            {listProblems.map((item, i) => (
              <li key={i} className="truncate" title={`${item.category}: ${item.message}`}>
                <code className="font-mono font-semibold">{item.category}</code> {item.message}
              </li>
            ))}
          </ul>
        </div>
      )}
      <nav className="min-h-0 flex-1 space-y-4 overflow-y-auto px-2 pb-3">
        <div>
          <h3 className="px-2 pb-1 text-[11px] font-semibold uppercase tracking-wide text-neutral-400">Recent</h3>
          {recent.length === 0 ? <p className="px-2 text-xs text-neutral-400">No recent folders.</p> : list(recent)}
        </div>
        {registered.length > 0 && (
          <div>
            <h3 className="px-2 pb-1 text-[11px] font-semibold uppercase tracking-wide text-neutral-400">
              Registered projects
            </h3>
            {list(registered)}
          </div>
        )}
      </nav>
      <div className="border-t border-neutral-200 p-2">
        <button
          type="button"
          onClick={onMachine}
          className={`flex w-full items-center gap-2 rounded-md px-2 py-1.5 text-left text-[13px] ${
            machineActive ? "bg-neutral-200/80 text-neutral-900" : "text-neutral-700 hover:bg-neutral-200/50"
          }`}
        >
          <span aria-hidden className="text-neutral-500">
            ⌂
          </span>
          This machine
        </button>
      </div>
    </aside>
  );
}
