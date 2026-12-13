import type { ReactNode } from "react";

export interface MutedProps {
  children: ReactNode;
  mono?: boolean;
}

/** Secondary cell text: paths, details, URLs. */
export default function Muted({ children, mono = false }: MutedProps) {
  return <span className={`break-all text-neutral-500 ${mono ? "font-mono text-xs" : ""}`}>{children}</span>;
}
