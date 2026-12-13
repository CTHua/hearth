import type { ReactNode } from "react";

export interface SectionProps {
  title: string;
  /** Short context next to the title, such as a count. */
  aside?: ReactNode;
  children: ReactNode;
}

export default function Section({ title, aside, children }: SectionProps) {
  return (
    <section className="space-y-2">
      <h2 className="flex items-baseline gap-2 text-[13px] font-semibold text-neutral-800">
        {title}
        {aside !== undefined && <span className="text-xs font-normal text-neutral-500">{aside}</span>}
      </h2>
      {children}
    </section>
  );
}
