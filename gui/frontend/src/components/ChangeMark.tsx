import Badge from "./Badge";
import { CHANGE_ADDED, CHANGE_MODIFIED, CHANGE_REMOVED } from "../lib/team-changes";

export interface ChangeMarkProps {
  /** A core.ChangeKind, or "" for an entry that matches HEAD. */
  kind: string;
}

/** Marks a team-file entry that differs from HEAD. */
export default function ChangeMark({ kind }: ChangeMarkProps) {
  switch (kind) {
    case CHANGE_ADDED:
      return <Badge tone="ok" title="added since HEAD">+ added</Badge>;
    case CHANGE_MODIFIED:
      return <Badge tone="warn" title="modified since HEAD">~ modified</Badge>;
    case CHANGE_REMOVED:
      return <Badge tone="error" title="removed since HEAD">removed</Badge>;
    default:
      return null;
  }
}
