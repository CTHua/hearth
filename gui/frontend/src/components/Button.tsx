import type { ReactNode } from "react";
import { useJobBusy } from "../lib/job-context";

export type ButtonVariant = "default" | "primary" | "danger" | "quiet";

const VARIANTS: Record<ButtonVariant, string> = {
  default: "border border-line-2 bg-raised text-ink hover:border-ink active:bg-surface",
  primary: "border border-accent bg-accent text-accent-ink hover:border-accent-hover hover:bg-accent-hover",
  danger: "border border-bad bg-bad text-bad-ink hover:opacity-90",
  quiet: "border border-transparent text-muted hover:bg-sunken hover:text-ink",
};

export interface ButtonProps {
  children: ReactNode;
  onClick?: () => void;
  variant?: ButtonVariant;
  type?: "button" | "submit";
  /** The id of the form a submit button outside it belongs to. */
  form?: string;
  disabled?: boolean;
  /** Writes or starts a job: also disabled while a job runs. */
  write?: boolean;
  small?: boolean;
  autoFocus?: boolean;
  title?: string;
  ariaLabel?: string;
}

export default function Button({
  children,
  onClick,
  variant = "default",
  type = "button",
  form,
  disabled = false,
  write = false,
  small = false,
  autoFocus = false,
  title,
  ariaLabel,
}: ButtonProps) {
  const busy = useJobBusy();
  const size = small ? "h-7 px-3 text-[12.5px]" : "h-9 px-4 text-[13.5px]";
  return (
    <button
      type={type}
      form={form}
      onClick={onClick}
      disabled={disabled || (write && busy)}
      autoFocus={autoFocus}
      title={title}
      aria-label={ariaLabel}
      className={`inline-flex shrink-0 items-center justify-center gap-1.5 whitespace-nowrap rounded-full font-semibold transition-colors focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent disabled:cursor-not-allowed disabled:opacity-45 ${size} ${VARIANTS[variant]}`}
    >
      {children}
    </button>
  );
}
