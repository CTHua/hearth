import { Fragment, useCallback, useEffect, useMemo, useRef, useState, useSyncExternalStore } from "react";
import AddHostDialog from "./components/AddHostDialog";
import AppBanner from "./components/AppBanner";
import ClosePrompt from "./components/ClosePrompt";
import CommandPalette from "./components/CommandPalette";
import type { LeaveAction, UnsyncedFolder } from "./components/ClosePrompt";
import ContentBody from "./components/ContentBody";
import type { Content } from "./components/ContentBody";
import ContentHeader from "./components/ContentHeader";
import type { HomeTab } from "./components/HomeView";
import HostBanner from "./components/HostBanner";
import JobButton from "./components/JobButton";
import JobResults from "./components/JobResults";
import OutputPanel from "./components/OutputPanel";
import PruneControl from "./components/PruneControl";
import RemoteFolderDialog from "./components/RemoteFolderDialog";
import SectionIndex from "./components/SectionIndex";
import SyncControl from "./components/SyncControl";
import SyncPreviewControl from "./components/SyncPreviewControl";
import TitleBar from "./components/TitleBar";
import UpgradeControl from "./components/UpgradeControl";
import {
  CATEGORY_LOCKED,
  CATEGORY_STALE,
  ITEM_PROJECT,
  JOB_DISCONNECTED,
  JOB_SYNC_ALL,
  JOB_SYNC_HOME,
  JOB_SYNC_PROJECT,
  MODE_HOME,
  MODE_PROJECT,
  SYNC_OK,
  closeWindow,
  deleteHost,
  hostState,
  jobState,
  listFolders,
  listHosts,
  onCloseRequested,
  onHostState,
  onJobDone,
  onJobLine,
  openFolder,
  pickFolder,
  readFolder,
  readMachine,
  reconnect,
  removeRecent,
  startSyncAll,
  switchHost,
} from "./lib/api";
import type {
  Folder,
  FolderOutcome,
  FolderSnapshot,
  Host,
  HostState,
  JobResult,
  MachineSnapshot,
  Outcome,
  Problem,
  UpgradeResult,
} from "./lib/api";
import { COMMAND_GROUPS, CommandContext, PaletteContext, useCommands } from "./lib/command-context";
import type { PaletteControl } from "./lib/command-context";
import { CommandRegistry, runCommand } from "./lib/commands";
import type { Command } from "./lib/commands";
import { AppContext, FolderContext, MachineContext } from "./lib/folder-context";
import type { AppActions, FolderActions, MachineActions } from "./lib/folder-context";
import { baseName } from "./lib/format";
import { activeSession, onWritingChange, restoreUnsynced, setUnsyncedFor, unsyncedFor, writing as writeInFlight } from "./lib/host-session";
import { STATUS_DISCONNECTED, hostLabel, hostUnavailable } from "./lib/host-status";
import { JobContext } from "./lib/job-context";
import { trackerFor } from "./lib/job-tracker";
import { MACHINE_TAB, activateTab, closeTab, loadTabs, openTab, renameTab, sameRoot, saveTabs, tabAt } from "./lib/open-tabs";
import type { OpenTabs } from "./lib/open-tabs";
import { isEditableTarget, matchShortcut, shortcutLabel } from "./lib/shortcuts";

// Dispatched on window in dev mode, where no native window can be closed
// (server mode in a browser): stands in for app:close-requested.
const DEV_CLOSE_EVENT = "dev:close-requested";

// The backend starts on This Mac (gui/remote/manager.go); HostState replaces this at mount.
const LOCAL_HOST: HostState = {
  target: "",
  sequence: activeSession().sequence,
  status: "local",
  connectingTo: "",
  home: "",
  version: "",
  os: "",
  arch: "",
  problem: null,
};

// A reply for a host or connection the window no longer shows (lib/api.ts settle).
function isStale(problem: Problem): boolean {
  return problem.category === CATEGORY_STALE;
}

/**
 * What the main area shows. tab is the folder tab it is shown under: null
 * while a folder that has no tab yet is being opened; the read's root decides
 * its tab, so a subdirectory of an open repo lands on that repo's tab.
 */
type Selection = { kind: "folder"; path: string; tab: string | null } | { kind: "machine" };

// "open" records the folder in the recent list; "read" only reads it again.
type LoadHow = "open" | "read";

function tabSelection(key: string): Selection {
  return key === MACHINE_TAB ? { kind: "machine" } : { kind: "folder", path: key, tab: key };
}

/** target's unsynced marks; the first call per target also restores the saved ones of open tabs. */
function savedUnsynced(target: string, roots: readonly string[]): ReadonlyMap<string, string> {
  restoreUnsynced(
    target,
    (root, mode) => (mode === MODE_HOME || mode === MODE_PROJECT) && roots.some((open) => sameRoot(open, root)),
  );
  return unsyncedFor(target);
}

export default function App() {
  // The host the window manages. Tabs, unsynced marks and the output panel
  // belong to it; hostRef is the same for callbacks that run between renders.
  const [host, setHost] = useState<HostState>(LOCAL_HOST);
  const hostRef = useRef<HostState>(LOCAL_HOST);
  const [hosts, setHosts] = useState<Host[]>([]);
  // The host list could not be read, or a host could not be removed; shown in the switcher's menu.
  const [hostProblem, setHostProblem] = useState<Problem | null>(null);
  // A switch or reconnect call is on its way.
  const [switching, setSwitching] = useState(false);
  const switchingRef = useRef(false);
  // The host a switch waits to go to while the unsynced prompt is open; null when none is.
  const [leaving, setLeaving] = useState<string | null>(null);
  const [addingHost, setAddingHost] = useState(false);
  const [remotePicking, setRemotePicking] = useState(false);
  // A write is on its way (lib/host-session.ts); switching waits for its reply.
  const [writingNow, setWritingNow] = useState(writeInFlight);
  const [tabs, setTabsState] = useState<OpenTabs>(() => loadTabs(() => localStorage, LOCAL_HOST.target));
  const [folders, setFolders] = useState<Folder[]>([]);
  // The folder list could not be read, or a recent row could not be removed; shown in the "+" menu.
  const [menuProblem, setMenuProblem] = useState<Problem | null>(null);
  // A folder could not be picked or opened; shown under the title bar.
  const [bannerProblem, setBannerProblem] = useState<Problem | null>(null);
  const [selection, setSelection] = useState<Selection>(() => tabSelection(tabs.active));
  const [content, setContent] = useState<Content | null>(null);
  const [loading, setLoading] = useState(false);
  const [tab, setTab] = useState<HomeTab>("mine");
  // Problems only on Mine or in a personal project; each folder shown starts with it off.
  const [problemsOnly, setProblemsOnly] = useState(false);
  // The last successful open could not update the recent list.
  const [historyProblem, setHistoryProblem] = useState<Problem | null>(null);
  // Registered projects that could not be listed; the other rows still show.
  const [listProblems, setListProblems] = useState<Problem[]>([]);
  // The current host's folder roots with saved choices that no successful
  // sync has applied, and each one's mode for syncing it before close. Kept
  // per host in lib/host-session.ts, which also saves them for the next start;
  // this state only re-renders them. Closing a tab keeps its mark until then.
  const [unsynced, setUnsynced] = useState<ReadonlyMap<string, string>>(() =>
    savedUnsynced(LOCAL_HOST.target, tabs.roots),
  );
  const [closing, setClosing] = useState(false);
  // One panel per host and connection; switching back shows the last finished job again.
  const tracker = useMemo(
    () => trackerFor({ target: host.target, sequence: host.sequence }),
    [host.target, host.sequence],
  );
  const busy = useSyncExternalStore(tracker.subscribe, tracker.isBusy);
  const [registry] = useState(() => new CommandRegistry());
  const [paletteOpen, setPaletteOpen] = useState(false);
  const [palette] = useState<PaletteControl>(() => ({
    open: () => setPaletteOpen(true),
    close: () => setPaletteOpen(false),
  }));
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
  const selectionRef = useRef<Selection>(selection);
  // contentKey of what the main area shows; writes from another key are dropped.
  const shownKey = useRef("");
  // The root the shown folder view knows, for Refresh; "" when it knows none.
  const readRoot = useRef("");
  const loadingRef = useRef(false);
  // The tabs as of the last change, for callbacks that run between renders.
  const tabsRef = useRef<OpenTabs>(tabs);
  // select, for load to fall back to the active tab; set once select exists.
  const selectRef = useRef<(target: Selection, how: LoadHow) => void>(() => {});

  const setTabs = useCallback((update: (current: OpenTabs) => OpenTabs) => {
    const next = update(tabsRef.current);
    if (next === tabsRef.current) return;
    tabsRef.current = next;
    setTabsState(next);
    // Saved under the host they belong to, which a host change replaces together with them.
    saveTabs(() => localStorage, next, hostRef.current.target);
  }, []);

  const refreshFolders = useCallback(async () => {
    const outcome = await listFolders();
    if (outcome.ok) {
      setFolders(outcome.data.folders);
      setListProblems(outcome.data.problems);
      setMenuProblem(null);
    } else if (!isStale(outcome.error)) {
      setMenuProblem(outcome.error);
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

  // Puts the shown folder under the tab of root: opens it for a folder that
  // had none, renames a tab whose folder now reads at another root.
  const placeTab = useCallback(
    (target: Selection, root: string) => {
      if (target.kind !== "folder") return;
      const from = target.tab;
      if (from !== null && sameRoot(from, root)) return;
      setTabs((current) => (from === null ? openTab(current, root) : renameTab(current, from, root)));
      const next: Selection = { kind: "folder", path: target.path, tab: root };
      selectionRef.current = next;
      setSelection(next);
    },
    [setTabs],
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
        // moved on, so the menu and the history warning follow every one;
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
      // Read on a host the window has left; the host change reads its own view.
      if (next.kind === "error" && isStale(next.error)) return;
      loadingRef.current = false;
      setLoading(false);
      if (target.kind === "folder") {
        // A folder that could not be read and names no root gets no tab: the
        // banner says why, and the active tab is shown again.
        if (next.kind === "error" && next.root === "" && target.tab === null) {
          setBannerProblem(next.error);
          selectRef.current(tabSelection(tabsRef.current.active), "read");
          return;
        }
        const root = knownRoot(next);
        if (root !== "") placeTab(target, root);
      }
      // This read replaces the view the saved write could not refresh.
      display(next);
    },
    [display, placeTab, refreshFolders],
  );

  // how is "open" only for a folder picked from the "+" menu or the folder
  // dialog; switching, closing and restoring tabs only read.
  const select = useCallback(
    (target: Selection, how: LoadHow) => {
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
      setProblemsOnly(false);
      void load(target, how);
    },
    [load],
  );

  useEffect(() => {
    selectRef.current = select;
  }, [select]);

  const refresh = useCallback(() => {
    const current = selectionRef.current;
    // A folder is read again at the root its view knows, not the subdirectory
    // that was opened, which may be gone (for example after a branch switch).
    const target: Selection =
      current.kind === "folder" && readRoot.current !== ""
        ? { kind: "folder", path: readRoot.current, tab: current.tab }
        : current;
    void load(target, "read");
  }, [load]);

  // The tabs saved at the last run: show the active one.
  useEffect(() => {
    select(tabSelection(tabsRef.current.active), "read");
  }, [select]);

  useEffect(() => {
    void refreshFolders();
  }, [refreshFolders]);

  useEffect(() => {
    const onFocus = () => {
      // Nothing can be read from a remote that is down or still connecting.
      if (hostUnavailable(hostRef.current)) return;
      void refreshFolders();
      // A read still running is as fresh as a new one would be.
      if (!loadingRef.current) refresh();
    };
    window.addEventListener("focus", onFocus);
    return () => window.removeEventListener("focus", onFocus);
  }, [refresh, refreshFolders]);

  const activate = useCallback(
    (key: string) => {
      setTabs((current) => activateTab(current, key));
      select(tabSelection(key), "read");
    },
    [select, setTabs],
  );

  // Opens a folder from the menu or the folder dialog: an open tab of that
  // root is activated; any other path is read first, and its root decides the tab.
  const openPath = useCallback(
    (path: string) => {
      setBannerProblem(null);
      const open = tabsRef.current.roots.find((root) => sameRoot(root, path));
      if (open !== undefined) {
        // Opened on purpose: it goes back on the recent list, unlike a tab click.
        setTabs((current) => activateTab(current, open));
        select(tabSelection(open), "open");
        return;
      }
      select({ kind: "folder", path, tab: null }, "open");
    },
    [select, setTabs],
  );

  // Closes the tab only: the recent list and the unsynced marks stay.
  const onCloseTab = useCallback(
    (root: string) => {
      const next = closeTab(tabsRef.current, root);
      setTabs(() => next);
      const current = selectionRef.current;
      if (current.kind === "folder" && current.tab !== null && sameRoot(current.tab, root)) {
        select(tabSelection(next.active), "read");
      }
    },
    [select, setTabs],
  );

  const onPick = useCallback(async () => {
    // A remote host has no native folder dialog: type a path or pick a known one.
    if (hostRef.current.target !== "") {
      setPaletteOpen(false);
      setRemotePicking(true);
      void refreshFolders();
      return;
    }
    const outcome = await pickFolder();
    if (!outcome.ok) {
      if (!isStale(outcome.error)) setBannerProblem(outcome.error);
      return;
    }
    if (outcome.data === "") return; // cancelled
    openPath(outcome.data);
  }, [openPath, refreshFolders]);

  const onRemove = useCallback(
    async (path: string) => {
      const outcome = await removeRecent(path);
      if (!outcome.ok) {
        if (!isStale(outcome.error)) setMenuProblem(outcome.error);
        return;
      }
      // A write: the last result's summary and Force… no longer apply.
      tracker.expireFresh();
      await refreshFolders();
    },
    [refreshFolders, tracker],
  );

  const onTab = useCallback(
    (next: HomeTab) => {
      setTab(next);
      refresh();
    },
    [refresh],
  );

  // The marks themselves live in lib/host-session.ts, per host; state only
  // re-renders the current host's. The close request and a host switch read
  // them there, so a mark added a moment ago counts before React renders it.
  // target is the host the write was made on, which may no longer be shown.
  const setMarks = useCallback((target: string, next: ReadonlyMap<string, string>) => {
    if (next === unsyncedFor(target)) return;
    setUnsyncedFor(target, next);
    if (target === hostRef.current.target) setUnsynced(unsyncedFor(target));
  }, []);

  const markUnsynced = useCallback(
    (target: string, root: string, mode: string) => {
      const current = unsyncedFor(target);
      if (current.get(root) === mode) return;
      setMarks(target, new Map(current).set(root, mode));
    },
    [setMarks],
  );

  // Clears the marks of the folders a sync of the current host applied.
  const markSynced = useCallback(
    (synced: (root: string) => boolean) => {
      const target = hostRef.current.target;
      const current = unsyncedFor(target);
      const next = new Map([...current].filter(([root]) => !synced(root)));
      if (next.size !== current.size) setMarks(target, next);
    },
    [setMarks],
  );

  // A write whose outcome is unknown marks its folder in lib/host-session.ts
  // itself; show that once the write settles.
  useEffect(
    () =>
      onWritingChange(() => {
        setWritingNow(writeInFlight());
        setUnsynced(unsyncedFor(hostRef.current.target));
      }),
    [],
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
      const onMachine = selectionRef.current.kind === "machine";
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
      // The connection dropped mid-job: nothing can be read until a reconnect,
      // which reads the view again itself; the marks stay.
      if (result.status === JOB_DISCONNECTED) return;
      const sync = result.sync;
      // Clone and Fix remote also carry a sync result; they apply no choice.
      if (sync?.status === SYNC_OK && (result.kind === JOB_SYNC_HOME || result.kind === JOB_SYNC_PROJECT)) {
        markSynced((root) => sameRoot(root, result.path));
      }
      // Sync all projects names each worktree it synced, also when others
      // failed or the run was cancelled after it.
      if (result.kind === JOB_SYNC_ALL && sync !== null) {
        const synced = (sync.done ?? []).filter((item) => item.kind === ITEM_PROJECT).map((item) => item.name);
        markSynced((root) => synced.some((path) => sameRoot(root, path)));
      }
      // A sync can register a project or change what the menu shows of it.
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
      // Only the current host's folders: Sync now cannot reach another one.
      if (unsyncedFor(hostRef.current.target).size === 0) {
        void closeWindow();
        return;
      }
      // The close prompt replaces an open command palette; dialogs never stack.
      setPaletteOpen(false);
      setLeaving(null);
      setAddingHost(false);
      setRemotePicking(false);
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

  // Every host:state the backend sends and every switch reply comes here.
  // Another target or connection replaces what the window shows: the old
  // host's dialogs close, its tabs and marks stay saved for it, and the new
  // host's tabs, marks and output panel are read and shown.
  const adoptHost = useCallback(
    (next: HostState) => {
      const previous = hostRef.current;
      hostRef.current = next;
      setHost(next);
      const moved = next.target !== previous.target;
      if (!moved && next.sequence === previous.sequence) return;
      setPaletteOpen(false);
      setClosing(false);
      setLeaving(null);
      setAddingHost(false);
      setRemotePicking(false);
      setBannerProblem(null);
      setHistoryProblem(null);
      setMenuProblem(null);
      setFolders([]);
      setListProblems([]);
      if (moved) {
        const loaded = loadTabs(() => localStorage, next.target);
        tabsRef.current = loaded;
        setTabsState(loaded);
        setUnsynced(savedUnsynced(next.target, loaded.roots));
      }
      void refreshFolders();
      select(tabSelection(tabsRef.current.active), "read");
    },
    [refreshFolders, select],
  );

  // Subscribe first, then ask, so no change falls between the two.
  useEffect(() => {
    const off = onHostState(adoptHost);
    void hostState().then((outcome) => {
      if (outcome.ok) adoptHost(outcome.data);
    });
    return off;
  }, [adoptHost]);

  const refreshHosts = useCallback(async () => {
    const outcome = await listHosts();
    if (outcome.ok) {
      setHosts(outcome.data);
      setHostProblem(null);
    } else {
      setHostProblem(outcome.error);
    }
  }, []);

  useEffect(() => {
    void refreshHosts();
  }, [refreshHosts]);

  // A failed connect leaves the window on the host it was on, with the reason in the banner.
  const changeHost = useCallback(
    async (call: () => Promise<Outcome<HostState>>) => {
      if (switchingRef.current) return;
      switchingRef.current = true;
      setLeaving(null);
      setBannerProblem(null);
      setSwitching(true);
      const outcome = await call();
      switchingRef.current = false;
      setSwitching(false);
      if (outcome.ok) {
        adoptHost(outcome.data);
        return;
      }
      if (!isStale(outcome.error)) setBannerProblem(outcome.error);
    },
    [adoptHost],
  );

  // Picking the current host again reconnects it when its connection dropped.
  // Leaving a host with unsynced folders asks first, like closing the window.
  const requestSwitch = useCallback(
    async (target: string) => {
      const current = hostRef.current;
      if (switchingRef.current || tracker.isBusy() || writeInFlight() || current.connectingTo !== "") return;
      if (target === current.target) {
        if (current.status === STATUS_DISCONNECTED) void changeHost(reconnect);
        return;
      }
      // A choice saved a moment ago adds its mark only when its call returns.
      await choiceWritesSettled();
      if (unsyncedFor(current.target).size > 0) {
        setPaletteOpen(false);
        setLeaving(target);
        return;
      }
      void changeHost(() => switchHost(target));
    },
    [changeHost, choiceWritesSettled, tracker],
  );

  const onDeleteHost = useCallback(async (target: string) => {
    const outcome = await deleteHost(target);
    if (outcome.ok) {
      setHosts(outcome.data);
      setHostProblem(null);
    } else {
      setHostProblem(outcome.error);
    }
  }, []);

  // The keyboard shortcuts (lib/shortcuts.ts). Each one runs the registered
  // command of the control it stands for, so it does what a click does and
  // only where that control is shown; nothing fires while any dialog is open.
  useEffect(() => {
    const runRegistered = (id: string) => {
      const command = registry.list().find((item) => item.id === id);
      if (command !== undefined) runCommand(command, tracker.isBusy(), () => {});
    };
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.isComposing) return;
      const match = matchShortcut(event, {
        inEditable: isEditableTarget(document.activeElement),
        dialogOpen: document.querySelector("dialog[open]") !== null,
      });
      if (match === null) return;
      // Also for a shortcut with nothing to do here: ⌘W must never close the window, ⌘S never save the page.
      event.preventDefault();
      switch (match.id) {
        case "palette":
          palette.open();
          return;
        case "tab": {
          const key = tabAt(tabsRef.current, match.position);
          if (key !== null) activate(key);
          return;
        }
        default:
          runRegistered(match.id);
      }
    };
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [activate, palette, registry, tracker]);

  const gen = generation.current;
  // What this render shows. A call started from it reports back only while
  // the same content is shown: a Refresh that lands on another root or mode
  // remounts the views (see key below), and late results of the old ones
  // are dropped here.
  const key = content === null ? "" : contentKey(content);
  // Two hosts can have the same root, and a reconnect restarts job ids: the
  // views and dialogs of another host or connection never carry over.
  const hostKey = `${host.target}#${host.sequence}`;
  const viewKey = `${hostKey}|${key}`;
  const stillShown = () => gen === generation.current && shownKey.current === key;
  const showHere = (next: Content) => {
    if (stillShown()) show(gen, next);
  };
  const onUpgraded = (result: UpgradeResult) => {
    // The upgrade went through whatever is shown now: Force targets may be out of date.
    tracker.expireFresh();
    if (!stillShown()) return;
    show(gen, { kind: "folder", snapshot: result.snapshot });
    // Upgraded from the error view of a subdirectory or a renamed tab: the tab follows the root.
    placeTab(selectionRef.current, result.snapshot.root);
    // Any shared file the upgrade rewrote (the team file, AGENTS.md, .gitignore) needs a commit.
    if (result.commitHint !== "") setCommitHint(result.commitHint);
  };
  const appActions: AppActions = {
    refresh,
    holdClose,
    reportSaved: (problem: Problem) => {
      // Saved: the write went through even though the view could not be read again.
      tracker.expireFresh();
      if (!stillShown()) return;
      setSavedProblem(problem);
      // The write may have registered a project; the menu can still be read.
      void refreshFolders();
    },
  };
  const root = content?.kind === "folder" ? content.snapshot.root : null;
  const mode = content?.kind === "folder" ? content.snapshot.mode : "";
  // A write that settles after a host switch still marks the host it was made on.
  const shownHost = host.target;
  const folderActions: FolderActions | null =
    root === null
      ? null
      : {
          root,
          apply: (snapshot: FolderSnapshot) => {
            tracker.expireFresh();
            showHere({ kind: "folder", snapshot });
          },
          markUnsynced: () => markUnsynced(shownHost, root, mode),
          refreshFolders: () => void refreshFolders(),
        };
  const unsyncedFolders: UnsyncedFolder[] = [...unsynced].map(([folderRoot, folderMode]) => ({
    root: folderRoot,
    mode: folderMode,
  }));
  const machineActions: MachineActions = {
    apply: (snapshot: MachineSnapshot) => {
      tracker.expireFresh();
      showHere({ kind: "machine", snapshot });
    },
    refreshFolders: () => void refreshFolders(),
  };
  // No tab is highlighted while a folder without one is being opened.
  const activeTab = selection.kind === "machine" ? MACHINE_TAB : selection.tab === null ? null : tabs.active;
  const isUnsynced = (tabRoot: string) => [...unsynced.keys()].some((marked) => sameRoot(marked, tabRoot));

  // The app's own palette commands; views register theirs (Sync, Add repo…, Problems only…).
  const tabKeys = [MACHINE_TAB, ...tabs.roots];
  const appCommands: Command[] = [
    {
      id: "open",
      title: "Open folder…",
      group: COMMAND_GROUPS.app,
      write: false,
      shortcut: shortcutLabel("open"),
      run: () => void onPick(),
    },
    { id: "refresh", title: "Refresh", group: COMMAND_GROUPS.app, write: false, run: refresh },
    ...tabKeys.map((key, i) => ({
      id: `tab:${key}`,
      title: key === MACHINE_TAB ? (host.target === "" ? "This machine" : host.target) : baseName(key),
      group: COMMAND_GROUPS.tabs,
      keywords: key === MACHINE_TAB ? [] : [key],
      write: false,
      shortcut: i < 9 ? `⌘${i + 1}` : undefined,
      run: () => activate(key),
    })),
  ];
  // The switcher is off while a job runs (busy), a write waits for its reply,
  // a connect is on its way or the unsynced prompt is open.
  let switchBlocked: string | null = null;
  if (busy) switchBlocked = "An action is running. Switch hosts when it finishes.";
  else if (writingNow) switchBlocked = "A change is being saved.";
  else if (host.connectingTo !== "") switchBlocked = `Connecting to ${host.connectingTo}…`;
  else if (switching || leaving !== null) switchBlocked = "Switching hosts…";
  // Marked as writes, so the palette disables them while a job runs; hidden
  // while a write or a connect is on its way, which the palette cannot tell.
  const hostCommandsHidden = switchBlocked !== null && !busy;
  if (!hostCommandsHidden) {
    const targets = ["", ...hosts.map((item) => item.target)].filter((target) => target !== host.target);
    for (const target of targets) {
      appCommands.push({
        id: `host:switch:${target}`,
        title: `Switch to ${hostLabel(target)}`,
        group: COMMAND_GROUPS.app,
        keywords: ["host", "ssh"],
        write: true,
        run: () => void requestSwitch(target),
      });
    }
    if (host.status === STATUS_DISCONNECTED) {
      appCommands.push({
        id: "host:reconnect",
        title: `Reconnect to ${host.target}`,
        group: COMMAND_GROUPS.app,
        keywords: ["host", "ssh"],
        write: true,
        run: () => void changeHost(reconnect),
      });
    }
  }
  appCommands.push({
    id: "host:add",
    title: "Add host…",
    group: COMMAND_GROUPS.app,
    keywords: ["ssh", "remote"],
    write: true,
    run: () => setAddingHost(true),
  });
  if (activeTab !== null && activeTab !== MACHINE_TAB) {
    const shownTab = activeTab;
    appCommands.splice(1, 0, {
      id: "close-tab",
      title: "Close tab",
      group: COMMAND_GROUPS.app,
      keywords: [shownTab],
      write: false,
      shortcut: shortcutLabel("close-tab"),
      run: () => onCloseTab(shownTab),
    });
  }

  return (
    <JobContext.Provider value={tracker}>
    <AppContext.Provider value={appActions}>
    <CommandContext.Provider value={registry}>
    <PaletteContext.Provider value={palette}>
    <RegisterCommands source="app" commands={appCommands} />
    <div className="flex h-screen flex-col bg-canvas text-[13.5px] text-ink antialiased select-none">
      <TitleBar
        onActions={palette.open}
        paletteOpen={paletteOpen}
        tabs={tabs}
        active={activeTab}
        unsynced={isUnsynced}
        onActivate={activate}
        onClose={onCloseTab}
        onMenuOpen={() => void refreshFolders()}
        menu={{
          folders,
          problem: menuProblem,
          historyProblem,
          listProblems,
          onOpen: openPath,
          onRemove: (path) => void onRemove(path),
          onPick: () => void onPick(),
        }}
        host={{
          state: host,
          blocked: switchBlocked,
          onMenuOpen: () => void refreshHosts(),
          menu: {
            hosts,
            problem: hostProblem,
            onSwitch: (target) => void requestSwitch(target),
            onDelete: (target) => void onDeleteHost(target),
            onAdd: () => setAddingHost(true),
          },
        }}
      />
      <HostBanner
        state={host}
        switching={switching || leaving !== null}
        onReconnect={() => void changeHost(reconnect)}
        onSwitchLocal={() => void requestSwitch("")}
      />
      {bannerProblem !== null && <AppBanner problem={bannerProblem} onDismiss={() => setBannerProblem(null)} />}
      <div className="app-body min-h-0 flex-1">
        <SectionIndex content={content} tab={tab} onTab={onTab} />
        <main className="app-content flex min-h-0 min-w-0 flex-col select-text">
          <MachineContext.Provider value={machineActions}>
            <FolderContext.Provider value={folderActions}>
              <ContentHeader
                {...header(selection, content, host)}
                loading={loading && content !== null}
                onRefresh={refresh}
                actions={
                  content?.kind === "folder" && root !== null ? (
                    // Keyed like the body: another root or mode closes these dialogs too.
                    <Fragment key={viewKey}>
                      {/* A failed upgrade check shows its problem in the body instead. */}
                      {content.snapshot.upgradeProblem === null && (
                        <UpgradeControl
                          path={root}
                          changes={content.snapshot.upgradeChanges ?? []}
                          onUpgraded={onUpgraded}
                        />
                      )}
                      <SyncPreviewControl mode={content.snapshot.mode} />
                      <SyncControl mode={content.snapshot.mode} />
                    </Fragment>
                  ) : content?.kind === "machine" ? (
                    <MachineHeaderActions key={hostKey} />
                  ) : undefined
                }
              />
              {/* Tabs, forms and dialogs act on the root they were opened for;
                  a Refresh that resolves to another root or mode remounts them. */}
              <ContentBody
                key={viewKey}
                content={content}
                path={selection.kind === "folder" ? selection.path : null}
                tab={tab}
                onTab={onTab}
                problemsOnly={problemsOnly}
                onProblemsOnly={setProblemsOnly}
                unsynced={root !== null && unsynced.has(root)}
                commitHint={commitHint}
                onDismissHint={() => setCommitHint(null)}
                savedProblem={savedProblem}
                onRefresh={refresh}
                onUpgraded={onUpgraded}
              />
            </FolderContext.Provider>
          </MachineContext.Provider>
        </main>
        <OutputPanel key={hostKey} activeTab={activeTab} />
      </div>
      <JobResults key={hostKey} />
      {closing && <ClosePrompt folders={unsyncedFolders} onCancel={() => setClosing(false)} />}
      {leaving !== null && (
        <ClosePrompt
          folders={unsyncedFolders}
          onCancel={() => setLeaving(null)}
          leave={leaveAction(host, leaving, () => void changeHost(() => switchHost(leaving)))}
        />
      )}
      {addingHost && <AddHostDialog hosts={hosts} onSaved={setHosts} onClose={() => setAddingHost(false)} />}
      {remotePicking && (
        <RemoteFolderDialog
          target={host.target}
          home={host.home}
          folders={folders}
          onOpen={openPath}
          onClose={() => setRemotePicking(false)}
        />
      )}
      {paletteOpen && <CommandPalette onClose={palette.close} />}
    </div>
    </PaletteContext.Provider>
    </CommandContext.Provider>
    </AppContext.Provider>
    </JobContext.Provider>
  );
}

// Registers App's own commands; App renders the provider, so its hooks cannot reach it.
function RegisterCommands({ source, commands }: { source: string; commands: readonly Command[] }) {
  useCommands(source, commands);
  return null;
}

function MachineHeaderActions() {
  return (
    <>
      <PruneControl />
      <JobButton
        variant="primary"
        kind={JOB_SYNC_ALL}
        path=""
        start={() => startSyncAll([])}
        runningLabel="Syncing…"
        command={{ id: "sync", title: "Sync all projects", group: COMMAND_GROUPS.actions, shortcut: shortcutLabel("sync") }}
      >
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

// The unsynced prompt before leaving current for target; Sync now syncs only current's folders.
function leaveAction(current: HostState, target: string, proceed: () => void): LeaveAction {
  const down = current.status === STATUS_DISCONNECTED;
  return {
    title: `Switch to ${hostLabel(target)} with changes not synced?`,
    skipLabel: "Switch without syncing",
    stays: `${hostLabel(current.target)} stays selected`,
    proceed,
    syncBlocked: down
      ? `The connection to ${current.target} is down, so these folders cannot be synced now. Their marks stay with ${current.target}.`
      : null,
  };
}

function header(
  selection: Selection,
  content: Content | null,
  host: HostState,
): { title: string; subtitle?: string; mode?: string } {
  if (selection.kind === "machine") {
    if (host.target !== "") {
      // The remote's own home, as its hello reported it.
      const where = host.home === "" ? "" : ` · ${host.home}`;
      return { title: host.target, subtitle: `Personal catalog, registered projects and shared store${where}` };
    }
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
