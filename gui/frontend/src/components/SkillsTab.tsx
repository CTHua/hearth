import { useState } from "react";
import AddSkillDialog from "./AddSkillDialog";
import Button from "./Button";
import ChangeMark from "./ChangeMark";
import DataTable from "./DataTable";
import type { DataRow } from "./DataTable";
import FieldDialog from "./FieldDialog";
import Muted from "./Muted";
import PendingChanges from "./PendingChanges";
import RemoveButton from "./RemoveButton";
import TeamToolbar from "./TeamToolbar";
import { addSkill, removeSkill, updateSkill } from "../lib/api";
import type { FolderSnapshot, HomeSnapshot, TeamChange, TeamSkill } from "../lib/api";
import { TEAM_FILE } from "../lib/brand";
import { COMMAND_GROUPS, useCommands } from "../lib/command-context";
import { useFolder } from "../lib/folder-context";
import type { FolderActions } from "../lib/folder-context";
import { shortSha } from "../lib/format";
import { HINT_REMOTE_HEAD, NETWORK_PENDING, NOTE_UPDATE_SKILL } from "../lib/form-text";
import { changeKind } from "../lib/team-changes";

// skill.VendorDir: where the team's external skills are checked out.
const VENDOR_DIR = "vendor/skills";

export interface SkillsTabProps {
  home: HomeSnapshot;
}

function entryRow(
  entry: TeamSkill,
  changes: TeamChange[],
  folder: FolderActions,
  onUpdate: (entry: TeamSkill) => void,
): DataRow {
  const group = entry.memberCount > 0;
  return {
    key: entry.name,
    variant: group ? "group" : "plain",
    cells: [
      <ChangeMark kind={changeKind(changes, "skills", entry.name)} />,
      <span className="font-medium">{entry.name}</span>,
      <code className="font-mono text-xs text-muted" title={entry.commit}>
        {shortSha(entry.commit)}
      </code>,
      <Muted mono>{group ? `group of ${entry.memberCount}` : entry.subdir}</Muted>,
      <Muted mono>{entry.url}</Muted>,
      <span className="flex items-center gap-1">
        <Button small variant="quiet" write onClick={() => onUpdate(entry)} ariaLabel={`Update pin of ${entry.name}`}>
          Update pin
        </Button>
        <RemoveButton
          name={entry.name}
          remove={() => removeSkill(folder.root, entry.name)}
          onRemoved={folder.apply}
        >
          <p>
            Remove {group ? "the whole group " : "skill "}
            <span className="font-medium">{entry.name}</span> from {TEAM_FILE}; the next sync removes its links.
          </p>
          <p className="text-muted">
            <code className="font-mono text-xs">
              {VENDOR_DIR}/{entry.name}
            </code>{" "}
            is not touched; delete it yourself if you no longer need it.
          </p>
        </RemoveButton>
      </span>,
    ],
  };
}

function memberRow(group: string, member: string, folder: FolderActions): DataRow {
  // "group/member" names the member even when another group has one of the same name.
  const name = `${group}/${member}`;
  return {
    key: `member:${name}`,
    cells: [
      null,
      <span className="pl-4">{member}</span>,
      null,
      null,
      null,
      <RemoveButton name={name} remove={() => removeSkill(folder.root, name)} onRemoved={folder.apply}>
        <p>
          Remove <span className="font-medium">{member}</span> from group <span className="font-medium">{group}</span>{" "}
          in {TEAM_FILE}; the next sync removes its links.
        </p>
        <p className="text-muted">The other members and the group's checkout stay.</p>
      </RemoveButton>,
    ],
  };
}

export default function SkillsTab({ home }: SkillsTabProps) {
  const folder = useFolder();
  const [adding, setAdding] = useState(false);
  const [updating, setUpdating] = useState<TeamSkill | null>(null);
  const skills = home.team.skills ?? [];
  const changes = home.changes ?? [];
  // The team rows count a group's members; their names are on the Mine rows.
  const members = (group: string) =>
    (home.mine.skills ?? []).filter((skill) => skill.group === group).map((skill) => skill.name);
  const rows = skills.flatMap((entry) => {
    const row = entryRow(entry, changes, folder, setUpdating);
    if (entry.memberCount === 0) return [row];
    return [row, ...members(entry.name).map((member) => memberRow(entry.name, member, folder))];
  });
  const add = () => setAdding(true);
  useCommands("team-skills", [
    { id: "add-skill", title: "Add external skill…", group: COMMAND_GROUPS.actions, write: true, run: add },
  ]);
  return (
    <div className="space-y-4">
      <PendingChanges changes={changes} />
      <TeamToolbar>
        <Button write onClick={add}>Add external skill…</Button>
      </TeamToolbar>
      <DataTable headers={["", "Name", "Pin", "Subdir", "URL", ""]} empty="No external skills in hearth.toml." rows={rows} />
      <p className="text-xs text-muted">
        External skills only; team skills are folders under skills/ and are edited as files. On or off for yourself is
        on Mine.
      </p>
      {adding && (
        <AddSkillDialog<FolderSnapshot>
          title="Add external skill"
          save={(form) => addSkill(folder.root, form)}
          onSaved={folder.apply}
          onClose={() => setAdding(false)}
        />
      )}
      {updating !== null && (
        <FieldDialog
          title={`Update pin of ${updating.name}`}
          note={NOTE_UPDATE_SKILL}
          label="Commit"
          placeholder={HINT_REMOTE_HEAD}
          submitLabel="Update"
          pendingLabel={NETWORK_PENDING}
          mono
          save={(commit) => updateSkill(folder.root, updating.name, commit)}
          onSaved={folder.apply}
          onClose={() => setUpdating(null)}
        />
      )}
    </div>
  );
}
