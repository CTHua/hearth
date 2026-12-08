// Mirrors groupLines in internal/tui/group.go: a title row goes before each
// run of skills that share a group; ungrouped skills stand alone.

export type SkillLine<T> =
  | { kind: "group"; group: string; members: T[] }
  | { kind: "skill"; skill: T; grouped: boolean };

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
