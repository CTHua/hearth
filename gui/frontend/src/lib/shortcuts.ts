// The keyboard shortcuts: one table that both the key handler and the hint
// list in the section index read. macOS only (⌘); the GUI is not built for
// other platforms. A pure module: tested by compiling it alone and asserting in node.

export type ShortcutId = "palette" | "sync" | "open" | "cancel" | "close-tab" | "problems-only" | "tab";

export interface Shortcut {
  id: ShortcutId;
  /** KeyboardEvent.key, lowercased; "digit" stands for 1–9. */
  key: string;
  shift: boolean;
  /** As shown in the hint list. */
  label: string;
  description: string;
}

export const SHORTCUTS: readonly Shortcut[] = [
  { id: "palette", key: "k", shift: false, label: "⌘K", description: "Actions" },
  { id: "sync", key: "s", shift: false, label: "⌘S", description: "Sync" },
  { id: "open", key: "o", shift: false, label: "⌘O", description: "Open folder…" },
  { id: "cancel", key: ".", shift: false, label: "⌘.", description: "Cancel job" },
  { id: "close-tab", key: "w", shift: false, label: "⌘W", description: "Close tab" },
  { id: "problems-only", key: "p", shift: true, label: "⇧⌘P", description: "Problems only" },
  { id: "tab", key: "digit", shift: false, label: "⌘1–9", description: "Switch tab" },
];

/** The fields of a KeyboardEvent this module reads. */
export interface KeyInput {
  key: string;
  metaKey: boolean;
  shiftKey: boolean;
  ctrlKey: boolean;
  altKey: boolean;
}

export interface KeyContext {
  /** Focus is in a text field, text area, select or contenteditable element. */
  inEditable: boolean;
  /** Any <dialog> is open; Esc and every key belong to it. */
  dialogOpen: boolean;
}

export type ShortcutMatch = { id: Exclude<ShortcutId, "tab"> } | { id: "tab"; position: number } | null;

/**
 * The shortcut a key press triggers, or null. Nothing fires while a dialog
 * is open; inside a text field only ⌘K does, so typing keeps its keys.
 */
export function matchShortcut(event: KeyInput, context: KeyContext): ShortcutMatch {
  if (context.dialogOpen) return null;
  if (!event.metaKey || event.ctrlKey || event.altKey) return null;
  const key = event.key.toLowerCase();
  // Digits match the table's "digit" row, so the hint list and the handler stay one definition.
  const tableKey = /^[1-9]$/.test(key) ? "digit" : key;
  const found = SHORTCUTS.find((item) => item.key === tableKey && item.shift === event.shiftKey);
  let match: ShortcutMatch = null;
  if (found?.id === "tab") match = { id: "tab", position: Number(key) };
  else if (found !== undefined) match = { id: found.id };
  if (match === null) return null;
  if (context.inEditable && match.id !== "palette") return null;
  return match;
}

/** The fields of an event target this module reads. */
export interface TargetInput {
  tagName?: string;
  isContentEditable?: boolean;
  type?: string;
}

// Inputs that take no typed text, so shortcuts still work on them.
const NON_TEXT_INPUTS = new Set(["checkbox", "radio", "button", "submit", "reset", "range", "color", "file"]);

export function isEditableTarget(target: TargetInput | null): boolean {
  if (target === null) return false;
  if (target.isContentEditable === true) return true;
  const tag = (target.tagName ?? "").toUpperCase();
  if (tag === "TEXTAREA" || tag === "SELECT") return true;
  if (tag !== "INPUT") return false;
  return !NON_TEXT_INPUTS.has((target.type ?? "text").toLowerCase());
}

/** The hint label of a shortcut, for command palette rows. */
export function shortcutLabel(id: ShortcutId): string {
  return SHORTCUTS.find((item) => item.id === id)?.label ?? "";
}
