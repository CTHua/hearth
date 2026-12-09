import { useState } from "react";
import AddRepoDialog from "./AddRepoDialog";
import Button from "./Button";
import ChangeMark from "./ChangeMark";
import DataTable from "./DataTable";
import FieldDialog from "./FieldDialog";
import Muted from "./Muted";
import PendingChanges from "./PendingChanges";
import RemoveButton from "./RemoveButton";
import StatusBadge from "./StatusBadge";
import TeamToolbar from "./TeamToolbar";
import { describeRepo, removeRepo } from "../lib/api";
import type { HomeSnapshot, TeamRepo } from "../lib/api";
import { TEAM_FILE } from "../lib/brand";
import { useFolder } from "../lib/folder-context";
import { changeKind } from "../lib/team-changes";

export interface ReposTabProps {
  home: HomeSnapshot;
}

export default function ReposTab({ home }: ReposTabProps) {
  const folder = useFolder();
  const [adding, setAdding] = useState(false);
  const [describing, setDescribing] = useState<TeamRepo | null>(null);
  const repos = home.team.repos ?? [];
  const changes = home.changes ?? [];
  // The checkout path comes from the Mine rows, which list the same repos.
  const pathOf = (name: string) => home.mine.repos?.find((repo) => repo.name === name)?.path ?? "";
  return (
    <div className="space-y-4">
      <PendingChanges changes={changes} />
      <TeamToolbar>
        <Button onClick={() => setAdding(true)}>Add repo…</Button>
      </TeamToolbar>
      <DataTable
        headers={["", "Name", "Branch", "Description", "Status", "Detail", ""]}
        empty="No repos in hearth.toml."
        rows={repos.map((repo) => ({
          key: repo.name,
          cells: [
            <ChangeMark kind={changeKind(changes, "repos", repo.name)} />,
            <span className="font-medium">{repo.name}</span>,
            <Muted mono>{repo.branch}</Muted>,
            <span className="flex items-start gap-1">
              {repo.description === "" ? <Muted>none</Muted> : <span className="break-words">{repo.description}</span>}
              <Button small variant="quiet" onClick={() => setDescribing(repo)} ariaLabel={`Edit description of ${repo.name}`}>
                Edit
              </Button>
            </span>,
            <StatusBadge status={repo.status} />,
            <Muted>{repo.detail}</Muted>,
            <RemoveButton name={repo.name} remove={() => removeRepo(folder.root, repo.name)} onRemoved={folder.apply}>
              <RemoveText name={repo.name} kept={pathOf(repo.name)} />
            </RemoveButton>,
          ],
        }))}
      />
      {adding && <AddRepoDialog onClose={() => setAdding(false)} />}
      {describing !== null && (
        <FieldDialog
          title={`Description of ${describing.name}`}
          note="Leave it blank to clear the description."
          label="Description"
          initial={describing.description}
          placeholder="none"
          submitLabel="Save"
          save={(value) => describeRepo(folder.root, describing.name, value.trim())}
          onSaved={folder.apply}
          onClose={() => setDescribing(null)}
        />
      )}
    </div>
  );
}

interface RemoveTextProps {
  name: string;
  kept: string;
}

// Wording follows the TUI's remove confirmation and its result line.
function RemoveText({ name, kept }: RemoveTextProps) {
  return (
    <>
      <p>
        Remove <span className="font-medium">{name}</span> from {TEAM_FILE}.
      </p>
      {kept !== "" && (
        <p className="text-neutral-600">
          The checkout at <code className="font-mono text-xs">{kept}</code> is not touched; delete it yourself if you
          no longer need it.
        </p>
      )}
    </>
  );
}
