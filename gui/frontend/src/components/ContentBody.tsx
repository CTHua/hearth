import HomeView from "./HomeView";
import type { HomeTab } from "./HomeView";
import MachineView from "./MachineView";
import ProblemBanner from "./ProblemBanner";
import ProjectView from "./ProjectView";
import Spinner from "./Spinner";
import { MODE_HOME, MODE_PROJECT } from "../lib/api";
import type { FolderSnapshot, MachineSnapshot, Problem } from "../lib/api";

export type Content =
  | { kind: "folder"; snapshot: FolderSnapshot }
  | { kind: "machine"; snapshot: MachineSnapshot }
  | { kind: "error"; error: Problem };

export interface ContentBodyProps {
  /** null while the first read of a new selection is running. */
  content: Content | null;
  tab: HomeTab;
  onTab: (tab: HomeTab) => void;
}

export default function ContentBody({ content, tab, onTab }: ContentBodyProps) {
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
        <div className="space-y-3 px-5 py-4">
          <ProblemBanner problem={content.error} />
          <p className="text-xs text-neutral-500">
            Pick another folder from the list, or fix the problem and press Refresh.
          </p>
        </div>
      );
    case "machine":
      return <MachineView machine={content.snapshot} />;
    case "folder": {
      const snapshot = content.snapshot;
      if (snapshot.mode === MODE_HOME && snapshot.home !== null) {
        return <HomeView home={snapshot.home} tab={tab} onTab={onTab} />;
      }
      if (snapshot.mode === MODE_PROJECT && snapshot.project !== null) {
        return <ProjectView project={snapshot.project} />;
      }
      return (
        <div className="px-5 py-4">
          <ProblemBanner problem={{ category: "internal", message: `unknown folder mode "${snapshot.mode}"` }} />
        </div>
      );
    }
  }
}
