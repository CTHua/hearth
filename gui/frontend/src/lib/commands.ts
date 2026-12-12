// What the command palette lists: each view registers the actions it can do
// right now, and the palette filters and runs them. A pure module: tested by
// compiling it alone and asserting in node.

export interface Command {
  /** Unique within the registry, such as "sync" or "tab:/path/to/repo". */
  id: string;
  title: string;
  /** Heading the palette groups rows under, such as "Actions" or "Tabs". */
  group: string;
  /** Extra words a query matches, such as a folder's full path. */
  keywords?: readonly string[];
  /** Changes files or starts a job: disabled while a job runs. */
  write: boolean;
  /** Shown at the right of the row, such as "⌘S". */
  shortcut?: string;
  run: () => void;
}

/** Whether a command can run now: writes wait while a job runs. */
export function canRun(command: Command, busy: boolean): boolean {
  return !(command.write && busy);
}

/**
 * Runs command unless it is disabled, closing the palette first, so a
 * command that opens a dialog never stacks it on the palette. Returns
 * whether it ran.
 */
export function runCommand(command: Command, busy: boolean, closePalette: () => void): boolean {
  if (!canRun(command, busy)) return false;
  closePalette();
  command.run();
  return true;
}

// Lower is better; null is no match.
function rank(command: Command, query: string): number | null {
  const title = command.title.toLowerCase();
  if (title.startsWith(query)) return 0;
  if (title.split(/[\s/·…-]+/).some((word) => word.startsWith(query))) return 1;
  if (title.includes(query)) return 2;
  if ((command.keywords ?? []).some((word) => word.toLowerCase().includes(query))) return 3;
  return null;
}

/**
 * Commands matching query, best first: title prefix, then a word of the
 * title, then anywhere in the title, then a keyword. Ties keep registry
 * order. An empty query keeps every command in order.
 */
export function filterCommands(commands: readonly Command[], query: string): Command[] {
  const wanted = query.trim().toLowerCase();
  if (wanted === "") return [...commands];
  const ranked: { command: Command; rank: number; at: number }[] = [];
  commands.forEach((command, at) => {
    const score = rank(command, wanted);
    if (score !== null) ranked.push({ command, rank: score, at });
  });
  ranked.sort((a, b) => a.rank - b.rank || a.at - b.at);
  return ranked.map((item) => item.command);
}

type Listener = () => void;

/**
 * Commands by source: each mounted view replaces its own list, and removing
 * a source drops its commands. list() is in source registration order and
 * stays the same array until a source changes (for useSyncExternalStore).
 */
export class CommandRegistry {
  private readonly sources = new Map<string, readonly Command[]>();
  private readonly listeners = new Set<Listener>();
  private snapshot: readonly Command[] = [];

  subscribe = (listener: Listener): (() => void) => {
    this.listeners.add(listener);
    return () => this.listeners.delete(listener);
  };

  list = (): readonly Command[] => this.snapshot;

  set(source: string, commands: readonly Command[]): void {
    this.sources.set(source, commands);
    this.changed();
  }

  remove(source: string): void {
    if (!this.sources.delete(source)) return;
    this.changed();
  }

  private changed(): void {
    this.snapshot = [...this.sources.values()].flat();
    for (const listener of this.listeners) listener();
  }
}
