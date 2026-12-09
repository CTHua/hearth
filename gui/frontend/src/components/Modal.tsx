import { useId, useLayoutEffect, useRef } from "react";
import type { ReactNode, SyntheticEvent } from "react";

export interface ModalProps {
  title: string;
  /** Called on Esc; the parent closes the modal by no longer rendering it. */
  onClose: () => void;
  /** False while an action runs: Esc then does nothing. */
  dismissible?: boolean;
  children: ReactNode;
  /** Buttons along the bottom edge. */
  footer?: ReactNode;
  wide?: boolean;
}

/**
 * A native modal <dialog>: showModal() makes the page inert, keeps focus
 * inside and turns Esc into a cancel event. The modal is open while it is
 * rendered; it closes before React removes it, and focus goes back to the
 * element that had it when the modal opened.
 */
export default function Modal({ title, onClose, dismissible = true, children, footer, wide = false }: ModalProps) {
  const ref = useRef<HTMLDialogElement>(null);
  const titleId = useId();

  // A layout effect, so its cleanup runs before the element leaves the DOM.
  useLayoutEffect(() => {
    const dialog = ref.current;
    if (dialog === null) return;
    const opener = document.activeElement;
    dialog.showModal();
    return () => {
      dialog.close();
      // WebKit does not always hand focus back after close().
      if (opener instanceof HTMLElement && opener.isConnected) opener.focus();
    };
  }, []);

  const onCancel = (event: SyntheticEvent<HTMLDialogElement>) => {
    // React state decides when the modal closes, not the browser.
    event.preventDefault();
    if (dismissible) onClose();
  };

  // The browser may still close it, for example on a repeated Esc without
  // user activation; keep React state and the element in step.
  const onNativeClose = () => {
    // A close event queued by an earlier close() can arrive after the dialog
    // was shown again, as under StrictMode's effect replay; ignore it.
    if (ref.current?.open) return;
    if (dismissible) {
      onClose();
      return;
    }
    ref.current?.showModal();
  };

  return (
    <dialog
      ref={ref}
      aria-labelledby={titleId}
      onCancel={onCancel}
      onClose={onNativeClose}
      className={`m-auto max-h-[85vh] w-full overflow-hidden rounded-lg border border-neutral-200 bg-white p-0 text-[13px] text-neutral-800 shadow-xl backdrop:bg-neutral-900/30 ${
        wide ? "max-w-2xl" : "max-w-md"
      }`}
    >
      <div className="flex max-h-[85vh] flex-col">
        <h1 id={titleId} className="border-b border-neutral-200 px-4 py-3 text-[14px] font-semibold text-neutral-900">
          {title}
        </h1>
        <div className="min-h-0 flex-1 space-y-3 overflow-y-auto px-4 py-3 select-text">{children}</div>
        {footer !== undefined && (
          <div className="flex items-center justify-end gap-2 border-t border-neutral-200 bg-neutral-50 px-4 py-2.5">
            {footer}
          </div>
        )}
      </div>
    </dialog>
  );
}
