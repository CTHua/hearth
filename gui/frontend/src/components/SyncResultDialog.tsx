import Badge from "./Badge";
import Button from "./Button";
import DataTable from "./DataTable";
import Modal from "./Modal";
import ProblemBanner from "./ProblemBanner";
import Section from "./Section";
import { SYNC_OK, SYNC_PARTIAL } from "../lib/api";
import type { SyncItem, SyncResult } from "../lib/api";

export interface SyncResultDialogProps {
  result: SyncResult;
  /** Set when some failures can be fixed by syncing again with force. */
  onForce?: () => void;
  onClose: () => void;
}

function title(status: string): string {
  if (status === SYNC_OK) return "Sync finished";
  if (status === SYNC_PARTIAL) return "Sync partly failed";
  return "Sync failed";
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

/** What the last sync did: counts, warnings and every failure. */
export default function SyncResultDialog({ result, onForce, onClose }: SyncResultDialogProps) {
  const done = result.done ?? [];
  const skipped = result.skipped ?? [];
  const warnings = result.warnings ?? [];
  const failures = result.failures ?? [];
  return (
    <Modal
      title={title(result.status)}
      onClose={onClose}
      wide
      footer={
        <>
          {onForce !== undefined && (
            <Button variant="danger" onClick={onForce}>
              Force…
            </Button>
          )}
          <Button variant="primary" onClick={onClose} autoFocus>
            Close
          </Button>
        </>
      }
    >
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
                <span className="whitespace-pre-wrap break-words">{failure.message}</span>,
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
