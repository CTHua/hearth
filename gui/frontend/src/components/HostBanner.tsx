import Button from "./Button";
import Notice from "./Notice";
import type { HostState } from "../lib/api";
import { STATUS_DISCONNECTED } from "../lib/host-status";

export interface HostBannerProps {
  state: HostState;
  /** A reconnect or switch is on its way, or the switch prompt is open. */
  switching: boolean;
  onReconnect: () => void;
  onSwitchLocal: () => void;
}

/**
 * The connection's strip under the title bar: while a host is connecting,
 * and after the SSH connection to the current host dropped. Nothing otherwise.
 */
export default function HostBanner({ state, switching, onReconnect, onSwitchLocal }: HostBannerProps) {
  if (state.connectingTo !== "") {
    return <Notice tone="warn">Connecting to {state.connectingTo}…</Notice>;
  }
  if (state.status !== STATUS_DISCONNECTED) return null;
  return (
    <Notice
      tone="error"
      action={
        <>
          <Button small onClick={onReconnect} disabled={switching}>
            Reconnect
          </Button>
          <Button small onClick={onSwitchLocal} disabled={switching}>
            Switch to This Mac
          </Button>
        </>
      }
    >
      {state.target}: {state.problem?.message ?? "Connection lost."}
    </Notice>
  );
}
