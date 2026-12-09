import { useState } from "react";
import type { ReactNode } from "react";
import ChangeMark from "./ChangeMark";
import ChoiceBadge from "./ChoiceBadge";
import DataTable from "./DataTable";
import type { DataRow } from "./DataTable";
import MineSettings from "./MineSettings";
import Muted from "./Muted";
import WriteProblem from "./WriteProblem";
import Section from "./Section";
import StatusBadge from "./StatusBadge";
import Toggle from "./Toggle";
import { setMCP, setRepoChoice, setSkills, setSubagent } from "../lib/api";
import type { FolderSnapshot, HomeSnapshot, MineSkill, Outcome } from "../lib/api";
import { useApp, useFolder } from "../lib/folder-context";
import { usageProblem } from "../lib/form-text";
import { groupChange, groupInvalidMessage, groupSkills } from "../lib/skill-groups";
import { useAction } from "../lib/use-action";

const BUILTIN_SOURCE = "builtin";
const STALE_SOURCE = "-";

// internal/tui/model.go msgBuiltin and msgSubagentInvalid.
const MSG_BUILTIN = "the built-in skill is installed whenever an agent is chosen; it cannot be toggled";
const msgSubagentInvalid = (reason: string) => `cannot enable: ${reason}`;

/** The section a switch belongs to, so its error shows next to it. */
type Where = "settings" | "repos" | "skills" | "mcp" | "subagents";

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

type Choose = (where: Where, call: (root: string) => Promise<Outcome<FolderSnapshot>>, unsynced: boolean) => void;

function skillRows(skills: MineSkill[], busy: boolean, choose: Choose, refuse: (where: Where, message: string) => void): DataRow[] {
  return groupSkills(skills).map((line) => {
    if (line.kind === "group") {
      const on = line.members.filter((member) => member.selected).length;
      const total = line.members.length;
      const toggle = () => {
        const change = groupChange(line.members, (member) => member.selected);
        if (change === null) {
          refuse("skills", groupInvalidMessage(line.group));
          return;
        }
        choose("skills", (root) => setSkills(root, change.names, change.on), true);
      };
      return {
        key: `group:${line.group}`,
        variant: "group",
        cells: [
          <Toggle
            checked={on === total && total > 0}
            mixed={on > 0 && on < total}
            label={`Use group ${line.group}`}
            disabled={busy}
            onChange={toggle}
          />,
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
    const builtin = skill.source === BUILTIN_SOURCE;
    return {
      key: `skill:${skill.group}:${skill.name}`,
      cells: [
        builtin ? (
          <span title={MSG_BUILTIN}>
            <ChoiceBadge on builtin />
          </span>
        ) : (
          <Toggle
            checked={skill.selected}
            label={`Use skill ${skill.name}`}
            disabled={busy}
            onChange={(next) => choose("skills", (root) => setSkills(root, [skill.name], next), true)}
          />
        ),
        <span className={line.grouped ? "pl-4" : ""}>{skill.name}</span>,
        <Muted>{skill.source || STALE_SOURCE}</Muted>,
        <StatusBadge status={skill.status} />,
        detailCell(skill.detail, skill.invalid),
      ],
    };
  });
}

export default function MineTab({ home }: MineTabProps) {
  const folder = useFolder();
  const app = useApp();
  const action = useAction();
  const [where, setWhere] = useState<Where | null>(null);
  const [refusal, setRefusal] = useState<string | null>(null);
  const mine = home.mine;
  const warnings = mine.warnings ?? [];
  const changes = home.changes ?? [];
  const repos = mine.repos ?? [];
  const skills = mine.skills ?? [];
  const servers = mine.mcp ?? [];
  const subagents = mine.subagents ?? [];
  const teamRepos = home.team.repos ?? [];
  const busy = action.pending;

  const write = (call: (root: string) => Promise<Outcome<FolderSnapshot>>, unsynced: boolean) =>
    app.holdClose(async () => {
      const result = await action.run(() => call(folder.root), folder.apply);
      // A choice saved without a refreshed view still needs a sync.
      if (unsynced && result !== "failed") folder.markUnsynced();
    });
  const choose: Choose = (target, call, unsynced) => {
    setWhere(target);
    setRefusal(null);
    void write(call, unsynced);
  };
  const refuse = (target: Where, message: string) => {
    setWhere(target);
    action.clear();
    setRefusal(message);
  };
  const problemAt = (target: Where): ReactNode => {
    if (where !== target) return null;
    const problem = refusal !== null ? usageProblem(refusal) : action.problem;
    return problem === null ? null : <WriteProblem problem={problem} />;
  };

  return (
    <div className="space-y-6">
      <MineSettings mine={mine} busy={busy} choose={(call, unsynced) => choose("settings", call, unsynced)} />
      {problemAt("settings")}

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
        {problemAt("repos")}
        <DataTable
          headers={["", "Repo", "Path", "Status", "Detail"]}
          empty={teamRepos.length === 0 ? "No repos in hearth.toml." : undefined}
          rows={repos.map((repo) => ({
            key: repo.name,
            cells: [
              <Toggle
                checked={repo.selected}
                label={`Use repo ${repo.name}`}
                disabled={busy}
                onChange={(next) => choose("repos", (root) => setRepoChoice(root, repo.name, next), true)}
              />,
              repo.name,
              <Muted mono>{repo.path}</Muted>,
              <StatusBadge status={repo.status} />,
              detailCell(repo.detail),
            ],
          }))}
        />
      </Section>

      <Section title="Skills" aside={skills.length}>
        {problemAt("skills")}
        <DataTable
          headers={["", "Skill", "Source", "Status", "Detail"]}
          empty="No skills."
          rows={skillRows(skills, busy, choose, refuse)}
        />
      </Section>

      <Section title="MCP servers" aside={servers.length}>
        {problemAt("mcp")}
        <DataTable
          headers={["", "MCP server", "Transport", "Status", "Detail"]}
          empty="No MCP servers in hearth.toml."
          rows={servers.map((server) => {
            // A stale choice counts as on: switching it removes it.
            const on = server.selected || server.stale;
            return {
              key: server.name,
              cells: [
                <span className="flex items-center gap-1.5">
                  <Toggle
                    checked={on}
                    label={`Use MCP server ${server.name}`}
                    disabled={busy}
                    onChange={() => choose("mcp", (root) => setMCP(root, server.name, !on), true)}
                  />
                  {server.stale && <ChoiceBadge on stale />}
                </span>,
                server.name,
                <Muted>{server.stale ? STALE_SOURCE : server.transport}</Muted>,
                <StatusBadge status={server.status} />,
                detailCell(server.detail),
              ],
            };
          })}
        />
      </Section>

      <Section title="Subagents" aside={subagents.length}>
        {problemAt("subagents")}
        <DataTable
          headers={["", "Subagent", "Status", "Detail"]}
          empty="No subagents; the team adds one as subagents/<name>.md."
          rows={subagents.map((agent) => {
            const on = agent.selected || agent.stale;
            const toggle = () => {
              // Like the TUI: an invalid one that is not chosen cannot be turned on.
              if (agent.invalid !== "" && !on) {
                refuse("subagents", msgSubagentInvalid(agent.invalid));
                return;
              }
              choose("subagents", (root) => setSubagent(root, agent.name, !on), true);
            };
            return {
              key: agent.name,
              cells: [
                <span className="flex items-center gap-1.5">
                  <Toggle checked={on} label={`Use subagent ${agent.name}`} disabled={busy} onChange={toggle} />
                  {agent.stale && <ChoiceBadge on stale />}
                </span>,
                agent.name,
                <StatusBadge status={agent.status} />,
                // FullDetail on the Go side already includes the invalid reason.
                detailCell(agent.detail),
              ],
            };
          })}
        />
      </Section>
    </div>
  );
}
