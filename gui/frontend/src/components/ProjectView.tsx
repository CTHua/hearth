import { useState } from "react";
import type { ReactElement, ReactNode } from "react";
import Badge from "./Badge";
import Button from "./Button";
import ChoiceBadge from "./ChoiceBadge";
import FieldDialog from "./FieldDialog";
import HealthBar from "./HealthBar";
import ItemCard, { CardList, GroupCard } from "./ItemCard";
import Section from "./Section";
import WriteProblem from "./WriteProblem";
import Toggle from "./Toggle";
import { pinProjectSkill, setProjectSkills, unpinProjectSkill } from "../lib/api";
import type { FolderSnapshot, Outcome, ProjectSkill, ProjectSnapshot } from "../lib/api";
import { useApp, useFolder } from "../lib/folder-context";
import { shortSha } from "../lib/format";
import { useModifiedCheckouts } from "../lib/job-context";
import { usageProblem } from "../lib/form-text";
import { useGroupOpen } from "../lib/group-open";
import type { GroupOpen } from "../lib/group-open";
import { classify, countHealth, needsLook } from "../lib/health";
import { PROJECT_SECTION } from "../lib/sections";
import { projectSkillHealth } from "../lib/view-health";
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

const NOTHING_TO_LOOK_AT = "Nothing needs a look here.";
// The source MineTab shows for the Home Repo's built-in skill.
const BUILTIN_SOURCE = "builtin";
// internal/tui/model.go msgBuiltin.
const MSG_BUILTIN = "the built-in skill is installed whenever an agent is chosen; it cannot be toggled";

export interface ProjectViewProps {
  project: ProjectSnapshot;
  /** Show only the skills that need a look; counts and group switches still use every skill. */
  problemsOnly: boolean;
  onProblemsOnly: (on: boolean) => void;
}

/** Handlers the cards call; pins apply to whole catalog entries (a group or an ungrouped skill). */
interface RowActions {
  busy: boolean;
  setSkills: (names: string[], on: boolean) => void;
  refuse: (message: string) => void;
  pin: (entry: string) => void;
  unpin: (entry: string) => void;
}

function pinButtons(entry: string, pinned: boolean, actions: RowActions): ReactNode {
  return (
    <span className="flex items-center gap-1">
      <Button small variant="quiet" disabled={actions.busy} write onClick={() => actions.pin(entry)} ariaLabel={`Pin ${entry}`}>
        Pin…
      </Button>
      {pinned && (
        <Button
          small
          variant="quiet"
          disabled={actions.busy}
          write
          onClick={() => actions.unpin(entry)}
          ariaLabel={`Unpin ${entry}`}
        >
          Unpin
        </Button>
      )}
    </span>
  );
}

function skillCard(
  skill: ProjectSkill,
  member: boolean,
  modified: ReadonlyMap<string, string>,
  actions: RowActions,
): ReactElement {
  const health = projectSkillHealth(skill, modified);
  // Drawn as MineTab draws the Home Repo's built-in skill: no commit, no pin, no switch.
  if (skill.builtin) {
    return (
      <ItemCard
        key={`skill:${skill.group}:${skill.name}`}
        status={skill.status}
        health={classify(health)}
        name={skill.name}
        sub={BUILTIN_SOURCE}
        detail={health.detail}
        control={
          <span title={MSG_BUILTIN}>
            <ChoiceBadge on builtin />
          </span>
        }
      />
    );
  }
  return (
    <ItemCard
      key={`skill:${skill.group}:${skill.name}`}
      status={skill.status}
      health={classify(health)}
      name={skill.name}
      sub={<span title={skill.commit}>{shortSha(skill.commit)}</span>}
      badges={skill.projectPin ? <Badge tone="accent">project pin</Badge> : undefined}
      // The last sync's failure for a hand-modified checkout, else the row's own detail.
      detail={health.detail}
      invalid={skill.invalid}
      member={member}
      // A member's pin is its group's.
      actions={member ? undefined : pinButtons(skill.name, skill.projectPin, actions)}
      control={
        <Toggle
          checked={skill.enabled}
          label={`Use skill ${skill.name}`}
          disabled={actions.busy}
          onChange={(next) => actions.setSkills([skill.name], next)}
        />
      }
    />
  );
}

function cards(
  skills: ProjectSkill[],
  problemsOnly: boolean,
  modified: ReadonlyMap<string, string>,
  actions: RowActions,
  groups: GroupOpen,
): ReactElement[] {
  const health = (skill: ProjectSkill) => classify(projectSkillHealth(skill, modified));
  const visible = (skill: ProjectSkill) => !problemsOnly || needsLook(health(skill));
  return groupSkills(skills).flatMap((line) => {
    if (line.kind === "skill") {
      // Members are drawn inside their group's card.
      if (line.grouped || !visible(line.skill)) return [];
      return [skillCard(line.skill, false, modified, actions)];
    }
    const shown = line.members.filter(visible);
    if (shown.length === 0) return [];
    // State, counts and names come from every member, whatever the filter hides.
    const isOn = (member: ProjectSkill) => member.enabled;
    const state = groupState(line.members, isOn);
    const send = (change: GroupWrite | null) => {
      if (change !== null) actions.setSkills(change.names, change.on);
    };
    const toggle = () => {
      if (state === "mixed") return;
      const change = groupToggle(line.members, isOn);
      if (change === null) {
        actions.refuse(groupInvalidMessage(line.group));
        return;
      }
      send(change);
    };
    const pinned = line.members.some((member) => member.projectPin);
    return [
      <GroupCard
        key={`group:${line.group}`}
        name={line.group}
        state={state}
        status={groupStatusText(line.members, isOn)}
        needLook={groupNeedLook(line.members, health)}
        open={problemsOnly || groups.isOpen(line.group)}
        forcedOpen={problemsOnly}
        onOpenChange={(open) => groups.setOpen(line.group, open)}
        busy={actions.busy}
        onAllOn={() => send(groupAllOn(line.members, isOn))}
        onAllOff={() => send(groupAllOff(line.members, isOn))}
        actions={pinButtons(line.group, pinned, actions)}
        control={
          <Toggle
            checked={state === "on"}
            mixed={state === "mixed"}
            label={`Use group ${line.group}`}
            disabled={actions.busy}
            onChange={toggle}
          />
        }
      >
        {shown.map((member) => skillCard(member, true, modified, actions))}
      </GroupCard>,
    ];
  });
}

export default function ProjectView({ project, problemsOnly, onProblemsOnly }: ProjectViewProps) {
  const folder = useFolder();
  const app = useApp();
  const action = useAction();
  const [refusal, setRefusal] = useState<string | null>(null);
  const [pinning, setPinning] = useState<string | null>(null);
  const modified = useModifiedCheckouts(folder.root);
  const groups = useGroupOpen(folder.root);
  const skills = project.skills ?? [];
  const agents = project.agents ?? [];
  const on = skills.filter((skill) => skill.enabled).length;

  // The first write registers the worktree, so the folder list is read again.
  // A write saved without a refreshed view gets the same from reportSaved.
  const saved = (snapshot: FolderSnapshot) => {
    folder.apply(snapshot);
    folder.refreshFolders();
  };
  const run = (call: (root: string) => Promise<Outcome<FolderSnapshot>>, unsynced: boolean) =>
    app.holdClose(async () => {
      const result = await action.run(() => call(folder.root), saved);
      if (unsynced && result !== "failed") folder.markUnsynced();
    });
  const write = (call: (root: string) => Promise<Outcome<FolderSnapshot>>, unsynced: boolean) => {
    setRefusal(null);
    void run(call, unsynced);
  };
  const actions: RowActions = {
    busy: action.pending,
    setSkills: (names, next) => write((root) => setProjectSkills(root, names, next), true),
    refuse: (message) => {
      action.clear();
      setRefusal(message);
    },
    pin: setPinning,
    // Only switches mark the folder unsynced, as in the TUI; pins are CLI-only there.
    unpin: (entry) => write((root) => unpinProjectSkill(root, entry), false),
  };
  const problem = refusal !== null ? usageProblem(refusal) : action.problem;
  const shown = cards(skills, problemsOnly, modified, actions, groups);

  return (
    <div className="min-h-0 flex-1 space-y-7 overflow-y-auto px-8 py-4">
      {skills.length > 0 && (
        <HealthBar
          counts={countHealth(skills.map((skill) => projectSkillHealth(skill, modified)))}
          problemsOnly={problemsOnly}
          onProblemsOnly={onProblemsOnly}
        />
      )}
      <section id={PROJECT_SECTION.project} className="scroll-mt-4 space-y-2.5">
        <div className="grid grid-cols-[max-content_1fr] items-center gap-x-6 gap-y-2 rounded-2xl border border-line bg-raised px-5 py-4">
          <span className="text-xs font-medium uppercase tracking-wide text-muted">Project</span>
          <span className="break-all font-mono text-xs">{project.key}</span>
          {project.root !== project.key && (
            <>
              <span className="text-xs font-medium uppercase tracking-wide text-muted">Worktree</span>
              <span className="break-all font-mono text-xs">{project.root}</span>
            </>
          )}
          <span className="text-xs font-medium uppercase tracking-wide text-muted">Agents</span>
          <span className="flex flex-wrap items-center gap-1.5">
            {agents.length === 0 ? (
              <span className="text-muted">none</span>
            ) : (
              agents.map((agent) => (
                <Badge key={agent} tone="accent">
                  {agent}
                </Badge>
              ))
            )}
            <span className="text-xs text-muted">
              · {on}/{skills.length} enabled
            </span>
          </span>
        </div>
        {project.agentsSet && agents.length === 0 && (
          <p className="rounded-2xl border border-sync/25 bg-sync-bg px-4 py-3 text-sync">
            agents = []: sync makes no links; skills can still be turned on or off.
          </p>
        )}
      </section>
      <Section id={PROJECT_SECTION.skills} title="Skills" aside={skills.length}>
        {problem !== null && <WriteProblem problem={problem} />}
        {/* Set while the catalog is empty, even with the built-in skill's row listed. */}
        {project.emptyHint !== "" && (
          <p className="rounded-2xl border border-dashed border-line-2 px-4 py-6 text-center text-muted">
            {project.emptyHint}
          </p>
        )}
        {skills.length > 0 && <CardList empty={shown.length === 0 ? NOTHING_TO_LOOK_AT : null}>{shown}</CardList>}
      </Section>
      {pinning !== null && (
        <FieldDialog
          title={`Pin ${pinning} in this project`}
          note="The pin applies to this project only; Unpin goes back to the catalog's commit."
          label="Commit"
          placeholder="full commit"
          submitLabel="Pin"
          mono
          save={(commit) => pinProjectSkill(folder.root, pinning, commit.trim())}
          onSaved={saved}
          onClose={() => setPinning(null)}
        />
      )}
    </div>
  );
}
