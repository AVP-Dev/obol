import React, { useCallback, useEffect, useState } from 'react';
import { api, AttendanceCalendar as CalendarData, Profile, WorkEntry } from '../api/client';
type CalendarDay = CalendarData['days'][number];
import { useApp } from '../context/AppContext';
import { currentMonthISO, formatDateRU, formatMoney, formatMonthLabel, formatQty, shiftMonth, todayISO } from '../utils/format';
import { Modal } from './Modal';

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
  sick: 'bg-light-error-container text-light-on-error-container dark:bg-dark-error-container dark:text-dark-on-error-container',
  unpaid: 'bg-light-error-container text-light-on-error-container dark:bg-dark-error-container dark:text-dark-on-error-container',
  vacation: 'bg-light-tertiary-container text-light-on-tertiary-container dark:bg-dark-tertiary-container dark:text-dark-on-tertiary-container',
  study: 'bg-light-tertiary-container text-light-on-tertiary-container dark:bg-dark-tertiary-container dark:text-dark-on-tertiary-container',
  extra: 'bg-light-secondary-container text-light-on-secondary-container dark:bg-dark-secondary-container dark:text-dark-on-secondary-container',
  working: 'bg-light-secondary-container text-light-on-secondary-container dark:bg-dark-secondary-container dark:text-dark-on-secondary-container',
  worked: 'bg-light-secondary-container text-light-on-secondary-container dark:bg-dark-secondary-container dark:text-dark-on-secondary-container',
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
  const [dayModal, setDayModal] = useState<CalendarDay | null>(null);
  const [modalStatus, setModalStatus] = useState('');
  const [modalNote, setModalNote] = useState('');
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);

  const load = useCallback(async () => {
    setError('');
    try {
      const [cal, hist] = await Promise.all([
        api.getAttendanceCalendar(month, profileId),
        api.listWorkEntries({ month, profile_id: String(profileId) }).catch(() => null),
      ]);
      setData(cal);
      const map: Record<string, WorkEntry[]> = {};
      for (const e of hist?.entries ?? []) {
        if (!map[e.work_date]) map[e.work_date] = [];
        map[e.work_date].push(e);
      }
      setEntriesByDate(map);
    } catch (e) {
      setError(e instanceof Error ? e.message : 'Ошибка загрузки календаря');
    }
  }, [month, profileId, dataVersion]);

  useEffect(() => {
    void load();
  }, [load]);

  const openDayModal = (day: CalendarDay) => {
    setDayModal(day);
    setModalStatus(day.status || '');
    setModalNote(day.note || '');
  };

  const handleSaveDay = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!dayModal || busy) return;
    setBusy(true);
    setError('');
    try {
      await api.setDayStatus({
        profile_id: profileId,
        work_date: dayModal.date,
        status: modalStatus,
        note: modalNote.trim(),
      });
      setDayModal(null);
      await load();
      bumpDataVersion();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Ошибка сохранения дня');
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

  const sourceLabel =
    data.calendar_source === 'isdayoff'
      ? 'Производственный календарь РБ (isdayoff.ru)'
      : data.calendar_source === 'fallback'
        ? 'Праздники РБ (офлайн-расчёт)'
        : data.calendar_source === 'off'
          ? 'По вашему графику недели'
          : '';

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
              <h2 className="font-headline text-headline-md text-light-on-surface dark:text-dark-on-surface px-xs">
                Календарь · {formatMonthLabel(month)}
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
                Текущий месяц
              </button>
            )}
            <span className="px-sm py-0.5 rounded-sm bg-light-surface-container-high dark:bg-dark-surface-container-high font-label text-label-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
              {profile.name}
            </span>
          </div>
          <p className="font-body text-body-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
            Рабочие дни считаются автоматически — отмечайте только отклонения. {sourceLabel}
          </p>
        </div>

        {hasSalaryCalendar && (
          <div className="flex flex-col items-start md:items-end gap-xs">
            <span className="font-mono text-mono-lg tabular-nums">{formatMoney(data.effective_amount, currency)}</span>
            <span className="font-body text-body-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
              На сегодня: {data.paid_days} из {data.norm_days} раб. дней
            </span>
          </div>
        )}
      </header>

      {error && (
        <div role="alert" className="p-md rounded bg-light-error-container text-light-on-error-container font-body text-body-md">
          {error}
        </div>
      )}

      <span className="font-body text-body-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
        Нажмите на любой день, чтобы посмотреть выполненные работы, добавить заметку или отметить отклонение по графику.
      </span>

      <div className="grid grid-cols-7 gap-xs" role="grid" aria-label="Дни месяца">
        {['Пн', 'Вт', 'Ср', 'Чт', 'Пт', 'Сб', 'Вс'].map((d, idx) => (
          <div
            key={d}
            className={`text-center font-label text-label-sm ${
              idx >= 5
                ? 'text-light-error dark:text-dark-error'
                : 'text-light-on-surface-variant dark:text-dark-on-surface-variant'
            }`}
          >
            {d}
          </div>
        ))}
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
          const hasNote = Boolean(day.note && day.note.trim() !== '');

          return (
            <button
              key={day.date}
              type="button"
              onClick={() => openDayModal(day)}
              title={`${day.date}${isToday ? ' (Сегодня)' : ''}${dayWorks.length > 0 ? ` · работ: ${dayWorks.length}` : ''}${hasNote ? ` · ${day.note}` : ''}`}
              className={`min-h-12 min-w-0 overflow-hidden rounded border p-xs flex flex-col items-stretch justify-between gap-xs text-left transition-colors ${
                isBeforeStart ? 'opacity-45 ' : ''
              }${
                isToday ? 'ring-2 ring-light-primary dark:ring-dark-primary ring-offset-1 ' : ''
              }${
                STATUS_STYLES[status] ||
                (day.scheduled
                  ? 'border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container'
                  : isHoliday
                    ? 'border-light-error/30 dark:border-dark-error/30 bg-light-error-container/20 dark:bg-dark-error-container/15'
                    : 'border-transparent bg-light-surface-container-lowest dark:bg-dark-surface-container-low')
              }`}
            >
              <div className="flex items-center justify-between gap-xs min-w-0">
                <span
                  className={`font-mono text-mono-sm tabular-nums inline-flex items-center justify-center shrink-0 ${
                    isToday
                      ? 'w-6 h-6 rounded-full bg-light-primary text-light-on-primary dark:bg-dark-primary dark:text-dark-on-primary font-semibold'
                      : isWeekdayHoliday
                        ? 'w-6 h-6 rounded-full border border-light-error dark:border-dark-error text-light-error dark:text-dark-error font-medium'
                        : !status && (isWeekend || isHoliday)
                          ? 'text-light-error dark:text-dark-error font-medium'
                          : ''
                  }`}
                >
                  {dayNum}
                </span>
                <div className="flex items-center gap-0.5 shrink-0">
                  {dayWorks.length > 0 && (
                    <span
                      className="inline-flex items-center gap-0.5 px-1 rounded-sm bg-light-secondary-container text-light-on-secondary-container dark:bg-dark-secondary-container dark:text-dark-on-secondary-container font-mono text-[10px] leading-tight"
                      title={`Выполнено работ: ${dayWorks.length}`}
                    >
                      ●{dayWorks.length > 1 ? dayWorks.length : ''}
                    </span>
                  )}
                  {hasNote && (
                    <span className="w-2 h-2 rounded-full bg-light-tertiary dark:bg-dark-tertiary" title="Есть заметка" />
                  )}
                </div>
              </div>

              {status ? (
                <span className="font-label text-label-sm truncate">{ATTENDANCE_STATUS_LABELS[status] || status}</span>
              ) : isBeforeStart ? (
                <span className="font-label text-label-sm truncate text-light-on-surface-variant dark:text-dark-on-surface-variant">До старта</span>
              ) : isWeekdayHoliday ? (
                <span className="font-label text-label-sm truncate text-light-error dark:text-dark-error">Праздник</span>
              ) : day.calendar_kind === 2 ? (
                <span className="font-label text-label-sm truncate text-light-tertiary dark:text-dark-tertiary">Сокращ.</span>
              ) : isWeekend && !day.scheduled ? (
                <span className="font-label text-label-sm truncate text-light-error/80 dark:text-dark-error/80">Вых.</span>
              ) : null}
            </button>
          );
        })}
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

            <div className="flex flex-col gap-xs">
              <label className="font-label text-label-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
                Заметка / важное событие за день
              </label>
              <input
                type="text"
                placeholder="Например: Сдал этап, выезд к клиенту..."
                value={modalNote}
                onChange={(e) => setModalNote(e.target.value)}
                className="h-9 px-sm rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container font-body text-body-sm focus:ring-0"
              />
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
