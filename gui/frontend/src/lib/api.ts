// The only module that talks to the generated Wails bindings. Components
// import the DTO types and the calls from here.
import { Events } from "@wailsio/runtime";
import { AppCloseRequested, JobDone, JobLine as JobLineEvent } from "../../bindings/events";
import { DesktopService } from "../../bindings/github.com/CTHua/hearth/gui";
import type {
  CatalogSkill,
  Folder,
  FolderSnapshot,
  ForceTarget,
  HomeSnapshot,
  JobLine,
  JobResult,
  JobStarted,
  JobState,
  MachineSnapshot,
  MCPForm,
  Mine,
  MineMCP,
  MineRepo,
  MineSkill,
  MineSubagent,
  Problem,
  ProjectSkill,
  ProjectSnapshot,
  PruneCandidate,
  PrunePlan,
  RegisteredProject,
  RepoForm,
  Result,
  SkillForm,
  StoreVersion,
  SyncFailure,
  SyncItem,
  SyncPreview,
  SyncPreviewItem,
  SyncResult,
  Team,
  TeamChange,
  TeamMCP,
  TeamRepo,
  TeamSkill,
  UpgradeChange,
  UpgradeResult,
} from "../../bindings/github.com/CTHua/hearth/internal/backend";

export type {
  CatalogSkill,
  Folder,
  FolderSnapshot,
  ForceTarget,
  HomeSnapshot,
  JobLine,
  JobResult,
  JobStarted,
  JobState,
  MachineSnapshot,
  MCPForm,
  Mine,
  MineMCP,
  MineRepo,
  MineSkill,
  MineSubagent,
  Problem,
  ProjectSkill,
  ProjectSnapshot,
  PruneCandidate,
  PrunePlan,
  RegisteredProject,
  RepoForm,
  SkillForm,
  StoreVersion,
  SyncFailure,
  SyncItem,
  SyncPreview,
  SyncPreviewItem,
  SyncResult,
  Team,
  TeamChange,
  TeamMCP,
  TeamRepo,
  TeamSkill,
  UpgradeChange,
  UpgradeResult,
};

export const MODE_HOME = "home";
export const MODE_PROJECT = "project";

// Values of SyncResult.status and ForceTarget.action (gui/backend/sync.go).
export const SYNC_OK = "ok";
export const SYNC_PARTIAL = "partial";
export const SYNC_FAILED = "failed";
// JobResult.status (and SyncResult.status) of a cancelled job.
export const JOB_INTERRUPTED = "interrupted";

// JobResult.kind (gui/backend/jobs.go).
export const JOB_CLONE = "clone";
export const JOB_FIX_REMOTE = "fix-remote";
export const JOB_DETECT = "detect-protocol";
export const JOB_SYNC_HOME = "sync-home";
export const JOB_SYNC_PROJECT = "sync-project";
export const JOB_SYNC_ALL = "sync-all";
export const JOB_PRUNE = "prune";

// SyncItem.kind of a worktree that Sync all projects synced; its name is the worktree root.
export const ITEM_PROJECT = "project";

// Problem.category of a write refused because a job holds the slot.
export const CATEGORY_LOCKED = "locked";

/**
 * A call's result. saved on a failure means the write itself went through
 * and only reading the folder again failed: the change must not be resent.
 */
export type Outcome<T> = { ok: true; data: T } | { ok: false; error: Problem; saved: boolean };

// gui/backend: a write, sync or upgrade against a folder whose root moved
// since the view was read.
export const MSG_FOLDER_CHANGED = "folder changed since it was opened; refresh";

/**
 * A folder read. A Home Repo whose config is too old also carries the
 * upgrade plan and its root, which may differ from the opened path (a
 * subdirectory); root is "" when the backend sent none.
 */
export type FolderOutcome =
  | { ok: true; data: FolderSnapshot }
  | { ok: false; error: Problem; upgradeChanges: UpgradeChange[]; root: string };

// Failures of the bridge itself (not a categorized backend error) are shown
// with the same category the backend uses for uncategorized errors.
const INTERNAL = "internal";

function bridgeProblem(err: unknown): Problem {
  const message = err instanceof Error ? err.message : String(err);
  return { category: INTERNAL, message };
}

// fallback stands in for a null payload, which Go sends for a nil slice.
async function settle<T>(call: () => PromiseLike<Result<T | null>>, fallback?: T): Promise<Outcome<T>> {
  try {
    const result = await call();
    if (result.error) {
      return { ok: false, error: result.error, saved: result.saved };
    }
    const data = result.data ?? fallback;
    if (data === null || data === undefined) {
      return { ok: false, error: { category: INTERNAL, message: "empty response" }, saved: false };
    }
    return { ok: true, data };
  } catch (err) {
    return { ok: false, error: bridgeProblem(err), saved: false };
  }
}

// Like settle, but keeps the upgrade plan the backend sends next to a load error.
async function settleFolder(call: () => PromiseLike<Result<FolderSnapshot>>): Promise<FolderOutcome> {
  try {
    const result = await call();
    if (result.error) {
      return {
        ok: false,
        error: result.error,
        upgradeChanges: result.data?.upgradeChanges ?? [],
        root: result.data?.root ?? "",
      };
    }
    if (result.data === null) {
      return { ok: false, error: { category: INTERNAL, message: "empty response" }, upgradeChanges: [], root: "" };
    }
    return { ok: true, data: result.data };
  } catch (err) {
    return { ok: false, error: bridgeProblem(err), upgradeChanges: [], root: "" };
  }
}

/** Asks for a folder; an empty string means the dialog was cancelled. */
export function pickFolder(): Promise<Outcome<string>> {
  return settle(() => DesktopService.PickFolder());
}

/** Reads a folder and records it in the recent list. */
export function openFolder(path: string): Promise<FolderOutcome> {
  return settleFolder(() => DesktopService.OpenFolder(path));
}

/** Reads a folder again without touching the recent list. */
export function readFolder(path: string): Promise<FolderOutcome> {
  return settleFolder(() => DesktopService.ReadFolder(path));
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

// Writes. Each returns the snapshot read again after the write.

export type FolderWrite = Promise<Outcome<FolderSnapshot>>;
export type MachineWrite = Promise<Outcome<MachineSnapshot>>;

export function setProtocol(path: string, protocol: string): FolderWrite {
  return settle(() => DesktopService.SetProtocol(path, protocol));
}

export function setAgent(path: string, name: string, on: boolean): FolderWrite {
  return settle(() => DesktopService.SetAgent(path, name, on));
}

export function setRepoChoice(path: string, name: string, on: boolean): FolderWrite {
  return settle(() => DesktopService.SetRepoChoice(path, name, on));
}

/** A repo group's switch: several choices in one write. Off takes only chosen names, on only names not chosen. */
export function setRepoChoices(path: string, names: string[], on: boolean): FolderWrite {
  return settle(() => DesktopService.SetRepoChoices(path, names, on));
}

/** A whole group is turned on or off by passing every member's name. */
export function setSkills(path: string, names: string[], on: boolean): FolderWrite {
  return settle(() => DesktopService.SetSkills(path, names, on));
}

export function setMCP(path: string, name: string, on: boolean): FolderWrite {
  return settle(() => DesktopService.SetMCP(path, name, on));
}

export function setSubagent(path: string, name: string, on: boolean): FolderWrite {
  return settle(() => DesktopService.SetSubagent(path, name, on));
}

export function addRepo(path: string, form: RepoForm): FolderWrite {
  return settle(() => DesktopService.AddRepo(path, form));
}

export function removeRepo(path: string, name: string): FolderWrite {
  return settle(() => DesktopService.RemoveRepo(path, name));
}

/** An empty description clears it. */
export function describeRepo(path: string, name: string, description: string): FolderWrite {
  return settle(() => DesktopService.DescribeRepo(path, name, description));
}

export function addSkill(path: string, form: SkillForm): FolderWrite {
  return settle(() => DesktopService.AddSkill(path, form));
}

/** "group/member" removes one member of a group. */
export function removeSkill(path: string, name: string): FolderWrite {
  return settle(() => DesktopService.RemoveSkill(path, name));
}

/** A blank commit moves the pin to the remote's HEAD. */
export function updateSkill(path: string, name: string, commit: string): FolderWrite {
  return settle(() => DesktopService.UpdateSkill(path, name, commit));
}

export function addMCP(path: string, form: MCPForm): FolderWrite {
  return settle(() => DesktopService.AddMCP(path, form));
}

export function removeMCP(path: string, name: string): FolderWrite {
  return settle(() => DesktopService.RemoveMCP(path, name));
}

export function setProjectSkills(path: string, names: string[], on: boolean): FolderWrite {
  return settle(() => DesktopService.SetProjectSkills(path, names, on));
}

export function pinProjectSkill(path: string, name: string, commit: string): FolderWrite {
  return settle(() => DesktopService.PinProjectSkill(path, name, commit));
}

export function unpinProjectSkill(path: string, name: string): FolderWrite {
  return settle(() => DesktopService.UnpinProjectSkill(path, name));
}

export function addCatalogSkill(form: SkillForm): MachineWrite {
  return settle(() => DesktopService.AddCatalogSkill(form));
}

export function updateCatalogSkill(name: string, commit: string): MachineWrite {
  return settle(() => DesktopService.UpdateCatalogSkill(name, commit));
}

export function removeCatalogSkill(name: string): MachineWrite {
  return settle(() => DesktopService.RemoveCatalogSkill(name));
}

export function removeProject(path: string): MachineWrite {
  return settle(() => DesktopService.RemoveProject(path));
}

// Long-running actions. Each starts a job and returns its id at once; the
// output arrives as job:line events and the result as one job:done event.

/** The new job's id. Zero with planChanged: a prune that started nothing. */
export type JobStart = Promise<Outcome<JobStarted>>;

export function startClone(path: string): JobStart {
  return settle(() => DesktopService.StartClone(path));
}

export function startFixRemote(path: string, name: string): JobStart {
  return settle(() => DesktopService.StartFixRemote(path, name));
}

export function startDetectProtocol(path: string): JobStart {
  return settle(() => DesktopService.StartDetectProtocol(path));
}

/**
 * Syncs one folder; mode picks the Home Repo or the personal project sync.
 * confirmed is empty for a normal sync. For Force it is the list the user
 * confirmed: the job forces only when the current targets equal it, and
 * otherwise ends with sync.planChanged and the current list.
 */
export function startSync(mode: string, path: string, confirmed: ForceTarget[]): JobStart {
  if (mode === MODE_HOME) return settle(() => DesktopService.StartSyncHome(path, confirmed));
  return settle(() => DesktopService.StartSyncProject(path, confirmed));
}

export function startSyncAll(confirmed: ForceTarget[]): JobStart {
  return settle(() => DesktopService.StartSyncAll(confirmed));
}

/** Runs a sync job of kind (JOB_SYNC_HOME, JOB_SYNC_PROJECT or JOB_SYNC_ALL) again. */
export function startSyncJob(kind: string, path: string, confirmed: ForceTarget[]): JobStart {
  if (kind === JOB_SYNC_ALL) return startSyncAll(confirmed);
  return startSync(kind === JOB_SYNC_HOME ? MODE_HOME : MODE_PROJECT, path, confirmed);
}

/** A dry run: what a prune would remove now. */
export function prunePreview(): Promise<Outcome<PrunePlan>> {
  return settle(() => DesktopService.PrunePreview());
}

/** An offline read: what a sync of path would change now. mode is MODE_HOME or MODE_PROJECT. */
export function previewSync(mode: string, path: string): Promise<Outcome<SyncPreview>> {
  if (mode === MODE_HOME) return settle(() => DesktopService.PreviewSyncHome(path));
  return settle(() => DesktopService.PreviewSyncProject(path));
}

/** expected is the list the user confirmed; a different list comes back as plan with planChanged. */
export function startPrune(expected: PruneCandidate[]): JobStart {
  return settle(() => DesktopService.StartPrune(expected));
}

/** The current or last job, with its retained lines. */
export async function jobState(): Promise<Outcome<JobState>> {
  try {
    return { ok: true, data: await DesktopService.JobState() };
  } catch (err) {
    return { ok: false, error: bridgeProblem(err), saved: false };
  }
}

/**
 * data is false when that job is no longer running (it ended, or another job
 * is current). A failed bridge call is an error; the job then runs on.
 */
export async function cancelJob(id: number): Promise<Outcome<boolean>> {
  try {
    return { ok: true, data: await DesktopService.CancelJob(id) };
  } catch (err) {
    return { ok: false, error: bridgeProblem(err), saved: false };
  }
}

/** Quits the app; the backend cancels a running job and waits for it first. */
export function closeWindow(): Promise<void> {
  return DesktopService.CloseWindow();
}

/** Each returns the function that unsubscribes. */
export function onJobLine(handle: (line: JobLine) => void): () => void {
  return Events.On(JobLineEvent, (event) => handle(event.data));
}

export function onJobDone(handle: (result: JobResult) => void): () => void {
  return Events.On(JobDone, (event) => handle(event.data));
}

/** The window's close button; the backend already kept the window open. */
export function onCloseRequested(handle: () => void): () => void {
  return Events.On(AppCloseRequested, () => handle());
}

/** expected is the list the user confirmed; a different plan comes back with planChanged and writes nothing. */
export function upgrade(path: string, expected: UpgradeChange[]): Promise<Outcome<UpgradeResult>> {
  return settle(() => DesktopService.Upgrade(path, expected));
}
