import React from 'react';
import { AppSettingsView } from '../../api/client';

interface TelegramSectionProps {
  settingsView: AppSettingsView | null;
  tgLink: AppSettingsView['telegram_link'] | undefined;
  tgGroupReady: boolean;
  tgConnected: boolean;
  linkCodeInfo: { code: string; expires: string } | null;
  botToken: string;
  setBotToken: (v: string) => void;
  notifyDays: string;
  setNotifyDays: (v: string) => void;
  notifyChatId: string;
  setNotifyChatId: (v: string) => void;
  notifyThreadId: string;
  setNotifyThreadId: (v: string) => void;
  testingTg: boolean;
  handleUnlinkTelegram: () => void;
  handleGenerateCode: () => void;
  handleSaveTelegram: (e: React.FormEvent) => void;
  handleTestTelegram: () => void;
}

export const TelegramSection: React.FC<TelegramSectionProps> = ({
  settingsView,
  tgLink,
  tgGroupReady,
  tgConnected,
  linkCodeInfo,
  botToken,
  setBotToken,
  notifyDays,
  setNotifyDays,
  notifyChatId,
  setNotifyChatId,
  notifyThreadId,
  setNotifyThreadId,
  testingTg,
  handleUnlinkTelegram,
  handleGenerateCode,
  handleSaveTelegram,
  handleTestTelegram,
}) => (
          <section
            aria-label="Привязка Telegram"
            className="p-lg rounded-md border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-lowest dark:bg-dark-surface-container-low flex flex-col gap-md"
          >
            <div className="flex items-center justify-between gap-sm">
              <h2 className="font-headline text-headline-md">Telegram-бот</h2>
              <span
                className={`px-sm py-xs rounded-sm font-label text-label-sm ${
                  tgConnected
                    ? 'bg-light-secondary-container text-light-on-secondary-container dark:bg-dark-secondary-container dark:text-dark-on-secondary-container'
                    : 'bg-light-surface-container-high dark:bg-dark-surface-container-high text-light-on-surface-variant dark:text-dark-on-surface-variant'
                }`}
              >
                {tgLink?.linked ? 'Подключён' : tgGroupReady ? 'Чат задан' : 'Не привязан'}
              </span>
            </div>
            <p className="font-body text-body-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
              Учёт работ, управление заказами, статистика и уведомления о дедлайнах через единый API.
            </p>

            {tgGroupReady && (
              <div className="p-md rounded bg-light-secondary-container/40 dark:bg-dark-secondary-container/40 border border-light-outline-variant dark:border-dark-outline-variant font-mono text-mono-sm">
                Группа: {settingsView?.telegram_notify_chat_id}
                {settingsView?.telegram_notify_thread_id ? ` · Топик #${settingsView.telegram_notify_thread_id}` : ''}
                {settingsView?.telegram_bot_username ? ` · @${settingsView.telegram_bot_username}` : ''}
              </div>
            )}

            {tgLink?.linked ? (
              <div className="p-md rounded bg-light-surface-container-low dark:bg-dark-surface-container border border-light-outline-variant dark:border-dark-outline-variant flex items-center justify-between gap-sm">
                <span className="font-mono text-mono-sm">
                  {tgLink.telegram_username ? `@${tgLink.telegram_username}` : 'Telegram'} · ID {tgLink.telegram_user_id}
                </span>
                <button
                  type="button"
                  onClick={handleUnlinkTelegram}
                  className="font-label text-label-sm text-light-error dark:text-dark-error hover:underline"
                >
                  Отвязать
                </button>
              </div>
            ) : (
              <div className="flex flex-col gap-sm">
                <button
                  type="button"
                  onClick={handleGenerateCode}
                  className="self-start h-9 px-md rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container font-label text-label-sm"
                >
                  Сгенерировать код привязки
                </button>
                {(linkCodeInfo?.code || tgLink?.link_code) && (
                  <div className="p-md rounded bg-light-surface-container-low dark:bg-dark-surface-container border border-light-outline-variant dark:border-dark-outline-variant font-mono text-mono-sm">
                    Отправьте боту {settingsView?.telegram_bot_username ? `@${settingsView.telegram_bot_username} ` : ''}
                    команду: <strong>/link {linkCodeInfo?.code || tgLink?.link_code}</strong>
                  </div>
                )}
              </div>
            )}

            <form onSubmit={handleSaveTelegram} className="flex flex-col gap-sm pt-sm border-t border-light-outline-variant dark:border-dark-outline-variant">
              <div className="grid grid-cols-1 sm:grid-cols-2 gap-sm">
                <div className="flex flex-col gap-xs">
                  <label className="font-label text-label-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
                    Токен бота {settingsView?.telegram_bot_configured ? `(${settingsView.telegram_bot_token_masked || 'сохранён'})` : ''}
                  </label>
                  <input
                    type="password"
                    placeholder={settingsView?.telegram_bot_configured ? '••••••••••••••••••••' : '123456:ABC-...'}
                    value={botToken}
                    onChange={(e) => setBotToken(e.target.value)}
                    className={`h-9 px-sm rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container font-mono text-mono-sm focus:ring-0 ${
                      settingsView?.telegram_bot_configured && !botToken
                        ? 'placeholder:text-light-on-surface dark:placeholder:text-dark-on-surface placeholder:tracking-widest'
                        : ''
                    }`}
                  />
                </div>
                <div className="flex flex-col gap-xs">
                  <label className="font-label text-label-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
                    Уведомлять о дедлайне за (дн.)
                  </label>
                  <input
                    type="number"
                    min="0"
                    max="30"
                    value={notifyDays}
                    onChange={(e) => setNotifyDays(e.target.value)}
                    className="h-9 px-sm rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container font-mono text-mono-sm focus:ring-0"
                  />
                </div>
                <div className="flex flex-col gap-xs">
                  <label className="font-label text-label-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
                    ID группы / чата для уведомлений
                  </label>
                  <input
                    type="text"
                    placeholder="-1001234567890"
                    value={notifyChatId}
                    onChange={(e) => setNotifyChatId(e.target.value)}
                    className="h-9 px-sm rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container font-mono text-mono-sm focus:ring-0"
                  />
                </div>
                <div className="flex flex-col gap-xs">
                  <label className="font-label text-label-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
                    ID топика / темы в группе
                  </label>
                  <input
                    type="text"
                    placeholder="Например: 42"
                    value={notifyThreadId}
                    onChange={(e) => setNotifyThreadId(e.target.value)}
                    className="h-9 px-sm rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container font-mono text-mono-sm focus:ring-0"
                  />
                </div>
              </div>
              <p className="font-body text-body-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
                Чтобы узнать ID группы и топика, добавьте бота в нужный топик и отправьте команду <span className="font-mono">/chatid</span>.
              </p>

              <div className="flex flex-wrap items-center gap-sm">
                <button
                  type="submit"
                  className="h-8 px-md rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container font-label text-label-sm"
                >
                  Сохранить параметры бота
                </button>
                <button
                  type="button"
                  disabled={testingTg || !notifyChatId.trim()}
                  onClick={handleTestTelegram}
                  className="h-8 px-md rounded border border-light-outline-variant dark:border-dark-outline-variant font-label text-label-sm disabled:opacity-50"
                >
                  {testingTg ? 'Отправка...' : 'Отправить тест в группу / чат'}
                </button>
              </div>
            </form>
          </section>
);
