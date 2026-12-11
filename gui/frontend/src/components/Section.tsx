import type { ReactNode } from "react";

export interface SectionProps {
  title: string;
  /** Short context next to the title, such as a count. */
  aside?: ReactNode;
  /** The anchor the section index scrolls to. */
  id?: string;
  /** A button at the right end of the title row, such as Clone chosen repos. */
  action?: ReactNode;
  children: ReactNode;
}

export default function Section({ title, aside, id, action, children }: SectionProps) {
  return (
    <section id={id} className="scroll-mt-4 space-y-2.5">
      <div className="flex min-h-9 flex-wrap items-center gap-x-2.5 gap-y-2">
        <h2 className="flex items-baseline gap-2.5 font-display text-[19px] font-semibold tracking-tight text-ink">
          {title}
          {aside !== undefined && <span className="font-mono text-[12.5px] font-medium text-muted">{aside}</span>}
        </h2>
        {action !== undefined && <div className="ml-auto flex items-center gap-2">{action}</div>}
      </div>
      {children}
    </section>
  );
}
