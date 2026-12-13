import { useEffect, useState } from "react";
import Badge from "./Badge";
import Button from "./Button";
import Modal from "./Modal";
import OutputLines from "./OutputLines";
import WriteProblem from "./WriteProblem";
import Spinner from "./Spinner";
import {
  JOB_CLONE,
  JOB_DETECT,
  JOB_FIX_REMOTE,
  JOB_INTERRUPTED,
  JOB_PRUNE,
  JOB_SYNC_ALL,
  JOB_SYNC_HOME,
  JOB_SYNC_PROJECT,
  SYNC_FAILED,
  SYNC_OK,
  SYNC_PARTIAL,
} from "../lib/api";
import type { JobResult, Problem } from "../lib/api";
import { requestCancel } from "../lib/cancel";
import { baseName } from "../lib/format";
import type { Tone } from "../lib/format";
import { useJobTracker, useJobView } from "../lib/job-context";
import type { JobView } from "../lib/job-tracker";

const KIND_LABELS: Record<string, string> = {
  [JOB_CLONE]: "Clone",
  [JOB_FIX_REMOTE]: "Fix remote",
  [JOB_DETECT]: "Detect protocol",
  [JOB_SYNC_HOME]: "Sync",
  [JOB_SYNC_PROJECT]: "Sync",
  [JOB_SYNC_ALL]: "Sync all projects",
  [JOB_PRUNE]: "Prune store",
};

const STATUS: Record<string, { label: string; tone: Tone }> = {
  [SYNC_OK]: { label: "done", tone: "ok" },
  [SYNC_PARTIAL]: { label: "partial", tone: "warn" },
  [SYNC_FAILED]: { label: "failed", tone: "error" },
  [JOB_INTERRUPTED]: { label: "interrupted", tone: "muted" },
};

function title(view: JobView): string {
  const label = KIND_LABELS[view.kind] ?? "Action";
  return view.path === "" ? label : `${label} · ${baseName(view.path)}`;
}

/** The bottom panel with the current or last job's output. */
export default function OutputPanel() {
  const view = useJobView();
  const [open, setOpen] = useState(false);

  // A new job opens the panel; closing it stays closed until the next one.
  useEffect(() => {
    if (view.jobId > 0 && view.running) setOpen(true);
  }, [view.jobId, view.running]);

  if (view.jobId === 0) return null;
  // seq counts every line of the job from 1, so a gap before the first kept
  // line is the number of lines dropped (the backend keeps the last 5000).
  const hidden = view.truncated && view.lines.length > 0 ? view.lines[0].seq - 1 : 0;
  return (
    <section aria-label="Output panel" className="flex shrink-0 flex-col border-t border-neutral-300 bg-white">
      <PanelBar view={view} open={open} onToggle={() => setOpen(!open)} />
      {open && (
        <div className="flex h-56 flex-col">
          <OutputLines lines={view.lines} hidden={hidden} />
          <PanelEnd view={view} />
        </div>
      )}
    </section>
  );
}

interface PanelBarProps {
  view: JobView;
  open: boolean;
  onToggle: () => void;
}

function PanelBar({ view, open, onToggle }: PanelBarProps) {
  const status = view.result === null ? undefined : STATUS[view.result.status];
  return (
    <div className="flex items-center gap-2 px-3 py-1.5">
      <button
        type="button"
        onClick={onToggle}
        aria-expanded={open}
        className="flex min-w-0 flex-1 items-center gap-2 rounded text-left text-xs font-medium text-neutral-700 focus-visible:outline-2 focus-visible:outline-blue-500"
      >
        <span aria-hidden className="w-3 text-neutral-500">
          {open ? "▾" : "▸"}
        </span>
        <span className="truncate" title={view.path}>
          {title(view)}
        </span>
        {view.running && <Spinner label={view.cancelling ? "cancelling…" : "running"} />}
        {status !== undefined && <Badge tone={status.tone}>{status.label}</Badge>}
      </button>
      {view.running && <CancelButton view={view} />}
      {view.result !== null && view.result.sync !== null && <ResultButton result={view.result} />}
    </div>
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

// Also reaches a result recovered from JobState after a reload, and its Force.
function ResultButton({ result }: { result: JobResult }) {
  const tracker = useJobTracker();
  return (
    <Button small onClick={() => tracker.showResult(result)}>
      View result
    </Button>
  );
}

function PanelEnd({ view }: { view: JobView }) {
  if (view.running && view.cancelling) {
    return (
      <p className="border-t border-neutral-200 px-4 py-1.5 text-xs text-neutral-600">
        Cancelling… An MCP or subagent step that already started finishes first.
      </p>
    );
  }
  const result = view.result;
  if (result === null) return null;
  if (result.status === JOB_INTERRUPTED) {
    return (
      <p className="border-t border-neutral-200 px-4 py-1.5 text-xs text-neutral-600">
        Cancelled. Work finished before the cancel is kept.
      </p>
    );
  }
  // A sync reports each failure in its result dialog; its problem is only the exit status.
  const problem = result.sync === null ? result.problem : null;
  if (problem === null) return null;
  return (
    <p className="border-t border-red-200 bg-red-50 px-4 py-1.5 text-xs text-red-800 whitespace-pre-wrap break-words">
      <code className="mr-2 font-mono font-semibold">{problem.category}</code>
      {problem.message}
    </p>
  );
}
