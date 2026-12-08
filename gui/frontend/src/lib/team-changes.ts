import type { TeamChange } from "./api";

// Values of core.TeamTable and core.ChangeKind.
export type TeamTable = "repos" | "skills" | "mcp";
export const CHANGE_ADDED = "added";
export const CHANGE_MODIFIED = "modified";
export const CHANGE_REMOVED = "removed";

/** The kind of change since HEAD for one team-file entry, or "" when none. */
export function changeKind(changes: readonly TeamChange[], table: TeamTable, name: string): string {
  return changes.find((change) => change.table === table && change.name === name)?.kind ?? "";
}
