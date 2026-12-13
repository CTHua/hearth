import { Fragment, useCallback, useEffect, useRef, useState } from "react";
import ContentBody from "./components/ContentBody";
import type { Content } from "./components/ContentBody";
import ContentHeader from "./components/ContentHeader";
import EmptyState from "./components/EmptyState";
import type { HomeTab } from "./components/HomeView";
import Sidebar from "./components/Sidebar";
import SyncControl from "./components/SyncControl";
import UpgradeControl from "./components/UpgradeControl";
import { MODE_HOME, listFolders, openFolder, pickFolder, readFolder, readMachine, removeRecent } from "./lib/api";
import type {
  Folder,
  FolderOutcome,
  FolderSnapshot,
  MachineSnapshot,
  Outcome,
  Problem,
  UpgradeResult,
} from "./lib/api";
import { AppContext, FolderContext, MachineContext } from "./lib/folder-context";
import type { AppActions, FolderActions, MachineActions } from "./lib/folder-context";
import { baseName } from "./lib/format";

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
  // Folder roots with saved choices that no successful sync has applied.
  // Kept for the session only, like the TUI's.
  const [unsynced, setUnsynced] = useState<ReadonlySet<string>>(new Set());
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
        const outcome = await openFolder(target.path);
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

  const markUnsynced = useCallback((root: string, on: boolean) => {
    setUnsynced((current) => {
      if (current.has(root) === on) return current;
      const next = new Set(current);
      if (on) next.add(root);
      else next.delete(root);
      return next;
    });
  }, []);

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
    reportSaved: (problem: Problem) => {
      if (!stillShown()) return;
      setSavedProblem(problem);
      // The write may have registered a project; the sidebar can still be read.
      void refreshFolders();
    },
  };
  const root = content?.kind === "folder" ? content.snapshot.root : null;
  const folderActions: FolderActions | null =
    root === null
      ? null
      : {
          root,
          apply: (snapshot: FolderSnapshot) => showHere({ kind: "folder", snapshot }),
          markUnsynced: () => markUnsynced(root, true),
          markSynced: () => markUnsynced(root, false),
          refreshFolders: () => void refreshFolders(),
        };
  const machineActions: MachineActions = {
    apply: (snapshot: MachineSnapshot) => showHere({ kind: "machine", snapshot }),
    refreshFolders: () => void refreshFolders(),
  };

  return (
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
          <AppContext.Provider value={appActions}>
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
          </AppContext.Provider>
        )}
      </main>
    </div>
  );
}

function toContent<T>(outcome: Outcome<T>, wrap: (data: T) => Content): Content {
  return outcome.ok ? wrap(outcome.data) : { kind: "error", error: outcome.error, upgradeChanges: [], root: "" };
}

function folderContent(outcome: FolderOutcome): Content {
  if (outcome.ok) return { kind: "folder", snapshot: outcome.data };
  return { kind: "error", error: outcome.error, upgradeChanges: outcome.upgradeChanges, root: outcome.root };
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
