import { useId } from "react";

export interface TextFieldProps {
  label: string;
  value: string;
  onChange: (value: string) => void;
  /** What a blank field means, like the TUI's hints. */
  placeholder?: string;
  disabled?: boolean;
  autoFocus?: boolean;
  mono?: boolean;
}

export default function TextField({
  label,
  value,
  onChange,
  placeholder,
  disabled = false,
  autoFocus = false,
  mono = false,
}: TextFieldProps) {
  const id = useId();
  return (
    <div className="grid grid-cols-[6rem_1fr] items-center gap-3">
      <label htmlFor={id} className="text-xs font-medium text-muted">
        {label}
      </label>
      <input
        id={id}
        type="text"
        value={value}
        onChange={(event) => onChange(event.target.value)}
        placeholder={placeholder}
        disabled={disabled}
        autoFocus={autoFocus}
        spellCheck={false}
        autoComplete="off"
        autoCapitalize="off"
        className={`h-9 min-w-0 rounded-[10px] border border-line-2 bg-surface px-3 text-[13.5px] text-ink placeholder:text-muted focus:border-accent focus:outline-2 focus:outline-accent/30 disabled:bg-sunken ${
          mono ? "font-mono text-xs" : ""
        }`}
      />
    </div>
  );
}
