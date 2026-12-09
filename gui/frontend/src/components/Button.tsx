import type { ReactNode } from "react";
import { useJobBusy } from "../lib/job-context";

export type ButtonVariant = "default" | "primary" | "danger" | "quiet";

const VARIANTS: Record<ButtonVariant, string> = {
  default: "border border-neutral-300 bg-white text-neutral-700 shadow-xs hover:bg-neutral-50 active:bg-neutral-100",
  primary: "border border-blue-700 bg-blue-600 text-white shadow-xs hover:bg-blue-700 active:bg-blue-800",
  danger: "border border-red-700 bg-red-600 text-white shadow-xs hover:bg-red-700 active:bg-red-800",
  quiet: "text-neutral-600 hover:bg-neutral-200/60 hover:text-neutral-900",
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
  const size = small ? "px-1.5 py-0.5 text-xs" : "px-2.5 py-1 text-[13px]";
  return (
    <button
      type={type}
      form={form}
      onClick={onClick}
      disabled={disabled || (write && busy)}
      autoFocus={autoFocus}
      title={title}
      aria-label={ariaLabel}
      className={`inline-flex items-center gap-1.5 whitespace-nowrap rounded-md focus-visible:outline-2 focus-visible:outline-offset-1 focus-visible:outline-blue-500 disabled:cursor-not-allowed disabled:opacity-50 ${size} ${VARIANTS[variant]}`}
    >
      {children}
    </button>
  );
}
