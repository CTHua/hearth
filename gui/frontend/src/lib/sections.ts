// The anchors the section index scrolls to; the views put them on their sections.

export const MINE_SECTION = {
  settings: "section-mine-settings",
  warnings: "section-mine-warnings",
  changes: "section-mine-changes",
  repos: "section-mine-repos",
  skills: "section-mine-skills",
  mcp: "section-mine-mcp",
  subagents: "section-mine-subagents",
} as const;

export const PROJECT_SECTION = {
  project: "section-project",
  skills: "section-project-skills",
} as const;

export const MACHINE_SECTION = {
  catalog: "section-machine-catalog",
  projects: "section-machine-projects",
  store: "section-machine-store",
} as const;
