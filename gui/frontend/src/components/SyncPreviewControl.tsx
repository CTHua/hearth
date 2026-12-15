import { useState } from "react";
import Badge from "./Badge";
import Button from "./Button";
import ConfirmDialog from "./ConfirmDialog";
import DataTable from "./DataTable";
import Modal from "./Modal";
import Spinner from "./Spinner";
import WriteProblem from "./WriteProblem";
import { JOB_SYNC_HOME, JOB_SYNC_PROJECT, MODE_HOME, previewSync, startSync } from "../lib/api";
import type { Problem, SyncPreview } from "../lib/api";
import { COMMAND_GROUPS, useCommands, useMounted, usePalette } from "../lib/command-context";
import { useFolder } from "../lib/folder-context";
import type { Tone } from "../lib/format";
import { useJobTracker } from "../lib/job-context";

// SyncPreviewItem.status values (sync --check words); unknown ones show as warn.
const STATUS_TONES: Record<string, Tone> = {
  clone: "accent",
  create: "accent",
  update: "accent",
  overwrite: "warn",
  delete: "error",
  "hand-edited": "warn",
  conflict: "warn",
  "symlink-blocked": "error",
  invalid: "error",
};

type Step =
  | { kind: "closed" }
  | { kind: "problem"; problem: Problem }
  | { kind: "empty"; unchanged: number }
  | { kind: "confirm"; preview: SyncPreview };

export interface SyncPreviewControlProps {
  /** MODE_HOME or MODE_PROJECT; picks the Home Repo or the personal project preview and sync. */
  mode: string;
}

/** Preview sync: an offline read of what a sync would change, then a confirm that starts it. */
export default function SyncPreviewControl({ mode }: SyncPreviewControlProps) {
  const folder = useFolder();
  const tracker = useJobTracker();
  const palette = usePalette();
  const mounted = useMounted();
  const [step, setStep] = useState<Step>({ kind: "closed" });
  const [reading, setReading] = useState(false);

  const preview = async () => {
    setReading(true);
    const outcome = await previewSync(mode, folder.root);
    // The user left this folder while the preview read: nothing to show here.
    if (!mounted()) return;
    setReading(false);
    // The palette may have been opened again while the preview read; it
    // closes in the same render that shows the dialog, so the two never stack.
    palette.close();
    if (!outcome.ok) {
      setStep({ kind: "problem", problem: outcome.error });
      return;
    }
    const empty = (outcome.data.items ?? []).length === 0;
    setStep(empty ? { kind: "empty", unchanged: outcome.data.unchanged } : { kind: "confirm", preview: outcome.data });
  };

  const start = () => void preview();
  // A plain read: usable while a job runs. Not listed while the preview reads.
  useCommands(
    "sync-preview",
    reading
      ? []
      : [{ id: "sync-preview", title: "Preview sync…", group: COMMAND_GROUPS.actions, write: false, run: start }],
  );

  const confirm = async (): Promise<Problem | null> => {
    const outcome = await tracker.start(() => startSync(mode, folder.root, []), {
      kind: mode === MODE_HOME ? JOB_SYNC_HOME : JOB_SYNC_PROJECT,
      path: folder.root,
    });
    return outcome.ok ? null : outcome.error;
  };

  const close = () => setStep({ kind: "closed" });

  return (
    <>
      <Button disabled={reading} onClick={start}>
        {reading ? <Spinner /> : null}
        Preview sync…
      </Button>
      {step.kind === "problem" && <ProblemDialog problem={step.problem} onClose={close} />}
      {step.kind === "empty" && <EmptyDialog unchanged={step.unchanged} onClose={close} />}
      {step.kind === "confirm" && (
        <ConfirmDialog
          title="Sync would change these paths"
          confirmLabel="Sync"
          wide
          onConfirm={confirm}
          onClose={close}
        >
          <PreviewBody preview={step.preview} home={mode === MODE_HOME} />
        </ConfirmDialog>
      )}
    </>
  );
}

function unchangedLine(unchanged: number): string {
  return `${unchanged} ${unchanged === 1 ? "path" : "paths"} unchanged`;
}

function PreviewBody({ preview, home }: { preview: SyncPreview; home: boolean }) {
  const items = preview.items ?? [];
  return (
    <>
      <DataTable
        headers={["Status", "Path", "Note"]}
        rows={items.map((item) => ({
          key: `${item.status}:${item.path}`,
          cells: [
            <Badge tone={STATUS_TONES[item.status] ?? "warn"}>{item.status}</Badge>,
            <span className="break-all font-mono text-xs">{item.path}</span>,
            <span className="text-xs text-muted">{item.note}</span>,
          ],
        }))}
      />
      {preview.unchanged > 0 && <p>{unchangedLine(preview.unchanged)}</p>}
      <p className="text-muted">
        Offline preview: sync still fetches, so clones and skill pin updates can fail on network or access errors.{" "}
        {home
          ? "Hand-edited files are skipped; sync offers Force afterwards."
          : "Modified store checkouts are skipped; if nothing else blocks the sync, it offers Force afterwards."}
      </p>
    </>
  );
}

function EmptyDialog({ unchanged, onClose }: { unchanged: number; onClose: () => void }) {
  return (
    <Modal
      title="Already up to date"
      onClose={onClose}
      footer={
        <Button variant="primary" onClick={onClose} autoFocus>
          Close
        </Button>
      }
    >
      <p>Sync would not change anything here.</p>
      {unchanged > 0 && <p className="text-muted">{unchangedLine(unchanged)}</p>}
    </Modal>
  );
}

function ProblemDialog({ problem, onClose }: { problem: Problem; onClose: () => void }) {
  return (
    <Modal
      title="Could not preview the sync"
      onClose={onClose}
      footer={
        <Button variant="primary" onClick={onClose} autoFocus>
          Close
        </Button>
      }
    >
      <WriteProblem problem={problem} />
    </Modal>
  );
}
