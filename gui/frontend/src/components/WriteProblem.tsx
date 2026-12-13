import Button from "./Button";
import ProblemBanner from "./ProblemBanner";
import { MSG_FOLDER_CHANGED } from "../lib/api";
import type { Problem } from "../lib/api";
import { useApp } from "../lib/folder-context";

export interface WriteProblemProps {
  problem: Problem;
}

/** Why a write was refused; offers Refresh when the folder changed under the view. */
export default function WriteProblem({ problem }: WriteProblemProps) {
  const app = useApp();
  const stale = problem.message === MSG_FOLDER_CHANGED;
  return (
    <ProblemBanner
      problem={problem}
      action={
        stale ? (
          <Button small onClick={app.refresh}>
            Refresh
          </Button>
        ) : undefined
      }
    />
  );
}
