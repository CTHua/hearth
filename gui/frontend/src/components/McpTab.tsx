import ChangeMark from "./ChangeMark";
import DataTable from "./DataTable";
import Muted from "./Muted";
import PendingChanges from "./PendingChanges";
import type { HomeSnapshot, TeamMCP } from "../lib/api";
import { changeKind } from "../lib/team-changes";

const TRANSPORT_STDIO = "stdio";

export interface McpTabProps {
  home: HomeSnapshot;
}

function target(server: TeamMCP): string {
  if (server.transport === TRANSPORT_STDIO) {
    return [server.command, ...(server.args ?? [])].join(" ");
  }
  return server.url;
}

export default function McpTab({ home }: McpTabProps) {
  const servers = home.team.mcp ?? [];
  const changes = home.changes ?? [];
  return (
    <div className="space-y-4">
      <PendingChanges changes={changes} />
      <DataTable
        headers={["", "Name", "Transport", "Command / URL", "Env"]}
        empty="No MCP servers in hearth.toml."
        rows={servers.map((server) => ({
          key: server.name,
          cells: [
            <ChangeMark kind={changeKind(changes, "mcp", server.name)} />,
            <span className="font-medium">{server.name}</span>,
            <Muted>{server.transport}</Muted>,
            <Muted mono>{target(server)}</Muted>,
            <Muted mono>{(server.envNames ?? []).join(", ")}</Muted>,
          ],
        }))}
      />
      <p className="text-xs text-neutral-500">
        Secrets are stored as variable names only. On or off for yourself is on Mine.
      </p>
    </div>
  );
}
