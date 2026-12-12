import React, { useEffect, useId, useLayoutEffect, useState } from 'react';

interface ModalProps {
  open: boolean;
  onClose: () => void;
  title: string;
  children: React.ReactNode;
  maxWidthClass?: string;
  panelClassName?: string;
}

const modalStack: string[] = [];

export const Modal: React.FC<ModalProps> = ({ open, onClose, title, children, maxWidthClass = 'max-w-lg', panelClassName = '' }) => {
  const modalId = useId();
  const [stackIndex, setStackIndex] = useState(0);

  useLayoutEffect(() => {
    if (!open) return;
    if (!modalStack.includes(modalId)) {
      modalStack.push(modalId);
    }
    setStackIndex(Math.max(0, modalStack.indexOf(modalId)));
    const prevOverflow = document.body.style.overflow;
    document.body.style.overflow = 'hidden';

    return () => {
      const idx = modalStack.indexOf(modalId);
      if (idx !== -1) modalStack.splice(idx, 1);
      if (modalStack.length === 0) {
        document.body.style.overflow = prevOverflow === 'hidden' ? '' : prevOverflow;
      }
    };
  }, [open, modalId]);

  useEffect(() => {
    if (!open) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape' && modalStack[modalStack.length - 1] === modalId) {
        e.stopImmediatePropagation();
        onClose();
      }
    };
    window.addEventListener('keydown', onKey);
    return () => {
      window.removeEventListener('keydown', onKey);
    };
  }, [open, onClose, modalId]);

  if (!open) return null;

  return (
    <div
      style={{ zIndex: 50 + stackIndex }}
      className="fixed inset-0 flex items-end sm:items-center justify-center bg-black/50 backdrop-blur-[2px] p-0 sm:p-lg"
      role="dialog"
      aria-modal="true"
      aria-label={title}
      onClick={(e) => {
        if (e.target === e.currentTarget) onClose();
      }}
    >
      <div
        className={`w-full ${maxWidthClass} max-h-[92dvh] sm:max-h-[90dvh] overflow-y-auto overscroll-contain rounded-t-lg sm:rounded-md border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-lowest dark:bg-dark-surface-container-low p-lg pb-[max(1.25rem,env(safe-area-inset-bottom))] sm:pb-lg flex flex-col gap-md ${panelClassName}`}
      >
        <div className="flex items-center justify-between gap-md pb-sm border-b border-light-outline-variant dark:border-dark-outline-variant">
          <h2 className="font-headline text-headline-md text-light-on-surface dark:text-dark-on-surface">{title}</h2>
          <button
            type="button"
            onClick={onClose}
            aria-label="Закрыть"
            className="w-8 h-8 rounded-sm inline-flex items-center justify-center text-light-on-surface-variant dark:text-dark-on-surface-variant hover:bg-light-surface-container dark:hover:bg-dark-surface-container"
          >
            <span className="material-symbols-outlined text-title-md">close</span>
          </button>
        </div>
        {children}
      </div>
    </div>
  );
};
