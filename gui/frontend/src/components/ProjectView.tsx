import type { ReactNode } from "react";
import Badge from "./Badge";
import ChoiceBadge from "./ChoiceBadge";
import DataTable from "./DataTable";
import type { DataRow } from "./DataTable";
import Muted from "./Muted";
import StatusBadge from "./StatusBadge";
import type { ProjectSkill, ProjectSnapshot } from "../lib/api";
import { shortSha } from "../lib/format";
import { groupSkills } from "../lib/skill-groups";

export interface ProjectViewProps {
  project: ProjectSnapshot;
}

function detailCell(skill: ProjectSkill): ReactNode {
  return (
    <span className="flex flex-col gap-0.5">
      {skill.detail !== "" && <Muted>{skill.detail}</Muted>}
      {skill.invalid !== "" && <span className="break-all text-red-700">{skill.invalid}</span>}
    </span>
  );
}

function rows(skills: ProjectSkill[]): DataRow[] {
  return groupSkills(skills).map((line) => {
    if (line.kind === "group") {
      const on = line.members.filter((member) => member.enabled).length;
      const total = line.members.length;
      const choice =
        on > 0 && on < total ? <Badge tone="warn">partial</Badge> : <ChoiceBadge on={on === total && total > 0} />;
      return {
        key: `group:${line.group}`,
        variant: "group",
        cells: [
          choice,
          <span className="font-medium">
            {line.group} <span className="font-normal text-neutral-500">({on}/{total})</span>
          </span>,
          null,
          null,
          null,
        ],
      };
    }
    const skill = line.skill;
    return {
      key: `skill:${skill.group}:${skill.name}`,
      cells: [
        <ChoiceBadge on={skill.enabled} />,
        <span className={line.grouped ? "pl-4" : ""}>{skill.name}</span>,
        <span className="flex items-center gap-1.5 whitespace-nowrap">
          <code className="font-mono text-xs text-neutral-600" title={skill.commit}>
            {shortSha(skill.commit)}
          </code>
          {skill.projectPin && <Badge tone="accent">project pin</Badge>}
        </span>,
        <StatusBadge status={skill.status} />,
        detailCell(skill),
      ],
    };
  });
}

export default function ProjectView({ project }: ProjectViewProps) {
  const skills = project.skills ?? [];
  const agents = project.agents ?? [];
  const on = skills.filter((skill) => skill.enabled).length;
  return (
    <div className="min-h-0 flex-1 space-y-4 overflow-y-auto px-5 py-4">
      <div className="grid grid-cols-[max-content_1fr] items-center gap-x-6 gap-y-2 rounded-md border border-neutral-200 bg-white px-4 py-3">
        <span className="text-xs font-medium uppercase tracking-wide text-neutral-500">Project</span>
        <span className="break-all font-mono text-xs">{project.key}</span>
        {project.root !== project.key && (
          <>
            <span className="text-xs font-medium uppercase tracking-wide text-neutral-500">Worktree</span>
            <span className="break-all font-mono text-xs">{project.root}</span>
          </>
        )}
        <span className="text-xs font-medium uppercase tracking-wide text-neutral-500">Agents</span>
        <span className="flex flex-wrap items-center gap-1.5">
          {agents.length === 0 ? (
            <span className="text-neutral-500">none</span>
          ) : (
            agents.map((agent) => (
              <Badge key={agent} tone="accent">
                {agent}
              </Badge>
            ))
          )}
          <span className="text-xs text-neutral-500">
            · {on}/{skills.length} enabled
          </span>
        </span>
      </div>
      {project.agentsSet && agents.length === 0 && (
        <p className="rounded-md border border-amber-200 bg-amber-50 px-3 py-2 text-amber-900">
          agents = []: sync makes no links; skills can still be turned on or off.
        </p>
      )}
      {skills.length === 0 ? (
        <p className="rounded-md border border-dashed border-neutral-200 px-3 py-6 text-center text-neutral-500">
          {project.emptyHint}
        </p>
      ) : (
        <DataTable headers={["", "Skill", "Commit", "Status", "Detail"]} rows={rows(skills)} />
      )}
    </div>
  );
}
