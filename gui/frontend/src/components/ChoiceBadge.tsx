import Badge from "./Badge";

export interface ChoiceBadgeProps {
  on: boolean;
  /** A choice for something the team file no longer has. */
  stale?: boolean;
  /** Built-in skills are always on and cannot be chosen. */
  builtin?: boolean;
}

/** Whether something is chosen in the personal file, as a read-only badge. */
export default function ChoiceBadge({ on, stale = false, builtin = false }: ChoiceBadgeProps) {
  if (builtin) return <Badge tone="muted">built-in</Badge>;
  if (stale) return <Badge tone="warn">stale</Badge>;
  return on ? <Badge tone="accent">on</Badge> : <Badge tone="muted">off</Badge>;
}
