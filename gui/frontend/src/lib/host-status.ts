// HostState.status values (gui/remote/manager.go) and how the title bar names
// a host. A pure module.
import type { HostState } from "./api";

export const STATUS_DISCONNECTED = "disconnected";

/** The name the switcher and the banner use; "" is the Mac the GUI runs on. */
export function hostLabel(target: string): string {
  return target === "" ? "This Mac" : target;
}

/** The connection is down or a connect is on its way: nothing is read from the host now. */
export function hostUnavailable(state: HostState): boolean {
  return state.status === STATUS_DISCONNECTED || state.connectingTo !== "";
}
