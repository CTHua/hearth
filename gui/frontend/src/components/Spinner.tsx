export interface SpinnerProps {
  label?: string;
}

export default function Spinner({ label }: SpinnerProps) {
  return (
    <span className="inline-flex items-center gap-2 text-neutral-500" role="status">
      <span className="size-3.5 animate-spin rounded-full border-2 border-neutral-300 border-t-neutral-600" />
      {label !== undefined && <span>{label}</span>}
    </span>
  );
}
