import React, { useEffect, useState } from 'react';
import { Profile } from '../api/client';
import { formatMonthName, monthDateRange, shiftMonth } from '../utils/format';
import { Modal } from './Modal';

interface WorksExportModalProps {
  open: boolean;
  onClose: () => void;
  defaultMonth: string;
  defaultProfileId: string;
  profiles: Profile[];
}

export const WorksExportModal: React.FC<WorksExportModalProps> = ({
  open,
  onClose,
  defaultMonth,
  defaultProfileId,
  profiles,
}) => {
  const [fromDate, setFromDate] = useState('');
  const [toDate, setToDate] = useState('');
  const [profileId, setProfileId] = useState('all');
  const [showMoney, setShowMoney] = useState(true);
  const [busyAction, setBusyAction] = useState<string>('');
  const [statusMsg, setStatusMsg] = useState('');
  const [errorMsg, setErrorMsg] = useState('');

  useEffect(() => {
    if (!open) return;
    const range = monthDateRange(defaultMonth);
    setFromDate(range.from);
    setToDate(range.to);
    setProfileId(defaultProfileId || 'all');
    setShowMoney(true);
    setBusyAction('');
    setStatusMsg('');
    setErrorMsg('');
  }, [open, defaultMonth, defaultProfileId]);

  const activeRange = monthDateRange(defaultMonth);
  const prevMonth = shiftMonth(defaultMonth, -1);
  const prevRange = monthDateRange(prevMonth);
  const canShare = typeof navigator !== 'undefined' && typeof navigator.share === 'function';

  const validateRange = (): boolean => {
    if (!fromDate || !toDate) {
      setErrorMsg('Укажите обе даты периода.');
      return false;
    }
    if (toDate < fromDate) {
      setErrorMsg('Конечная дата не может быть раньше начальной.');
      return false;
    }
    setErrorMsg('');
    return true;
  };

  const buildQuery = (extra?: Record<string, string>) => {
    const qs = new URLSearchParams();
    qs.set('from', fromDate);
    qs.set('to', toDate);
    if (profileId && profileId !== 'all') {
      qs.set('profile_id', profileId);
    }
    if (extra) {
      for (const [k, v] of Object.entries(extra)) {
        qs.set(k, v);
      }
    }
    return qs.toString();
  };

  const htmlDownloadUrl = `/api/export/report?${buildQuery({ format: 'html', show_money: String(showMoney) })}`;
  const htmlPreviewUrl = `/api/export/report?${buildQuery({ format: 'html', inline: 'true', show_money: String(showMoney) })}`;
  const csvDownloadUrl = `/api/export/csv?${buildQuery()}`;
  const textUrl = `/api/export/report?${buildQuery({ format: 'text', show_money: String(showMoney) })}`;

  const handleCopyText = async () => {
    if (!validateRange()) return;
    setBusyAction('copy');
    setStatusMsg('');
    try {
      const resp = await fetch(textUrl, { credentials: 'include' });
      if (!resp.ok) {
        const body = await resp.json().catch(() => null);
        throw new Error(body?.error?.message || `Ошибка ${resp.status}`);
      }
      const text = await resp.text();
      if (navigator.clipboard?.writeText) {
        await navigator.clipboard.writeText(text);
      } else {
        const ta = document.createElement('textarea');
        ta.value = text;
        ta.style.position = 'fixed';
        ta.style.opacity = '0';
        document.body.appendChild(ta);
        ta.select();
        document.execCommand('copy');
        document.body.removeChild(ta);
      }
      setStatusMsg('Текст отчёта скопирован — можно вставить в Telegram или WhatsApp.');
    } catch (e) {
      setErrorMsg(e instanceof Error ? e.message : 'Не удалось скопировать отчёт');
    } finally {
      setBusyAction('');
    }
  };

  const handleShare = async () => {
    if (!validateRange() || !canShare) return;
    setBusyAction('share');
    setStatusMsg('');
    try {
      const resp = await fetch(htmlDownloadUrl, { credentials: 'include' });
      if (!resp.ok) {
        const body = await resp.json().catch(() => null);
        throw new Error(body?.error?.message || `Ошибка ${resp.status}`);
      }
      const blob = await resp.blob();
      const cd = resp.headers.get('Content-Disposition') || '';
      const match = cd.match(/filename="([^"]+)"/);
      const filename = match?.[1] || `obol-works-${fromDate}_${toDate}.html`;
      const file = new File([blob], filename, { type: 'text/html' });
      if (navigator.canShare && navigator.canShare({ files: [file] })) {
        await navigator.share({
          title: `Отчёт о работах (${fromDate} — ${toDate})`,
          files: [file],
        });
      } else {
        const txtResp = await fetch(textUrl, { credentials: 'include' });
        if (!txtResp.ok) throw new Error(`Ошибка ${txtResp.status}`);
        const text = await txtResp.text();
        await navigator.share({
          title: `Отчёт о работах (${fromDate} — ${toDate})`,
          text,
        });
      }
      setStatusMsg('Отчёт передан в меню отправки.');
    } catch (e) {
      if (e instanceof Error && e.name === 'AbortError') {
        return;
      }
      setErrorMsg(e instanceof Error ? e.message : 'Не удалось поделиться отчётом');
    } finally {
      setBusyAction('');
    }
  };

  const invalid = !fromDate || !toDate || toDate < fromDate;

  return (
    <Modal open={open} onClose={onClose} title="Выгрузка работ">
      <div className="flex flex-col gap-md">
        <p className="font-body text-body-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
          По умолчанию выбран весь активный месяц. HTML-отчёт удобно открывать на телефоне и пересылать, а текст — сразу вставлять в мессенджер.
        </p>

        {/* Quick presets */}
        <div className="flex flex-wrap gap-xs">
          <button
            type="button"
            onClick={() => {
              setFromDate(activeRange.from);
              setToDate(activeRange.to);
              setErrorMsg('');
            }}
            className={`h-8 px-sm rounded-sm border font-label text-label-sm transition-colors ${
              fromDate === activeRange.from && toDate === activeRange.to
                ? 'border-light-primary bg-light-primary text-light-on-primary dark:border-dark-primary dark:bg-dark-primary dark:text-dark-on-primary'
                : 'border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container'
            }`}
          >
            Весь {formatMonthName(defaultMonth)}
          </button>
          <button
            type="button"
            onClick={() => {
              setFromDate(prevRange.from);
              setToDate(prevRange.to);
              setErrorMsg('');
            }}
            className={`h-8 px-sm rounded-sm border font-label text-label-sm transition-colors ${
              fromDate === prevRange.from && toDate === prevRange.to
                ? 'border-light-primary bg-light-primary text-light-on-primary dark:border-dark-primary dark:bg-dark-primary dark:text-dark-on-primary'
                : 'border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container'
            }`}
          >
            Прошлый ({formatMonthName(prevMonth)})
          </button>
        </div>

        {/* Date range */}
        <div className="grid grid-cols-1 sm:grid-cols-2 gap-sm">
          <div className="flex flex-col gap-xs">
            <label htmlFor="exp-from" className="font-label text-label-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
              С даты
            </label>
            <input
              id="exp-from"
              type="date"
              value={fromDate}
              max={toDate || undefined}
              onChange={(e) => {
                setFromDate(e.target.value);
                setErrorMsg('');
              }}
              className="h-9 px-sm rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container font-mono text-mono-sm focus:ring-0"
            />
          </div>
          <div className="flex flex-col gap-xs">
            <label htmlFor="exp-to" className="font-label text-label-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
              По дату
            </label>
            <input
              id="exp-to"
              type="date"
              value={toDate}
              min={fromDate || undefined}
              onChange={(e) => {
                setToDate(e.target.value);
                setErrorMsg('');
              }}
              className="h-9 px-sm rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container font-mono text-mono-sm focus:ring-0"
            />
          </div>
        </div>

        {/* Profile scope */}
        <div className="flex flex-col gap-xs">
          <label htmlFor="exp-profile" className="font-label text-label-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
            Направление
          </label>
          <select
            id="exp-profile"
            value={profileId}
            onChange={(e) => setProfileId(e.target.value)}
            className="h-9 px-sm rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container font-body text-body-sm focus:ring-0"
          >
            <option value="all">Все направления</option>
            {profiles.map((p) => (
              <option key={p.id} value={String(p.id)}>
                {p.name}
              </option>
            ))}
          </select>
        </div>

        <label className="inline-flex items-center gap-xs cursor-pointer">
          <input
            type="checkbox"
            checked={showMoney}
            onChange={(e) => setShowMoney(e.target.checked)}
            className="rounded border-light-outline text-light-primary focus:ring-0"
          />
          <span className="font-body text-body-sm">Показывать тарифы, суммы и статус оплаты</span>
        </label>

        {errorMsg && (
          <div role="alert" className="p-sm rounded bg-light-error-container text-light-on-error-container font-body text-body-sm">
            {errorMsg}
          </div>
        )}
        {statusMsg && (
          <div role="status" className="p-sm rounded bg-light-secondary-container text-light-on-secondary-container dark:bg-dark-secondary-container dark:text-dark-on-secondary-container font-body text-body-sm">
            {statusMsg}
          </div>
        )}

        {/* Formats */}
        <div className="flex flex-col gap-xs pt-xs">
          <a
            href={invalid ? undefined : htmlDownloadUrl}
            onClick={(e) => {
              if (!validateRange()) e.preventDefault();
            }}
            className={`w-full h-10 px-md rounded inline-flex items-center justify-center gap-xs font-label text-label-lg bg-light-primary text-light-on-primary dark:bg-dark-primary dark:text-dark-on-primary hover:opacity-90 transition-opacity ${
              invalid ? 'opacity-50 pointer-events-none' : ''
            }`}
          >
            <span className="material-symbols-outlined text-title-md" aria-hidden="true">description</span>
            <span>Скачать HTML (для телефона и PDF)</span>
          </a>

          <div className="grid grid-cols-1 sm:grid-cols-2 gap-xs">
            <a
              href={invalid ? undefined : htmlPreviewUrl}
              target="_blank"
              rel="noopener noreferrer"
              onClick={(e) => {
                if (!validateRange()) e.preventDefault();
              }}
              className={`h-9 px-md rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container inline-flex items-center justify-center gap-xs font-label text-label-sm hover:bg-light-surface-container-high dark:hover:bg-dark-surface-container-high ${
                invalid ? 'opacity-50 pointer-events-none' : ''
              }`}
            >
              <span className="material-symbols-outlined text-title-md" aria-hidden="true">open_in_new</span>
              <span>Открыть отчёт</span>
            </a>

            <button
              type="button"
              disabled={invalid || busyAction === 'copy'}
              onClick={() => void handleCopyText()}
              className="h-9 px-md rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container inline-flex items-center justify-center gap-xs font-label text-label-sm hover:bg-light-surface-container-high dark:hover:bg-dark-surface-container-high disabled:opacity-50"
            >
              <span className="material-symbols-outlined text-title-md" aria-hidden="true">content_copy</span>
              <span>{busyAction === 'copy' ? 'Копирование…' : 'Текст для чата'}</span>
            </button>
          </div>

          <div className={`grid grid-cols-1 ${canShare ? 'sm:grid-cols-2' : ''} gap-xs`}>
            {canShare && (
              <button
                type="button"
                disabled={invalid || busyAction === 'share'}
                onClick={() => void handleShare()}
                className="h-9 px-md rounded border border-light-secondary/40 dark:border-dark-secondary/40 bg-light-secondary-container text-light-on-secondary-container dark:bg-dark-secondary-container dark:text-dark-on-secondary-container inline-flex items-center justify-center gap-xs font-label text-label-sm disabled:opacity-50"
              >
                <span className="material-symbols-outlined text-title-md" aria-hidden="true">share</span>
                <span>{busyAction === 'share' ? 'Подготовка…' : 'Поделиться'}</span>
              </button>
            )}

            <a
              href={invalid ? undefined : csvDownloadUrl}
              onClick={(e) => {
                if (!validateRange()) e.preventDefault();
              }}
              className={`h-9 px-md rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container inline-flex items-center justify-center gap-xs font-label text-label-sm hover:bg-light-surface-container-high dark:hover:bg-dark-surface-container-high ${
                invalid ? 'opacity-50 pointer-events-none' : ''
              }`}
            >
              <span className="material-symbols-outlined text-title-md" aria-hidden="true">table_view</span>
              <span>Скачать CSV (Excel)</span>
            </a>
          </div>
        </div>

        <div className="flex justify-end pt-xs">
          <button
            type="button"
            onClick={onClose}
            className="px-md h-8 rounded border border-light-outline-variant dark:border-dark-outline-variant font-label text-label-sm"
          >
            Закрыть
          </button>
        </div>
      </div>
    </Modal>
  );
};
