import type { ReactNode } from "react";

export interface TeamToolbarProps {
  children: ReactNode;
}

/** The add button row above a team table. */
export default function TeamToolbar({ children }: TeamToolbarProps) {
  return <div className="flex items-center justify-end gap-2">{children}</div>;
}
