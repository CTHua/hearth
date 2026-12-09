// Mirrors groupLines in internal/tui/group.go: a title row goes before each
// run of skills that share a group; ungrouped skills stand alone.

export type SkillLine<T> =
  | { kind: "group"; group: string; members: T[] }
  | { kind: "skill"; skill: T; grouped: boolean };

/**
 * What switching a group's title row does, as groupChange in
 * internal/tui/group.go: turn on every valid member that is off, or when
 * none is, turn off the ones that are on. null means nothing can change.
 */
export function groupChange<T extends { name: string; invalid: string }>(
  members: readonly T[],
  isOn: (member: T) => boolean,
): { names: string[]; on: boolean } | null {
  const off = members.filter((member) => !isOn(member) && member.invalid === "").map((member) => member.name);
  if (off.length > 0) return { names: off, on: true };
  const on = members.filter(isOn).map((member) => member.name);
  if (on.length > 0) return { names: on, on: false };
  return null;
}

/** internal/tui/model.go msgGroupInvalid. */
export function groupInvalidMessage(group: string): string {
  return `no skill of group ${group} can be turned on; see each one's detail`;
}

export function groupSkills<T extends { group: string }>(skills: readonly T[]): SkillLine<T>[] {
  const lines: SkillLine<T>[] = [];
  let title: { kind: "group"; group: string; members: T[] } | null = null;
  for (const skill of skills) {
    if (skill.group === "") {
      title = null;
    } else if (title === null || title.group !== skill.group) {
      title = { kind: "group", group: skill.group, members: [] };
      lines.push(title);
    }
    title?.members.push(skill);
    lines.push({ kind: "skill", skill, grouped: title !== null });
  }
  return lines;
}
