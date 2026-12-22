import React from 'react';
import { api, AppSettingsView, BackupItem } from '../../api/client';
import { formatBytes } from '../../utils/format';

interface BackupsSectionProps {
  settingsView: AppSettingsView | null;
  tgLink: AppSettingsView['telegram_link'] | undefined;
  selectedMonth: string;
  backups: BackupItem[];
  setBackups: (items: BackupItem[]) => void;
  backupEnabled: boolean;
  setBackupEnabled: (v: boolean) => void;
  backupDays: number[];
  toggleBackupDay: (day: number) => void;
  backupTime: string;
  setBackupTime: (v: string) => void;
  backupSlots: number;
  setBackupSlots: (v: number) => void;
  notifyChatId: string;
  sendingBackupTg: boolean;
  handleSaveTelegram: (e: React.FormEvent) => void;
  handleSendBackupToTelegram: () => void;
  refreshShell: () => Promise<void>;
  notify: (text: string) => void;
  notifyErr: (e: unknown) => void;
}

export const BackupsSection: React.FC<BackupsSectionProps> = ({
  settingsView,
  tgLink,
  selectedMonth,
  backups,
  setBackups,
  backupEnabled,
  setBackupEnabled,
  backupDays,
  toggleBackupDay,
  backupTime,
  setBackupTime,
  backupSlots,
  setBackupSlots,
  notifyChatId,
  sendingBackupTg,
  handleSaveTelegram,
  handleSendBackupToTelegram,
  refreshShell,
  notify,
  notifyErr,
}) => (
          <section
            aria-label="Резервное копирование SQLite"
            className="p-lg rounded-md border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-lowest dark:bg-dark-surface-container-low flex flex-col gap-md"
          >
            <h2 className="font-headline text-headline-md">База данных SQLite и бэкапы</h2>
            <p className="font-body text-body-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
              Единая локальная база SQLite ({formatBytes(settingsView?.db_size_bytes ?? 0)}).
              {settingsView?.last_backup_at ? ` Последний бэкап: ${settingsView.last_backup_at.slice(0, 16).replace('T', ' ')} UTC.` : ''}
            </p>
            <div className="flex flex-wrap items-center gap-sm">
              <a
                href="/api/backup/sqlite"
                className="inline-flex items-center h-9 px-md rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container font-label text-label-sm hover:bg-light-surface-container-high dark:hover:bg-dark-surface-container-high"
              >
                Скачать SQLite (.db)
              </a>
              <a
                href={`/api/export/csv?month=${encodeURIComponent(selectedMonth)}`}
                className="inline-flex items-center h-9 px-md rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container font-label text-label-sm hover:bg-light-surface-container-high dark:hover:bg-dark-surface-container-high"
              >
                Экспорт отчёта (CSV)
              </a>
              <button
                type="button"
                onClick={async () => {
                  try {
                    const list = await api.runBackup();
                    setBackups(list);
                    await refreshShell();
                    notify('Локальный снимок SQLite создан');
                  } catch (e2) {
                    notifyErr(e2);
                  }
                }}
                className="inline-flex items-center h-9 px-md rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container font-label text-label-sm hover:bg-light-surface-container-high dark:hover:bg-dark-surface-container-high"
              >
                Создать снимок сейчас
              </button>
            </div>

            {/* Rotating SQLite Backup to Telegram Topic */}
            <form onSubmit={handleSaveTelegram} className="p-md rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container flex flex-col gap-sm">
              <label className="flex items-center gap-sm cursor-pointer">
                <input
                  type="checkbox"
                  checked={backupEnabled}
                  onChange={(e) => setBackupEnabled(e.target.checked)}
                  className="rounded border-light-outline text-light-primary focus:ring-0"
                />
                <span className="font-label text-label-md">
                  Автоотправка SQLite в Telegram
                </span>
              </label>

              <div className="flex flex-wrap items-center gap-xs">
                <span className="font-label text-label-sm text-light-on-surface-variant dark:text-dark-on-surface-variant mr-xs">
                  Дни:
                </span>
                {(
                  [
                    [1, 'Пн'],
                    [2, 'Вт'],
                    [3, 'Ср'],
                    [4, 'Чт'],
                    [5, 'Пт'],
                    [6, 'Сб'],
                    [7, 'Вс'],
                  ] as const
                ).map(([dayNum, label]) => {
                  const active = backupDays.includes(dayNum);
                  return (
                    <button
                      key={dayNum}
                      type="button"
                      onClick={() => toggleBackupDay(dayNum)}
                      className={`px-sm h-7 rounded-sm font-label text-label-sm border transition-colors ${
                        active
                          ? 'border-light-primary bg-light-primary text-light-on-primary dark:border-dark-primary dark:bg-dark-primary dark:text-dark-on-primary'
                          : 'border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-lowest dark:bg-dark-surface-container-low'
                      }`}
                    >
                      {label}
                    </button>
                  );
                })}
              </div>

              <div className="grid grid-cols-1 sm:grid-cols-2 gap-sm">
                <div className="flex flex-col gap-xs">
                  <label className="font-label text-label-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
                    Время отправки
                  </label>
                  <input
                    type="time"
                    value={backupTime}
                    onChange={(e) => setBackupTime(e.target.value)}
                    className="h-9 px-sm rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-lowest dark:bg-dark-surface-container-low font-mono text-mono-sm focus:ring-0"
                  />
                </div>
                <div className="flex flex-col gap-xs">
                  <label className="font-label text-label-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
                    Сообщений в ротации (слотов)
                  </label>
                  <input
                    type="number"
                    min="1"
                    max="10"
                    value={backupSlots}
                    onChange={(e) => setBackupSlots(Math.max(1, Math.min(10, Number(e.target.value) || 3)))}
                    className="h-9 px-sm rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-lowest dark:bg-dark-surface-container-low font-mono text-mono-sm focus:ring-0"
                  />
                </div>
              </div>

              <p className="font-body text-body-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
                Перезаписывает по кругу {backupSlots} сообщений.
                {settingsView?.telegram_backup_state?.last_sent_at && (
                  <> Последний: {new Date(settingsView.telegram_backup_state.last_sent_at).toLocaleString('ru-RU')} (слот {(settingsView.telegram_backup_state.next_slot ?? 0) + 1}/{backupSlots})</>
                )}
              </p>
              {settingsView?.telegram_backup_state?.last_error && (
                <p className="font-body text-body-sm text-light-error dark:text-dark-error">
                  Ошибка авто-бэкапа: {settingsView.telegram_backup_state.last_error}
                </p>
              )}
              <div className="flex flex-wrap items-center gap-sm">
                <button
                  type="submit"
                  className="h-8 px-md rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-lowest dark:bg-dark-surface-container-low font-label text-label-sm"
                >
                  Сохранить расписание
                </button>
                <button
                  type="button"
                  disabled={sendingBackupTg || (!notifyChatId.trim() && !tgLink?.linked)}
                  onClick={handleSendBackupToTelegram}
                  className="h-8 px-md rounded border border-light-outline-variant dark:border-dark-outline-variant font-label text-label-sm disabled:opacity-50"
                >
                  {sendingBackupTg ? 'Отправка...' : 'Отправить в Telegram сейчас'}
                </button>
              </div>
            </form>

            {backups.length > 0 && (
              <div className="pt-sm border-t border-light-outline-variant dark:border-dark-outline-variant flex flex-col gap-xs">
                <span className="font-label text-label-sm uppercase text-light-on-surface-variant dark:text-dark-on-surface-variant">
                  Локальные авто-бэкапы ({backups.length})
                </span>
                {backups.slice(0, 5).map((b) => (
                  <div key={b.name} className="flex items-center justify-between font-mono text-mono-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
                    <span>{b.name}</span>
                    <span>{formatBytes(b.size_bytes)}</span>
                  </div>
                ))}
              </div>
            )}
          </section>
);
