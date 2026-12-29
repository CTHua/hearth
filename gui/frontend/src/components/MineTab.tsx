import { useState } from "react";
import type { ReactNode } from "react";
import ChangeMark from "./ChangeMark";
import ChoiceBadge from "./ChoiceBadge";
import DataTable from "./DataTable";
import HealthBar from "./HealthBar";
import ItemCard, { CardList, GroupCard } from "./ItemCard";
import JobButton from "./JobButton";
import MineSettings from "./MineSettings";
import Muted from "./Muted";
import WriteProblem from "./WriteProblem";
import Section from "./Section";
import Toggle from "./Toggle";
import {
  JOB_CLONE,
  JOB_FIX_REMOTE,
  setMCP,
  setRepoChoice,
  setRepoChoices,
  setSkills,
  setSubagent,
  startClone,
  startFixRemote,
} from "../lib/api";
import type { FolderSnapshot, HomeSnapshot, MineRepo, MineSkill, Outcome } from "../lib/api";
import { COMMAND_GROUPS } from "../lib/command-context";
import { useApp, useFolder } from "../lib/folder-context";
import { usageProblem } from "../lib/form-text";
import { useGroupOpen } from "../lib/group-open";
import { classify, countHealth, mineHealth, needsLook } from "../lib/health";
import type { HealthInput } from "../lib/health";
import {
  groupRepos,
  repoGroupAllOff,
  repoGroupAllOn,
  repoGroupNeedLook,
  repoGroupState,
  repoGroupStatusText,
  repoGroupToggle,
} from "../lib/repo-groups";
import { MINE_SECTION } from "../lib/sections";
import {
  groupAllOff,
  groupAllOn,
  groupInvalidMessage,
  groupNeedLook,
  groupSkills,
  groupState,
  groupStatusText,
  groupToggle,
} from "../lib/skill-groups";
import type { GroupWrite } from "../lib/skill-groups";
import { useAction } from "../lib/use-action";

const BUILTIN_SOURCE = "builtin";
const STALE_SOURCE = "-";
// checkout.RemoteMismatch: origin points elsewhere; Fix remote repairs it.
const STATUS_REMOTE_MISMATCH = "remote-mismatch";
// checkout.Missing: a chosen repo without a checkout, which Clone creates.
const STATUS_MISSING = "missing";
const NOTHING_TO_LOOK_AT = "Nothing needs a look here.";

// internal/tui/model.go msgBuiltin and msgSubagentInvalid.
const MSG_BUILTIN = "the built-in skill is installed whenever an agent is chosen; it cannot be toggled";
const msgSubagentInvalid = (reason: string) => `cannot enable: ${reason}`;

/** The section a switch belongs to, so its error shows next to it. */
type Where = "settings" | "repos" | "skills" | "mcp" | "subagents";

export interface MineTabProps {
  home: HomeSnapshot;
  /** Show only the items that need a look; counts and group switches still use every item. */
  problemsOnly: boolean;
  onProblemsOnly: (on: boolean) => void;
}

type Choose = (where: Where, call: (root: string) => Promise<Outcome<FolderSnapshot>>, unsynced: boolean) => void;

function skillHealth(skill: MineSkill): HealthInput {
  return { status: skill.status, detail: skill.detail, builtin: skill.source === BUILTIN_SOURCE };
}

/** The empty line of a section: its own when it has no items, the filter's when none needs a look. */
function emptyLine(total: number, shown: number, none: ReactNode): ReactNode | null {
  if (total === 0) return none;
  return shown === 0 ? NOTHING_TO_LOOK_AT : null;
}

interface SkillCardsProps {
  skills: MineSkill[];
  busy: boolean;
  problemsOnly: boolean;
  choose: Choose;
  refuse: (where: Where, message: string) => void;
}

function SkillCards({ skills, busy, problemsOnly, choose, refuse }: SkillCardsProps) {
  const groups = useGroupOpen(useFolder().root);
  const visible = (skill: MineSkill) => !problemsOnly || needsLook(classify(skillHealth(skill)));
  const card = (skill: MineSkill, member: boolean) => {
    const builtin = skill.source === BUILTIN_SOURCE;
    return (
      <ItemCard
        key={`skill:${skill.group}:${skill.name}`}
        status={skill.status}
        health={classify(skillHealth(skill))}
        name={skill.name}
        sub={skill.source || STALE_SOURCE}
        detail={skill.detail}
        invalid={skill.invalid}
        member={member}
        control={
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
          )
        }
      />
    );
  };
  const cards = groupSkills(skills).flatMap((line) => {
    if (line.kind === "skill") {
      // Members are drawn inside their group's card.
      if (line.grouped || !visible(line.skill)) return [];
      return [card(line.skill, false)];
    }
    const shown = line.members.filter(visible);
    if (shown.length === 0) return [];
    // State, counts and names come from every member, whatever the filter hides.
    const isOn = (member: MineSkill) => member.selected;
    const state = groupState(line.members, isOn);
    const send = (change: GroupWrite | null) => {
      if (change !== null) choose("skills", (root) => setSkills(root, change.names, change.on), true);
    };
    const toggle = () => {
      if (state === "mixed") return;
      const change = groupToggle(line.members, isOn);
      if (change === null) {
        refuse("skills", groupInvalidMessage(line.group));
        return;
      }
      send(change);
    };
    return [
      <GroupCard
        key={`group:${line.group}`}
        name={line.group}
        state={state}
        status={groupStatusText(line.members, isOn)}
        needLook={groupNeedLook(line.members, (member) => classify(skillHealth(member)))}
        open={problemsOnly || groups.isOpen(line.group)}
        forcedOpen={problemsOnly}
        onOpenChange={(open) => groups.setOpen(line.group, open)}
        busy={busy}
        onAllOn={() => send(groupAllOn(line.members, isOn))}
        onAllOff={() => send(groupAllOff(line.members, isOn))}
        control={
          <Toggle
            checked={state === "on"}
            mixed={state === "mixed"}
            label={`Use group ${line.group}`}
            disabled={busy}
            onChange={toggle}
          />
        }
      >
        {shown.map((member) => card(member, true))}
      </GroupCard>,
    ];
  });
  return <CardList empty={emptyLine(skills.length, cards.length, "No skills.")}>{cards}</CardList>;
}

interface RepoCardsProps {
  repos: MineRepo[];
  busy: boolean;
  problemsOnly: boolean;
  choose: Choose;
}

/** Repos in one folder under products/ share a group card, by the skill group rules. */
function RepoCards({ repos, busy, problemsOnly, choose }: RepoCardsProps) {
  const root = useFolder().root;
  const groups = useGroupOpen(root, "repos");
  const repoHealth = (repo: MineRepo) => classify({ status: repo.status, detail: repo.detail });
  const visible = (repo: MineRepo) => !problemsOnly || needsLook(repoHealth(repo));
  const card = (repo: MineRepo, member: boolean) => (
    <ItemCard
      key={`repo:${repo.name}`}
      status={repo.status}
      health={repoHealth(repo)}
      name={repo.name}
      sub={repo.path}
      detail={repo.detail}
      member={member}
      actions={
        repo.status === STATUS_REMOTE_MISMATCH ? (
          <JobButton
            small
            kind={JOB_FIX_REMOTE}
            path={root}
            target={repo.name}
            start={() => startFixRemote(root, repo.name)}
            runningLabel="Fixing…"
            ariaLabel={`Fix remote of ${repo.name}`}
          >
            Fix remote
          </JobButton>
        ) : undefined
      }
      control={
        <Toggle
          checked={repo.selected}
          label={`Use repo ${repo.name}`}
          disabled={busy}
          onChange={(next) => choose("repos", (path) => setRepoChoice(path, repo.name, next), true)}
        />
      }
    />
  );
  const cards = groupRepos(repos).flatMap((line) => {
    if (line.kind === "item") {
      // Members are drawn inside their group's card.
      if (line.grouped || !visible(line.item)) return [];
      return [card(line.item, false)];
    }
    const shown = line.members.filter(visible);
    if (shown.length === 0) return [];
    // State, counts and names come from every member, whatever the filter hides.
    const state = repoGroupState(line.members);
    const send = (change: GroupWrite | null) => {
      if (change !== null) choose("repos", (path) => setRepoChoices(path, change.names, change.on), true);
    };
    return [
      <GroupCard
        key={`group:${line.group}`}
        name={line.group}
        state={state}
        status={repoGroupStatusText(line.members)}
        needLook={repoGroupNeedLook(line.members)}
        open={problemsOnly || groups.isOpen(line.group)}
        forcedOpen={problemsOnly}
        onOpenChange={(open) => groups.setOpen(line.group, open)}
        busy={busy}
        onAllOn={() => send(repoGroupAllOn(line.members))}
        onAllOff={() => send(repoGroupAllOff(line.members))}
        control={
          <Toggle
            checked={state === "on"}
            mixed={state === "mixed"}
            label={`Use repo group ${line.group}`}
            disabled={busy}
            // Repos have no invalid state, so only a mixed group, which is locked, writes nothing.
            onChange={() => send(repoGroupToggle(line.members))}
          />
        }
      >
        {shown.map((member) => card(member, true))}
      </GroupCard>,
    ];
  });
  return <CardList empty={emptyLine(repos.length, cards.length, "No repos in hearth.toml.")}>{cards}</CardList>;
}

export default function MineTab({ home, problemsOnly, onProblemsOnly }: MineTabProps) {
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
  const busy = action.pending;
  const health = mineHealth(mine);
  const counts = countHealth([...health.repos, ...health.skills, ...health.mcp, ...health.subagents]);
  const keep = (item: HealthInput) => !problemsOnly || needsLook(classify(item));
  const shownServers = servers.filter((_, i) => keep(health.mcp[i]));
  const shownSubagents = subagents.filter((_, i) => keep(health.subagents[i]));
  // When listing them fails, the problems above say why; the team file still has them.
  const unlisted = servers.length === 0 && (home.team.mcp ?? []).length > 0;
  const noServers = unlisted ? null : emptyLine(servers.length, shownServers.length, "No MCP servers in hearth.toml.");
  // Like the TUI's c: Clone takes every chosen repo without a checkout at once.
  const cloneable = repos.some((repo) => repo.selected && repo.status === STATUS_MISSING);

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
    <div className="space-y-7">
      <HealthBar counts={counts} problemsOnly={problemsOnly} onProblemsOnly={onProblemsOnly} />

      <section id={MINE_SECTION.settings} className="scroll-mt-4 space-y-2.5">
        <MineSettings mine={mine} busy={busy} choose={(call, unsynced) => choose("settings", call, unsynced)} />
        {problemAt("settings")}
      </section>

      {warnings.length > 0 && (
        <Section id={MINE_SECTION.warnings} title="Warnings" aside={warnings.length}>
          <ul className="space-y-1 rounded-2xl border border-sync/25 bg-sync-bg px-4 py-3 text-sync">
            {warnings.map((warning, i) => (
              <li key={i} className="break-words">
                {warning}
              </li>
            ))}
          </ul>
        </Section>
      )}

      {changes.length > 0 && (
        <Section id={MINE_SECTION.changes} title="Team changes" aside="hearth.toml differs from HEAD; commit and open a PR">
          <DataTable
            headers={["Change", "Table", "Name"]}
            rows={changes.map((change) => ({
              key: `${change.table}:${change.name}`,
              cells: [<ChangeMark kind={change.kind} />, <Muted>{change.table}</Muted>, change.name],
            }))}
          />
        </Section>
      )}

      <Section
        id={MINE_SECTION.repos}
        title="Repos"
        aside={repos.length}
        action={
          cloneable ? (
            <JobButton
              small
              kind={JOB_CLONE}
              path={folder.root}
              start={() => startClone(folder.root)}
              runningLabel="Cloning…"
              command={{ id: "clone", title: "Clone chosen repos", group: COMMAND_GROUPS.actions }}
            >
              Clone chosen repos
            </JobButton>
          ) : undefined
        }
      >
        {problemAt("repos")}
        <RepoCards repos={repos} busy={busy} problemsOnly={problemsOnly} choose={choose} />
      </Section>

      <Section id={MINE_SECTION.skills} title="Skills" aside={skills.length}>
        {problemAt("skills")}
        <SkillCards skills={skills} busy={busy} problemsOnly={problemsOnly} choose={choose} refuse={refuse} />
      </Section>

      <Section id={MINE_SECTION.mcp} title="MCP servers" aside={servers.length}>
        {problemAt("mcp")}
        <CardList empty={noServers}>
          {shownServers.map((server) => {
            // A stale choice counts as on: switching it removes it.
            const on = server.selected || server.stale;
            return (
              <ItemCard
                key={server.name}
                status={server.status}
                health={classify({ status: server.status, detail: server.detail, stale: server.stale })}
                name={server.name}
                sub={server.stale ? STALE_SOURCE : server.transport}
                badges={server.stale ? <ChoiceBadge on stale /> : undefined}
                detail={server.detail}
                control={
                  <Toggle
                    checked={on}
                    label={`Use MCP server ${server.name}`}
                    disabled={busy}
                    onChange={() => choose("mcp", (root) => setMCP(root, server.name, !on), true)}
                  />
                }
              />
            );
          })}
        </CardList>
      </Section>

      <Section id={MINE_SECTION.subagents} title="Subagents" aside={subagents.length}>
        {problemAt("subagents")}
        <CardList
          empty={emptyLine(subagents.length, shownSubagents.length, "No subagents; the team adds one as subagents/<name>.md.")}
        >
          {shownSubagents.map((agent) => {
            const on = agent.selected || agent.stale;
            const toggle = () => {
              // Like the TUI: an invalid one that is not chosen cannot be turned on.
              if (agent.invalid !== "" && !on) {
                refuse("subagents", msgSubagentInvalid(agent.invalid));
                return;
              }
              choose("subagents", (root) => setSubagent(root, agent.name, !on), true);
            };
            return (
              <ItemCard
                key={agent.name}
                status={agent.status}
                health={classify({ status: agent.status, detail: agent.detail, stale: agent.stale })}
                name={agent.name}
                badges={agent.stale ? <ChoiceBadge on stale /> : undefined}
                // FullDetail on the Go side already includes the invalid reason.
                detail={agent.detail}
                control={<Toggle checked={on} label={`Use subagent ${agent.name}`} disabled={busy} onChange={toggle} />}
              />
            );
          })}
        </CardList>
      </Section>
    </div>
  );
}
