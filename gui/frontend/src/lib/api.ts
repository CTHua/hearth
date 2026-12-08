// The only module that talks to the generated Wails bindings. Components
// import the DTO types and the calls from here.
import { DesktopService } from "../../bindings/github.com/CTHua/hearth/gui";
import type {
  CatalogSkill,
  Folder,
  FolderSnapshot,
  HomeSnapshot,
  MachineSnapshot,
  Mine,
  MineMCP,
  MineRepo,
  MineSkill,
  MineSubagent,
  Problem,
  ProjectSkill,
  ProjectSnapshot,
  RegisteredProject,
  Result,
  StoreVersion,
  Team,
  TeamChange,
  TeamMCP,
  TeamRepo,
  TeamSkill,
} from "../../bindings/github.com/CTHua/hearth/gui/backend";

export type {
  CatalogSkill,
  Folder,
  FolderSnapshot,
  HomeSnapshot,
  MachineSnapshot,
  Mine,
  MineMCP,
  MineRepo,
  MineSkill,
  MineSubagent,
  Problem,
  ProjectSkill,
  ProjectSnapshot,
  RegisteredProject,
  StoreVersion,
  Team,
  TeamChange,
  TeamMCP,
  TeamRepo,
  TeamSkill,
};

export const MODE_HOME = "home";
export const MODE_PROJECT = "project";

export type Outcome<T> = { ok: true; data: T } | { ok: false; error: Problem };

// Failures of the bridge itself (not a categorized backend error) are shown
// with the same category the backend uses for uncategorized errors.
const INTERNAL = "internal";

// fallback stands in for a null payload, which Go sends for a nil slice.
async function settle<T>(call: () => PromiseLike<Result<T | null>>, fallback?: T): Promise<Outcome<T>> {
  try {
    const result = await call();
    if (result.error) {
      return { ok: false, error: result.error };
    }
    const data = result.data ?? fallback;
    if (data === null || data === undefined) {
      return { ok: false, error: { category: INTERNAL, message: "empty response" } };
    }
    return { ok: true, data };
  } catch (err) {
    const message = err instanceof Error ? err.message : String(err);
    return { ok: false, error: { category: INTERNAL, message } };
  }
}

/** Asks for a folder; an empty string means the dialog was cancelled. */
export function pickFolder(): Promise<Outcome<string>> {
  return settle(() => DesktopService.PickFolder());
}

/** Reads a folder and records it in the recent list. */
export function openFolder(path: string): Promise<Outcome<FolderSnapshot>> {
  return settle(() => DesktopService.OpenFolder(path));
}

/** Reads a folder again without touching the recent list. */
export function readFolder(path: string): Promise<Outcome<FolderSnapshot>> {
  return settle(() => DesktopService.ReadFolder(path));
}

export function readMachine(): Promise<Outcome<MachineSnapshot>> {
  return settle(() => DesktopService.ReadMachine());
}

/** The sidebar rows, and why some registered projects could not be listed. */
export interface FolderListing {
  folders: Folder[];
  problems: Problem[];
}

/** Fails only when the recent list itself cannot be read. */
export async function listFolders(): Promise<Outcome<FolderListing>> {
  const outcome = await settle(() => DesktopService.ListFolders());
  if (!outcome.ok) return outcome;
  return { ok: true, data: { folders: outcome.data.folders ?? [], problems: outcome.data.problems ?? [] } };
}

export function removeRecent(path: string): Promise<Outcome<boolean>> {
  return settle(() => DesktopService.RemoveRecent(path));
}
