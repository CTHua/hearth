import type { ReactNode } from "react";
import type { Tone } from "../lib/format";

const TONES: Record<Tone, string> = {
  ok: "bg-emerald-50 text-emerald-700 ring-emerald-600/20",
  muted: "bg-neutral-100 text-neutral-500 ring-neutral-500/15",
  warn: "bg-amber-50 text-amber-800 ring-amber-600/25",
  error: "bg-red-50 text-red-700 ring-red-600/20",
  accent: "bg-blue-50 text-blue-700 ring-blue-600/20",
};

export interface BadgeProps {
  tone: Tone;
  children: ReactNode;
  title?: string;
}

export default function Badge({ tone, children, title }: BadgeProps) {
  return (
    <span
      title={title}
      className={`inline-flex items-center whitespace-nowrap rounded px-1.5 py-px text-[11px] font-medium leading-4 ring-1 ring-inset ${TONES[tone]}`}
    >
      {children}
    </span>
  );
}
