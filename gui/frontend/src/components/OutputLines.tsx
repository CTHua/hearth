import { useLayoutEffect, useRef } from "react";
import type { JobLine } from "../lib/api";

export interface OutputLinesProps {
  lines: JobLine[];
  /** How many lines before lines[0] were dropped. */
  hidden: number;
}

// Within this many pixels of the end counts as following the output.
const STICK = 24;

/** A job's output in order; stderr is red. Follows the end unless the user scrolled up. */
export default function OutputLines({ lines, hidden }: OutputLinesProps) {
  const ref = useRef<HTMLDivElement>(null);
  const atEnd = useRef(true);

  const onScroll = () => {
    const box = ref.current;
    if (box === null) return;
    atEnd.current = box.scrollHeight - box.scrollTop - box.clientHeight <= STICK;
  };

  useLayoutEffect(() => {
    const box = ref.current;
    if (box !== null && atEnd.current) box.scrollTop = box.scrollHeight;
  }, [lines]);

  return (
    <div
      ref={ref}
      onScroll={onScroll}
      role="log"
      aria-label="Output"
      className="min-h-0 flex-1 overflow-y-auto rounded-[10px] bg-term-bg px-3.5 py-3 font-mono text-[12px] leading-[1.65] text-term-ink select-text"
    >
      {hidden > 0 && <p className="text-term-muted">{hidden} earlier lines not shown</p>}
      {lines.length === 0 && <p className="text-term-muted">No output yet.</p>}
      {lines.map((line) => (
        <p
          key={line.seq}
          className={`whitespace-pre-wrap break-all ${line.stream === "stderr" ? "text-term-err" : ""}`}
        >
          {line.text === "" ? " " : line.text}
        </p>
      ))}
    </div>
  );
}
