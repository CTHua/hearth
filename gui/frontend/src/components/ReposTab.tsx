import ChangeMark from "./ChangeMark";
import DataTable from "./DataTable";
import Muted from "./Muted";
import PendingChanges from "./PendingChanges";
import StatusBadge from "./StatusBadge";
import type { HomeSnapshot } from "../lib/api";
import { changeKind } from "../lib/team-changes";

export interface ReposTabProps {
  home: HomeSnapshot;
}

export default function ReposTab({ home }: ReposTabProps) {
  const repos = home.team.repos ?? [];
  const changes = home.changes ?? [];
  return (
    <div className="space-y-4">
      <PendingChanges changes={changes} />
      <DataTable
        headers={["", "Name", "Branch", "Status", "Detail"]}
        empty="No repos in hearth.toml."
        rows={repos.map((repo) => ({
          key: repo.name,
          cells: [
            <ChangeMark kind={changeKind(changes, "repos", repo.name)} />,
            <span className="font-medium">{repo.name}</span>,
            <Muted mono>{repo.branch}</Muted>,
            <StatusBadge status={repo.status} />,
            <Muted>{repo.detail}</Muted>,
          ],
        }))}
      />
    </div>
  );
}
