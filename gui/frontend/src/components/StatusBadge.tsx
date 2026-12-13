import Badge from "./Badge";
import { statusTone } from "../lib/format";

export interface StatusBadgeProps {
  status: string;
}

export default function StatusBadge({ status }: StatusBadgeProps) {
  if (status === "") return null;
  return <Badge tone={statusTone(status)}>{status}</Badge>;
}
