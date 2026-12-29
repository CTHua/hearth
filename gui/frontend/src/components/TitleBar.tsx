import { useEffect, useLayoutEffect, useRef, useState } from "react";
import type { MouseEvent as ReactMouseEvent, ReactNode, RefObject } from "react";
import FolderMenu, { menuHasProblems } from "./FolderMenu";
import type { FolderMenuProps } from "./FolderMenu";
import HostMenu from "./HostMenu";
import type { HostMenuProps } from "./HostMenu";
import { ChevronIcon, CloseIcon, LaptopIcon, PlusIcon, ServerIcon } from "./Icons";
import type { HostState } from "../lib/api";
import { baseName } from "../lib/format";
import { STATUS_DISCONNECTED, hostLabel } from "../lib/host-status";
import { MACHINE_TAB } from "../lib/open-tabs";
import type { OpenTabs } from "../lib/open-tabs";
import { shortcutLabel } from "../lib/shortcuts";

export interface TitleBarProps {
  tabs: OpenTabs;
  /** The highlighted tab; null while a folder that has no tab yet is being opened. */
  active: string | null;
  /** The folder root has saved choices that no sync applied. */
  unsynced: (root: string) => boolean;
  onActivate: (key: string) => void;
  /** Closes the tab only: the recent list and unsynced marks stay. */
  onClose: (root: string) => void;
  /** The "+" menu opened; the parent may read the folder list again. */
  onMenuOpen: () => void;
  menu: FolderMenuProps;
  /** Opens the command palette. */
  onActions: () => void;
  /** The command palette is open: the "+" menu closes so a single Esc closes the palette. */
  paletteOpen: boolean;
  host: HostSwitcherProps;
}

export interface HostSwitcherProps {
  /** The host the window manages, and its connection. */
  state: HostState;
  /** Why switching is unavailable now (a job or a write runs); null when it works. */
  blocked: string | null;
  menu: Omit<HostMenuProps, "current">;
  /** The switcher's menu opened; the parent may read the host list again. */
  onMenuOpen: () => void;
}

// The macOS traffic lights sit over the left end of this bar (hidden-inset title bar in gui/main.go).
const LIGHTS_INSET = "pl-[92px]";
const MENU_WIDTH = 380;
const HOST_MENU_WIDTH = 300;
const EDGE = 8;

/*
 * A press on the draggable part of the bar hands the gesture to the native window drag, so the
 * web view never sees the mouseup and keeps extending a text selection into the page.
 * user-select: none on the bar does not stop that; cancelling the press's default does.
 * The Wails runtime arms the drag in its own capture listener and ignores defaultPrevented.
 */
function preventDragSelection(event: ReactMouseEvent<HTMLElement>): void {
  if (event.button !== 0 || !(event.target instanceof Element)) return;
  if (getComputedStyle(event.target).getPropertyValue("--wails-draggable").trim() === "drag") {
    event.preventDefault();
  }
}

interface Popup<T extends HTMLElement> {
  open: boolean;
  at: { left: number; top: number };
  anchor: RefObject<T | null>;
  popup: RefObject<HTMLDivElement | null>;
  close: (refocus: boolean) => void;
  toggle: () => void;
}

// A popup under a title bar button: Esc, a press outside and a resize close it.
function usePopup<T extends HTMLElement>(width: number, paletteOpen: boolean, onOpen: () => void): Popup<T> {
  const [open, setOpen] = useState(false);
  const [at, setAt] = useState({ left: 0, top: 0 });
  const anchor = useRef<T>(null);
  const popup = useRef<HTMLDivElement>(null);

  const close = (refocus: boolean) => {
    setOpen(false);
    if (refocus) anchor.current?.focus();
  };

  useLayoutEffect(() => {
    if (!open || anchor.current === null) return;
    const rect = anchor.current.getBoundingClientRect();
    const left = Math.max(EDGE, Math.min(rect.left, window.innerWidth - width - EDGE));
    setAt({ left, top: rect.bottom + 6 });
    // Keyboard users land in the menu; Esc brings them back to the button.
    popup.current?.querySelector<HTMLButtonElement>("button:not(:disabled)")?.focus();
  }, [open, width]);

  // The palette opened over the menu (⌘K or Actions): close the menu and
  // put focus on its button. A layout effect, and the title bar renders
  // before the palette, so this runs before the palette's Modal records the
  // button as the element to give focus back to.
  useLayoutEffect(() => {
    if (paletteOpen && open) close(true);
  }, [paletteOpen, open]);

  useEffect(() => {
    if (!open) return;
    const onKey = (event: KeyboardEvent) => {
      if (event.key !== "Escape") return;
      event.preventDefault();
      close(true);
    };
    const onDown = (event: PointerEvent) => {
      const target = event.target;
      if (!(target instanceof Node)) return;
      if (popup.current?.contains(target) || anchor.current?.contains(target)) return;
      close(false);
    };
    const onResize = () => close(false);
    document.addEventListener("keydown", onKey);
    document.addEventListener("pointerdown", onDown);
    window.addEventListener("resize", onResize);
    return () => {
      document.removeEventListener("keydown", onKey);
      document.removeEventListener("pointerdown", onDown);
      window.removeEventListener("resize", onResize);
    };
  }, [open]);

  const toggle = () => {
    if (open) {
      close(true);
      return;
    }
    setOpen(true);
    onOpen();
  };

  return { open, at, anchor, popup, close, toggle };
}

/** The window's title bar: tabs for This machine and each open folder, the "+" folder menu and the host switcher. */
export default function TitleBar({ tabs, active, unsynced, onActivate, onClose, onMenuOpen, menu, onActions, paletteOpen, host }: TitleBarProps) {
  const folders = usePopup<HTMLButtonElement>(MENU_WIDTH, paletteOpen, onMenuOpen);
  const hostPopup = usePopup<HTMLButtonElement>(HOST_MENU_WIDTH, paletteOpen, host.onMenuOpen);
  const { open, at, popup, close, toggle } = folders;
  const plus = folders.anchor;
  const switcherDisabled = host.blocked !== null;

  // The switcher turned off (a job or a write started): its menu goes too.
  const hostMenuOpen = hostPopup.open;
  const closeHostMenu = hostPopup.close;
  useEffect(() => {
    if (switcherDisabled && hostMenuOpen) closeHostMenu(false);
  }, [switcherDisabled, hostMenuOpen, closeHostMenu]);

  // Keeps the active tab in view: when another one is picked, when the bar
  // gets narrower, and when an unsynced dot widens any tab and moves the rest.
  const nav = useRef<HTMLElement>(null);
  useEffect(() => {
    const tab = nav.current?.querySelector("[aria-current=page]");
    if (nav.current === null || !tab) return;
    const observer = new ResizeObserver(() => tab.scrollIntoView({ block: "nearest", inline: "nearest" }));
    for (const element of [nav.current, ...nav.current.children]) observer.observe(element);
    return () => observer.disconnect();
  }, [active, tabs.roots]);

  const machineLabel = host.state.target === "" ? "This machine" : host.state.target;
  const warn = menuHasProblems(menu);
  return (
    <header
      className={`drag-region flex h-[52px] shrink-0 items-end gap-2 bg-band pr-4 text-band-ink ${LIGHTS_INSET}`}
      onMouseDown={preventDragSelection}
    >
      <nav ref={nav} aria-label="Open folders" className="flex min-w-0 items-end gap-1 overflow-x-auto [scrollbar-width:none]">
        <Tab
          label={machineLabel}
          title={host.state.target === "" ? "This machine" : `This machine: ${host.state.target}`}
          active={active === MACHINE_TAB}
          onActivate={() => onActivate(MACHINE_TAB)}
        >
          {host.state.target === "" ? <LaptopIcon size={15} /> : <ServerIcon size={15} />}
        </Tab>
        {tabs.roots.map((root) => (
          <Tab
            key={root}
            label={baseName(root)}
            title={root}
            active={active === root}
            dot={unsynced(root)}
            onActivate={() => onActivate(root)}
            onClose={() => onClose(root)}
          />
        ))}
      </nav>
      {/* mb-1 centres the 32px buttons on the 40px bottom-aligned tabs. */}
      <div className="no-drag mb-1 shrink-0">
        <button
          ref={plus}
          type="button"
          onClick={toggle}
          aria-haspopup="dialog"
          aria-expanded={open}
          aria-label={warn ? "Open a folder (the folder list has problems)" : "Open a folder"}
          title="Open a folder"
          className={`relative flex size-8 items-center justify-center rounded-[10px] border border-dashed border-band-muted text-band-ink hover:bg-band-2 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-band-ink ${
            open ? "bg-band-2" : ""
          }`}
        >
          <PlusIcon size={15} />
          {warn && <span aria-hidden className="absolute -right-1 -top-1 size-2.5 rounded-full bg-bad-bar ring-2 ring-band" />}
        </button>
      </div>
      <div className="no-drag mb-1 ml-auto flex shrink-0 items-center gap-2">
        <HostButton
          state={host.state}
          blocked={host.blocked}
          open={hostPopup.open}
          anchor={hostPopup.anchor}
          onToggle={hostPopup.toggle}
        />
        <button
          type="button"
          onClick={onActions}
          aria-haspopup="dialog"
          aria-keyshortcuts="Meta+K"
          className="flex h-8 items-center gap-2 rounded-[10px] border border-band-muted/60 px-3 text-[13px] font-medium text-band-ink hover:bg-band-2 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-band-ink"
        >
          Actions
          <kbd className="font-mono text-[12px] text-band-muted">{shortcutLabel("palette")}</kbd>
        </button>
      </div>
      {open && (
        <div
          ref={popup}
          role="dialog"
          aria-label="Folders"
          style={{ left: at.left, top: at.top }}
          className="no-drag fixed z-40 overflow-hidden rounded-2xl border border-line-2 bg-raised shadow-2xl shadow-shadow select-none"
        >
          <FolderMenu
            {...menu}
            onOpen={(path) => {
              close(false);
              menu.onOpen(path);
            }}
            onPick={() => {
              close(false);
              menu.onPick();
            }}
          />
        </div>
      )}
      {hostPopup.open && (
        <div
          ref={hostPopup.popup}
          role="dialog"
          aria-label="Hosts"
          style={{ left: hostPopup.at.left, top: hostPopup.at.top }}
          className="no-drag fixed z-40 overflow-hidden rounded-2xl border border-line-2 bg-raised shadow-2xl shadow-shadow select-none"
        >
          <HostMenu
            {...host.menu}
            current={host.state.target}
            onSwitch={(target) => {
              hostPopup.close(false);
              host.menu.onSwitch(target);
            }}
            onAdd={() => {
              hostPopup.close(false);
              host.menu.onAdd();
            }}
          />
        </div>
      )}
    </header>
  );
}

interface HostButtonProps {
  state: HostState;
  blocked: string | null;
  open: boolean;
  anchor: RefObject<HTMLButtonElement | null>;
  onToggle: () => void;
}

// The connection's dot: green connected, amber connecting, red disconnected; none for This Mac.
function statusDot(state: HostState): { tone: string; label: string } | null {
  if (state.connectingTo !== "") return { tone: "bg-sync-bar", label: `connecting to ${state.connectingTo}` };
  if (state.target === "") return null;
  if (state.status === STATUS_DISCONNECTED) return { tone: "bg-bad-bar", label: "disconnected" };
  return { tone: "bg-ok-bar", label: "connected" };
}

function HostButton({ state, blocked, open, anchor, onToggle }: HostButtonProps) {
  const label = hostLabel(state.target);
  const dot = statusDot(state);
  const describe = dot === null ? label : `${label} (${dot.label})`;
  return (
    <button
      ref={anchor}
      type="button"
      onClick={onToggle}
      disabled={blocked !== null}
      aria-haspopup="dialog"
      aria-expanded={open}
      aria-label={`Host: ${describe}`}
      title={blocked ?? `Host: ${describe}`}
      className={`flex h-8 max-w-[220px] items-center gap-2 rounded-[10px] border border-band-muted/60 px-3 text-[13px] font-medium text-band-ink hover:bg-band-2 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-band-ink disabled:cursor-not-allowed disabled:opacity-50 disabled:hover:bg-transparent ${
        open ? "bg-band-2" : ""
      }`}
    >
      {state.target === "" ? <LaptopIcon size={14} /> : <ServerIcon size={14} />}
      {dot !== null && <span aria-hidden className={`size-2 shrink-0 rounded-full ${dot.tone}`} />}
      <span className={`truncate ${state.target === "" ? "" : "font-mono text-[12px]"}`}>{label}</span>
      <ChevronIcon size={12} open />
    </button>
  );
}

interface TabProps {
  label: string;
  title: string;
  active: boolean;
  /** Unsynced choices in this folder. */
  dot?: boolean;
  onActivate: () => void;
  /** Absent for This machine, which cannot be closed. */
  onClose?: () => void;
  /** An icon before the label. */
  children?: ReactNode;
}

function Tab({ label, title, active, dot = false, onActivate, onClose, children }: TabProps) {
  const tone = active ? "bg-canvas text-ink" : "text-band-muted hover:bg-band-2 hover:text-band-ink";
  return (
    <div className="no-drag relative flex shrink-0 items-center">
      <button
        type="button"
        onClick={onActivate}
        title={title}
        aria-current={active ? "page" : undefined}
        className={`flex h-10 max-w-[220px] items-center gap-2 rounded-t-xl text-[13.5px] font-medium transition-colors focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-accent ${
          onClose === undefined ? "px-3.5" : "pl-3.5 pr-9"
        } ${tone}`}
      >
        {children}
        {dot && <span className="size-2 shrink-0 rounded-full bg-sync-bar" aria-label="Changes not synced" role="img" />}
        <span className="truncate">{label}</span>
      </button>
      {onClose !== undefined && (
        <button
          type="button"
          onClick={onClose}
          title={`Close ${title}`}
          aria-label={`Close tab ${label}`}
          className={`absolute right-2 flex size-[22px] items-center justify-center rounded-md opacity-75 hover:bg-band-muted/25 hover:opacity-100 focus-visible:outline-2 focus-visible:outline-accent ${
            active ? "text-muted" : "text-band-muted"
          }`}
        >
          <CloseIcon size={11} />
        </button>
      )}
    </div>
  );
}
