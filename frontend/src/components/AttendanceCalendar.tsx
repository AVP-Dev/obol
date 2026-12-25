import React, { useCallback, useEffect, useRef, useState } from 'react';
import { api, AttendanceCalendar as CalendarData, DayEvent, Profile, WorkEntry } from '../api/client';
type CalendarDay = CalendarData['days'][number];
import { useApp } from '../context/AppContext';
import { currentMonthISO, formatDateRU, formatMoney, formatMonthLabel, formatQty, shiftMonth, todayISO } from '../utils/format';
import { Modal } from './Modal';

type CachedMonthView = {
  cal: CalendarData;
  entriesByDate: Record<string, WorkEntry[]>;
};

const STATUS_OPTIONS: { value: string; label: string }[] = [
  { value: 'sick', label: 'Больничный' },
  { value: 'vacation', label: 'Отпуск' },
  { value: 'study', label: 'Учёба' },
  { value: 'unpaid', label: 'За свой счёт' },
  { value: 'extra', label: 'Выход в выходной' },
  { value: 'day_off', label: 'Выходной' },
];

export const ATTENDANCE_STATUS_LABELS: Record<string, string> = {
  worked: 'Работал',
  working: 'Рабочий',
  day_off: 'Выходной',
  unpaid: 'За свой счёт',
  vacation: 'Отпуск',
  sick: 'Больничный',
  study: 'Учёба',
  extra: 'Доп. смена',
};

const STATUS_STYLES: Record<string, string> = {
  sick: 'border-light-error/40 dark:border-dark-error/40 bg-light-error-container text-light-on-error-container dark:bg-dark-error-container dark:text-dark-on-error-container',
  unpaid: 'border-light-error/40 dark:border-dark-error/40 bg-light-error-container text-light-on-error-container dark:bg-dark-error-container dark:text-dark-on-error-container',
  vacation: 'border-light-tertiary/40 dark:border-dark-tertiary/40 bg-light-tertiary-container text-light-on-tertiary-container dark:bg-dark-tertiary-container dark:text-dark-on-tertiary-container',
  study: 'border-light-tertiary/40 dark:border-dark-tertiary/40 bg-light-tertiary-container text-light-on-tertiary-container dark:bg-dark-tertiary-container dark:text-dark-on-tertiary-container',
  extra: 'border-light-secondary/40 dark:border-dark-secondary/40 bg-light-secondary-container text-light-on-secondary-container dark:bg-dark-secondary-container dark:text-dark-on-secondary-container',
  working: 'border-light-secondary/40 dark:border-dark-secondary/40 bg-light-secondary-container text-light-on-secondary-container dark:bg-dark-secondary-container dark:text-dark-on-secondary-container',
  worked: 'border-light-secondary/40 dark:border-dark-secondary/40 bg-light-secondary-container text-light-on-secondary-container dark:bg-dark-secondary-container dark:text-dark-on-secondary-container',
  day_off: 'border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-high/60 dark:bg-dark-surface-container-high/60 text-light-on-surface-variant dark:text-dark-on-surface-variant',
};

interface Props {
  profile: Profile;
  month: string;
  currency: string;
}

export const AttendanceCalendar: React.FC<Props> = ({ profile, month, currency }) => {
  const { bumpDataVersion, setSelectedMonth, openQuickEntry, dataVersion } = useApp();
  const profileId = profile.id;
  const startDate = profile.settings.payment_rules.salary_start_date || '';
  const hasSalaryCalendar = Boolean(profile.settings.payment_rules.has_fixed_salary && profile.settings.payment_rules.use_attendance_calendar);
  const today = todayISO();

  const [data, setData] = useState<CalendarData | null>(null);
  const [entriesByDate, setEntriesByDate] = useState<Record<string, WorkEntry[]>>({});
  const [loading, setLoading] = useState(false);
  const [dayModal, setDayModal] = useState<CalendarDay | null>(null);
  const [modalStatus, setModalStatus] = useState('');
  const [modalLegacyNote, setModalLegacyNote] = useState('');
  const [modalEvents, setModalEvents] = useState<DayEvent[]>([]);
  const [newEventTitle, setNewEventTitle] = useState('');
  const [modalError, setModalError] = useState('');
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);
  const [eventBusy, setEventBusy] = useState(false);

  const cacheRef = useRef<Map<string, CachedMonthView>>(new Map());
  const cacheVersionRef = useRef(dataVersion);
  const requestIdRef = useRef(0);
  const retriedFallbackRef = useRef<Set<string>>(new Set());

  const load = useCallback(async (opts?: { force?: boolean; silent?: boolean }) => {
    if (cacheVersionRef.current !== dataVersion) {
      cacheRef.current.clear();
      cacheVersionRef.current = dataVersion;
    }
    const cacheKey = `${profileId}:${month}`;
    const cached = !opts?.force ? cacheRef.current.get(cacheKey) : undefined;
    if (cached && !opts?.silent) {
      setData(cached.cal);
      setEntriesByDate(cached.entriesByDate);
      setLoading(false);
      setError('');
      return;
    }

    const reqId = ++requestIdRef.current;
    if (!opts?.silent) {
      setLoading(true);
      setError('');
    }
    try {
      const [cal, hist] = await Promise.all([
        api.getAttendanceCalendar(month, profileId),
        opts?.silent
          ? Promise.resolve(null)
          : api.listWorkEntries({ month, profile_id: String(profileId) }).catch(() => null),
      ]);
      if (reqId !== requestIdRef.current) return;
      const prev = cacheRef.current.get(cacheKey);
      let map: Record<string, WorkEntry[]> = prev?.entriesByDate ?? {};
      if (!opts?.silent) {
        map = {};
        for (const e of hist?.entries ?? []) {
          if (!map[e.work_date]) map[e.work_date] = [];
          map[e.work_date].push(e);
        }
      }
      cacheRef.current.set(cacheKey, { cal, entriesByDate: map });
      setData(cal);
      setEntriesByDate(map);
    } catch (e) {
      if (reqId !== requestIdRef.current || opts?.silent) return;
      setError(e instanceof Error ? e.message : 'Ошибка загрузки календаря');
    } finally {
      if (reqId === requestIdRef.current && !opts?.silent) {
        setLoading(false);
      }
    }
  }, [month, profileId, dataVersion]);

  useEffect(() => {
    void load();
  }, [load]);

  // One quiet re-check after a cold offline-fallback response so cached upstream holidays appear automatically.
  useEffect(() => {
    if (!data || data.year_month !== month || data.profile_id !== profileId) return;
    if (data.calendar_source !== 'fallback' || (data.calendar_country || 'by').toLowerCase() === 'off') return;
    const retryKey = `${data.calendar_country || 'by'}:${month}`;
    if (retriedFallbackRef.current.has(retryKey)) return;
    retriedFallbackRef.current.add(retryKey);
    const timer = window.setTimeout(() => {
      void load({ force: true, silent: true });
    }, 1500);
    return () => window.clearTimeout(timer);
  }, [data, month, profileId, load]);

  const openDayModal = (day: CalendarDay) => {
    const rawNote = (day.note || '').trim();
    const events = day.events ?? [];
    const duplicated = rawNote !== '' && events.some((ev) => ev.title.trim() === rawNote);
    setDayModal(day);
    setModalStatus(day.status || '');
    setModalLegacyNote(duplicated ? '' : rawNote);
    setModalEvents(events);
    setNewEventTitle('');
    setModalError('');
  };

  const handleAddEvent = async () => {
    if (!dayModal || eventBusy) return;
    const title = newEventTitle.trim();
    if (!title) {
      setModalError('Введите текст события');
      return;
    }
    setEventBusy(true);
    setModalError('');
    try {
      const created = await api.addDayEvent({
        profile_id: profileId,
        work_date: dayModal.date,
        title,
      });
      setModalEvents((prev) => [...prev, created]);
      setNewEventTitle('');
      await load({ force: true });
      bumpDataVersion();
    } catch (err) {
      setModalError(err instanceof Error ? err.message : 'Ошибка добавления события');
    } finally {
      setEventBusy(false);
    }
  };

  const handleDeleteEvent = async (eventId: number) => {
    if (eventBusy) return;
    setEventBusy(true);
    setModalError('');
    try {
      await api.deleteDayEvent(eventId);
      setModalEvents((prev) => prev.filter((ev) => ev.id !== eventId));
      await load({ force: true });
      bumpDataVersion();
    } catch (err) {
      setModalError(err instanceof Error ? err.message : 'Ошибка удаления события');
    } finally {
      setEventBusy(false);
    }
  };

  const handleSaveDay = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!dayModal || busy) return;
    setBusy(true);
    setModalError('');
    try {
      await api.setDayStatus({
        profile_id: profileId,
        work_date: dayModal.date,
        status: modalStatus,
        note: modalLegacyNote.trim(),
      });
      setDayModal(null);
      await load({ force: true });
      bumpDataVersion();
    } catch (err) {
      setModalError(err instanceof Error ? err.message : 'Ошибка сохранения дня');
    } finally {
      setBusy(false);
    }
  };

  if (!data) {
    return (
      <section aria-label="Календарь посещаемости" className="p-lg rounded-md border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-lowest dark:bg-dark-surface-container-low">
        <p className="font-body text-body-sm">{error || 'Загрузка календаря…'}</p>
      </section>
    );
  }

  const calCode = (data.calendar_country || 'by').toLowerCase();
  const sourceLabel =
    data.calendar_source === 'isdayoff'
      ? calCode === 'by'
        ? 'Производственный календарь РБ (isdayoff.ru)'
        : `Производственный календарь (${calCode.toUpperCase()} · isdayoff.ru)`
      : data.calendar_source === 'fallback'
        ? calCode === 'by'
          ? 'Праздники РБ (офлайн-расчёт)'
          : `Выходные Сб–Вс (${calCode.toUpperCase()}, офлайн-расчёт)`
        : data.calendar_source === 'off'
          ? 'По вашему графику недели'
          : '';

  const isStaleMonth = data.year_month !== month || data.profile_id !== profileId;
  const leadingBlanks = data.days.length ? (data.days[0].weekday - 1) : 0;

  return (
    <section aria-label="Календарь посещаемости" className="p-lg rounded-md border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-lowest dark:bg-dark-surface-container-low flex flex-col gap-md">
      <header className="flex flex-wrap items-start justify-between gap-md">
        <div className="flex flex-col gap-xs">
          <div className="flex flex-wrap items-center gap-sm">
            <div className="inline-flex items-center gap-xs rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container px-xs py-0.5">
              <button
                type="button"
                onClick={() => setSelectedMonth(shiftMonth(month, -1))}
                aria-label="Предыдущий месяц в календаре"
                className="w-7 h-7 inline-flex items-center justify-center rounded-sm hover:bg-light-surface-container-high dark:hover:bg-dark-surface-container-high"
              >
                <span className="material-symbols-outlined text-title-md">chevron_left</span>
              </button>
              <h2 className="font-headline text-headline-md text-light-on-surface dark:text-dark-on-surface px-xs min-w-[144px] text-center whitespace-nowrap">
                {formatMonthLabel(month)}
              </h2>
              <button
                type="button"
                onClick={() => setSelectedMonth(shiftMonth(month, 1))}
                aria-label="Следующий месяц в календаре"
                className="w-7 h-7 inline-flex items-center justify-center rounded-sm hover:bg-light-surface-container-high dark:hover:bg-dark-surface-container-high"
              >
                <span className="material-symbols-outlined text-title-md">chevron_right</span>
              </button>
            </div>
            {month !== currentMonthISO() && (
              <button
                type="button"
                onClick={() => setSelectedMonth(currentMonthISO())}
                className="h-8 px-sm rounded-sm border border-light-outline-variant dark:border-dark-outline-variant font-label text-label-sm hover:bg-light-surface-container-high dark:hover:bg-dark-surface-container-high"
              >
                Текущий
              </button>
            )}
            <span className="px-sm py-0.5 rounded-sm bg-light-surface-container-high dark:bg-dark-surface-container-high font-label text-label-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
              {profile.name}
            </span>
            {(loading || isStaleMonth) && (
              <span className="px-sm py-0.5 rounded-sm bg-light-surface-container-low dark:bg-dark-surface-container font-label text-label-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
                Загрузка…
              </span>
            )}
          </div>
          {!isStaleMonth && sourceLabel && (
            <p className="font-body text-body-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
              {sourceLabel}
            </p>
          )}
        </div>

        {hasSalaryCalendar && (
          <div className={`flex flex-col items-start md:items-end gap-xs transition-opacity ${isStaleMonth ? 'opacity-40' : ''}`}>
            <span className="font-mono text-mono-lg tabular-nums">
              {isStaleMonth ? '—' : formatMoney(data.effective_amount, currency)}
            </span>
            <span className="font-body text-body-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
              {isStaleMonth ? 'Обновление расчёта…' : `На сегодня: ${data.paid_days} из ${data.norm_days} раб. дней`}
            </span>
          </div>
        )}
      </header>

      {error && (
        <div role="alert" className="p-md rounded bg-light-error-container text-light-on-error-container font-body text-body-md">
          {error}
        </div>
      )}

      <div className="flex flex-col gap-xs">
        <div className="grid grid-cols-7 gap-xs" aria-hidden="true">
          {['Пн', 'Вт', 'Ср', 'Чт', 'Пт', 'Сб', 'Вс'].map((d, idx) => (
            <div
              key={d}
              className={`h-7 rounded-sm border flex items-center justify-center font-label text-label-sm font-semibold uppercase tracking-wide ${
                idx >= 5
                  ? 'border-light-error/30 dark:border-dark-error/35 bg-light-error-container/50 dark:bg-dark-error-container/30 text-light-error dark:text-dark-error'
                  : 'border-light-outline-variant/60 dark:border-dark-outline-variant/60 bg-light-surface-container-high/80 dark:bg-dark-surface-container-high text-light-on-surface-variant dark:text-dark-on-surface-variant'
              }`}
            >
              {d}
            </div>
          ))}
        </div>

        <div
          className={`grid grid-cols-7 auto-rows-fr gap-xs transition-opacity ${isStaleMonth ? 'opacity-45 pointer-events-none' : ''}`}
          role="grid"
          aria-label="Дни месяца"
          aria-busy={loading || isStaleMonth}
        >
        {Array.from({ length: leadingBlanks }).map((_, i) => (
          <div key={`blank-${i}`} />
        ))}
        {data.days.map((day) => {
          const dayNum = Number(day.date.slice(8));
          const status = day.status || '';
          const isToday = day.date === today;
          const isBeforeStart = Boolean(startDate && day.date < startDate);
          const isWeekend = day.weekday >= 6;
          const isHoliday = day.calendar_kind === 1 && !day.scheduled;
          const isWeekdayHoliday = day.calendar_kind === 1 && day.weekday <= 5 && !day.scheduled;
          const dayWorks = entriesByDate[day.date] || [];
          const dayEvents = day.events ?? [];
          const trimmedNote = (day.note || '').trim();
          const hasUniqueNote = trimmedNote !== '' && !dayEvents.some((ev) => ev.title.trim() === trimmedNote);
          const eventCount = dayEvents.length + (hasUniqueNote ? 1 : 0);
          const eventsTooltip = [
            ...dayEvents.map((ev) => ev.title),
            ...(hasUniqueNote ? [trimmedNote] : []),
          ].join('; ');

          return (
            <button
              key={day.date}
              type="button"
              onClick={() => openDayModal(day)}
              title={`${day.date}${isToday ? ' (Сегодня)' : ''}${dayWorks.length > 0 ? ` · работ: ${dayWorks.length}` : ''}${eventsTooltip ? ` · ${eventsTooltip}` : ''}`}
              className={`min-h-12 md:min-h-[58px] min-w-0 overflow-hidden rounded border p-xs md:p-1.5 flex flex-col items-center md:items-stretch justify-center md:justify-between gap-1 text-center md:text-left transition-colors hover:border-light-primary/60 dark:hover:border-dark-primary/60 ${
                isBeforeStart ? 'opacity-45 ' : ''
              }${
                isToday ? 'ring-2 ring-light-primary dark:ring-dark-primary ring-offset-1 ' : ''
              }${
                STATUS_STYLES[status] ||
                (day.scheduled
                  ? 'border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container'
                  : isHoliday
                    ? 'border-light-error/40 dark:border-dark-error/40 bg-light-error-container/40 dark:bg-dark-error-container/15'
                    : 'border-light-outline-variant/60 dark:border-dark-outline-variant/60 bg-light-surface-container-lowest dark:bg-dark-surface-container-low')
              }`}
            >
              <div className="flex w-full h-6 items-center justify-center md:justify-between gap-xs min-w-0">
                <span
                  className={`font-mono text-mono-sm leading-none tabular-nums inline-flex items-center justify-center shrink-0 w-6 h-6 ${
                    isToday
                      ? 'rounded-full bg-light-primary text-light-on-primary dark:bg-dark-primary dark:text-dark-on-primary font-semibold'
                      : isWeekdayHoliday
                        ? 'rounded-full border border-light-error dark:border-dark-error text-light-error dark:text-dark-error font-medium'
                        : !status && (isWeekend || isHoliday)
                          ? 'text-light-error dark:text-dark-error font-medium'
                          : ''
                  }`}
                >
                  {dayNum}
                </span>
                <div className="hidden md:flex items-center gap-1 shrink-0">
                  {dayWorks.length > 0 && (
                    <span
                      className="inline-flex items-center justify-center gap-1 h-[18px] min-w-[18px] px-1 rounded-sm border border-light-secondary/35 dark:border-dark-secondary/35 bg-light-secondary-container text-light-on-secondary-container dark:bg-dark-secondary-container dark:text-dark-on-secondary-container font-mono text-[10px] leading-none tabular-nums"
                      title={`Выполнено работ: ${dayWorks.length}`}
                    >
                      <span className="w-1.5 h-1.5 rounded-full bg-current shrink-0" aria-hidden="true" />
                      {dayWorks.length > 1 && <span>{dayWorks.length}</span>}
                    </span>
                  )}
                  {eventCount > 0 && (
                    <span
                      className="inline-flex items-center justify-center gap-1 h-[18px] min-w-[18px] px-1 rounded-sm border border-light-tertiary/30 dark:border-dark-tertiary/30 bg-light-tertiary-container text-light-on-tertiary-container dark:bg-dark-tertiary-container dark:text-dark-on-tertiary-container font-mono text-[10px] leading-none tabular-nums"
                      title={eventsTooltip || 'Есть события'}
                    >
                      <svg className="w-2.5 h-2.5 shrink-0 fill-current" viewBox="0 0 12 12" aria-hidden="true">
                        <path d="M6 1l1.45 3.1L10.8 4.5 8.3 6.8l.65 3.4L6 8.55 3.05 10.2l.65-3.4-2.5-2.3 3.35-.4L6 1z" />
                      </svg>
                      {eventCount > 1 && <span>{eventCount}</span>}
                    </span>
                  )}
                </div>
              </div>

              <div className="flex md:hidden items-center justify-center gap-1 h-1.5" aria-hidden="true">
                {dayWorks.length > 0 && (
                  <span className="w-1.5 h-1.5 rounded-full bg-light-secondary dark:bg-dark-secondary" />
                )}
                {eventCount > 0 && (
                  <span className="w-1.5 h-1.5 rounded-full bg-light-tertiary dark:bg-dark-tertiary" />
                )}
              </div>

              {status ? (
                <span className="hidden md:block h-[14px] leading-[14px] max-w-full font-label text-label-sm truncate">{ATTENDANCE_STATUS_LABELS[status] || status}</span>
              ) : isBeforeStart ? (
                <span className="hidden md:block h-[14px] leading-[14px] max-w-full font-label text-label-sm truncate text-light-on-surface-variant dark:text-dark-on-surface-variant">До старта</span>
              ) : isWeekdayHoliday ? (
                <span className="hidden md:block h-[14px] leading-[14px] max-w-full font-label text-label-sm truncate text-light-error dark:text-dark-error">Праздник</span>
              ) : day.calendar_kind === 2 ? (
                <span className="hidden md:block h-[14px] leading-[14px] max-w-full font-label text-label-sm truncate text-light-tertiary dark:text-dark-tertiary">Сокращ.</span>
              ) : isWeekend && !day.scheduled ? (
                <span className="hidden md:block h-[14px] leading-[14px] max-w-full font-label text-label-sm truncate text-light-error/80 dark:text-dark-error/80">Вых.</span>
              ) : (
                <span className="hidden md:block h-[14px]" aria-hidden="true" />
              )}
            </button>
          );
        })}
        </div>
      </div>

      {/* Day Detail Modal */}
      <Modal
        open={Boolean(dayModal)}
        onClose={() => setDayModal(null)}
        title={dayModal ? `${formatDateRU(dayModal.date)} · ${profile.name}` : 'День'}
      >
        {dayModal && (
          <form onSubmit={handleSaveDay} className="flex flex-col gap-md">
            <div className="flex flex-col gap-xs">
              <span className="font-label text-label-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
                Статус дня
              </span>
              <div className="flex flex-wrap gap-xs">
                <button
                  type="button"
                  onClick={() => setModalStatus('')}
                  className={`h-8 px-sm rounded-sm border font-label text-label-sm transition-colors ${
                    modalStatus === ''
                      ? 'border-light-primary bg-light-primary text-light-on-primary dark:border-dark-primary dark:bg-dark-primary dark:text-dark-on-primary'
                      : 'border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container'
                  }`}
                >
                  По графику (авто)
                </button>
                {STATUS_OPTIONS.map((o) => {
                  const active = modalStatus === o.value;
                  return (
                    <button
                      key={o.value}
                      type="button"
                      onClick={() => setModalStatus(o.value)}
                      className={`h-8 px-sm rounded-sm border font-label text-label-sm transition-colors ${
                        active
                          ? 'border-light-primary bg-light-primary text-light-on-primary dark:border-dark-primary dark:bg-dark-primary dark:text-dark-on-primary'
                          : 'border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container'
                      }`}
                    >
                      {o.label}
                    </button>
                  );
                })}
              </div>
            </div>

            {modalError && (
              <div role="alert" className="p-sm rounded bg-light-error-container text-light-on-error-container font-body text-body-sm">
                {modalError}
              </div>
            )}

            {modalLegacyNote && (
              <div className="flex items-center justify-between gap-sm px-sm py-xs rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container font-body text-body-sm">
                <span className="min-w-0 break-words">Заметка: {modalLegacyNote}</span>
                <button
                  type="button"
                  onClick={() => setModalLegacyNote('')}
                  aria-label="Удалить заметку"
                  className="font-label text-label-sm text-light-error dark:text-dark-error hover:underline shrink-0"
                >
                  Убрать
                </button>
              </div>
            )}

            <div className="flex flex-col gap-xs">
              <label className="font-label text-label-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
                Важные события ({modalEvents.length})
              </label>
              <div className="flex gap-xs">
                <input
                  type="text"
                  placeholder="Например: Сдал этап, выезд к клиенту..."
                  value={newEventTitle}
                  onChange={(e) => setNewEventTitle(e.target.value)}
                  onKeyDown={(e) => {
                    if (e.key === 'Enter') {
                      e.preventDefault();
                      void handleAddEvent();
                    }
                  }}
                  className="flex-1 min-w-0 h-9 px-sm rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container font-body text-body-sm focus:ring-0"
                />
                <button
                  type="button"
                  onClick={() => void handleAddEvent()}
                  disabled={eventBusy || !newEventTitle.trim()}
                  className="h-9 px-md rounded border border-light-primary text-light-primary dark:border-dark-primary dark:text-dark-primary font-label text-label-sm hover:bg-light-primary/10 dark:hover:bg-dark-primary/10 disabled:opacity-45 shrink-0"
                >
                  Добавить
                </button>
              </div>
              {modalEvents.length > 0 && (
                <ul className="flex flex-col gap-xs max-h-36 overflow-y-auto pt-xs">
                  {modalEvents.map((ev) => (
                    <li
                      key={ev.id}
                      className="flex items-center justify-between gap-sm px-sm py-xs rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container font-body text-body-sm"
                    >
                      <span className="min-w-0 break-words">{ev.title}</span>
                      <button
                        type="button"
                        onClick={() => void handleDeleteEvent(ev.id)}
                        disabled={eventBusy}
                        aria-label={`Удалить событие: ${ev.title}`}
                        className="w-6 h-6 inline-flex items-center justify-center rounded-sm text-light-on-surface-variant dark:text-dark-on-surface-variant hover:text-light-error dark:hover:text-dark-error shrink-0"
                      >
                        <span className="material-symbols-outlined text-body-md">close</span>
                      </button>
                    </li>
                  ))}
                </ul>
              )}
            </div>

            <div className="p-md rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container flex flex-col gap-sm">
              <div className="flex items-center justify-between gap-sm">
                <span className="font-label text-label-sm uppercase text-light-on-surface-variant dark:text-dark-on-surface-variant">
                  Выполненные работы ({(entriesByDate[dayModal.date] || []).length})
                </span>
                {(profile.settings.enabled_sections.timesheet || profile.settings.accounting_model.track_works) && (
                  <button
                    type="button"
                    onClick={() => {
                      openQuickEntry({ profileId, workDate: dayModal.date });
                    }}
                    className="font-label text-label-sm text-light-primary dark:text-dark-primary hover:underline"
                  >
                    + Записать работу
                  </button>
                )}
              </div>
              {(entriesByDate[dayModal.date] || []).length === 0 ? (
                <p className="font-body text-body-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
                  За этот день работ не записано.
                </p>
              ) : (
                <div className="flex flex-col gap-xs max-h-40 overflow-y-auto">
                  {(entriesByDate[dayModal.date] || []).map((entry) => (
                    <div key={entry.id} className="flex items-center justify-between gap-sm font-body text-body-sm">
                      <span className="truncate">
                        {entry.work_type_name} ({formatQty(entry.quantity)} {entry.unit})
                      </span>
                      <span className="font-mono text-mono-sm shrink-0">
                        {formatMoney(entry.total, entry.currency || currency)}
                      </span>
                    </div>
                  ))}
                </div>
              )}
            </div>

            <div className="flex justify-end gap-sm pt-xs">
              <button
                type="button"
                onClick={() => setDayModal(null)}
                className="px-md h-9 rounded border border-light-outline-variant dark:border-dark-outline-variant font-label text-label-sm"
              >
                Отмена
              </button>
              <button
                type="submit"
                disabled={busy}
                className="px-lg h-9 rounded bg-light-primary text-light-on-primary dark:bg-dark-primary dark:text-dark-on-primary font-label text-label-lg disabled:opacity-50"
              >
                Сохранить
              </button>
            </div>
          </form>
        )}
      </Modal>
    </section>
  );
};
