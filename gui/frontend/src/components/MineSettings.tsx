import { useId } from "react";
import JobButton from "./JobButton";
import { JOB_DETECT, setAgent, setProtocol, startDetectProtocol } from "../lib/api";
import type { FolderSnapshot, Mine, Outcome } from "../lib/api";
import { COMMAND_GROUPS } from "../lib/command-context";
import { useFolder } from "../lib/folder-context";
import { useJobBusy } from "../lib/job-context";
import { lockable } from "../lib/lockable";

// giturl.SSH and giturl.HTTPS; Detect runs as a job and saves what it finds.
const PROTOCOLS = ["ssh", "https"];

export interface MineSettingsProps {
  mine: Mine;
  busy: boolean;
  /** Runs a write; unsynced marks the folder as having changes no sync applied. */
  choose: (call: (root: string) => Promise<Outcome<FolderSnapshot>>, unsynced: boolean) => void;
}

const INPUT = "accent-accent aria-disabled:cursor-not-allowed aria-disabled:opacity-50";
const LABEL = "text-xs font-medium uppercase tracking-wide text-muted";

/** The protocol and agent choices at the top of Mine. */
export default function MineSettings({ mine, busy: writing, choose }: MineSettingsProps) {
  const folder = useFolder();
  const jobBusy = useJobBusy();
  const busy = writing || jobBusy;
  const protocolName = useId();
  const agents = mine.agents ?? [];
  const available = mine.availableAgents ?? [];
  // Agents chosen in the personal file but unknown to this build still show.
  const agentNames = [...available, ...agents.filter((agent) => !available.includes(agent))];

  return (
    <div className="grid grid-cols-[max-content_1fr] items-center gap-x-6 gap-y-2 rounded-md border border-line bg-raised px-4 py-3">
      <span className={LABEL} id={`${protocolName}-label`}>
        Protocol
      </span>
      <span role="radiogroup" aria-labelledby={`${protocolName}-label`} className="flex flex-wrap items-center gap-4">
        {PROTOCOLS.map((protocol) => (
          <label key={protocol} className="inline-flex cursor-pointer items-center gap-1.5">
            <input
              type="radio"
              name={protocolName}
              value={protocol}
              checked={mine.protocol === protocol}
              {...lockable(busy)}
              // Protocol is not a sync choice; the TUI does not mark it unsynced either.
              onChange={() => {
                if (!busy) choose((root) => setProtocol(root, protocol), false);
              }}
              className={INPUT}
            />
            {protocol}
          </label>
        ))}
        {mine.protocol === "" && <span className="text-muted">not set · detect from the repo URLs</span>}
        <JobButton
          small
          kind={JOB_DETECT}
          path={folder.root}
          start={() => startDetectProtocol(folder.root)}
          runningLabel="Detecting…"
          command={{ id: "detect", title: "Detect protocol", group: COMMAND_GROUPS.actions }}
        >
          Detect
        </JobButton>
      </span>
      <span className={LABEL}>Agents</span>
      <span className="flex flex-wrap items-center gap-4">
        {agentNames.length === 0 && <span className="text-muted">none</span>}
        {agentNames.map((agent) => {
          const on = agents.includes(agent);
          return (
            <label key={agent} className="inline-flex cursor-pointer items-center gap-1.5">
              <input
                type="checkbox"
                checked={on}
                {...lockable(busy)}
                onChange={() => {
                  if (!busy) choose((root) => setAgent(root, agent, !on), true);
                }}
                className={INPUT}
              />
              {agent}
            </label>
          );
        })}
      </span>
    </div>
  );
}
