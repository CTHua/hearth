import ChangeMark from "./ChangeMark";
import DataTable from "./DataTable";
import Muted from "./Muted";
import PendingChanges from "./PendingChanges";
import type { HomeSnapshot } from "../lib/api";
import { shortSha } from "../lib/format";
import { changeKind } from "../lib/team-changes";

export interface SkillsTabProps {
  home: HomeSnapshot;
}

export default function SkillsTab({ home }: SkillsTabProps) {
  const skills = home.team.skills ?? [];
  const changes = home.changes ?? [];
  return (
    <div className="space-y-4">
      <PendingChanges changes={changes} />
      <DataTable
        headers={["", "Name", "Pin", "Subdir", "URL"]}
        empty="No external skills in hearth.toml."
        rows={skills.map((entry) => ({
          key: entry.name,
          cells: [
            <ChangeMark kind={changeKind(changes, "skills", entry.name)} />,
            <span className="font-medium">{entry.name}</span>,
            <code className="font-mono text-xs text-neutral-600" title={entry.commit}>
              {shortSha(entry.commit)}
            </code>,
            // A group is one row, like the TUI.
            <Muted mono>{entry.memberCount > 0 ? `group of ${entry.memberCount}` : entry.subdir}</Muted>,
            <Muted mono>{entry.url}</Muted>,
          ],
        }))}
      />
      <p className="text-xs text-neutral-500">
        External skills only; team skills are folders under skills/ and are edited as files. On or off for yourself is
        on Mine.
      </p>
    </div>
  );
}
