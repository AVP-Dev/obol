import React, { useEffect, useState } from 'react';
import { api, AppSettingsView } from '../../api/client';

const COUNTRY_PRESETS: { code: string; label: string }[] = [
  { code: 'by', label: 'BY — Беларусь (по умолчанию)' },
  { code: 'ru', label: 'RU — Россия' },
  { code: 'kz', label: 'KZ — Казахстан' },
  { code: 'ua', label: 'UA — Украина' },
  { code: 'uz', label: 'UZ — Узбекистан' },
  { code: 'ge', label: 'GE — Грузия' },
  { code: 'tr', label: 'TR — Турция' },
  { code: 'us', label: 'US — США' },
  { code: 'off', label: 'Отключить API (только график недели)' },
];

const PRESET_CODES = COUNTRY_PRESETS.map((c) => c.code);

interface CalendarSectionProps {
  settingsView: AppSettingsView | null;
  refreshShell: () => Promise<void>;
  notify: (msg: string) => void;
  notifyErr: (e: unknown) => void;
}

export const CalendarSection: React.FC<CalendarSectionProps> = ({
  settingsView,
  refreshShell,
  notify,
  notifyErr,
}) => {
  const effectiveCode = (settingsView?.calendar_country || 'by').toLowerCase();
  const source = settingsView?.calendar_country_source || 'default';
  const overriddenByEnv = source === 'env';

  const [selected, setSelected] = useState<string>(PRESET_CODES.includes(effectiveCode) ? effectiveCode : 'custom');
  const [customCode, setCustomCode] = useState<string>(PRESET_CODES.includes(effectiveCode) ? '' : effectiveCode);
  const [saving, setSaving] = useState(false);

  useEffect(() => {
    const code = (settingsView?.calendar_country || 'by').toLowerCase();
    if (PRESET_CODES.includes(code)) {
      setSelected(code);
      setCustomCode('');
    } else {
      setSelected('custom');
      setCustomCode(code);
    }
  }, [settingsView?.calendar_country]);

  const sourceBadge =
    source === 'env'
      ? 'Из .env (OBOL_CALENDAR_COUNTRY)'
      : source === 'settings'
        ? 'Из настроек системы'
        : 'По умолчанию (BY)';

  const handleSave = async (e: React.FormEvent) => {
    e.preventDefault();
    if (overriddenByEnv) return;
    const value = (selected === 'custom' ? customCode : selected).trim().toLowerCase();
    setSaving(true);
    try {
      await api.updateSettings({ calendar_country: value });
      await refreshShell();
      notify('Настройка производственного календаря сохранена');
    } catch (err) {
      notifyErr(err);
    } finally {
      setSaving(false);
    }
  };

  return (
    <section
      aria-label="Производственный календарь"
      className="p-lg rounded-md border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-lowest dark:bg-dark-surface-container-low flex flex-col gap-md"
    >
      <div className="flex flex-wrap items-start justify-between gap-sm">
        <div>
          <h2 className="font-headline text-headline-md">Производственный календарь</h2>
          <p className="font-body text-body-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
            Источник праздников и переносов через <span className="font-mono text-mono-sm">isdayoff.ru</span> для расчёта оклада.
          </p>
        </div>
        <span className="px-sm py-0.5 rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container font-label text-label-sm text-light-on-surface-variant dark:text-dark-on-surface-variant whitespace-nowrap">
          {sourceBadge}
        </span>
      </div>

      <form onSubmit={handleSave} className="flex flex-col gap-md">
        <div className="grid grid-cols-1 sm:grid-cols-2 gap-md">
          <div className="flex flex-col gap-xs">
            <label htmlFor="set-cal-country" className="font-label text-label-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
              Страна календаря
            </label>
            <select
              id="set-cal-country"
              disabled={overriddenByEnv}
              value={selected}
              onChange={(e) => setSelected(e.target.value)}
              className="h-9 px-sm rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container font-body text-body-sm disabled:opacity-60 focus:ring-0"
            >
              {COUNTRY_PRESETS.map((c) => (
                <option key={c.code} value={c.code}>
                  {c.label}
                </option>
              ))}
              <option value="custom">Другой ISO-код (2 буквы)…</option>
            </select>
          </div>
          {selected === 'custom' && (
            <div className="flex flex-col gap-xs">
              <label htmlFor="set-cal-custom" className="font-label text-label-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
                Код страны (2 латинские буквы)
              </label>
              <input
                id="set-cal-custom"
                type="text"
                maxLength={2}
                required
                disabled={overriddenByEnv}
                placeholder="by, ru, kz..."
                value={customCode}
                onChange={(e) => setCustomCode(e.target.value.toLowerCase())}
                className="h-9 px-sm rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container font-mono text-mono-sm uppercase disabled:opacity-60 focus:ring-0"
              />
            </div>
          )}
        </div>

        {overriddenByEnv ? (
          <p className="font-body text-body-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
            Сейчас значение задано через переменную окружения <code className="font-mono text-mono-sm">OBOL_CALENDAR_COUNTRY={effectiveCode}</code>. Она имеет приоритет над настройками в интерфейсе. Чтобы управлять страной здесь, удалите эту переменную из <code className="font-mono text-mono-sm">.env</code> и перезапустите Obol.
          </p>
        ) : (
          <div className="flex flex-wrap items-center gap-sm">
            <button
              type="submit"
              disabled={saving}
              className="h-9 px-lg rounded bg-light-primary text-light-on-primary dark:bg-dark-primary dark:text-dark-on-primary font-label text-label-sm disabled:opacity-60"
            >
              {saving ? 'Сохранение…' : 'Сохранить календарь'}
            </button>
            <span className="font-body text-body-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
              Приоритет: <code className="font-mono text-mono-sm">OBOL_CALENDAR_COUNTRY</code> → эта настройка → <code className="font-mono text-mono-sm">by</code>.
            </span>
          </div>
        )}
      </form>
    </section>
  );
};
