import { Fragment, useCallback, useEffect, useRef, useState } from "react";
import ClosePrompt from "./components/ClosePrompt";
import type { UnsyncedFolder } from "./components/ClosePrompt";
import ContentBody from "./components/ContentBody";
import type { Content } from "./components/ContentBody";
import ContentHeader from "./components/ContentHeader";
import EmptyState from "./components/EmptyState";
import type { HomeTab } from "./components/HomeView";
import JobButton from "./components/JobButton";
import JobResults from "./components/JobResults";
import OutputPanel from "./components/OutputPanel";
import PruneControl from "./components/PruneControl";
import Sidebar from "./components/Sidebar";
import SyncControl from "./components/SyncControl";
import UpgradeControl from "./components/UpgradeControl";
import {
  CATEGORY_LOCKED,
  ITEM_PROJECT,
  JOB_SYNC_ALL,
  JOB_SYNC_HOME,
  JOB_SYNC_PROJECT,
  MODE_HOME,
  SYNC_OK,
  closeWindow,
  jobState,
  listFolders,
  onCloseRequested,
  onJobDone,
  onJobLine,
  openFolder,
  pickFolder,
  readFolder,
  readMachine,
  removeRecent,
  startSyncAll,
} from "./lib/api";
import type {
  Folder,
  FolderOutcome,
  FolderSnapshot,
  JobResult,
  MachineSnapshot,
  Outcome,
  Problem,
  UpgradeResult,
} from "./lib/api";
import { AppContext, FolderContext, MachineContext } from "./lib/folder-context";
import type { AppActions, FolderActions, MachineActions } from "./lib/folder-context";
import { baseName } from "./lib/format";
import { JobContext } from "./lib/job-context";
import { JobTracker } from "./lib/job-tracker";

// Dispatched on window in dev mode, where no native window can be closed
// (server mode in a browser): stands in for app:close-requested.
const DEV_CLOSE_EVENT = "dev:close-requested";

type Selection = { kind: "folder"; path: string } | { kind: "machine" };

// "open" records the folder in the recent list; "read" only reads it again.
type LoadHow = "open" | "read";

export default function App() {
  const [folders, setFolders] = useState<Folder[]>([]);
  const [sidebarProblem, setSidebarProblem] = useState<Problem | null>(null);
  const [selection, setSelection] = useState<Selection | null>(null);
  const [content, setContent] = useState<Content | null>(null);
  const [loading, setLoading] = useState(false);
  const [tab, setTab] = useState<HomeTab>("mine");
  // The last successful open could not update the recent list.
  const [historyProblem, setHistoryProblem] = useState<Problem | null>(null);
  // Registered projects that could not be listed; the other rows still show.
  const [listProblems, setListProblems] = useState<Problem[]>([]);
  // Folder roots with saved choices that no successful sync has applied, and
  // each one's mode for syncing it before close. Kept for the session only,
  // like the TUI's.
  const [unsynced, setUnsynced] = useState<ReadonlyMap<string, string>>(new Map());
  const [closing, setClosing] = useState(false);
  const [tracker] = useState(() => new JobTracker());
  // What to commit after an upgrade changed shared files.
  const [commitHint, setCommitHint] = useState<string | null>(null);
  // A write was saved but the view could not be read again; cleared by the next read.
  const [savedProblem, setSavedProblem] = useState<Problem | null>(null);

  // Each load takes a number; a response whose number is no longer the
  // latest belongs to a folder the user has left and is dropped.
  const seq = useRef(0);
  // Bumped on every selection; a write's snapshot is shown only when the
  // selection it was made for is still the current one.
  const generation = useRef(0);
  const selectionRef = useRef<Selection | null>(null);
  // contentKey of what the main area shows; writes from another key are dropped.
  const shownKey = useRef("");
  // The root the shown folder view knows, for Refresh; "" when it knows none.
  const readRoot = useRef("");
  const loadingRef = useRef(false);

  const refreshFolders = useCallback(async () => {
    const outcome = await listFolders();
    if (outcome.ok) {
      setFolders(outcome.data.folders);
      setListProblems(outcome.data.problems);
      setSidebarProblem(null);
    } else {
      setSidebarProblem(outcome.error);
    }
  }, []);

  // Shows content a write returned and drops any read still running, which
  // started before the write and would show older data.
  const display = useCallback((next: Content) => {
    shownKey.current = contentKey(next);
    readRoot.current = knownRoot(next);
    setSavedProblem(null);
    setContent(next);
  }, []);

  const show = useCallback(
    (gen: number, next: Content) => {
      if (gen !== generation.current) return;
      seq.current++;
      loadingRef.current = false;
      setLoading(false);
      display(next);
    },
    [display],
  );

  const load = useCallback(
    async (target: Selection, how: LoadHow) => {
      const id = ++seq.current;
      loadingRef.current = true;
      setLoading(true);
      let next: Content;
      if (target.kind === "machine") {
        next = toContent(await readMachine(), (snapshot) => ({ kind: "machine", snapshot }));
      } else if (how === "open") {
        let outcome = await openFolder(target.path);
        // Opening also writes the recent list, which a running job locks.
        // Browsing goes on with a plain read; the folder is not added to the
        // list this time.
        if (!outcome.ok && outcome.error.category === CATEGORY_LOCKED) {
          outcome = await readFolder(target.path);
        }
        // A successful open changed the recent list even when the user has
        // moved on, so the sidebar and the history warning follow every one;
        // the sequence number only decides which snapshot the main area shows.
        if (outcome.ok) {
          setHistoryProblem(outcome.data.historyProblem);
          void refreshFolders();
        }
        next = folderContent(outcome);
      } else {
        next = folderContent(await readFolder(target.path));
      }
      if (id !== seq.current) return;
      loadingRef.current = false;
      setLoading(false);
      // This read replaces the view the saved write could not refresh.
      display(next);
    },
    [display, refreshFolders],
  );

  const select = useCallback(
    (target: Selection) => {
      generation.current++;
      selectionRef.current = target;
      setSelection(target);
      // Clear the previous folder's data so it never shows under the new title.
      shownKey.current = "";
      readRoot.current = "";
      setContent(null);
      setCommitHint(null);
      setSavedProblem(null);
      setTab("mine");
      void load(target, "open");
    },
    [load],
  );

  const refresh = useCallback(() => {
    const current = selectionRef.current;
    if (current === null) return;
    // A folder is read again at the root its view knows, not the subdirectory
    // that was opened, which may be gone (for example after a branch switch).
    const target: Selection = current.kind === "folder" && readRoot.current !== "" ? { kind: "folder", path: readRoot.current } : current;
    void load(target, "read");
  }, [load]);

  useEffect(() => {
    void refreshFolders();
  }, [refreshFolders]);

  useEffect(() => {
    const onFocus = () => {
      void refreshFolders();
      // A read still running is as fresh as a new one would be.
      if (!loadingRef.current) refresh();
    };
    window.addEventListener("focus", onFocus);
    return () => window.removeEventListener("focus", onFocus);
  }, [refresh, refreshFolders]);

  const onPick = useCallback(async () => {
    const outcome = await pickFolder();
    if (!outcome.ok) {
      setSidebarProblem(outcome.error);
      return;
    }
    if (outcome.data === "") return; // cancelled
    select({ kind: "folder", path: outcome.data });
  }, [select]);

  const onRemove = useCallback(
    async (path: string) => {
      const outcome = await removeRecent(path);
      if (!outcome.ok) {
        setSidebarProblem(outcome.error);
        return;
      }
      await refreshFolders();
    },
    [refreshFolders],
  );

  const onTab = useCallback(
    (next: HomeTab) => {
      setTab(next);
      refresh();
    },
    [refresh],
  );

  // The marks themselves; state only re-renders them. The close request reads
  // this ref, so a mark added a moment ago counts before React renders it.
  const marks = useRef<ReadonlyMap<string, string>>(new Map());
  const setMarks = useCallback((next: ReadonlyMap<string, string>) => {
    if (next === marks.current) return;
    marks.current = next;
    setUnsynced(next);
  }, []);

  const markUnsynced = useCallback(
    (root: string, mode: string) => {
      if (marks.current.get(root) === mode) return;
      setMarks(new Map(marks.current).set(root, mode));
    },
    [setMarks],
  );

  // Clears the marks of the folders a sync applied.
  const markSynced = useCallback(
    (synced: (root: string) => boolean) => {
      const next = new Map([...marks.current].filter(([root]) => !synced(root)));
      setMarks(next.size === marks.current.size ? marks.current : next);
    },
    [setMarks],
  );

  // Choice writes still running: one of them may be about to add a mark.
  const writing = useRef(0);
  const writesDone = useRef<(() => void)[]>([]);
  const holdClose = useCallback(async (work: () => Promise<void>) => {
    writing.current++;
    try {
      await work();
    } finally {
      writing.current--;
      if (writing.current === 0) {
        const waiting = writesDone.current;
        writesDone.current = [];
        for (const resolve of waiting) resolve();
      }
    }
  }, []);
  const choiceWritesSettled = useCallback(
    () =>
      new Promise<void>((resolve) => {
        if (writing.current === 0) resolve();
        else writesDone.current.push(resolve);
      }),
    [],
  );

  // A finished job's refreshed snapshot is shown only on the view it belongs
  // to; a view the job touched without a usable snapshot is read again.
  const showJobResult = useCallback(
    (result: JobResult) => {
      const shown = shownKey.current;
      const folder = result.folder ?? result.sync?.snapshot ?? null;
      if (folder !== null && contentKey({ kind: "folder", snapshot: folder }) === shown) {
        show(generation.current, { kind: "folder", snapshot: folder });
        return;
      }
      // Selected, not shown: its first read may still be on its way.
      const onMachine = selectionRef.current?.kind === "machine";
      if (result.machine !== null && onMachine) {
        show(generation.current, { kind: "machine", snapshot: result.machine });
        return;
      }
      // A project sync installs store checkouts that This machine lists.
      const machineTouched = onMachine && (result.path === "" || result.kind === JOB_SYNC_PROJECT);
      const folderTouched = result.path !== "" && readRoot.current === result.path;
      // Sync all projects changes every registered worktree, whatever is shown.
      // The new read gets the next sequence number, so a read started before
      // the job ended can no longer replace it.
      if (result.kind === JOB_SYNC_ALL || machineTouched || folderTouched) refresh();
    },
    [refresh, show],
  );

  const jobDone = useCallback(
    (result: JobResult) => {
      const sync = result.sync;
      // Clone and Fix remote also carry a sync result; they apply no choice.
      if (sync?.status === SYNC_OK && (result.kind === JOB_SYNC_HOME || result.kind === JOB_SYNC_PROJECT)) {
        markSynced((root) => samePath(root, result.path));
      }
      // Sync all projects names each worktree it synced, also when others
      // failed or the run was cancelled after it.
      if (result.kind === JOB_SYNC_ALL && sync !== null) {
        const synced = (sync.done ?? []).filter((item) => item.kind === ITEM_PROJECT).map((item) => item.name);
        markSynced((root) => synced.some((path) => samePath(root, path)));
      }
      // A sync can register a project or change what the sidebar shows of it.
      void refreshFolders();
      showJobResult(result);
    },
    [markSynced, refreshFolders, showJobResult],
  );

  // Subscribe first, then backfill, so no line falls between the two.
  useEffect(() => {
    const offLine = onJobLine(tracker.line);
    const offDone = onJobDone(tracker.done);
    let live = true;
    void jobState().then((outcome) => {
      if (live && outcome.ok) tracker.backfill(outcome.data);
    });
    return () => {
      live = false;
      offLine();
      offDone();
    };
  }, [tracker]);

  useEffect(() => tracker.onDone(jobDone), [tracker, jobDone]);

  useEffect(() => {
    const requested = async () => {
      // A choice saved a moment ago adds its mark only when its call returns.
      await choiceWritesSettled();
      if (marks.current.size === 0) {
        void closeWindow();
        return;
      }
      setClosing(true);
    };
    const onRequest = () => void requested();
    const off = onCloseRequested(onRequest);
    if (import.meta.env.DEV) window.addEventListener(DEV_CLOSE_EVENT, onRequest);
    return () => {
      off();
      window.removeEventListener(DEV_CLOSE_EVENT, onRequest);
    };
  }, [choiceWritesSettled]);

  const gen = generation.current;
  // What this render shows. A call started from it reports back only while
  // the same content is shown: a Refresh that lands on another root or mode
  // remounts the views (see key below), and late results of the old ones
  // are dropped here.
  const key = content === null ? "" : contentKey(content);
  const stillShown = () => gen === generation.current && shownKey.current === key;
  const showHere = (next: Content) => {
    if (stillShown()) show(gen, next);
  };
  const onUpgraded = (result: UpgradeResult) => {
    if (!stillShown()) return;
    show(gen, { kind: "folder", snapshot: result.snapshot });
    // Any shared file the upgrade rewrote (the team file, AGENTS.md, .gitignore) needs a commit.
    if (result.commitHint !== "") setCommitHint(result.commitHint);
  };
  const appActions: AppActions = {
    refresh,
    holdClose,
    reportSaved: (problem: Problem) => {
      if (!stillShown()) return;
      setSavedProblem(problem);
      // The write may have registered a project; the sidebar can still be read.
      void refreshFolders();
    },
  };
  const root = content?.kind === "folder" ? content.snapshot.root : null;
  const mode = content?.kind === "folder" ? content.snapshot.mode : "";
  const folderActions: FolderActions | null =
    root === null
      ? null
      : {
          root,
          apply: (snapshot: FolderSnapshot) => showHere({ kind: "folder", snapshot }),
          markUnsynced: () => markUnsynced(root, mode),
          refreshFolders: () => void refreshFolders(),
        };
  const unsyncedFolders: UnsyncedFolder[] = [...unsynced].map(([folderRoot, folderMode]) => ({
    root: folderRoot,
    mode: folderMode,
  }));
  const machineActions: MachineActions = {
    apply: (snapshot: MachineSnapshot) => showHere({ kind: "machine", snapshot }),
    refreshFolders: () => void refreshFolders(),
  };

  return (
    <JobContext.Provider value={tracker}>
    <AppContext.Provider value={appActions}>
    <div className="flex h-screen bg-neutral-50 text-[13px] text-neutral-800 antialiased select-none">
      <Sidebar
        folders={folders}
        activePath={selection?.kind === "folder" ? selection.path : null}
        machineActive={selection?.kind === "machine"}
        problem={sidebarProblem}
        historyProblem={historyProblem}
        listProblems={listProblems}
        onPick={() => void onPick()}
        onOpen={(path) => select({ kind: "folder", path })}
        onRemove={(path) => void onRemove(path)}
        onMachine={() => select({ kind: "machine" })}
      />
      <main className="flex min-w-0 flex-1 flex-col select-text">
        {selection === null ? (
          <EmptyState title="No folder open">Open a Home Repo or a project folder, or pick one from the list.</EmptyState>
        ) : (
          <MachineContext.Provider value={machineActions}>
            <FolderContext.Provider value={folderActions}>
              <ContentHeader
                {...header(selection, content)}
                loading={loading && content !== null}
                onRefresh={refresh}
                actions={
                  content?.kind === "folder" && root !== null ? (
                    // Keyed like the body: another root or mode closes these dialogs too.
                    <Fragment key={key}>
                      {/* A failed upgrade check shows its problem in the body instead. */}
                      {content.snapshot.upgradeProblem === null && (
                        <UpgradeControl
                          path={root}
                          changes={content.snapshot.upgradeChanges ?? []}
                          onUpgraded={onUpgraded}
                        />
                      )}
                      <SyncControl mode={content.snapshot.mode} />
                    </Fragment>
                  ) : content?.kind === "machine" ? (
                    <MachineHeaderActions />
                  ) : undefined
                }
              />
              {/* Tabs, forms and dialogs act on the root they were opened for;
                  a Refresh that resolves to another root or mode remounts them. */}
              <ContentBody
                key={key}
                content={content}
                path={selection.kind === "folder" ? selection.path : null}
                tab={tab}
                onTab={onTab}
                unsynced={root !== null && unsynced.has(root)}
                commitHint={commitHint}
                onDismissHint={() => setCommitHint(null)}
                savedProblem={savedProblem}
                onRefresh={refresh}
                onUpgraded={onUpgraded}
              />
            </FolderContext.Provider>
          </MachineContext.Provider>
        )}
        <OutputPanel />
      </main>
      <JobResults />
      {closing && <ClosePrompt folders={unsyncedFolders} onCancel={() => setClosing(false)} />}
    </div>
    </AppContext.Provider>
    </JobContext.Provider>
  );
}

function MachineHeaderActions() {
  return (
    <>
      <PruneControl />
      <JobButton variant="primary" kind={JOB_SYNC_ALL} path="" start={() => startSyncAll([])} runningLabel="Syncing…">
        Sync all projects
      </JobButton>
    </>
  );
}

function toContent<T>(outcome: Outcome<T>, wrap: (data: T) => Content): Content {
  return outcome.ok ? wrap(outcome.data) : { kind: "error", error: outcome.error, upgradeChanges: [], root: "" };
}

function folderContent(outcome: FolderOutcome): Content {
  if (outcome.ok) return { kind: "folder", snapshot: outcome.data };
  return { kind: "error", error: outcome.error, upgradeChanges: outcome.upgradeChanges, root: outcome.root };
}

// Marks are keyed by the backend's folder root and sync all reports the
// registered worktree root; both come from git, so only a trailing slash can differ.
function samePath(a: string, b: string): boolean {
  return a.replace(/[\\/]+$/, "") === b.replace(/[\\/]+$/, "");
}

/** Which root and mode a view acts on; a change remounts every form and dialog. */
function knownRoot(content: Content): string {
  switch (content.kind) {
    case "folder":
      return content.snapshot.root;
    case "machine":
      return "";
    case "error":
      return content.root;
  }
}

function contentKey(content: Content): string {
  switch (content.kind) {
    case "folder":
      return `folder:${content.snapshot.mode}:${content.snapshot.root}`;
    case "machine":
      return "machine";
    case "error":
      return `error:${content.root}`;
  }
}

function header(selection: Selection, content: Content | null): { title: string; subtitle?: string; mode?: string } {
  if (selection.kind === "machine") {
    return { title: "This machine", subtitle: "Personal catalog, registered projects and shared store" };
  }
  if (content?.kind === "folder") {
    const root = content.snapshot.root;
    const mode = content.snapshot.mode === MODE_HOME ? "Home Repo" : "Personal project";
    return { title: baseName(root), subtitle: root, mode };
  }
  // A Home Repo that failed to load from a subdirectory is named by its root.
  if (content?.kind === "error" && content.root !== "") {
    return { title: baseName(content.root), subtitle: content.root };
  }
  return { title: baseName(selection.path), subtitle: selection.path };
}
