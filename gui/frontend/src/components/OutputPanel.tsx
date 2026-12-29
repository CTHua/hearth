import { useEffect, useState } from "react";
import Button from "./Button";
import { ChevronIcon } from "./Icons";
import Modal from "./Modal";
import OutputLines from "./OutputLines";
import WriteProblem from "./WriteProblem";
import {
  JOB_CLONE,
  JOB_DETECT,
  JOB_FIX_REMOTE,
  JOB_DISCONNECTED,
  JOB_INTERRUPTED,
  JOB_PRUNE,
  JOB_SYNC_ALL,
  JOB_SYNC_HOME,
  JOB_SYNC_PROJECT,
  SYNC_FAILED,
  SYNC_OK,
  SYNC_PARTIAL,
  startSyncJob,
} from "../lib/api";
import type { JobResult, Problem } from "../lib/api";
import { requestCancel } from "../lib/cancel";
import { COMMAND_GROUPS, useCommands, useMounted, usePalette } from "../lib/command-context";
import type { Command } from "../lib/commands";
import { forceOffer } from "../lib/force-offer";
import { baseName } from "../lib/format";
import { useJobTracker, useJobView } from "../lib/job-context";
import type { JobView } from "../lib/job-tracker";
import { MACHINE_TAB, sameRoot } from "../lib/open-tabs";
import { shortcutLabel } from "../lib/shortcuts";

const KIND_LABELS: Record<string, string> = {
  [JOB_CLONE]: "Clone",
  [JOB_FIX_REMOTE]: "Fix remote",
  [JOB_DETECT]: "Detect protocol",
  [JOB_SYNC_HOME]: "Sync",
  [JOB_SYNC_PROJECT]: "Sync",
  [JOB_SYNC_ALL]: "Sync all projects",
  [JOB_PRUNE]: "Prune store",
};

type ChipTone = "run" | "ok" | "bad" | "off";

const CHIP_TONES: Record<ChipTone, string> = {
  run: "bg-sync-bg text-sync",
  ok: "bg-ok-bg text-ok",
  bad: "bg-bad-bg text-bad",
  off: "bg-off-bg text-off",
};

const STATUS: Record<string, { label: string; tone: ChipTone }> = {
  [SYNC_OK]: { label: "ok", tone: "ok" },
  [SYNC_PARTIAL]: { label: "partial", tone: "bad" },
  [SYNC_FAILED]: { label: "failed", tone: "bad" },
  [JOB_INTERRUPTED]: { label: "cancelled", tone: "off" },
  // The SSH connection dropped; the remote job runs on and its outcome is unknown.
  [JOB_DISCONNECTED]: { label: "connection lost", tone: "bad" },
};

function title(view: JobView): string {
  if (view.jobId === 0) return "Output";
  const label = KIND_LABELS[view.kind] ?? "Action";
  return view.path === "" ? label : `${label} · ${baseName(view.path)}`;
}

/** The job belongs to the tab on screen; one without a folder, such as Sync all projects, to This machine. */
function belongsTo(view: JobView, activeTab: string | null): boolean {
  if (activeTab === null) return false;
  return view.path === "" ? activeTab === MACHINE_TAB : sameRoot(activeTab, view.path);
}

export interface OutputPanelProps {
  /** The highlighted tab; null while a folder that has no tab yet is being opened. */
  activeTab: string | null;
}

/**
 * The current or last job's output. One element at every width (see
 * .app-output in index.css): a right column from 1280px, below that a bottom
 * panel that collapses to its header row. Only CSS moves it, so the log and
 * its scroll position survive a resize.
 */
export default function OutputPanel({ activeTab }: OutputPanelProps) {
  const view = useJobView();
  const [open, setOpen] = useState(false);

  // A new job opens the panel; closing it stays closed until the next one.
  useEffect(() => {
    if (view.jobId > 0 && view.running) setOpen(true);
  }, [view.jobId, view.running]);

  // seq counts every line of the job from 1, so a gap before the first kept
  // line is the number of lines dropped (the backend keeps the last 5000).
  const hidden = view.truncated && view.lines.length > 0 ? view.lines[0].seq - 1 : 0;
  return (
    <section aria-label="Output panel" className="app-output flex min-h-0 flex-col border-t border-line bg-surface">
      <PanelBar view={view} listed={belongsTo(view, activeTab)} open={open} onToggle={() => setOpen(!open)} />
      <div className={`output-body min-h-0 flex-1 flex-col gap-2 px-4 pb-4 ${open ? "flex" : "is-collapsed flex"}`}>
        {view.jobId === 0 ? (
          <p className="px-1 text-[12.5px] text-muted">No job has run in this session.</p>
        ) : (
          <>
            <div className="output-log flex min-h-0 flex-col">
              <OutputLines lines={view.lines} hidden={hidden} />
            </div>
            <PanelEnd view={view} />
          </>
        )}
      </div>
    </section>
  );
}

interface PanelBarProps {
  view: JobView;
  /** The command palette lists the result's actions too. */
  listed: boolean;
  open: boolean;
  onToggle: () => void;
}

function PanelBar({ view, listed, open, onToggle }: PanelBarProps) {
  const result = view.result;
  return (
    <div className="flex flex-wrap items-center gap-2 px-4 py-3">
      <button
        type="button"
        onClick={onToggle}
        aria-expanded={open}
        aria-label={open ? "Collapse output" : "Expand output"}
        className="output-toggle flex size-6 shrink-0 items-center justify-center rounded-md text-muted hover:bg-sunken hover:text-ink focus-visible:outline-2 focus-visible:outline-accent"
      >
        <ChevronIcon size={14} open={open} />
      </button>
      <h2 className="min-w-0 truncate font-display text-[16px] font-semibold tracking-tight text-ink" title={view.path}>
        {title(view)}
      </h2>
      <StatusChip view={view} />
      <div className="ml-auto flex items-center gap-2">
        {view.running && <CancelButton view={view} />}
        {result !== null && <ResultActions view={view} result={result} listed={listed} />}
      </div>
    </div>
  );
}

function StatusChip({ view }: { view: JobView }) {
  let chip: { label: string; tone: ChipTone } | undefined;
  if (view.running) chip = { label: view.cancelling ? "cancelling…" : "running", tone: "run" };
  else if (view.result !== null) chip = STATUS[view.result.status];
  if (chip === undefined) return null;
  return (
    <span
      role="status"
      className={`shrink-0 whitespace-nowrap rounded-full px-2.5 py-0.5 font-mono text-[12px] font-medium ${CHIP_TONES[chip.tone]}`}
    >
      {chip.label}
    </span>
  );
}

function CancelButton({ view }: { view: JobView }) {
  const tracker = useJobTracker();
  const [problem, setProblem] = useState<Problem | null>(null);

  const cancel = async () => {
    setProblem(null);
    const failed = await requestCancel(tracker, view.jobId);
    setProblem(failed);
  };
  // Not a write: it must work while the job runs. Gone while cancelling, like the button.
  useCommands(
    "output-cancel",
    view.cancelling
      ? []
      : [
          {
            id: "cancel",
            title: "Cancel job",
            group: COMMAND_GROUPS.app,
            write: false,
            shortcut: shortcutLabel("cancel"),
            run: () => void cancel(),
          },
        ],
  );

  return (
    <>
      <Button small onClick={() => void cancel()} disabled={view.cancelling}>
        {view.cancelling ? "Cancelling…" : "Cancel"}
      </Button>
      {problem !== null && (
        <Modal
          title="Could not cancel"
          onClose={() => setProblem(null)}
          footer={
            <Button variant="primary" onClick={() => setProblem(null)} autoFocus>
              Close
            </Button>
          }
        >
          <WriteProblem problem={problem} />
        </Modal>
      )}
    </>
  );
}

interface ResultActionsProps {
  view: JobView;
  result: JobResult;
  listed: boolean;
}

// View result also reaches a result recovered from JobState after a reload.
// Force… opens the Force dialog with the result's own targets while it is
// fresh; once a job or a write has run since, Sync again plans afresh.
function ResultActions({ view, result, listed }: ResultActionsProps) {
  const tracker = useJobTracker();
  const palette = usePalette();
  const mounted = useMounted();
  const [problem, setProblem] = useState<Problem | null>(null);
  const offer = forceOffer(result, view.fresh);

  const syncAgain = async () => {
    setProblem(null);
    const { kind, path } = result;
    const outcome = await tracker.start(() => startSyncJob(kind, path, []), { kind, path });
    if (outcome.ok || !mounted()) return;
    // The palette may have been opened again while the start call was on its way.
    palette.close();
    setProblem(outcome.error);
  };
  const force = () => tracker.showResult(result, "force");
  const again = () => void syncAgain();
  const viewResult = () => tracker.showResult(result);

  // The same actions as the buttons below, listed only while each is shown and
  // the job's own tab is: the panel's title names the folder, the palette does not.
  const commands: Command[] = [];
  if (offer?.kind === "force") {
    commands.push({ id: "force", title: "Force…", group: COMMAND_GROUPS.actions, write: true, run: force });
  }
  if (offer?.kind === "sync-again") {
    commands.push({ id: "sync-again", title: "Sync again", group: COMMAND_GROUPS.actions, write: true, run: again });
  }
  if (result.sync !== null) {
    commands.push({ id: "view-result", title: "View result", group: COMMAND_GROUPS.actions, write: false, run: viewResult });
  }
  useCommands("output-result", listed ? commands : []);

  return (
    <>
      {offer?.kind === "force" && (
        <Button small variant="danger" write onClick={force}>
          Force…
        </Button>
      )}
      {offer?.kind === "sync-again" && (
        <Button small write onClick={again}>
          Sync again
        </Button>
      )}
      {result.sync !== null && (
        <Button small onClick={viewResult}>
          View result
        </Button>
      )}
      {problem !== null && (
        <Modal
          title="Could not start"
          onClose={() => setProblem(null)}
          footer={
            <Button variant="primary" onClick={() => setProblem(null)} autoFocus>
              Close
            </Button>
          }
        >
          <WriteProblem problem={problem} />
        </Modal>
      )}
    </>
  );
}

function PanelEnd({ view }: { view: JobView }) {
  if (view.running && view.cancelling) {
    return (
      <p className="px-1 text-xs text-muted">Cancelling… An MCP or subagent step that already started finishes first.</p>
    );
  }
  const result = view.result;
  if (result === null) return null;
  if (result.status === JOB_INTERRUPTED) {
    return <p className="px-1 text-xs text-muted">Cancelled. Work finished before the cancel is kept.</p>;
  }
  // A sync reports each failure in its result dialog; its problem is only the exit status.
  const problem = result.sync === null ? result.problem : null;
  if (problem === null) return null;
  return (
    <p className="rounded-[10px] border border-bad/25 bg-bad-bg px-3 py-2 text-xs text-bad whitespace-pre-wrap break-words">
      <code className="mr-2 font-mono font-medium">{problem.category}</code>
      {problem.message}
    </p>
  );
}
