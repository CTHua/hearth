import type { ReactNode } from "react";

export interface EmptyStateProps {
  title: string;
  children?: ReactNode;
}

export default function EmptyState({ title, children }: EmptyStateProps) {
  return (
    <div className="flex flex-1 flex-col items-center justify-center gap-2 p-8 text-center">
      <p className="text-[15px] font-medium text-neutral-700">{title}</p>
      {children !== undefined && <div className="max-w-md text-neutral-500">{children}</div>}
    </div>
  );
}
