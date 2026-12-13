import { useRef, useState } from "react";
import Badge from "./Badge";
import Button from "./Button";
import ConfirmDialog from "./ConfirmDialog";
import DataTable from "./DataTable";
import Modal from "./Modal";
import Notice from "./Notice";
import Spinner from "./Spinner";
import WriteProblem from "./WriteProblem";
import { JOB_PRUNE, prunePreview, startPrune } from "../lib/api";
import type { Problem, PrunePlan } from "../lib/api";
import { COMMAND_GROUPS, useCommands, useMounted, usePalette } from "../lib/command-context";
import { formatBytes } from "../lib/format";
import { useJobTracker } from "../lib/job-context";

type Step =
  | { kind: "closed" }
  | { kind: "problem"; problem: Problem }
  | { kind: "empty" }
  | { kind: "confirm"; plan: PrunePlan; changed: boolean };

/** Prune store: a dry run first, then a confirm listing what goes. */
export default function PruneControl() {
  const tracker = useJobTracker();
  const palette = usePalette();
  const mounted = useMounted();
  const [step, setStep] = useState<Step>({ kind: "closed" });
  const [reading, setReading] = useState(false);
  // The confirm turned into a new list; ConfirmDialog's close must not end it.
  const replanned = useRef(false);

  const preview = async () => {
    setReading(true);
    const outcome = await prunePreview();
    // The user left This machine while the dry run read: nothing to show here.
    if (!mounted()) return;
    setReading(false);
    // The palette may have been opened again while the dry run read; it
    // closes in the same render that shows the dialog, so the two never stack.
    palette.close();
    if (!outcome.ok) {
      setStep({ kind: "problem", problem: outcome.error });
      return;
    }
    const empty = (outcome.data.candidates ?? []).length === 0;
    setStep(empty ? { kind: "empty" } : { kind: "confirm", plan: outcome.data, changed: false });
  };

  const start = () => void preview();
  // The button is disabled while the dry run reads; the command is not listed then.
  useCommands(
    "prune",
    reading ? [] : [{ id: "prune", title: "Prune store…", group: COMMAND_GROUPS.actions, write: true, run: start }],
  );

  const confirm = async (plan: PrunePlan): Promise<Problem | null> => {
    const expected = plan.candidates ?? [];
    const outcome = await tracker.start(() => startPrune(expected), { kind: JOB_PRUNE, path: "" });
    if (!outcome.ok) return outcome.error;
    const next = outcome.data.plan;
    if (outcome.data.planChanged && next !== null) {
      // Nothing was deleted: ask again with the list as it is now.
      replanned.current = true;
      const empty = (next.candidates ?? []).length === 0;
      setStep(empty ? { kind: "empty" } : { kind: "confirm", plan: next, changed: true });
    }
    return null;
  };

  const close = () => {
    if (replanned.current) {
      replanned.current = false;
      return;
    }
    setStep({ kind: "closed" });
  };

  return (
    <>
      <Button write disabled={reading} onClick={start}>
        {reading ? <Spinner /> : null}
        Prune store…
      </Button>
      {step.kind === "problem" && <ProblemDialog problem={step.problem} onClose={close} />}
      {step.kind === "empty" && <EmptyDialog onClose={close} />}
      {step.kind === "confirm" && (
        <ConfirmDialog
          title="Prune the shared store?"
          confirmLabel="Prune"
          danger
          wide
          onConfirm={() => confirm(step.plan)}
          onClose={close}
        >
          <PlanBody plan={step.plan} changed={step.changed} />
        </ConfirmDialog>
      )}
    </>
  );
}

function PlanBody({ plan, changed }: { plan: PrunePlan; changed: boolean }) {
  const candidates = plan.candidates ?? [];
  return (
    <>
      {changed && (
        <div className="-mx-4 -mt-3">
          <Notice tone="warn">The list changed since it was shown; nothing was removed. Check it again.</Notice>
        </div>
      )}
      <p>These unused store checkouts and their untracked files are removed:</p>
      <DataTable
        headers={["Path", "Size", ""]}
        rows={candidates.map((candidate) => ({
          key: candidate.path,
          cells: [
            <span className="break-all font-mono text-xs">{candidate.path}</span>,
            <span className="whitespace-nowrap tabular-nums">{formatBytes(candidate.bytes)}</span>,
            candidate.modified ? <Badge tone="warn">modified</Badge> : null,
          ],
        }))}
      />
      <p className="text-muted">
        {candidates.length} {candidates.length === 1 ? "checkout" : "checkouts"} · {formatBytes(plan.totalBytes)} in
        total
      </p>
    </>
  );
}

function EmptyDialog({ onClose }: { onClose: () => void }) {
  return (
    <Modal
      title="Nothing to prune"
      onClose={onClose}
      footer={
        <Button variant="primary" onClick={onClose} autoFocus>
          Close
        </Button>
      }
    >
      <p>Every checkout in the shared store is pinned or linked in a registered worktree.</p>
    </Modal>
  );
}

function ProblemDialog({ problem, onClose }: { problem: Problem; onClose: () => void }) {
  return (
    <Modal
      title="Could not check the store"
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
