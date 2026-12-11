import { useState } from "react";
import type { ReactNode } from "react";
import AddSkillDialog from "./AddSkillDialog";
import Badge from "./Badge";
import Button from "./Button";
import ChoiceBadge from "./ChoiceBadge";
import DataTable from "./DataTable";
import type { DataRow } from "./DataTable";
import FieldDialog from "./FieldDialog";
import Muted from "./Muted";
import RemoveButton from "./RemoveButton";
import Section from "./Section";
import TeamToolbar from "./TeamToolbar";
import { addCatalogSkill, removeCatalogSkill, removeProject, updateCatalogSkill } from "../lib/api";
import type { CatalogSkill, MachineSnapshot } from "../lib/api";
import { COMMAND_GROUPS, useCommands } from "../lib/command-context";
import { formatBytes, shortSha } from "../lib/format";
import { HINT_REMOTE_HEAD, NETWORK_PENDING, NOTE_UPDATE_SKILL } from "../lib/form-text";
import { useMachine } from "../lib/folder-context";
import type { MachineActions } from "../lib/folder-context";
import { MACHINE_SECTION } from "../lib/sections";
import { groupSkills } from "../lib/skill-groups";

export interface MachineViewProps {
  machine: MachineSnapshot;
}

const STORE_KEPT = "Store checkouts stay until the store is pruned.";

function entryActions(entry: string, whole: string, machine: MachineActions, onUpdate: (entry: string) => void): ReactNode {
  return (
    <span className="flex items-center gap-1">
      <Button small variant="quiet" write onClick={() => onUpdate(entry)} ariaLabel={`Update pin of ${entry}`}>
        Update pin
      </Button>
      <RemoveButton name={entry} remove={() => removeCatalogSkill(entry)} onRemoved={machine.apply}>
        <p>
          Remove {whole}
          <span className="font-medium">{entry}</span> from the personal catalog and from every registered project that
          chose it.
        </p>
        <p className="text-muted">{STORE_KEPT}</p>
      </RemoveButton>
    </span>
  );
}

function catalogRows(catalog: CatalogSkill[], machine: MachineActions, onUpdate: (entry: string) => void): DataRow[] {
  return groupSkills(catalog).map((line) => {
    if (line.kind === "group") {
      return {
        key: `group:${line.group}`,
        variant: "group",
        cells: [
          null,
          <span className="font-medium">{line.group}</span>,
          <Muted>group of {line.members.length}</Muted>,
          <code className="font-mono text-xs text-muted" title={line.members[0]?.commit}>
            {shortSha(line.members[0]?.commit ?? "")}
          </code>,
          entryActions(line.group, "the whole group ", machine, onUpdate),
        ],
      };
    }
    const skill = line.skill;
    const member = `${skill.group}/${skill.name}`;
    return {
      key: `${skill.group}:${skill.name}`,
      cells: [
        <ChoiceBadge on={skill.enabled} />,
        <span className={line.grouped ? "pl-4" : "font-medium"}>{skill.name}</span>,
        <Muted>{skill.group}</Muted>,
        <code className="font-mono text-xs text-muted" title={skill.commit}>
          {shortSha(skill.commit)}
        </code>,
        line.grouped ? (
          <RemoveButton name={member} remove={() => removeCatalogSkill(member)} onRemoved={machine.apply}>
            <p>
              Remove <span className="font-medium">{skill.name}</span> from group{" "}
              <span className="font-medium">{skill.group}</span> in the personal catalog; the other members stay.
            </p>
            <p className="text-muted">{STORE_KEPT}</p>
          </RemoveButton>
        ) : (
          entryActions(skill.name, "skill ", machine, onUpdate)
        ),
      ],
    };
  });
}

export default function MachineView({ machine: snapshot }: MachineViewProps) {
  const machine = useMachine();
  const [adding, setAdding] = useState(false);
  const [updating, setUpdating] = useState<string | null>(null);
  const catalog = snapshot.catalog ?? [];
  const projects = snapshot.projects ?? [];
  const store = snapshot.store ?? [];
  const total = store.reduce((sum, version) => sum + version.bytes, 0);
  // Removing a project changes the sidebar's registered rows.
  const projectRemoved = (next: MachineSnapshot) => {
    machine.apply(next);
    machine.refreshFolders();
  };
  const add = () => setAdding(true);
  useCommands("machine-catalog", [
    { id: "add-catalog-skill", title: "Add catalog skill…", group: COMMAND_GROUPS.actions, write: true, run: add },
  ]);
  return (
    <div className="min-h-0 flex-1 space-y-6 overflow-y-auto px-8 py-4">
      <Section id={MACHINE_SECTION.catalog} title="Catalog" aside={`${catalog.length} · defaults for new projects`}>
        <TeamToolbar>
          <Button write onClick={add}>Add skill…</Button>
        </TeamToolbar>
        <DataTable
          headers={["", "Skill", "Group", "Pin", ""]}
          empty="No skills in the catalog."
          rows={catalogRows(catalog, machine, setUpdating)}
        />
      </Section>

      <Section id={MACHINE_SECTION.projects} title="Registered projects" aside={projects.length}>
        <DataTable
          headers={["Path", "Skills", "Pins", ""]}
          empty="No registered projects."
          rows={projects.map((project) => {
            const pins = Object.entries(project.pins ?? {});
            return {
              key: project.path,
              cells: [
                <span className="break-all font-mono text-xs">{project.path}</span>,
                <span className="flex flex-wrap gap-1">
                  {(project.skills ?? []).length === 0 ? (
                    <Muted>none</Muted>
                  ) : (
                    (project.skills ?? []).map((name) => (
                      <Badge key={name} tone="muted">
                        {name}
                      </Badge>
                    ))
                  )}
                </span>,
                <span className="flex flex-col gap-0.5">
                  {pins.length === 0 && <Muted>none</Muted>}
                  {pins.map(([name, commit]) => (
                    <span key={name} className="whitespace-nowrap text-xs">
                      {name}{" "}
                      <code className="font-mono text-muted" title={commit}>
                        {shortSha(commit ?? "")}
                      </code>
                    </span>
                  ))}
                </span>,
                <RemoveButton name={project.path} remove={() => removeProject(project.path)} onRemoved={projectRemoved}>
                  <p>
                    Unregister <code className="break-all font-mono text-xs">{project.path}</code>: its skill choices
                    and pins are dropped, and the links it manages are removed from every worktree, with the shared Git
                    exclude block.
                  </p>
                  <p className="text-muted">
                    The worktrees and links or files of other tools are not touched. {STORE_KEPT}
                  </p>
                </RemoveButton>,
              ],
            };
          })}
        />
      </Section>

      <Section id={MACHINE_SECTION.store} title="Store" aside={`${store.length} · ${formatBytes(total)}`}>
        <DataTable
          headers={["Path", "Size", "Projects", ""]}
          empty="The store is empty."
          rows={store.map((version) => ({
            key: version.path,
            cells: [
              <span className="break-all font-mono text-xs">{version.path}</span>,
              <span className="whitespace-nowrap tabular-nums">{formatBytes(version.bytes)}</span>,
              <span className="tabular-nums">{version.projects}</span>,
              version.catalogPin ? <Badge tone="accent">catalog pin</Badge> : null,
            ],
          }))}
        />
      </Section>

      {adding && (
        <AddSkillDialog<MachineSnapshot>
          title="Add skill to the catalog"
          save={addCatalogSkill}
          onSaved={machine.apply}
          onClose={() => setAdding(false)}
        />
      )}
      {updating !== null && (
        <FieldDialog
          title={`Update pin of ${updating}`}
          note={NOTE_UPDATE_SKILL}
          label="Commit"
          placeholder={HINT_REMOTE_HEAD}
          submitLabel="Update"
          pendingLabel={NETWORK_PENDING}
          mono
          save={(commit) => updateCatalogSkill(updating, commit)}
          onSaved={machine.apply}
          onClose={() => setUpdating(null)}
        />
      )}
    </div>
  );
}
