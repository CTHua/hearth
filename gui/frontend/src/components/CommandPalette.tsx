import { useEffect, useId, useMemo, useState } from "react";
import type { KeyboardEvent } from "react";
import Modal from "./Modal";
import { GROUP_ORDER, useCommandList } from "../lib/command-context";
import { canRun, filterCommands, runCommand } from "../lib/commands";
import type { Command } from "../lib/commands";
import { useJobBusy } from "../lib/job-context";

export interface CommandPaletteProps {
  /** Called on Esc and before a command runs; the parent closes the palette by no longer rendering it. */
  onClose: () => void;
}

interface Section {
  group: string;
  commands: Command[];
}

// Groups in GROUP_ORDER first, any other in order of appearance; rows keep the filter's order.
function sections(commands: readonly Command[]): Section[] {
  const byGroup = new Map<string, Command[]>();
  for (const command of commands) {
    const rows = byGroup.get(command.group) ?? [];
    rows.push(command);
    byGroup.set(command.group, rows);
  }
  const rank = (group: string) => {
    const at = GROUP_ORDER.indexOf(group);
    return at < 0 ? GROUP_ORDER.length : at;
  };
  return [...byGroup]
    .map(([group, rows]) => ({ group, commands: rows }))
    .sort((a, b) => rank(a.group) - rank(b.group));
}

/**
 * The ⌘K command palette: what the shown view can do now and every tab.
 * Typing filters, ↑/↓ move, Enter runs, Esc closes; writes are disabled
 * while a job runs. A Modal, so focus goes back where it was on close.
 */
export default function CommandPalette({ onClose }: CommandPaletteProps) {
  const commands = useCommandList();
  const busy = useJobBusy();
  const [query, setQuery] = useState("");
  const [selected, setSelected] = useState(0);
  const listId = useId();

  const shown = useMemo(() => sections(filterCommands(commands, query)), [commands, query]);
  // The rows in the order they are drawn, which ↑/↓ walk.
  const rows = useMemo(() => shown.flatMap((section) => section.commands), [shown]);
  const current = rows.length === 0 ? -1 : Math.min(selected, rows.length - 1);
  const optionId = (at: number) => `${listId}-${at}`;

  useEffect(() => {
    if (current < 0) return;
    document.getElementById(optionId(current))?.scrollIntoView({ block: "nearest" });
  });

  const run = (command: Command) => {
    runCommand(command, busy, onClose);
  };

  const onKeyDown = (event: KeyboardEvent<HTMLInputElement>) => {
    // An input method is composing: Enter and the arrows pick its candidates.
    // WebKit reports some of those keys only as keyCode 229.
    if (event.nativeEvent.isComposing || event.keyCode === 229) return;
    if (event.key === "ArrowDown" || event.key === "ArrowUp") {
      event.preventDefault();
      if (rows.length === 0) return;
      const step = event.key === "ArrowDown" ? 1 : -1;
      // Wraps at both ends.
      setSelected((current + step + rows.length) % rows.length);
      return;
    }
    if (event.key === "Enter") {
      event.preventDefault();
      if (current >= 0) run(rows[current]);
    }
  };

  let at = -1;
  return (
    <Modal title="Actions" onClose={onClose} wide>
      <input
        type="text"
        role="combobox"
        aria-expanded
        aria-controls={listId}
        aria-activedescendant={current >= 0 ? optionId(current) : undefined}
        aria-label="Search actions and tabs"
        placeholder="Search actions and tabs…"
        autoComplete="off"
        spellCheck={false}
        value={query}
        onChange={(event) => {
          setQuery(event.target.value);
          setSelected(0);
        }}
        onKeyDown={onKeyDown}
        className="h-10 w-full rounded-[10px] border border-line-2 bg-canvas px-3 text-[14px] text-ink placeholder:text-muted focus-visible:outline-2 focus-visible:outline-offset-1 focus-visible:outline-accent"
      />
      <ul id={listId} role="listbox" aria-label="Actions" className="max-h-[52vh] overflow-y-auto select-none">
        {rows.length === 0 && <li className="px-3 py-6 text-center text-muted">No matching actions.</li>}
        {shown.map((section) => (
          <li key={section.group} role="presentation" className="pb-1">
            <p className="px-3 pb-1 pt-2.5 text-[12px] font-semibold text-muted">{section.group}</p>
            <ul role="presentation">
              {section.commands.map((command) => {
                at++;
                const index = at;
                const enabled = canRun(command, busy);
                const active = index === current;
                return (
                  <li
                    key={command.id}
                    id={optionId(index)}
                    role="option"
                    aria-selected={active}
                    aria-disabled={!enabled}
                    data-command={command.id}
                    onMouseMove={() => {
                      if (!active) setSelected(index);
                    }}
                    onClick={() => run(command)}
                    className={`flex h-9 items-center gap-3 rounded-[10px] px-3 text-[13.5px] ${
                      active ? "bg-accent-soft" : ""
                    } ${enabled ? "cursor-pointer text-ink" : "cursor-not-allowed text-muted opacity-60"}`}
                  >
                    <span className="min-w-0 flex-1 truncate font-medium">{command.title}</span>
                    {!enabled && <span className="text-[12px]">A job is running</span>}
                    {command.shortcut !== undefined && command.shortcut !== "" && (
                      <kbd className="shrink-0 rounded-md border border-line bg-surface px-1.5 py-0.5 font-mono text-[12px] text-muted">
                        {command.shortcut}
                      </kbd>
                    )}
                  </li>
                );
              })}
            </ul>
          </li>
        ))}
      </ul>
    </Modal>
  );
}
