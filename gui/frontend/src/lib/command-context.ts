import { createContext, useContext, useEffect, useRef, useSyncExternalStore } from "react";
import { CommandRegistry } from "./commands";
import type { Command } from "./commands";

/** Palette groups, in the order the palette shows them. */
export const COMMAND_GROUPS = { actions: "Actions", app: "App", tabs: "Tabs" } as const;
export const GROUP_ORDER: readonly string[] = [COMMAND_GROUPS.actions, COMMAND_GROUPS.app, COMMAND_GROUPS.tabs];

/** The app's command registry. The default is a private one, for views rendered outside App. */
export const CommandContext = createContext<CommandRegistry>(new CommandRegistry());

export function useCommandRegistry(): CommandRegistry {
  return useContext(CommandContext);
}

/** Opens and closes the command palette; both do nothing when it is already so. */
export interface PaletteControl {
  open: () => void;
  close: () => void;
}

/** The app's palette. The default does nothing, for views rendered outside App. */
export const PaletteContext = createContext<PaletteControl>({ open: () => {}, close: () => {} });

export function usePalette(): PaletteControl {
  return useContext(PaletteContext);
}

/**
 * Whether the calling component is still mounted, for async replies: a reply
 * that lands after the user left the view must not close the palette they
 * opened elsewhere, nor set state of a view that is gone.
 */
export function useMounted(): () => boolean {
  const mounted = useRef(false);
  useEffect(() => {
    mounted.current = true;
    return () => {
      mounted.current = false;
    };
  }, []);
  return () => mounted.current;
}

/** Every registered command; re-renders when a source changes its list. */
export function useCommandList(): readonly Command[] {
  const registry = useCommandRegistry();
  return useSyncExternalStore(registry.subscribe, registry.list);
}

// What a command shows; a change re-registers the list, a new run does not.
function signature(commands: readonly Command[]): string {
  return JSON.stringify(
    commands.map(({ id, title, group, keywords, write, shortcut }) => [id, title, group, keywords, write, shortcut]),
  );
}

/**
 * Registers what the calling view can do now under source, and removes it on
 * unmount. Each registered run calls the run of the latest render, so a
 * command never acts on stale state; source must be unique per mounted view.
 */
export function useCommands(source: string, commands: readonly Command[]): void {
  const registry = useCommandRegistry();
  const latest = useRef<readonly Command[]>(commands);
  useEffect(() => {
    latest.current = commands;
  });
  const shape = signature(commands);
  useEffect(() => {
    if (latest.current.length === 0) {
      registry.remove(source);
      return;
    }
    const registered = latest.current.map((command) => ({
      ...command,
      run: () => latest.current.find((item) => item.id === command.id)?.run(),
    }));
    registry.set(source, registered);
  }, [registry, source, shape]);
  useEffect(() => () => registry.remove(source), [registry, source]);
}
