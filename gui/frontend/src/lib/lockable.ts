import type { MouseEvent } from "react";

/**
 * Props that lock a checkbox or radio without the native disabled attribute:
 * a browser moves focus off a control that becomes disabled, so a keyboard
 * user would lose their place on every write. Cancelling the click undoes
 * the change, the half-way state included; React still calls onChange, so
 * the handler must check locked itself.
 */
export function lockable(locked: boolean) {
  return {
    "aria-disabled": locked,
    onClick: (event: MouseEvent<HTMLInputElement>) => {
      if (locked) event.preventDefault();
    },
  };
}
