import type { ReactNode } from "react";
import StatusChip from "./StatusChip";
import type { Health } from "../lib/health";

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

export interface GroupCardProps {
  name: string;
  on: number;
  total: number;
  /** The group switch. */
  control: ReactNode;
  /** Group-wide buttons, such as Pin… in a project. */
  actions?: ReactNode;
  /** The member cards shown under it. */
  children: ReactNode;
}

/** A skill group: a header card with the group switch, its member cards indented below. */
export function GroupCard({ name, on, total, control, actions, children }: GroupCardProps) {
  return (
    <li className="space-y-2">
      <div className="flex min-h-12 items-center gap-4 rounded-2xl border border-line bg-surface py-2 pl-4 pr-4">
        <p className="min-w-0 flex-1 font-semibold text-ink">
          {name}{" "}
          <span className="font-mono text-[12.5px] font-medium text-muted">
            ({on}/{total})
          </span>
        </p>
        <div className="flex items-center gap-3">
          {actions}
          {control}
        </div>
      </div>
      <ul className="space-y-2">{children}</ul>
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
