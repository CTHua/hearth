import { useState } from "react";
import type { ReactNode } from "react";
import Button from "./Button";
import type { ButtonVariant } from "./Button";
import Modal from "./Modal";
import Spinner from "./Spinner";
import WriteProblem from "./WriteProblem";
import type { JobStarted, Outcome, Problem } from "../lib/api";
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
}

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
}: JobButtonProps) {
  const tracker = useJobTracker();
  const running = useJobRunning([kind], path, target);
  const [problem, setProblem] = useState<Problem | null>(null);

  const click = async () => {
    const outcome = await tracker.start(start, { kind, path, target });
    if (!outcome.ok) setProblem(outcome.error);
  };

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
