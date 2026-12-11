import { useEffect, useState } from "react";
import type { Content } from "./ContentBody";
import type { HomeTab } from "./HomeView";
import ShortcutHints from "./ShortcutHints";
import { HEALTH_DOT } from "./StatusChip";
import { MODE_HOME, MODE_PROJECT } from "../lib/api";
import type { HomeSnapshot, MachineSnapshot, ProjectSnapshot } from "../lib/api";
import { mineHealth, worstHealth } from "../lib/health";
import { useModifiedCheckouts } from "../lib/job-context";
import type { Health } from "../lib/health";
import { MACHINE_SECTION, MINE_SECTION, PROJECT_SECTION } from "../lib/sections";
import { projectSkillHealth } from "../lib/view-health";

export interface SectionIndexProps {
  /** What the main area shows; null while it loads. */
  content: Content | null;
  /** The Home Repo tab shown. */
  tab: HomeTab;
  onTab: (tab: HomeTab) => void;
}

interface Entry {
  label: string;
  /** A section to scroll to (on Mine for a Home Repo), or a team tab to show. */
  to: { kind: "section"; id: string } | { kind: "tab"; tab: HomeTab };
  /** The worst health of the section's items, for its dot; null for none. */
  health?: Health | null;
  count?: number;
}

interface Group {
  title: string;
  entries: Entry[];
}

function homeGroups(home: HomeSnapshot): Group[] {
  const mine = home.mine;
  const health = mineHealth(mine);
  const warnings = mine.warnings ?? [];
  const changes = home.changes ?? [];
  const section = (id: string) => ({ kind: "section", id }) as const;
  const entries: Entry[] = [{ label: "Settings", to: section(MINE_SECTION.settings) }];
  if (warnings.length > 0) entries.push({ label: "Warnings", to: section(MINE_SECTION.warnings), count: warnings.length });
  if (changes.length > 0) entries.push({ label: "Team changes", to: section(MINE_SECTION.changes), count: changes.length });
  entries.push(
    { label: "Repos", to: section(MINE_SECTION.repos), health: worstHealth(health.repos), count: health.repos.length },
    { label: "Skills", to: section(MINE_SECTION.skills), health: worstHealth(health.skills), count: health.skills.length },
    { label: "MCP servers", to: section(MINE_SECTION.mcp), health: worstHealth(health.mcp), count: health.mcp.length },
    {
      label: "Subagents",
      to: section(MINE_SECTION.subagents),
      health: worstHealth(health.subagents),
      count: health.subagents.length,
    },
  );
  return [
    { title: "Mine", entries },
    {
      title: "Team file",
      entries: [
        { label: "Repos", to: { kind: "tab", tab: "repos" }, count: (home.team.repos ?? []).length },
        { label: "Skills", to: { kind: "tab", tab: "skills" }, count: (home.team.skills ?? []).length },
        { label: "MCP", to: { kind: "tab", tab: "mcp" }, count: (home.team.mcp ?? []).length },
      ],
    },
  ];
}

function projectGroups(project: ProjectSnapshot, modified: ReadonlyMap<string, string>): Group[] {
  const skills = (project.skills ?? []).map((skill) => projectSkillHealth(skill, modified));
  return [
    {
      title: "Project",
      entries: [
        { label: "Project", to: { kind: "section", id: PROJECT_SECTION.project } },
        { label: "Skills", to: { kind: "section", id: PROJECT_SECTION.skills }, health: worstHealth(skills), count: skills.length },
      ],
    },
  ];
}

function machineGroups(machine: MachineSnapshot): Group[] {
  return [
    {
      title: "This machine",
      entries: [
        { label: "Catalog", to: { kind: "section", id: MACHINE_SECTION.catalog }, count: (machine.catalog ?? []).length },
        { label: "Projects", to: { kind: "section", id: MACHINE_SECTION.projects }, count: (machine.projects ?? []).length },
        { label: "Store", to: { kind: "section", id: MACHINE_SECTION.store }, count: (machine.store ?? []).length },
      ],
    },
  ];
}

function groupsOf(content: Content | null, modified: ReadonlyMap<string, string>): Group[] {
  if (content === null) return [];
  if (content.kind === "machine") return machineGroups(content.snapshot);
  if (content.kind !== "folder") return [];
  const snapshot = content.snapshot;
  if (snapshot.mode === MODE_HOME && snapshot.home !== null) return homeGroups(snapshot.home);
  if (snapshot.mode === MODE_PROJECT && snapshot.project !== null) return projectGroups(snapshot.project, modified);
  return [];
}

/** The left column: the shown view's sections with a status dot and count; a click scrolls there. */
export default function SectionIndex({ content, tab, onTab }: SectionIndexProps) {
  // A section of Mine picked from a team tab: scrolled to once Mine has rendered it.
  const [pending, setPending] = useState<string | null>(null);
  const home = content?.kind === "folder" && content.snapshot.mode === MODE_HOME;
  // Same source as the project view's cards, so the Skills dot agrees with them.
  const modified = useModifiedCheckouts(content?.kind === "folder" ? content.snapshot.root : "");

  useEffect(() => {
    if (pending === null) return;
    const target = document.getElementById(pending);
    if (target === null) return;
    target.scrollIntoView({ block: "start", behavior: "smooth" });
    setPending(null);
  }, [pending, tab, content]);

  const go = (entry: Entry) => {
    if (entry.to.kind === "tab") {
      onTab(entry.to.tab);
      return;
    }
    if (home && tab !== "mine") {
      onTab("mine");
      setPending(entry.to.id);
      return;
    }
    document.getElementById(entry.to.id)?.scrollIntoView({ block: "start", behavior: "smooth" });
  };

  const groups = groupsOf(content, modified);
  return (
    <nav aria-label="Sections" className="app-index flex min-h-0 flex-col overflow-y-auto border-r border-line px-3 py-6">
      {groups.map((group) => (
        <div key={group.title} className="mb-5">
          <h2 className="mx-2 mb-1.5 text-[12.5px] font-semibold text-muted">{group.title}</h2>
          <ul className="space-y-0.5">
            {group.entries.map((entry) => {
              const current = entry.to.kind === "tab" ? home && tab === entry.to.tab : home && tab === "mine";
              return (
                <li key={`${group.title}:${entry.label}`}>
                  <button
                    type="button"
                    onClick={() => go(entry)}
                    aria-current={entry.to.kind === "tab" && current ? "page" : undefined}
                    className={`flex h-9 w-full items-center gap-2.5 rounded-[10px] px-2.5 text-left text-[13.5px] font-medium transition-colors hover:bg-surface focus-visible:outline-2 focus-visible:outline-accent ${
                      entry.to.kind === "tab" && current ? "bg-raised ring-1 ring-line" : ""
                    }`}
                  >
                    {entry.health !== undefined && (
                      <span
                        aria-hidden
                        className={`size-2 shrink-0 rounded-full ${entry.health === null ? "bg-line-2" : HEALTH_DOT[entry.health]}`}
                      />
                    )}
                    <span className="min-w-0 flex-1 truncate">{entry.label}</span>
                    {entry.count !== undefined && <span className="font-mono text-[12px] text-muted">{entry.count}</span>}
                  </button>
                </li>
              );
            })}
          </ul>
        </div>
      ))}
      <ShortcutHints />
    </nav>
  );
}
