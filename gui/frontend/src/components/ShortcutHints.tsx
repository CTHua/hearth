import { SHORTCUTS } from "../lib/shortcuts";

/** The keyboard shortcuts at the bottom of the section index, from the table the key handler reads. */
export default function ShortcutHints() {
  return (
    <section aria-label="Keyboard shortcuts" className="mt-auto border-t border-line px-2 pt-4">
      <h2 className="mb-1.5 text-[12.5px] font-semibold text-muted">Shortcuts</h2>
      <dl className="grid grid-cols-[max-content_1fr] gap-x-3 gap-y-1 text-[12.5px]">
        {SHORTCUTS.map((shortcut) => (
          <div key={shortcut.id} className="contents" data-shortcut={shortcut.id}>
            <dt>
              <kbd className="font-mono text-[12px] text-ink">{shortcut.label}</kbd>
            </dt>
            <dd className="truncate text-muted">{shortcut.description}</dd>
          </div>
        ))}
      </dl>
    </section>
  );
}
