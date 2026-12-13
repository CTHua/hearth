export interface SpinnerProps {
  label?: string;
}

export default function Spinner({ label }: SpinnerProps) {
  return (
    <span className="inline-flex items-center gap-2 text-muted" role="status">
      <span className="size-3.5 animate-spin rounded-full border-2 border-line-2 border-t-muted" />
      {label !== undefined && <span>{label}</span>}
    </span>
  );
}
