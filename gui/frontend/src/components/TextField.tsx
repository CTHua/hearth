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
      <label htmlFor={id} className="text-xs font-medium text-neutral-600">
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
        className={`min-w-0 rounded-md border border-neutral-300 bg-white px-2 py-1 text-[13px] text-neutral-900 placeholder:text-neutral-400 focus:border-blue-500 focus:outline-2 focus:outline-blue-500/30 disabled:bg-neutral-100 ${
          mono ? "font-mono text-xs" : ""
        }`}
      />
    </div>
  );
}
