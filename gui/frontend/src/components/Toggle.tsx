import { useEffect, useRef } from "react";
import { useJobBusy } from "../lib/job-context";

export interface ToggleProps {
  checked: boolean;
  /** Some members of a group are on. */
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
      disabled={disabled || busy}
      // A mixed group turns fully on, like the TUI's group title row.
      onChange={() => onChange(mixed || !checked)}
      className="size-3.5 cursor-pointer accent-blue-600 disabled:cursor-not-allowed disabled:opacity-50"
    />
  );
}
