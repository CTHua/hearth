import type { ReactNode } from "react";
import type { Tone } from "../lib/format";

const TONES: Record<Tone, string> = {
  ok: "bg-ok-bg text-ok",
  muted: "bg-off-bg text-off",
  warn: "bg-sync-bg text-sync",
  error: "bg-bad-bg text-bad",
  accent: "bg-edit-bg text-edit",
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
      className={`inline-flex items-center whitespace-nowrap rounded-full px-2 py-px font-mono text-[11.5px] font-medium leading-[18px] ${TONES[tone]}`}
    >
      {children}
    </span>
  );
}
