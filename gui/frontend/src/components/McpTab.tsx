import { useState } from "react";
import AddMcpDialog from "./AddMcpDialog";
import Button from "./Button";
import ChangeMark from "./ChangeMark";
import DataTable from "./DataTable";
import Muted from "./Muted";
import PendingChanges from "./PendingChanges";
import RemoveButton from "./RemoveButton";
import TeamToolbar from "./TeamToolbar";
import { removeMCP } from "../lib/api";
import type { HomeSnapshot, TeamMCP } from "../lib/api";
import { TEAM_FILE } from "../lib/brand";
import { COMMAND_GROUPS, useCommands } from "../lib/command-context";
import { useFolder } from "../lib/folder-context";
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
  const folder = useFolder();
  const [adding, setAdding] = useState(false);
  const servers = home.team.mcp ?? [];
  const changes = home.changes ?? [];
  const add = () => setAdding(true);
  useCommands("team-mcp", [{ id: "add-mcp", title: "Add MCP server…", group: COMMAND_GROUPS.actions, write: true, run: add }]);
  return (
    <div className="space-y-4">
      <PendingChanges changes={changes} />
      <TeamToolbar>
        <Button write onClick={add}>Add MCP server…</Button>
      </TeamToolbar>
      <DataTable
        headers={["", "Name", "Transport", "Command / URL", "Env", ""]}
        empty="No MCP servers in hearth.toml."
        rows={servers.map((server) => ({
          key: server.name,
          cells: [
            <ChangeMark kind={changeKind(changes, "mcp", server.name)} />,
            <span className="font-medium">{server.name}</span>,
            <Muted>{server.transport}</Muted>,
            <Muted mono>{target(server)}</Muted>,
            <Muted mono>{(server.envNames ?? []).join(", ")}</Muted>,
            <RemoveButton name={server.name} remove={() => removeMCP(folder.root, server.name)} onRemoved={folder.apply}>
              <p>
                Remove MCP server <span className="font-medium">{server.name}</span> from {TEAM_FILE}; the next sync
                removes it from the agents' files.
              </p>
            </RemoveButton>,
          ],
        }))}
      />
      <p className="text-xs text-muted">
        Secrets are stored as variable names only. On or off for yourself is on Mine.
      </p>
      {adding && <AddMcpDialog onClose={() => setAdding(false)} />}
    </div>
  );
}
