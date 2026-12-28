import { useEffect, useRef } from "react";
import { useJobBusy } from "../lib/job-context";
import { lockable } from "../lib/lockable";

export interface ToggleProps {
  checked: boolean;
  /** Some members of a group are on: drawn half way and locked, since one click cannot say what it would write. */
  mixed?: boolean;
  /** Read by screen readers, such as "Use skill review". */
  label: string;
  disabled?: boolean;
  onChange: (on: boolean) => void;
}

/** An on/off switch for one personal choice. */
export default function Toggle({ checked, mixed = false, label, disabled = false, onChange }: ToggleProps) {
  // Every switch writes, so none works while a job runs.
  const busy = useJobBusy();
  const locked = disabled || busy || mixed;
  const ref = useRef<HTMLInputElement>(null);
  useEffect(() => {
    if (ref.current !== null) ref.current.indeterminate = mixed;
  }, [mixed]);
  return (
    <input
      ref={ref}
      type="checkbox"
      checked={checked}
      aria-label={label}
      title={label}
      {...lockable(locked)}
      onChange={() => {
        if (!locked) onChange(!checked);
      }}
      className="relative h-[22px] w-[38px] shrink-0 cursor-pointer appearance-none rounded-full bg-off-bar align-middle transition-colors after:absolute after:left-[3px] after:top-[3px] after:size-4 after:rounded-full after:bg-knob after:shadow-sm after:transition-transform after:content-[''] checked:bg-ok-bar checked:after:translate-x-4 indeterminate:bg-sync-bar indeterminate:after:translate-x-2 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent aria-disabled:cursor-not-allowed aria-disabled:opacity-50"
    />
  );
}
