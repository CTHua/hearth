import Badge from "./Badge";
import Button from "./Button";
import DataTable from "./DataTable";
import Modal from "./Modal";
import ProblemBanner from "./ProblemBanner";
import Section from "./Section";
import WriteProblem from "./WriteProblem";
import JobRoot from "./JobRoot";
import { JOB_CLONE, JOB_FIX_REMOTE, JOB_INTERRUPTED, JOB_SYNC_ALL, SYNC_OK, SYNC_PARTIAL } from "../lib/api";
import type { Problem, SyncItem, SyncResult } from "../lib/api";

export interface SyncResultDialogProps {
  result: SyncResult;
  /** The job kind, for the title: a sync, Clone or Fix remote. */
  kind: string;
  /** The job's folder root; "" for Sync all projects. */
  path: string;
  /** The job was started from the Force dialog; whether it forced is result.forced. */
  forceRequested?: boolean;
  /** Set when some failures can be fixed by syncing again with force. */
  onForce?: () => void;
  /**
   * Set instead of onForce on a result shown again later: its force targets
   * may be stale, so a plain sync finds the current ones first.
   */
  onSyncAgain?: () => void;
  /** Why Sync again could not start. */
  problem?: Problem | null;
  onClose: () => void;
}

const ACTIONS: Record<string, string> = {
  [JOB_CLONE]: "Clone",
  [JOB_FIX_REMOTE]: "Fix remote",
  [JOB_SYNC_ALL]: "Sync all projects",
};

function title(kind: string, status: string): string {
  const action = ACTIONS[kind] ?? "Sync";
  if (status === SYNC_OK) return `${action} finished`;
  if (status === SYNC_PARTIAL) return `${action} partly failed`;
  if (status === JOB_INTERRUPTED) return `${action} cancelled`;
  return `${action} failed`;
}

function ItemList({ items }: { items: SyncItem[] }) {
  return (
    <ul className="flex flex-wrap gap-1">
      {items.map((item, i) => (
        <li key={i}>
          <Badge tone="muted">
            {item.kind} {item.name}
          </Badge>
        </li>
      ))}
    </ul>
  );
}

/** A Force whose confirmed list no longer matched: the job ran a normal sync only. */
function PlanChanged({ left, canForce }: { left: number; canForce: boolean }) {
  const paths = `${left} path${left === 1 ? "" : "s"}`;
  const next = canForce ? "; Force again to review the new list." : ".";
  return (
    <div role="status" className="space-y-1 rounded-md border border-amber-200 bg-amber-50 px-3 py-2 text-amber-900">
      <p className="font-medium">The list changed since you confirmed it. Nothing was forced.</p>
      <p>
        {left > 0
          ? `A normal sync ran instead. Force would change ${paths}${next}`
          : "A normal sync ran instead, and nothing is left to force."}
      </p>
    </div>
  );
}

/**
 * The forced pass ran but the run did not end ok. It may have failed before
 * changing anything, so no path is claimed as replaced.
 */
function ForceRan({ status }: { status: string }) {
  const detail =
    status === JOB_INTERRUPTED
      ? "Some confirmed paths may have changed; the run was then cancelled."
      : "Some confirmed paths may have changed; see the failures below.";
  return (
    <div role="status" className="space-y-1 rounded-md border border-amber-200 bg-amber-50 px-3 py-2 text-amber-900">
      <p className="font-medium">Force ran.</p>
      <p>{detail}</p>
    </div>
  );
}

/**
 * Some failure leaves unclear what Force would replace, so it is not offered.
 * notForced: Force was asked for and its forced pass did not run.
 */
function ForceBlocked({ reason, notForced }: { reason: string; notForced: boolean }) {
  return (
    <div role="status" className="space-y-1 rounded-md border border-amber-200 bg-amber-50 px-3 py-2 text-amber-900">
      <p className="font-medium">
        {notForced ? "Nothing was forced: Force is not available for this result." : "Force is not available for this result."}
      </p>
      {reason !== "" && <p>{reason}</p>}
      <p>Fix the other errors listed below first; once they are gone, a sync shows what Force would change.</p>
    </div>
  );
}

/** What the last sync did: counts, warnings and every failure. */
export default function SyncResultDialog({
  result,
  kind,
  path,
  forceRequested = false,
  onForce,
  onSyncAgain,
  problem = null,
  onClose,
}: SyncResultDialogProps) {
  const done = result.done ?? [];
  const skipped = result.skipped ?? [];
  const warnings = result.warnings ?? [];
  const failures = result.failures ?? [];
  return (
    <Modal
      title={title(kind, result.status)}
      onClose={onClose}
      wide
      footer={
        <>
          {onForce !== undefined && (
            <Button variant="danger" write onClick={onForce}>
              {result.planChanged ? "Force again…" : "Force…"}
            </Button>
          )}
          {onSyncAgain !== undefined && (
            <Button write onClick={onSyncAgain}>
              Sync again
            </Button>
          )}
          <Button variant="primary" onClick={onClose} autoFocus>
            Close
          </Button>
        </>
      }
    >
      <JobRoot path={path} />
      {problem !== null && <WriteProblem problem={problem} />}
      {result.forced && result.status !== SYNC_OK && <ForceRan status={result.status} />}
      {result.forceBlocked && (
        <ForceBlocked reason={result.forceBlockedReason} notForced={forceRequested && !result.forced} />
      )}
      {result.planChanged && (
        <PlanChanged left={(result.forceTargets ?? []).length} canForce={onForce !== undefined} />
      )}
      {onSyncAgain !== undefined && (
        <p className="text-neutral-600">
          This result is from an earlier run. Sync again to see what Force would change now.
        </p>
      )}
      <p>
        <span className="font-medium">{done.length}</span> done · <span className="font-medium">{skipped.length}</span>{" "}
        skipped · <span className={failures.length > 0 ? "font-medium text-red-700" : "font-medium"}>{failures.length}</span>{" "}
        failed
      </p>
      {failures.length > 0 && (
        <Section title="Failures" aside={failures.length}>
          <DataTable
            headers={["Name", "Category", "Message"]}
            rows={failures.map((failure, i) => ({
              key: `${i}`,
              cells: [
                // Short names such as .mcp.json stay on one line; a long path still wraps.
                <span className="inline-block min-w-24 break-all font-medium">{failure.name}</span>,
                <code className="font-mono text-[11px] font-semibold text-red-700">{failure.category}</code>,
                // Store paths and git commands have no break points; wrap them anywhere.
                <span className="whitespace-pre-wrap [overflow-wrap:anywhere]">{failure.message}</span>,
              ],
            }))}
          />
        </Section>
      )}
      {warnings.length > 0 && (
        <Section title="Warnings" aside={warnings.length}>
          <ul className="space-y-1 rounded-md border border-amber-200 bg-amber-50 px-3 py-2 text-amber-900">
            {warnings.map((warning, i) => (
              <li key={i} className="whitespace-pre-wrap break-words">
                {warning}
              </li>
            ))}
          </ul>
        </Section>
      )}
      {done.length > 0 && (
        <Section title="Done" aside={done.length}>
          <ItemList items={done} />
        </Section>
      )}
      {skipped.length > 0 && (
        <Section title="Skipped" aside={skipped.length}>
          <ItemList items={skipped} />
        </Section>
      )}
      {result.snapshotProblem !== null && (
        <div className="space-y-1">
          <p className="text-xs text-neutral-500">The folder could not be read again after the sync:</p>
          <ProblemBanner problem={result.snapshotProblem} tone="warn" />
        </div>
      )}
    </Modal>
  );
}
