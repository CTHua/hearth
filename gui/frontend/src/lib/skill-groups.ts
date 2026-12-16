// Mirrors groupLines in internal/tui/group.go: a title row goes before each
// run of skills that share a group; ungrouped skills stand alone.
//
// A pure module: no React or DOM, so it can be compiled alone and asserted on
// in node.
//
// The group switch differs from the TUI on purpose. In the TUI (groupChange in
// internal/tui/group.go), space on a mixed group first turns on the valid
// members that are off, and only turns members off when none can be turned on;
// the members are always in view there. The GUI collapses groups, so a mixed
// group's switch is locked rather than overwrite choices the user cannot see:
// the user expands the group and switches members, or uses All on / All off.

import { needsLook } from "./health";
import type { Health } from "./health";

export type SkillLine<T> =
  | { kind: "group"; group: string; members: T[] }
  | { kind: "skill"; skill: T; grouped: boolean };

/** A line of any grouped list: lib/repo-groups.ts cuts repos with it too. */
export type ItemLine<T> =
  | { kind: "group"; group: string; members: T[] }
  | { kind: "item"; item: T; grouped: boolean };

/** What a group's header reads and its switch does. */
export type GroupState = "on" | "off" | "mixed";

/** One write: the member names to turn on or off. */
export interface GroupWrite {
  names: string[];
  on: boolean;
}

interface Member {
  name: string;
  /** Why it cannot be turned on; empty when it can. Repos have none. */
  invalid?: string;
}

function canTurnOn<T extends Member>(member: T, isOn: (member: T) => boolean): boolean {
  return !isOn(member) && (member.invalid ?? "") === "";
}

/**
 * off: no member is on. on: at least one is on and none is off that could be
 * turned on, so invalid members that are off do not keep a group mixed.
 * Otherwise mixed.
 */
export function groupState<T extends Member>(members: readonly T[], isOn: (member: T) => boolean): GroupState {
  if (!members.some(isOn)) return "off";
  if (members.some((member) => canTurnOn(member, isOn))) return "mixed";
  return "on";
}

/** All on: turn on every member that is off and not invalid; null when there is none. */
export function groupAllOn<T extends Member>(members: readonly T[], isOn: (member: T) => boolean): GroupWrite | null {
  const names = members.filter((member) => canTurnOn(member, isOn)).map((member) => member.name);
  return names.length === 0 ? null : { names, on: true };
}

/** All off: turn off every member that is on; null when there is none. */
export function groupAllOff<T extends Member>(members: readonly T[], isOn: (member: T) => boolean): GroupWrite | null {
  const names = members.filter(isOn).map((member) => member.name);
  return names.length === 0 ? null : { names, on: false };
}

/**
 * What the group switch writes: an on group turns its members off, an off
 * group turns on every member that is not invalid. null when the group is
 * mixed (the switch is locked) or off with no member that can be turned on
 * (show groupInvalidMessage).
 */
export function groupToggle<T extends Member>(members: readonly T[], isOn: (member: T) => boolean): GroupWrite | null {
  switch (groupState(members, isOn)) {
    case "on":
      return groupAllOff(members, isOn);
    case "off":
      return groupAllOn(members, isOn);
    case "mixed":
      return null;
  }
}

/** The header's status: On, Off, or "<on> of <members> on", counting invalid members too. */
export function groupStatusText<T extends Member>(members: readonly T[], isOn: (member: T) => boolean): string {
  switch (groupState(members, isOn)) {
    case "on":
      return "On";
    case "off":
      return "Off";
    case "mixed":
      return `${members.filter(isOn).length} of ${members.length} on`;
  }
}

/** How many members need a look, by the same rule as Problems only. */
export function groupNeedLook<T>(members: readonly T[], health: (member: T) => Health): number {
  return members.filter((member) => needsLook(health(member))).length;
}

/** internal/tui/model.go msgGroupInvalid. */
export function groupInvalidMessage(group: string): string {
  return `no skill of group ${group} can be turned on; see each one's detail`;
}

/** A title line before each run of items that share a non-empty group; the list's order is kept. */
export function groupItems<T extends { group: string }>(items: readonly T[]): ItemLine<T>[] {
  const lines: ItemLine<T>[] = [];
  let title: { kind: "group"; group: string; members: T[] } | null = null;
  for (const item of items) {
    if (item.group === "") {
      title = null;
    } else if (title === null || title.group !== item.group) {
      title = { kind: "group", group: item.group, members: [] };
      lines.push(title);
    }
    title?.members.push(item);
    lines.push({ kind: "item", item, grouped: title !== null });
  }
  return lines;
}

export function groupSkills<T extends { group: string }>(skills: readonly T[]): SkillLine<T>[] {
  return groupItems(skills).map((line) =>
    line.kind === "group" ? line : { kind: "skill", skill: line.item, grouped: line.grouped },
  );
}
