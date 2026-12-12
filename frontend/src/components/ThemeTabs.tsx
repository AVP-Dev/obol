import React from 'react';
import { ThemeMode, useApp } from '../context/AppContext';

const MODES: { id: ThemeMode; label: string; icon: string }[] = [
  { id: 'light', label: 'Светлая', icon: 'light_mode' },
  { id: 'dark', label: 'Тёмная', icon: 'dark_mode' },
  { id: 'auto', label: 'Авто', icon: 'contrast' },
];

export const ThemeTabs: React.FC<{ compact?: boolean }> = ({ compact = false }) => {
  const { themeMode, setThemeMode } = useApp();

  return (
    <div
      role="tablist"
      aria-label="Тема оформления"
      className="inline-flex items-center p-xs rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container"
    >
      {MODES.map((m) => {
        const active = themeMode === m.id;
        return (
          <button
            key={m.id}
            role="tab"
            type="button"
            aria-selected={active}
            aria-label={m.label}
            onClick={() => setThemeMode(m.id)}
            className={`inline-flex items-center gap-xs px-sm py-xs rounded-sm transition-colors duration-state-change whitespace-nowrap focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-light-primary dark:focus-visible:ring-dark-primary ${
              active
                ? 'bg-light-surface-container-lowest text-light-on-surface border border-light-outline-variant dark:bg-dark-surface-container-highest dark:text-dark-on-surface dark:border-dark-outline-variant'
                : 'text-light-on-surface-variant dark:text-dark-on-surface-variant hover:text-light-on-surface dark:hover:text-dark-on-surface border border-transparent'
            }`}
          >
            <span className="material-symbols-outlined text-body-md" aria-hidden="true">
              {m.icon}
            </span>
            {!compact && <span className="font-label text-label-sm">{m.label}</span>}
          </button>
        );
      })}
    </div>
  );
};
