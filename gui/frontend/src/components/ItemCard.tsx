import type { ReactNode } from "react";
import Badge from "./Badge";
import Button from "./Button";
import { ChevronIcon } from "./Icons";
import StatusChip from "./StatusChip";
import type { Health } from "../lib/health";
import type { GroupState } from "../lib/skill-groups";

export interface ItemCardProps {
  status: string;
  health: Health;
  name: string;
  /** The path or source next to the name, in mono. */
  sub?: ReactNode;
  /** Badges after the name, such as stale or project pin. */
  badges?: ReactNode;
  detail?: string;
  /** Why it cannot be turned on. */
  invalid?: string;
  /** Buttons before the switch, such as Fix remote or Pin…. */
  actions?: ReactNode;
  /** The switch, or what stands in for it. */
  control?: ReactNode;
  /** A member of a group: indented under its group card. */
  member?: boolean;
}

/** One repo, skill, MCP server or subagent: status chip, name and detail, actions and switch. */
export default function ItemCard({
  status,
  health,
  name,
  sub,
  badges,
  detail = "",
  invalid = "",
  actions,
  control,
  member = false,
}: ItemCardProps) {
  return (
    <li
      className={`grid min-h-14 grid-cols-[minmax(0,150px)_minmax(0,1fr)_auto] items-center gap-4 rounded-2xl border border-line py-2.5 pl-2.5 pr-4 ${
        health === "off" ? "bg-surface" : "bg-raised"
      } ${member ? "ml-7" : ""}`}
    >
      <StatusChip status={status} health={health} />
      <div className="min-w-0">
        <p className="flex flex-wrap items-baseline gap-x-2 gap-y-0.5">
          <span className={`font-semibold ${health === "off" ? "text-muted" : "text-ink"}`}>{name}</span>
          {sub !== undefined && <span className="break-all font-mono text-[12px] text-muted">{sub}</span>}
          {badges}
        </p>
        {detail !== "" && <p className="mt-0.5 break-words text-[12.5px] text-muted">{detail}</p>}
        {invalid !== "" && <p className="mt-0.5 break-all text-[12.5px] text-bad">{invalid}</p>}
      </div>
      <div className="flex items-center gap-3">
        {actions}
        {control}
      </div>
    </li>
  );
}

const MIXED_HINT_CLOSED = "Expand to switch members one by one, or use All on / All off";
const MIXED_HINT_OPEN = "Switch members one by one, or use All on / All off";
const FORCED_OPEN_TITLE = "Shown expanded while Problems only is on";

export interface GroupCardProps {
  name: string;
  state: GroupState;
  /** On, Off, or "<on> of <members> on". */
  status: string;
  /** Members that need a look; nothing shows when 0. */
  needLook: number;
  open: boolean;
  /** Kept open, as while Problems only is on: the expand button is disabled. */
  forcedOpen?: boolean;
  onOpenChange: (open: boolean) => void;
  /** Disables All on and All off, like the switches. */
  busy: boolean;
  onAllOn: () => void;
  onAllOff: () => void;
  /** The group switch. */
  control: ReactNode;
  /** Group-wide buttons, such as Pin… in a project. */
  actions?: ReactNode;
  /** The member cards shown under it while it is open. */
  children: ReactNode;
}

/** A skill group: a header card with its state and the group switch, its member cards indented below when open. */
export function GroupCard({
  name,
  state,
  status,
  needLook,
  open,
  forcedOpen = false,
  onOpenChange,
  busy,
  onAllOn,
  onAllOff,
  control,
  actions,
  children,
}: GroupCardProps) {
  const mixed = state === "mixed";
  return (
    <li className="space-y-2">
      <div className="flex min-h-12 items-center gap-4 rounded-2xl border border-line bg-surface py-2 pl-2 pr-4">
        <button
          type="button"
          aria-expanded={open}
          disabled={forcedOpen}
          title={forcedOpen ? FORCED_OPEN_TITLE : undefined}
          onClick={() => onOpenChange(!open)}
          className="flex min-w-0 shrink items-center gap-1.5 rounded-xl px-2 py-1 text-left font-semibold text-ink transition-colors hover:bg-sunken focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent disabled:cursor-default disabled:hover:bg-transparent"
        >
          <ChevronIcon size={14} open={open} className="shrink-0 text-muted" />
          <span className="break-all">{name}</span>
        </button>
        <p className="flex min-w-0 flex-1 flex-wrap items-center gap-x-2 gap-y-0.5 text-[12.5px] text-muted">
          <span className="font-mono font-medium">{status}</span>
          {needLook > 0 && <Badge tone="warn">{needLook} need a look</Badge>}
          {mixed && <span>{open ? MIXED_HINT_OPEN : MIXED_HINT_CLOSED}</span>}
        </p>
        <div className="flex items-center gap-3">
          {mixed && open && (
            <span className="flex items-center gap-1">
              <Button small variant="quiet" disabled={busy} write onClick={onAllOn} ariaLabel={`Turn on all of ${name}`}>
                All on
              </Button>
              <Button small variant="quiet" disabled={busy} write onClick={onAllOff} ariaLabel={`Turn off all of ${name}`}>
                All off
              </Button>
            </span>
          )}
          {actions}
          {control}
        </div>
      </div>
      {open && <ul className="space-y-2">{children}</ul>}
    </li>
  );
}

export interface CardListProps {
  /** Shown instead of the cards; null when there are cards to show. */
  empty: ReactNode | null;
  children: ReactNode;
}

/** The list a section's cards go in; empty shows a line instead. */
export function CardList({ empty, children }: CardListProps) {
  if (empty !== null) {
    return <p className="rounded-2xl border border-dashed border-line-2 px-4 py-3 text-muted">{empty}</p>;
  }
  return <ul className="space-y-2">{children}</ul>;
}
