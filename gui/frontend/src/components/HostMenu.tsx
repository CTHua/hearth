import { CloseIcon, LaptopIcon, PlusIcon, ServerIcon } from "./Icons";
import ProblemBanner from "./ProblemBanner";
import type { Host, Problem } from "../lib/api";
import { hostLabel } from "../lib/host-status";

export interface HostMenuProps {
  /** The SSH target the window manages; "" is This Mac. */
  current: string;
  hosts: Host[];
  /** The host list could not be read, or a host could not be removed. */
  problem: Problem | null;
  onSwitch: (target: string) => void;
  onDelete: (target: string) => void;
  onAdd: () => void;
}

/** The host switcher's popup: This Mac, each saved host, and Add host…. */
export default function HostMenu({ current, hosts, problem, onSwitch, onDelete, onAdd }: HostMenuProps) {
  return (
    <div className="flex max-h-[min(480px,calc(100vh-72px))] w-[300px] flex-col text-[13px] text-ink">
      {problem !== null && (
        <div className="border-b border-line p-3 text-xs">
          <ProblemBanner problem={problem} />
        </div>
      )}
      <ul className="min-h-0 flex-1 space-y-0.5 overflow-y-auto p-2">
        <HostRow target="" current={current} onSwitch={onSwitch} />
        {hosts.map((host) => (
          <HostRow key={host.target} target={host.target} path={host.path} current={current} onSwitch={onSwitch} onDelete={onDelete} />
        ))}
      </ul>
      <div className="border-t border-line p-2">
        <button
          type="button"
          onClick={onAdd}
          className="flex w-full items-center gap-2.5 rounded-[10px] px-2.5 py-2 text-left font-semibold text-accent hover:bg-surface focus-visible:outline-2 focus-visible:outline-accent"
        >
          <PlusIcon size={15} />
          Add host…
        </button>
      </div>
    </div>
  );
}

interface HostRowProps {
  target: string;
  /** The hearth path saved for the host; "" finds it on the remote's PATH. */
  path?: string;
  current: string;
  onSwitch: (target: string) => void;
  /** Absent for This Mac, which cannot be removed. */
  onDelete?: (target: string) => void;
}

function HostRow({ target, path = "", current, onSwitch, onDelete }: HostRowProps) {
  const active = target === current;
  const label = hostLabel(target);
  return (
    <li className="relative">
      <button
        type="button"
        onClick={() => onSwitch(target)}
        aria-current={active ? "true" : undefined}
        title={path === "" ? label : `${label} (${path})`}
        className={`flex w-full items-center gap-2.5 rounded-[10px] px-2.5 py-1.5 text-left hover:bg-surface focus-visible:outline-2 focus-visible:outline-accent ${
          onDelete !== undefined ? "pr-9" : ""
        } ${active ? "bg-accent-soft" : ""}`}
      >
        {target === "" ? <LaptopIcon size={15} /> : <ServerIcon size={15} />}
        <span className="flex min-w-0 flex-col">
          <span className={`truncate font-semibold ${target === "" ? "" : "font-mono text-[12.5px]"}`}>{label}</span>
          {path !== "" && <span className="truncate font-mono text-[11.5px] text-muted">{path}</span>}
        </span>
        {active && <span className="ml-auto shrink-0 text-[11.5px] font-medium text-muted">current</span>}
      </button>
      {/* The current host is left first, so its unsynced folders are asked about. */}
      {onDelete !== undefined && !active && (
        <button
          type="button"
          onClick={() => onDelete(target)}
          title={`Remove ${target}`}
          aria-label={`Remove host ${target}`}
          className="absolute right-1.5 top-1/2 flex size-6 -translate-y-1/2 items-center justify-center rounded-md text-muted hover:bg-sunken hover:text-ink focus-visible:outline-2 focus-visible:outline-accent"
        >
          <CloseIcon size={12} />
        </button>
      )}
    </li>
  );
}
