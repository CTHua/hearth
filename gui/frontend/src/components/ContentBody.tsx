import Button from "./Button";
import HomeView from "./HomeView";
import type { HomeTab } from "./HomeView";
import MachineView from "./MachineView";
import Notice from "./Notice";
import ProblemBanner from "./ProblemBanner";
import ProjectView from "./ProjectView";
import Spinner from "./Spinner";
import UpgradeControl from "./UpgradeControl";
import { MODE_HOME, MODE_PROJECT } from "../lib/api";
import type { FolderSnapshot, MachineSnapshot, Problem, UpgradeChange, UpgradeResult } from "../lib/api";

export type Content =
  | { kind: "folder"; snapshot: FolderSnapshot }
  | { kind: "machine"; snapshot: MachineSnapshot }
  /**
   * upgradeChanges is the plan that can repair a config too old to load;
   * root is that Home Repo's root, or "" when unknown.
   */
  | { kind: "error"; error: Problem; upgradeChanges: UpgradeChange[]; root: string };

export interface ContentBodyProps {
  /** null while the first read of a new selection is running. */
  content: Content | null;
  /** The selected path, for the Upgrade button when the folder did not load. */
  path: string | null;
  tab: HomeTab;
  onTab: (tab: HomeTab) => void;
  /** Problems only on Mine or in a personal project; reset when another folder is shown. */
  problemsOnly: boolean;
  onProblemsOnly: (on: boolean) => void;
  /** The open folder has saved choices that no sync applied. */
  unsynced: boolean;
  /** Set after an upgrade that rewrote files to commit. */
  commitHint: string | null;
  onDismissHint: () => void;
  onUpgraded: (result: UpgradeResult) => void;
  /** A write was saved but the view could not be read again. */
  savedProblem: Problem | null;
  onRefresh: () => void;
}

export default function ContentBody(props: ContentBodyProps) {
  const { savedProblem, onRefresh } = props;
  return (
    <>
      {savedProblem !== null && (
        <Notice
          tone="error"
          action={
            <Button small onClick={onRefresh}>
              Refresh
            </Button>
          }
        >
          Saved, but the view could not be refreshed: [{savedProblem.category}] {savedProblem.message}
        </Notice>
      )}
      <Body {...props} />
    </>
  );
}

function Body({
  content,
  path,
  tab,
  onTab,
  problemsOnly,
  onProblemsOnly,
  unsynced,
  commitHint,
  onDismissHint,
  onUpgraded,
}: ContentBodyProps) {
  if (content === null) {
    return (
      <div className="flex flex-1 items-center justify-center">
        <Spinner label="Loading…" />
      </div>
    );
  }
  switch (content.kind) {
    case "error":
      return (
        <div className="space-y-3 px-8 py-4">
          <ProblemBanner problem={content.error} />
          {content.upgradeChanges.length > 0 && path !== null ? (
            <div className="flex items-center gap-3">
              {/* Upgrade must name the root, not the subdirectory that was opened. */}
              <UpgradeControl
                path={content.root !== "" ? content.root : path}
                changes={content.upgradeChanges}
                onUpgraded={onUpgraded}
              />
              <p className="text-xs text-muted">Upgrade rewrites the old files after you confirm the list.</p>
            </div>
          ) : (
            <p className="text-xs text-muted">
              Pick another folder from the list, or fix the problem and press Refresh.
            </p>
          )}
        </div>
      );
    case "machine":
      return <MachineView machine={content.snapshot} />;
    case "folder":
      return (
        <>
          {unsynced && <Notice tone="warn">Changes not synced. Press Sync to apply them.</Notice>}
          {commitHint !== null && (
            <Notice tone="accent" onDismiss={onDismissHint}>
              Upgraded. {capitalize(commitHint)}.
            </Notice>
          )}
          {content.snapshot.upgradeProblem !== null && (
            <div className="space-y-1 border-b border-line px-8 py-2">
              <p className="text-xs text-muted">Could not check whether this Home Repo needs an upgrade:</p>
              <ProblemBanner problem={content.snapshot.upgradeProblem} tone="warn" />
            </div>
          )}
          <FolderView
            snapshot={content.snapshot}
            tab={tab}
            onTab={onTab}
            problemsOnly={problemsOnly}
            onProblemsOnly={onProblemsOnly}
          />
        </>
      );
  }
}

// The backend's hint is a sentence fragment, "commit … and open a PR".
function capitalize(text: string): string {
  return text.charAt(0).toUpperCase() + text.slice(1);
}

interface FolderViewProps {
  snapshot: FolderSnapshot;
  tab: HomeTab;
  onTab: (tab: HomeTab) => void;
  problemsOnly: boolean;
  onProblemsOnly: (on: boolean) => void;
}

function FolderView({ snapshot, tab, onTab, problemsOnly, onProblemsOnly }: FolderViewProps) {
  if (snapshot.mode === MODE_HOME && snapshot.home !== null) {
    return (
      <HomeView home={snapshot.home} tab={tab} onTab={onTab} problemsOnly={problemsOnly} onProblemsOnly={onProblemsOnly} />
    );
  }
  if (snapshot.mode === MODE_PROJECT && snapshot.project !== null) {
    return <ProjectView project={snapshot.project} problemsOnly={problemsOnly} onProblemsOnly={onProblemsOnly} />;
  }
  return (
    <div className="px-8 py-4">
      <ProblemBanner problem={{ category: "internal", message: `unknown folder mode "${snapshot.mode}"` }} />
    </div>
  );
}
