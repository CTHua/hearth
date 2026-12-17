// Repo groups: the folders under products/ that hold repos. core computes each
// repo's group from its path and sends both repo lists with a group's members
// adjacent, so this module only cuts the list; it never re-sorts.
//
// A group card follows the skill group rules of lib/skill-groups.ts (locked
// when mixed, All on / All off). Repos have no invalid state, so an off group
// always has members to turn on. The backend refuses to turn off a repo that
// is not chosen: off writes only the chosen members, on only the others.
//
// A pure module: no React or DOM, so it can be compiled alone and asserted on
// in node.

import { classify } from "./health";
import {
  groupAllOff,
  groupAllOn,
  groupItems,
  groupNeedLook,
  groupState,
  groupStatusText,
  groupToggle,
} from "./skill-groups";
import type { GroupState, GroupWrite, ItemLine } from "./skill-groups";

/** What the group logic reads of a Mine repo row. */
export interface RepoMember {
  name: string;
  selected: boolean;
  status: string;
  detail: string;
}

const chosen = (repo: RepoMember): boolean => repo.selected;

/** A title line before each group's members; ungrouped repos stand alone. */
export function groupRepos<T extends { group: string }>(repos: readonly T[]): ItemLine<T>[] {
  return groupItems(repos);
}

export function repoGroupState(members: readonly RepoMember[]): GroupState {
  return groupState(members, chosen);
}

/** On, Off, or "<chosen> of <members> on". */
export function repoGroupStatusText(members: readonly RepoMember[]): string {
  return groupStatusText(members, chosen);
}

/** The group switch: an on group turns off its chosen members, an off group turns on all; null when mixed (locked). */
export function repoGroupToggle(members: readonly RepoMember[]): GroupWrite | null {
  return groupToggle(members, chosen);
}

/** All on: the members not chosen; null when there is none. */
export function repoGroupAllOn(members: readonly RepoMember[]): GroupWrite | null {
  return groupAllOn(members, chosen);
}

/** All off: the chosen members; null when there is none. */
export function repoGroupAllOff(members: readonly RepoMember[]): GroupWrite | null {
  return groupAllOff(members, chosen);
}

/** How many members need a look, by the same rule as Problems only. */
export function repoGroupNeedLook(members: readonly RepoMember[]): number {
  return groupNeedLook(members, (repo) => classify({ status: repo.status, detail: repo.detail }));
}
