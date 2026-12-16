import { useState } from "react";
import AddRepoDialog from "./AddRepoDialog";
import Button from "./Button";
import ChangeMark from "./ChangeMark";
import DataTable from "./DataTable";
import type { DataRow } from "./DataTable";
import FieldDialog from "./FieldDialog";
import Muted from "./Muted";
import PendingChanges from "./PendingChanges";
import RemoveButton from "./RemoveButton";
import StatusBadge from "./StatusBadge";
import TeamToolbar from "./TeamToolbar";
import JobButton from "./JobButton";
import { JOB_CLONE, JOB_FIX_REMOTE, describeRepo, removeRepo, startClone, startFixRemote } from "../lib/api";
import type { HomeSnapshot, TeamRepo } from "../lib/api";
import { TEAM_FILE } from "../lib/brand";
import { COMMAND_GROUPS, useCommands } from "../lib/command-context";
import { useFolder } from "../lib/folder-context";
import { groupRepos } from "../lib/repo-groups";
import { changeKind } from "../lib/team-changes";

// checkout.RemoteMismatch: origin points elsewhere; Fix remote repairs it.
const STATUS_REMOTE_MISMATCH = "remote-mismatch";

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
  const add = () => setAdding(true);
  useCommands("team-repos", [{ id: "add-repo", title: "Add repo…", group: COMMAND_GROUPS.actions, write: true, run: add }]);
  return (
    <div className="space-y-4">
      <PendingChanges changes={changes} />
      <TeamToolbar>
        <Button write onClick={add}>
          Add repo…
        </Button>
        {/* Like the TUI's c: every chosen repo without a checkout. */}
        <JobButton
          kind={JOB_CLONE}
          path={folder.root}
          start={() => startClone(folder.root)}
          runningLabel="Cloning…"
          command={{ id: "clone", title: "Clone chosen repos", group: COMMAND_GROUPS.actions }}
        >
          Clone chosen repos
        </JobButton>
      </TeamToolbar>
      <DataTable
        headers={["", "Name", "Branch", "Description", "Status", "Detail", ""]}
        empty="No repos in hearth.toml."
        rows={groupRepos(repos).map((line): DataRow => {
          // A group's title is only a title: it does not collapse and has no actions.
          if (line.kind === "group") {
            return {
              key: `group:${line.group}`,
              variant: "group",
              cells: [
                null,
                <span className="font-medium">{line.group}</span>,
                null,
                <Muted>group of {line.members.length}</Muted>,
                null,
                null,
                null,
              ],
            };
          }
          const repo = line.item;
          return {
            key: repo.name,
            cells: [
              <ChangeMark kind={changeKind(changes, "repos", repo.name)} />,
              <span className={line.grouped ? "pl-4" : "font-medium"}>{repo.name}</span>,
              <Muted mono>{repo.branch}</Muted>,
              <span className="flex items-start gap-1">
                {repo.description === "" ? <Muted>none</Muted> : <span className="break-words">{repo.description}</span>}
                <Button small variant="quiet" write onClick={() => setDescribing(repo)} ariaLabel={`Edit description of ${repo.name}`}>
                  Edit
                </Button>
              </span>,
              <StatusBadge status={repo.status} />,
              <Muted>{repo.detail}</Muted>,
              <span className="flex items-center gap-1">
                {repo.status === STATUS_REMOTE_MISMATCH && (
                  <JobButton
                    small
                    variant="quiet"
                    kind={JOB_FIX_REMOTE}
                    path={folder.root}
                    target={repo.name}
                    start={() => startFixRemote(folder.root, repo.name)}
                    runningLabel="Fixing…"
                    ariaLabel={`Fix remote of ${repo.name}`}
                  >
                    Fix remote
                  </JobButton>
                )}
                <RemoveButton name={repo.name} remove={() => removeRepo(folder.root, repo.name)} onRemoved={folder.apply}>
                  <RemoveText name={repo.name} kept={pathOf(repo.name)} />
                </RemoveButton>
              </span>,
            ],
          };
        })}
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
        <p className="text-muted">
          The checkout at <code className="font-mono text-xs">{kept}</code> is not touched; delete it yourself if you
          no longer need it.
        </p>
      )}
    </>
  );
}
