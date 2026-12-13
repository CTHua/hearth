import type { ReactNode } from "react";
import Badge from "./Badge";
import ChangeMark from "./ChangeMark";
import ChoiceBadge from "./ChoiceBadge";
import DataTable from "./DataTable";
import type { DataRow } from "./DataTable";
import Muted from "./Muted";
import Section from "./Section";
import StatusBadge from "./StatusBadge";
import type { HomeSnapshot, MineSkill } from "../lib/api";
import { groupSkills } from "../lib/skill-groups";

const BUILTIN_SOURCE = "builtin";
const STALE_SOURCE = "-";

export interface MineTabProps {
  home: HomeSnapshot;
}

function detailCell(detail: string, invalid = ""): ReactNode {
  return (
    <span className="flex flex-col gap-0.5">
      {detail !== "" && <Muted>{detail}</Muted>}
      {invalid !== "" && <span className="break-all text-red-700">{invalid}</span>}
    </span>
  );
}

function skillRows(skills: MineSkill[]): DataRow[] {
  return groupSkills(skills).map((line) => {
    if (line.kind === "group") {
      const on = line.members.filter((member) => member.selected).length;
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
          <Muted>external</Muted>,
          null,
          null,
        ],
      };
    }
    const skill = line.skill;
    return {
      key: `skill:${skill.group}:${skill.name}`,
      cells: [
        <ChoiceBadge on={skill.selected} builtin={skill.source === BUILTIN_SOURCE} />,
        <span className={line.grouped ? "pl-4" : ""}>{skill.name}</span>,
        <Muted>{skill.source || STALE_SOURCE}</Muted>,
        <StatusBadge status={skill.status} />,
        detailCell(skill.detail, skill.invalid),
      ],
    };
  });
}

export default function MineTab({ home }: MineTabProps) {
  const mine = home.mine;
  const agents = mine.agents ?? [];
  const available = mine.availableAgents ?? [];
  const warnings = mine.warnings ?? [];
  const changes = home.changes ?? [];
  const repos = mine.repos ?? [];
  const skills = mine.skills ?? [];
  const servers = mine.mcp ?? [];
  const subagents = mine.subagents ?? [];
  const teamRepos = home.team.repos ?? [];
  // Agents chosen in the personal file but unknown to this build still show.
  const agentNames = [...available, ...agents.filter((agent) => !available.includes(agent))];

  return (
    <div className="space-y-6">
      <div className="grid grid-cols-[max-content_1fr] items-center gap-x-6 gap-y-2 rounded-md border border-neutral-200 bg-white px-4 py-3">
        <span className="text-xs font-medium uppercase tracking-wide text-neutral-500">Protocol</span>
        <span>
          {mine.protocol === "" ? (
            <span className="text-neutral-500">not set · detect from the repo URLs</span>
          ) : (
            <Badge tone="accent">{mine.protocol}</Badge>
          )}
        </span>
        <span className="text-xs font-medium uppercase tracking-wide text-neutral-500">Agents</span>
        <span className="flex flex-wrap gap-1.5">
          {agentNames.length === 0 && <span className="text-neutral-500">none</span>}
          {agentNames.map((agent) => (
            <Badge key={agent} tone={agents.includes(agent) ? "accent" : "muted"}>
              {agents.includes(agent) ? "✓ " : ""}
              {agent}
            </Badge>
          ))}
        </span>
      </div>

      {warnings.length > 0 && (
        <Section title="Warnings" aside={warnings.length}>
          <ul className="space-y-1 rounded-md border border-amber-200 bg-amber-50 px-3 py-2 text-amber-900">
            {warnings.map((warning, i) => (
              <li key={i} className="break-words">
                {warning}
              </li>
            ))}
          </ul>
        </Section>
      )}

      {changes.length > 0 && (
        <Section title="Team changes" aside="hearth.toml differs from HEAD; commit and open a PR">
          <DataTable
            headers={["Change", "Table", "Name"]}
            rows={changes.map((change) => ({
              key: `${change.table}:${change.name}`,
              cells: [<ChangeMark kind={change.kind} />, <Muted>{change.table}</Muted>, change.name],
            }))}
          />
        </Section>
      )}

      <Section title="Repos" aside={repos.length}>
        <DataTable
          headers={["", "Repo", "Path", "Status", "Detail"]}
          empty={teamRepos.length === 0 ? "No repos in hearth.toml." : undefined}
          rows={repos.map((repo) => ({
            key: repo.name,
            cells: [
              <ChoiceBadge on={repo.selected} />,
              repo.name,
              <Muted mono>{repo.path}</Muted>,
              <StatusBadge status={repo.status} />,
              detailCell(repo.detail),
            ],
          }))}
        />
      </Section>

      <Section title="Skills" aside={skills.length}>
        <DataTable
          headers={["", "Skill", "Source", "Status", "Detail"]}
          empty="No skills."
          rows={skillRows(skills)}
        />
      </Section>

      <Section title="MCP servers" aside={servers.length}>
        <DataTable
          headers={["", "MCP server", "Transport", "Status", "Detail"]}
          empty="No MCP servers in hearth.toml."
          rows={servers.map((server) => ({
            key: server.name,
            cells: [
              <ChoiceBadge on={server.selected} stale={server.stale} />,
              server.name,
              <Muted>{server.stale ? STALE_SOURCE : server.transport}</Muted>,
              <StatusBadge status={server.status} />,
              detailCell(server.detail),
            ],
          }))}
        />
      </Section>

      <Section title="Subagents" aside={subagents.length}>
        <DataTable
          headers={["", "Subagent", "Status", "Detail"]}
          empty="No subagents; the team adds one as subagents/<name>.md."
          rows={subagents.map((agent) => ({
            key: agent.name,
            cells: [
              <ChoiceBadge on={agent.selected} stale={agent.stale} />,
              agent.name,
              <StatusBadge status={agent.status} />,
              // FullDetail on the Go side already includes the invalid reason.
              detailCell(agent.detail),
            ],
          }))}
        />
      </Section>
    </div>
  );
}
