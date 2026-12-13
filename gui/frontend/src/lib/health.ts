// How each item of a Home Repo's Mine tab or a personal project reads at a
// glance: the health bar's segments and the Problems only filter. A pure
// module: tested by compiling it alone and asserting in node.

/** From the worst; the health bar's segments go in this order. */
export const HEALTH_ORDER = ["problem", "edited", "unsynced", "fine", "off"] as const;
export type Health = (typeof HEALTH_ORDER)[number];

export const HEALTH_LABEL: Readonly<Record<Health, string>> = {
  problem: "Problems",
  edited: "Hand-edited",
  unsynced: "Not synced",
  fine: "Fine",
  off: "Off",
};

/** What classify reads of a repo, skill, MCP server or subagent row. */
export interface HealthInput {
  status: string;
  detail?: string;
  /** A chosen MCP server or subagent the team file no longer has; sync leaves it, the user turns it off. */
  stale?: boolean;
  /** A built-in skill: installed whenever an agent is chosen, never toggled. */
  builtin?: boolean;
}

// Files hearth generated and the user changed; Force replaces them.
const EDITED = new Set(["generated-modified"]);
// The next sync fixes these.
const UNSYNCED = new Set(["not-installed", "link-missing", "missing", "not-synced", "pin-mismatch", "link-stale"]);
const OFF = new Set(["off", "disabled", "not-selected"]);
const FINE = new Set(["ok"]);
// internal/store: a store checkout with local changes, which a personal sync
// refuses to replace without --force. It may come wrapped in another message.
const MODIFIED_CHECKOUT = /\bmodified checkout /;

/** A sync failure message saying a store checkout was changed by hand. */
export function isModifiedCheckout(message: string): boolean {
  return MODIFIED_CHECKOUT.test(message);
}

/**
 * Anything not listed is a problem, so a state added on the Go side shows up
 * rather than hides: remote-mismatch, env-missing, command-missing, the
 * conflicts, invalid, unknown and stale ones.
 */
export function classify(item: HealthInput): Health {
  if (item.stale === true) return "problem";
  if (EDITED.has(item.status) || isModifiedCheckout(item.detail ?? "")) return "edited";
  if (UNSYNCED.has(item.status)) return "unsynced";
  if (FINE.has(item.status)) return "fine";
  if (OFF.has(item.status)) return item.builtin === true ? "fine" : "off";
  return "problem";
}

/** What "need a look" and Problems only keep. */
export function needsLook(health: Health): boolean {
  return health === "problem" || health === "edited" || health === "unsynced";
}

export type HealthCounts = Readonly<Record<Health, number>> & { total: number; needLook: number };

/** Each item counts once, whichever group it belongs to. */
export function countHealth(items: readonly HealthInput[]): HealthCounts {
  const counts: Record<Health, number> = { problem: 0, edited: 0, unsynced: 0, fine: 0, off: 0 };
  for (const item of items) counts[classify(item)]++;
  return {
    ...counts,
    total: items.length,
    needLook: counts.problem + counts.edited + counts.unsynced,
  };
}

/** The worst health among items, for a section's status dot; null when empty. */
export function worstHealth(items: readonly HealthInput[]): Health | null {
  let worst: number | null = null;
  for (const item of items) {
    const rank = HEALTH_ORDER.indexOf(classify(item));
    if (worst === null || rank < worst) worst = rank;
  }
  return worst === null ? null : HEALTH_ORDER[worst];
}

// Structural, so this module needs no import of the generated bindings.
interface MineLike {
  repos: readonly { status: string; detail: string }[] | null;
  skills: readonly { status: string; detail: string; source: string }[] | null;
  mcp: readonly { status: string; detail: string; stale: boolean }[] | null;
  subagents: readonly { status: string; detail: string; stale: boolean }[] | null;
}

const BUILTIN_SOURCE = "builtin";

/** Every item of a Home Repo's Mine tab, grouped by section. */
export function mineHealth(mine: MineLike): {
  repos: HealthInput[];
  skills: HealthInput[];
  mcp: HealthInput[];
  subagents: HealthInput[];
} {
  return {
    repos: (mine.repos ?? []).map((repo) => ({ status: repo.status, detail: repo.detail })),
    skills: (mine.skills ?? []).map((skill) => ({
      status: skill.status,
      detail: skill.detail,
      builtin: skill.source === BUILTIN_SOURCE,
    })),
    mcp: (mine.mcp ?? []).map((server) => ({ status: server.status, detail: server.detail, stale: server.stale })),
    subagents: (mine.subagents ?? []).map((agent) => ({ status: agent.status, detail: agent.detail, stale: agent.stale })),
  };
}
