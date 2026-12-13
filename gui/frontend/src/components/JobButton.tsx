import { useId, useState } from "react";
import type { ReactNode } from "react";
import Button from "./Button";
import type { ButtonVariant } from "./Button";
import Modal from "./Modal";
import Spinner from "./Spinner";
import WriteProblem from "./WriteProblem";
import type { JobStarted, Outcome, Problem } from "../lib/api";
import { useCommands, useMounted, usePalette } from "../lib/command-context";
import type { Command } from "../lib/commands";
import { useJobRunning, useJobTracker } from "../lib/job-context";

export interface JobButtonProps {
  children: ReactNode;
  /** Shown with a spinner while this job runs, such as "Syncing…". */
  runningLabel: string;
  kind: string;
  /** Passed to the job; "" for jobs of This machine. */
  path: string;
  /** What within path the job acts on; only the button of that target shows runningLabel. */
  target?: string;
  start: () => Promise<Outcome<JobStarted>>;
  variant?: ButtonVariant;
  small?: boolean;
  ariaLabel?: string;
  /** Lists this button in the command palette; running the command clicks it. */
  command?: JobCommand;
}

/** How a JobButton shows in the command palette; it is always a write. */
export type JobCommand = Pick<Command, "id" | "title" | "group" | "shortcut" | "keywords">;

/** Starts a long-running action; its output goes to the panel, a refused start to a dialog. */
export default function JobButton({
  children,
  runningLabel,
  kind,
  path,
  target,
  start,
  variant = "default",
  small = false,
  ariaLabel,
  command,
}: JobButtonProps) {
  const tracker = useJobTracker();
  const palette = usePalette();
  const mounted = useMounted();
  const running = useJobRunning([kind], path, target);
  const [problem, setProblem] = useState<Problem | null>(null);

  const click = async () => {
    const outcome = await tracker.start(start, { kind, path, target });
    if (outcome.ok || !mounted()) return;
    // The palette may have been opened again while the start call was on its way.
    palette.close();
    setProblem(outcome.error);
  };
  const source = `job-button:${useId()}`;
  useCommands(source, command === undefined ? [] : [{ ...command, write: true, run: () => void click() }]);

  return (
    <>
      <Button variant={variant} small={small} write onClick={() => void click()} ariaLabel={ariaLabel}>
        {running ? <Spinner /> : null}
        {running ? runningLabel : children}
      </Button>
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
