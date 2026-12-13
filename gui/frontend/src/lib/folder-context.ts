import { createContext, useContext } from "react";
import type { FolderSnapshot, MachineSnapshot, Problem } from "./api";

/** What the views of an open folder need to write and show the result. */
export interface FolderActions {
  /** The folder's root, passed to every write. */
  root: string;
  /** Shows a snapshot a write returned, unless the user has moved on. */
  apply: (snapshot: FolderSnapshot) => void;
  /**
   * Records a saved choice that no sync has applied yet. The app clears the
   * mark when a sync of this folder (or Sync all projects) ends with ok.
   */
  markUnsynced: () => void;
  /** Reads the sidebar list again, such as after a project got registered. */
  refreshFolders: () => void;
}

export const FolderContext = createContext<FolderActions | null>(null);

export function useFolder(): FolderActions {
  const actions = useContext(FolderContext);
  if (actions === null) throw new Error("useFolder outside FolderContext");
  return actions;
}

/** Window-wide actions, available to every view and dialog. */
export interface AppActions {
  /** Reads the selected folder or This machine again. */
  refresh: () => void;
  /** A write was saved, but the view could not be read again afterwards. */
  reportSaved: (problem: Problem) => void;
  /**
   * Runs a choice write and the marking after it; a close request waits for
   * it, so it decides on the marks that write adds.
   */
  holdClose: (work: () => Promise<void>) => Promise<void>;
}

export const AppContext = createContext<AppActions | null>(null);

export function useApp(): AppActions {
  const actions = useContext(AppContext);
  if (actions === null) throw new Error("useApp outside AppContext");
  return actions;
}

/** The same for This machine. */
export interface MachineActions {
  apply: (snapshot: MachineSnapshot) => void;
  refreshFolders: () => void;
}

export const MachineContext = createContext<MachineActions | null>(null);

export function useMachine(): MachineActions {
  const actions = useContext(MachineContext);
  if (actions === null) throw new Error("useMachine outside MachineContext");
  return actions;
}
