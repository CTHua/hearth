import { useState } from "react";
import type { ReactNode } from "react";
import Badge from "./Badge";
import Button from "./Button";
import DataTable from "./DataTable";
import type { DataRow } from "./DataTable";
import FieldDialog from "./FieldDialog";
import Muted from "./Muted";
import WriteProblem from "./WriteProblem";
import StatusBadge from "./StatusBadge";
import Toggle from "./Toggle";
import { pinProjectSkill, setProjectSkills, unpinProjectSkill } from "../lib/api";
import type { FolderSnapshot, Outcome, ProjectSkill, ProjectSnapshot } from "../lib/api";
import { useApp, useFolder } from "../lib/folder-context";
import { shortSha } from "../lib/format";
import { usageProblem } from "../lib/form-text";
import { groupChange, groupInvalidMessage, groupSkills } from "../lib/skill-groups";
import { useAction } from "../lib/use-action";

export interface ProjectViewProps {
  project: ProjectSnapshot;
}

/** Handlers the rows call; pins apply to whole catalog entries (a group or an ungrouped skill). */
interface RowActions {
  busy: boolean;
  setSkills: (names: string[], on: boolean) => void;
  refuse: (message: string) => void;
  pin: (entry: string) => void;
  unpin: (entry: string) => void;
}

function detailCell(skill: ProjectSkill): ReactNode {
  return (
    <span className="flex flex-col gap-0.5">
      {skill.detail !== "" && <Muted>{skill.detail}</Muted>}
      {skill.invalid !== "" && <span className="break-all text-red-700">{skill.invalid}</span>}
    </span>
  );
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

function rows(skills: ProjectSkill[], actions: RowActions): DataRow[] {
  return groupSkills(skills).map((line) => {
    if (line.kind === "group") {
      const on = line.members.filter((member) => member.enabled).length;
      const total = line.members.length;
      const toggle = () => {
        const change = groupChange(line.members, (member) => member.enabled);
        if (change === null) {
          actions.refuse(groupInvalidMessage(line.group));
          return;
        }
        actions.setSkills(change.names, change.on);
      };
      const pinned = line.members.some((member) => member.projectPin);
      return {
        key: `group:${line.group}`,
        variant: "group",
        cells: [
          <Toggle
            checked={on === total && total > 0}
            mixed={on > 0 && on < total}
            label={`Use group ${line.group}`}
            disabled={actions.busy}
            onChange={toggle}
          />,
          <span className="font-medium">
            {line.group} <span className="font-normal text-neutral-500">({on}/{total})</span>
          </span>,
          null,
          null,
          null,
          pinButtons(line.group, pinned, actions),
        ],
      };
    }
    const skill = line.skill;
    return {
      key: `skill:${skill.group}:${skill.name}`,
      cells: [
        <Toggle
          checked={skill.enabled}
          label={`Use skill ${skill.name}`}
          disabled={actions.busy}
          onChange={(next) => actions.setSkills([skill.name], next)}
        />,
        <span className={line.grouped ? "pl-4" : ""}>{skill.name}</span>,
        <span className="flex items-center gap-1.5 whitespace-nowrap">
          <code className="font-mono text-xs text-neutral-600" title={skill.commit}>
            {shortSha(skill.commit)}
          </code>
          {skill.projectPin && <Badge tone="accent">project pin</Badge>}
        </span>,
        <StatusBadge status={skill.status} />,
        detailCell(skill),
        // A member's pin is its group's.
        line.grouped ? null : pinButtons(skill.name, skill.projectPin, actions),
      ],
    };
  });
}

export default function ProjectView({ project }: ProjectViewProps) {
  const folder = useFolder();
  const app = useApp();
  const action = useAction();
  const [refusal, setRefusal] = useState<string | null>(null);
  const [pinning, setPinning] = useState<string | null>(null);
  const skills = project.skills ?? [];
  const agents = project.agents ?? [];
  const on = skills.filter((skill) => skill.enabled).length;

  // The first write registers the worktree, so the sidebar is read again.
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
      {problem !== null && <WriteProblem problem={problem} />}
      {skills.length === 0 ? (
        <p className="rounded-md border border-dashed border-neutral-200 px-3 py-6 text-center text-neutral-500">
          {project.emptyHint}
        </p>
      ) : (
        <DataTable headers={["", "Skill", "Commit", "Status", "Detail", "Pin"]} rows={rows(skills, actions)} />
      )}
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
