import { useId } from "react";
import { HEALTH_DOT } from "./StatusChip";
import { COMMAND_GROUPS, useCommands } from "../lib/command-context";
import { HEALTH_LABEL, HEALTH_ORDER } from "../lib/health";
import { shortcutLabel } from "../lib/shortcuts";
import type { HealthCounts } from "../lib/health";

export interface HealthBarProps {
  counts: HealthCounts;
  problemsOnly: boolean;
  onProblemsOnly: (on: boolean) => void;
}

/** "N of M items need a look", a bar split by health class, and the Problems only switch. */
export default function HealthBar({ counts, problemsOnly, onProblemsOnly }: HealthBarProps) {
  const switchId = useId();
  const noun = counts.total === 1 ? "item needs" : "items need";
  useCommands("health-bar", [
    {
      id: "problems-only",
      title: "Problems only",
      group: COMMAND_GROUPS.app,
      keywords: [problemsOnly ? "on" : "off", "filter"],
      write: false,
      shortcut: shortcutLabel("problems-only"),
      run: () => onProblemsOnly(!problemsOnly),
    },
  ]);
  return (
    <section aria-label="Health" className="rounded-2xl border border-line bg-raised px-5 py-4">
      <div className="mb-3 flex flex-wrap items-center gap-3">
        <p className="font-display text-[20px] font-semibold tracking-tight text-ink">
          {counts.needLook} of {counts.total} {noun} a look
        </p>
        <label htmlFor={switchId} className="ml-auto flex cursor-pointer items-center gap-2 text-[13px] font-semibold">
          {/* Not a write: a plain checkbox styled like Toggle, enabled while a job runs. */}
          <input
            id={switchId}
            type="checkbox"
            checked={problemsOnly}
            onChange={(event) => onProblemsOnly(event.target.checked)}
            className="relative h-[22px] w-[38px] shrink-0 cursor-pointer appearance-none rounded-full bg-off-bar transition-colors after:absolute after:left-[3px] after:top-[3px] after:size-4 after:rounded-full after:bg-knob after:shadow-sm after:transition-transform after:content-[''] checked:bg-accent checked:after:translate-x-4 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent"
          />
          Problems only
        </label>
      </div>
      <div className="flex h-3.5 gap-0.5 overflow-hidden rounded-full bg-sunken" aria-hidden>
        {HEALTH_ORDER.map((health) =>
          counts[health] === 0 ? null : (
            <i key={health} className={`block h-full ${HEALTH_DOT[health]}`} style={{ flexGrow: counts[health] }} />
          ),
        )}
      </div>
      <ul className="mt-3 flex flex-wrap gap-x-5 gap-y-2 text-[13px]">
        {HEALTH_ORDER.map((health) => (
          <li key={health} className="flex items-center gap-2" data-health={health}>
            <span aria-hidden className={`size-2.5 rounded-[3px] ${HEALTH_DOT[health]}`} />
            <b className="font-mono font-medium">{counts[health]}</b>
            <span className="text-muted">{HEALTH_LABEL[health]}</span>
          </li>
        ))}
      </ul>
    </section>
  );
}
