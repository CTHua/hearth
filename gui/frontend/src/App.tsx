import { useCallback, useEffect, useRef, useState } from "react";
import ContentBody from "./components/ContentBody";
import type { Content } from "./components/ContentBody";
import ContentHeader from "./components/ContentHeader";
import EmptyState from "./components/EmptyState";
import type { HomeTab } from "./components/HomeView";
import Sidebar from "./components/Sidebar";
import { MODE_HOME, listFolders, openFolder, pickFolder, readFolder, readMachine, removeRecent } from "./lib/api";
import type { Folder, Outcome, Problem } from "./lib/api";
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

  // Each load takes a number; a response whose number is no longer the
  // latest belongs to a folder the user has left and is dropped.
  const seq = useRef(0);
  const selectionRef = useRef<Selection | null>(null);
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
        next = toContent(outcome, (snapshot) => ({ kind: "folder", snapshot }));
      } else {
        next = toContent(await readFolder(target.path), (snapshot) => ({ kind: "folder", snapshot }));
      }
      if (id !== seq.current) return;
      loadingRef.current = false;
      setLoading(false);
      setContent(next);
    },
    [refreshFolders],
  );

  const select = useCallback(
    (target: Selection) => {
      selectionRef.current = target;
      setSelection(target);
      // Clear the previous folder's data so it never shows under the new title.
      setContent(null);
      setTab("mine");
      void load(target, "open");
    },
    [load],
  );

  const refresh = useCallback(() => {
    const current = selectionRef.current;
    if (current !== null) void load(current, "read");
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
          <EmptyState title="No folder open">
            Open a Home Repo or a project folder, or pick one from the list. This app only reads; nothing is changed.
          </EmptyState>
        ) : (
          <>
            <ContentHeader {...header(selection, content)} loading={loading && content !== null} onRefresh={refresh} />
            <ContentBody content={content} tab={tab} onTab={onTab} />
          </>
        )}
      </main>
    </div>
  );
}

function toContent<T>(outcome: Outcome<T>, wrap: (data: T) => Content): Content {
  return outcome.ok ? wrap(outcome.data) : { kind: "error", error: outcome.error };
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
  return { title: baseName(selection.path), subtitle: selection.path };
}
