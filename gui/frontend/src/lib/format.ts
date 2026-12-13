const SHORT_COMMIT = 7;
const BYTE_UNITS = ["B", "KB", "MB", "GB", "TB"];
const KILO = 1024;

export function shortSha(commit: string): string {
  return commit.length > SHORT_COMMIT ? commit.slice(0, SHORT_COMMIT) : commit;
}

export function formatBytes(bytes: number): string {
  let value = bytes;
  let unit = 0;
  while (value >= KILO && unit < BYTE_UNITS.length - 1) {
    value /= KILO;
    unit++;
  }
  const digits = unit === 0 || value >= 100 ? 0 : 1;
  return `${value.toFixed(digits)} ${BYTE_UNITS[unit]}`;
}

/** The last path segment, for compact labels; the full path stays in a tooltip. */
export function baseName(path: string): string {
  const trimmed = path.replace(/[\\/]+$/, "");
  const parts = trimmed.split(/[\\/]/);
  return parts[parts.length - 1] || trimmed || path;
}

export type Tone = "ok" | "muted" | "warn" | "error" | "accent";

// Same grouping as statusCell in internal/tui/theme.go: anything not listed
// is a warning.
const OK_STATES = new Set(["ok"]);
const MUTED_STATES = new Set([
  "disabled",
  "not-installed",
  "link-missing",
  "missing",
  "not-selected",
  "off",
  "not-synced",
]);
const ERROR_STATES = new Set(["path-conflict", "link-conflict", "skill-invalid", "subagent-invalid"]);

export function statusTone(state: string): Tone {
  if (OK_STATES.has(state)) return "ok";
  if (MUTED_STATES.has(state)) return "muted";
  if (ERROR_STATES.has(state)) return "error";
  return "warn";
}
