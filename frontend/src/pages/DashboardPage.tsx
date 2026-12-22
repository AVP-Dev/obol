import React, { useEffect, useState } from 'react';
import { AccrualsOverview, api, DashboardResponse } from '../api/client';
import { AttendanceCalendar } from '../components/AttendanceCalendar';
import { useApp } from '../context/AppContext';
import { useDelayedLoading } from '../hooks/useDelayedLoading';
import {
  currentMonthISO,
  formatDateRU,
  formatMoney,
  formatMonthLabel,
  formatMonthName,
  formatMonthPeriod,
  formatMonthShort,
  formatQty,
  formatShortMoney,
  shiftMonth,
  todayISO,
} from '../utils/format';

export const DashboardPage: React.FC = () => {
  const {
    profiles,
    selectedProfileId,
    selectedMonth,
    setSelectedMonth,
    selectedDate,
    setSelectedDate,
    setPage,
    openQuickEntry,
    dataVersion,
  } = useApp();

  const [compareMonthOverride, setCompareMonthOverride] = useState<string | null>(null);
  const compareMonth = compareMonthOverride ?? shiftMonth(selectedMonth, -1);
  const setCompareMonth = (m: string) => setCompareMonthOverride(m);
  const [data, setData] = useState<DashboardResponse | null>(null);
  const [accruals, setAccruals] = useState<AccrualsOverview | null>(null);
  const [loading, setLoading] = useState(true);
  const showLoading = useDelayedLoading(loading && !data);
  const [error, setError] = useState('');

  useEffect(() => {
    setCompareMonthOverride(null);
  }, [selectedMonth]);

  useEffect(() => {
    let active = true;
    setLoading(true);
    setError('');
    Promise.all([
      api.getDashboard({
        month: selectedMonth,
        compare_month: compareMonth,
        date: selectedDate,
        profile_id: selectedProfileId,
      }),
      api.getAccruals(selectedMonth, selectedProfileId).catch(() => null),
    ])
      .then(([dashRes, accRes]) => {
        if (active) {
          setData(dashRes);
          setAccruals(accRes);
        }
      })
      .catch((err) => {
        if (active) setError(err instanceof Error ? err.message : 'Ошибка загрузки дашборда');
      })
      .finally(() => {
        if (active) setLoading(false);
      });
    return () => {
      active = false;
    };
  }, [selectedMonth, compareMonth, selectedDate, selectedProfileId, dataVersion]);

  const currency = data?.currency || 'BYN';

  const profileDist = data?.profile_distribution ?? [];
  const workTypeDist = data?.work_type_distribution ?? [];
  const dynamics = data?.monthly_dynamics ?? [];
  const compareOptions = [-1, -2, -3, -6].map((d) => shiftMonth(selectedMonth, d));
  const maxBarTotal = dynamics.length > 0
    ? Math.max(1, ...dynamics.map((p) => p.total))
    : 1;

  const isSingleProfile = selectedProfileId !== 'all';
  const activeProfile = profiles.find((p) => String(p.id) === selectedProfileId);
  const calendarProfile = activeProfile
    ?? profiles.find((p) => p.settings.payment_rules.use_attendance_calendar && p.settings.payment_rules.has_fixed_salary)
    ?? profiles[0];
  const payoutsList = accruals?.payouts ?? [];
  const confirmedPayoutsTotal = payoutsList
    .filter((po) => po.status === 'confirmed')
    .reduce((sum, po) => sum + po.actual_amount, 0);
  const confirmedFinalProfileIds = new Set(
    payoutsList.filter((po) => po.status === 'confirmed' && po.kind === 'final').map((po) => po.profile_id)
  );
  const paidAccrualsInConfirmedFinal = (accruals?.accruals ?? [])
    .filter((a) => a.is_paid && confirmedFinalProfileIds.has(a.profile_id))
    .reduce((sum, a) => sum + a.amount, 0);
  const allShownConfirmedFinal =
    confirmedFinalProfileIds.size > 0 &&
    (isSingleProfile || (profiles.length > 0 && profiles.every((p) => confirmedFinalProfileIds.has(p.id))));
  const effectivePaidItems = allShownConfirmedFinal
    ? 0
    : Math.max(0, (data?.totals.paid_total ?? 0) - paidAccrualsInConfirmedFinal);
  const factReceivedTotal = confirmedPayoutsTotal + effectivePaidItems;
  const remainingToReceive = data ? Math.max(0, data.totals.total - factReceivedTotal) : 0;
  const showWorks = activeProfile ? (activeProfile.settings.enabled_sections.timesheet || activeProfile.settings.accounting_model.track_works) : true;
  const showSalary = activeProfile ? (activeProfile.settings.enabled_sections.accruals && activeProfile.settings.payment_rules.has_fixed_salary && activeProfile.settings.payment_rules.show_salary && activeProfile.settings.payment_rules.salary_counted) : true;
  const showAccruals = activeProfile ? (activeProfile.settings.enabled_sections.accruals && activeProfile.settings.accounting_model.track_additional_accruals) : true;
  const showOrders = activeProfile ? (activeProfile.settings.enabled_sections.orders && activeProfile.settings.accounting_model.track_orders) : true;
  const showDeadlines = activeProfile ? activeProfile.settings.accounting_model.track_deadlines : true;
  const showQtyUnits = activeProfile ? activeProfile.settings.accounting_model.track_quantity_units : true;
  const worksPct = data && data.totals.total > 0 ? ((data.totals.works / data.totals.total) * 100).toFixed(1) : '0.0';
  const diffSign = data && data.comparison.diff >= 0 ? '+' : '';
  const diffPctSign = data && data.comparison.diff_percent >= 0 ? '+' : '';

  return (
    <>
      <main className="p-lg md:p-xl flex flex-col gap-lg md:gap-xl w-full">
        {/* Desktop Month + Date Controls & Quick Action */}
        <div className="hidden md:flex flex-wrap items-center justify-between gap-md">
          <div className="inline-flex items-center gap-xs p-xs rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-lowest dark:bg-dark-surface-container-low">
            <button
              type="button"
              onClick={() => setSelectedMonth(shiftMonth(selectedMonth, -1))}
              aria-label="Предыдущий месяц"
              className="inline-flex items-center justify-center w-9 h-9 rounded-sm text-light-on-surface dark:text-dark-on-surface hover:bg-light-surface-container-high dark:hover:bg-dark-surface-container-high transition-colors duration-state-change"
            >
              <span className="material-symbols-outlined text-title-md">chevron_left</span>
            </button>
            <div className="px-sm flex items-center gap-sm whitespace-nowrap">
              <span className="font-label text-label-lg text-light-on-surface dark:text-dark-on-surface">
                {formatMonthLabel(selectedMonth)}
              </span>
              <span className="text-light-outline-variant dark:text-dark-outline-variant">|</span>
              <label className="inline-flex items-center gap-xs cursor-pointer text-light-on-surface-variant dark:text-dark-on-surface-variant">
                <span className="material-symbols-outlined text-body-md" aria-hidden="true">calendar_today</span>
                <input
                  type="date"
                  value={selectedDate}
                  onChange={(e) => {
                    if (e.target.value) {
                      setSelectedDate(e.target.value);
                      setSelectedMonth(e.target.value.slice(0, 7));
                    }
                  }}
                  aria-label="Выбрать дату в календаре"
                  className="bg-transparent border-0 p-0 font-mono text-mono-sm text-light-on-surface dark:text-dark-on-surface focus:ring-0 cursor-pointer"
                />
              </label>
              <button
                type="button"
                onClick={() => {
                  setSelectedDate(todayISO());
                  setSelectedMonth(currentMonthISO());
                }}
                className="px-xs py-xs rounded-sm bg-light-secondary-container text-light-on-secondary-container dark:bg-dark-secondary-container dark:text-dark-on-secondary-container font-label text-label-sm"
              >
                Сегодня
              </button>
            </div>
            <button
              type="button"
              onClick={() => setSelectedMonth(shiftMonth(selectedMonth, 1))}
              aria-label="Следующий месяц"
              className="inline-flex items-center justify-center w-9 h-9 rounded-sm text-light-on-surface dark:text-dark-on-surface hover:bg-light-surface-container-high dark:hover:bg-dark-surface-container-high transition-colors duration-state-change"
            >
              <span className="material-symbols-outlined text-title-md">chevron_right</span>
            </button>
          </div>

          <button
            type="button"
            onClick={() => openQuickEntry()}
            className="inline-flex items-center justify-center gap-sm h-9 px-lg rounded bg-light-primary text-light-on-primary dark:bg-dark-primary dark:text-dark-on-primary hover:opacity-90 active:opacity-80 transition-opacity duration-state-change shrink-0 whitespace-nowrap"
          >
            <span className="material-symbols-outlined text-title-md" aria-hidden="true">add</span>
            <span className="font-label text-label-lg">Записать работу</span>
          </button>
        </div>
        {/* Mobile Month Controls */}
        <div className="flex md:hidden items-center justify-between gap-sm">
          <div className="inline-flex items-center gap-xs p-xs rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container">
            <button
              type="button"
              onClick={() => setSelectedMonth(shiftMonth(selectedMonth, -1))}
              aria-label="Предыдущий месяц"
              className="w-8 h-8 inline-flex items-center justify-center"
            >
              <span className="material-symbols-outlined text-title-md">chevron_left</span>
            </button>
            <span className="font-label text-label-lg px-xs">{formatMonthLabel(selectedMonth)}</span>
            <button
              type="button"
              onClick={() => setSelectedMonth(shiftMonth(selectedMonth, 1))}
              aria-label="Следующий месяц"
              className="w-8 h-8 inline-flex items-center justify-center"
            >
              <span className="material-symbols-outlined text-title-md">chevron_right</span>
            </button>
          </div>
        </div>

        {/* Orders Status Strip */}
        {data && showOrders && (
          <div className="flex flex-wrap items-center justify-end gap-md">
            <div className="inline-flex flex-wrap items-center gap-md px-md py-xs rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-lowest dark:bg-dark-surface-container-low">
              <button type="button" onClick={() => setPage('orders')} className="inline-flex items-center gap-xs font-body text-body-sm hover:underline">
                <span className="text-light-on-surface-variant dark:text-dark-on-surface-variant">Активные заказы:</span>
                <span className="font-mono text-mono-sm tabular-nums">{data.orders_summary.active_count}</span>
              </button>
              <span className="text-light-outline-variant dark:text-dark-outline-variant">·</span>
              <button type="button" onClick={() => setPage('orders')} className="inline-flex items-center gap-xs font-body text-body-sm hover:underline">
                <span className="text-light-on-surface-variant dark:text-dark-on-surface-variant">Ожидают:</span>
                <span className="font-mono text-mono-sm tabular-nums">{data.orders_summary.pending_count}</span>
              </button>
              {showDeadlines && (
                <>
                  <span className="text-light-outline-variant dark:text-dark-outline-variant">·</span>
                  <button
                    type="button"
                    onClick={() => setPage('orders')}
                    className="inline-flex items-center gap-xs font-body text-body-sm text-light-error dark:text-dark-error hover:underline"
                  >
                    <span>Просрочено:</span>
                    <span className="font-mono text-mono-sm tabular-nums">{data.orders_summary.overdue_count}</span>
                  </button>
                </>
              )}
            </div>
          </div>
        )}

        {error && (
          <div role="alert" className="p-md rounded border border-light-error bg-light-error-container text-light-on-error-container font-body text-body-md">
            {error}
          </div>
        )}

        {loading && !data ? (
          <div className="p-xl rounded-md border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-lowest dark:bg-dark-surface-container-low font-body text-body-md text-light-on-surface-variant dark:text-dark-on-surface-variant">
            {showLoading ? 'Загрузка аналитики...' : 'Обновление...'}
          </div>
        ) : data ? (
          <>
            {/* Hero Earnings Summary + Breakdown */}
            <section
              aria-label="Финансовый итог за месяц и день"
              className="p-lg rounded-md border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-lowest dark:bg-dark-surface-container-low flex flex-col gap-lg"
            >
              <div className="flex flex-wrap items-end justify-between gap-lg pb-lg border-b border-light-outline-variant dark:border-dark-outline-variant">
                <div className="flex flex-wrap items-end gap-xl">
                  <div className="flex flex-col gap-xs">
                    <span className="font-label text-label-sm uppercase text-light-on-surface-variant dark:text-dark-on-surface-variant">
                      {selectedMonth >= currentMonthISO()
                        ? `Ожидается за месяц · План (${formatMonthPeriod(data.start_date, data.end_date)})`
                        : `Итого за месяц · План (${formatMonthPeriod(data.start_date, data.end_date)})`}
                    </span>
                    {data.mixed_currencies ? (
                      <div className="flex flex-wrap items-center gap-md">
                        {data.currency_totals.map((ct) => (
                          <div
                            key={ct.currency}
                            className="px-md py-xs rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container"
                          >
                            <span className="font-display text-headline-lg tabular-nums">{formatMoney(ct.total, ct.currency)}</span>
                          </div>
                        ))}
                      </div>
                    ) : (
                      <div className="flex flex-wrap items-center gap-md">
                        <span className="font-display text-display-lg-mobile md:text-display-lg tabular-nums text-light-on-surface dark:text-dark-on-surface">
                          {formatMoney(data.totals.total, currency)}
                        </span>
                        {data.comparison.compare_total > 0 && (
                          <span
                            className={`inline-flex items-center gap-xs px-sm py-xs rounded-sm font-mono text-mono-sm tabular-nums ${
                              data.comparison.diff >= 0
                                ? 'bg-light-secondary-container text-light-on-secondary-container dark:bg-dark-secondary-container dark:text-dark-on-secondary-container'
                                : 'bg-light-error-container text-light-on-error-container dark:bg-dark-error-container dark:text-dark-on-error-container'
                            }`}
                          >
                            {diffPctSign}
                            {data.comparison.diff_percent.toFixed(1)}% к {formatMonthShort(data.comparison.compare_month)}
                          </span>
                        )}
                      </div>
                    )}
                    {!data.mixed_currencies && (
                      <div className="flex flex-wrap items-center gap-x-md gap-y-xs font-mono text-mono-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
                        <span className="text-light-secondary dark:text-dark-secondary">
                          Получено (Факт): {formatMoney(factReceivedTotal, currency)}
                        </span>
                        <span className="hidden sm:inline" aria-hidden="true">·</span>
                        <span>Осталось получить: {formatMoney(remainingToReceive, currency)}</span>
                      </div>
                    )}
                  </div>

                  {showWorks && (
                    <div className="flex flex-col gap-xs md:pl-lg md:border-l border-light-outline-variant dark:border-dark-outline-variant">
                      <span className="font-label text-label-sm uppercase text-light-on-surface-variant dark:text-dark-on-surface-variant">
                        За день · {formatDateRU(data.selected_day.date)}
                      </span>
                      <div className="flex items-baseline gap-sm">
                        <span className="font-mono text-mono-lg tabular-nums text-light-primary dark:text-dark-primary">
                          {formatMoney(data.selected_day.amount, currency)}
                        </span>
                        <span className="font-body text-body-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
                          {data.selected_day.entries_count} зап.
                        </span>
                      </div>
                    </div>
                  )}
                </div>

                {/* Formula Equation */}
                {!data.mixed_currencies ? (
                  <div className="flex flex-wrap items-center gap-sm px-md py-sm rounded bg-light-surface-container-low dark:bg-dark-surface-container border border-light-outline-variant dark:border-dark-outline-variant">
                    <span className="font-body text-body-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">Формула:</span>
                    {showWorks && (
                      <span className="font-mono text-mono-sm tabular-nums text-light-secondary dark:text-dark-secondary">
                        {formatMoney(data.totals.works, currency)}
                      </span>
                    )}
                    {showSalary && (
                      <>
                        {showWorks && <span className="font-mono text-mono-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">+</span>}
                        <span className="font-mono text-mono-sm tabular-nums text-light-on-surface dark:text-dark-on-surface">
                          {formatMoney(data.totals.salary, currency)}
                        </span>
                      </>
                    )}
                    {showAccruals && (
                      <>
                        {(showWorks || showSalary) && <span className="font-mono text-mono-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">+</span>}
                        <span className="font-mono text-mono-sm tabular-nums text-light-tertiary dark:text-dark-tertiary">
                          {formatMoney(data.totals.accruals, currency)}
                        </span>
                      </>
                    )}
                  </div>
                ) : (
                  <div className="px-md py-sm rounded bg-light-surface-container-low dark:bg-dark-surface-container border border-light-outline-variant dark:border-dark-outline-variant font-body text-body-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
                    Итоги разделены по валютам без конвертации
                  </div>
                )}
              </div>

              {/* Active Breakdown KPI Cards */}
              <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-md items-stretch">
                {showWorks && (
                  <article className="h-full p-lg rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container flex flex-col justify-between gap-sm">
                    <header className="flex items-center justify-between gap-sm">
                      <h2 className="font-label text-label-sm uppercase text-light-on-surface-variant dark:text-dark-on-surface-variant">
                        Выполненные работы
                      </h2>
                      <span className="material-symbols-outlined text-title-md text-light-secondary dark:text-dark-secondary" aria-hidden="true">
                        construction
                      </span>
                    </header>
                    <div className="flex flex-col gap-xs">
                      <p className="font-mono text-mono-lg tabular-nums">{formatMoney(data.totals.works, currency)}</p>
                      <p className="font-body text-body-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
                        {worksPct}% от общего дохода
                      </p>
                    </div>
                  </article>
                )}

                {showSalary && (
                  <article className="h-full p-lg rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container flex flex-col justify-between gap-sm">
                    <header className="flex items-center justify-between gap-sm">
                      <h2 className="font-label text-label-sm uppercase text-light-on-surface-variant dark:text-dark-on-surface-variant">
                        Фиксированный оклад
                      </h2>
                      <span className="material-symbols-outlined text-title-md text-light-primary dark:text-dark-primary" aria-hidden="true">
                        account_balance_wallet
                      </span>
                    </header>
                    <div className="flex flex-col gap-xs">
                      <p className="font-mono text-mono-lg tabular-nums">{formatMoney(data.totals.salary, currency)}</p>
                      <p className="font-body text-body-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
                        Базовая ставка месяца
                      </p>
                    </div>
                  </article>
                )}

                {showAccruals && (
                  <article className="h-full p-lg rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container flex flex-col justify-between gap-sm">
                    <header className="flex items-center justify-between gap-sm">
                      <h2 className="font-label text-label-sm uppercase text-light-on-surface-variant dark:text-dark-on-surface-variant">
                        Доп. начисления
                      </h2>
                      <span className="material-symbols-outlined text-title-md text-light-tertiary dark:text-dark-tertiary" aria-hidden="true">
                        add_card
                      </span>
                    </header>
                    <div className="flex flex-col gap-xs">
                      <p className="font-mono text-mono-lg tabular-nums">{formatMoney(data.totals.accruals, currency)}</p>
                      <p className="font-body text-body-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
                        Премии, командировки, доплаты
                      </p>
                    </div>
                  </article>
                )}

                {showWorks && (
                  <article className="h-full p-lg rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container flex flex-col justify-between gap-sm">
                    <header className="flex items-center justify-between gap-sm">
                      <h2 className="font-label text-label-sm uppercase text-light-on-surface-variant dark:text-dark-on-surface-variant">
                        Выполнено работ
                      </h2>
                      <span className="material-symbols-outlined text-title-md text-light-on-surface-variant dark:text-dark-on-surface-variant" aria-hidden="true">
                        assignment_turned_in
                      </span>
                    </header>
                    <div className="flex flex-col gap-xs">
                      <p className="font-mono text-mono-lg tabular-nums">{data.totals.entries_count} зап.</p>
                      {showQtyUnits && (
                        <p className="font-body text-body-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
                          {formatQty(data.totals.total_quantity)} учётных единиц
                        </p>
                      )}
                    </div>
                  </article>
                )}
              </div>
            </section>

            {/* Attendance Calendar (Work Schedule & Events) */}
            {calendarProfile && (
              <AttendanceCalendar
                profile={calendarProfile}
                month={selectedMonth}
                currency={calendarProfile.settings.payment_rules.currency || currency}
              />
            )}

            {/* Charts Row */}
            <div className="grid grid-cols-1 lg:grid-cols-12 gap-lg items-stretch">
              <section
                aria-label="Динамика и сравнение месяцев"
                className="lg:col-span-7 p-lg rounded-md border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-lowest dark:bg-dark-surface-container-low flex flex-col justify-between gap-lg"
              >
                <header className="flex flex-wrap items-start justify-between gap-md">
                  <div className="flex flex-col gap-xs">
                    <h2 className="font-headline text-headline-md text-light-on-surface dark:text-dark-on-surface">
                      Динамика и сравнение
                    </h2>
                    {data.comparison.compare_total > 0 ? (
                      <p
                        className={`font-mono text-mono-sm tabular-nums ${
                          data.comparison.diff >= 0
                            ? 'text-light-secondary dark:text-dark-secondary'
                            : 'text-light-error dark:text-dark-error'
                        }`}
                      >
                        {formatMonthShort(selectedMonth)} vs {formatMonthShort(data.comparison.compare_month)}: {diffSign}
                        {formatMoney(data.comparison.diff, currency)} ({diffPctSign}
                        {data.comparison.diff_percent.toFixed(1)}%)
                      </p>
                    ) : (
                      <p className="font-body text-body-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
                        За {formatMonthName(data.comparison.compare_month)} начислений не было
                      </p>
                    )}
                  </div>

                  <div className="flex items-center gap-sm">
                    <label htmlFor="compare-select" className="font-body text-body-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
                      Сравнить с:
                    </label>
                    <select
                      id="compare-select"
                      value={compareMonth}
                      onChange={(e) => setCompareMonth(e.target.value)}
                      className="h-8 pl-sm pr-lg rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container font-label text-label-sm text-light-on-surface dark:text-dark-on-surface focus:ring-0"
                    >
                      {compareOptions.map((ym) => (
                        <option key={ym} value={ym}>
                          {formatMonthLabel(ym)}
                        </option>
                      ))}
                    </select>
                  </div>
                </header>

                {/* Stacked Bar Chart */}
                <div className="grid grid-cols-6 gap-sm md:gap-md items-end pt-md h-52 border-b border-light-outline-variant dark:border-dark-outline-variant pb-sm">
                  {dynamics.map((pt) => {
                    const isCurrent = pt.year_month === selectedMonth;
                    const barHeightPct = pt.total > 0 ? Math.max(12, Math.round((pt.total / maxBarTotal) * 86)) : 4;
                    const wPct = pt.total > 0 ? (pt.works / pt.total) * 100 : 0;
                    const sPct = pt.total > 0 ? (pt.salary / pt.total) * 100 : 0;
                    const aPct = pt.total > 0 ? (pt.accruals / pt.total) * 100 : 0;
                    return (
                      <div key={pt.year_month} className="flex flex-col items-center gap-xs h-full justify-end">
                        <span
                          className={`font-mono text-mono-sm tabular-nums ${
                            isCurrent ? 'text-light-primary dark:text-dark-primary' : 'text-light-on-surface-variant dark:text-dark-on-surface-variant'
                          }`}
                        >
                          {formatShortMoney(pt.total)}
                        </span>
                        <div
                          className={`w-full max-w-12 flex flex-col gap-0.5 justify-end ${
                            isCurrent ? 'p-xs rounded border border-light-primary dark:border-dark-primary' : ''
                          }`}
                          style={{ height: `${barHeightPct}%` }}
                        >
                          {aPct > 0 && (
                            <div className="w-full rounded-sm bg-light-tertiary dark:bg-dark-tertiary" style={{ height: `${Math.max(8, aPct)}%` }} />
                          )}
                          {sPct > 0 && (
                            <div className="w-full rounded-sm bg-light-primary dark:bg-dark-primary" style={{ height: `${Math.max(8, sPct)}%` }} />
                          )}
                          {wPct > 0 && (
                            <div className="w-full rounded-sm bg-light-secondary dark:bg-dark-secondary" style={{ height: `${Math.max(8, wPct)}%` }} />
                          )}
                          {pt.total <= 0 && (
                            <div className="w-full h-1 rounded-sm bg-light-surface-container-high dark:bg-dark-surface-container-high" />
                          )}
                        </div>
                        <span
                          className={`font-label text-label-sm ${
                            isCurrent ? 'text-light-primary dark:text-dark-primary' : 'text-light-on-surface-variant dark:text-dark-on-surface-variant'
                          }`}
                        >
                          {pt.label}
                        </span>
                      </div>
                    );
                  })}
                </div>

                <div className="flex items-center gap-md">
                  <span className="inline-flex items-center gap-xs font-body text-body-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
                    <span className="w-2.5 h-2.5 rounded-sm bg-light-secondary dark:bg-dark-secondary inline-block" />
                    Работы
                  </span>
                  <span className="inline-flex items-center gap-xs font-body text-body-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
                    <span className="w-2.5 h-2.5 rounded-sm bg-light-primary dark:bg-dark-primary inline-block" />
                    Оклад
                  </span>
                  <span className="inline-flex items-center gap-xs font-body text-body-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
                    <span className="w-2.5 h-2.5 rounded-sm bg-light-tertiary dark:bg-dark-tertiary inline-block" />
                    Начисления
                  </span>
                </div>
              </section>

              {/* Distribution Card */}
              {(!isSingleProfile || showWorks) && (
              <section
                aria-label="Распределение дохода"
                className="lg:col-span-5 p-lg rounded-md border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-lowest dark:bg-dark-surface-container-low flex flex-col gap-lg"
              >
                <header className="flex items-center justify-between gap-sm">
                  <div className="flex flex-col gap-xs">
                    <h2 className="font-headline text-headline-md text-light-on-surface dark:text-dark-on-surface">
                      {isSingleProfile ? 'По видам работ' : 'По направлениям'}
                    </h2>
                    <p className="font-body text-body-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
                      {isSingleProfile
                        ? `Работы профиля (${formatMoney(data.totals.works, currency)})`
                        : `Доход по всем профилям (${formatMoney(data.totals.total, currency)})`}
                    </p>
                  </div>
                  <button
                    type="button"
                    onClick={() => setPage('work-history')}
                    className="font-label text-label-sm text-light-primary dark:text-dark-primary hover:underline shrink-0 whitespace-nowrap"
                  >
                    Все записи
                  </button>
                </header>

                {!isSingleProfile ? (
                  <div className="flex flex-col gap-md">
                    {profileDist.length === 0 ? (
                      <p className="font-body text-body-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
                        Профили ещё не созданы.
                      </p>
                    ) : (
                      profileDist.map((item, idx) => {
                        const barColor =
                          idx % 3 === 0
                            ? 'bg-light-secondary dark:bg-dark-secondary'
                            : idx % 3 === 1
                            ? 'bg-light-primary dark:bg-dark-primary'
                            : 'bg-light-tertiary dark:bg-dark-tertiary';
                        return (
                          <div key={item.profile_id} className="flex flex-col gap-xs">
                            <div className="flex items-baseline justify-between gap-sm">
                              <span className="font-body text-body-md text-light-on-surface dark:text-dark-on-surface inline-flex items-center gap-xs">
                                {item.profile_name}
                                {item.is_month_closed && (
                                  <span className="px-xs py-0.5 rounded-sm bg-light-surface-container-high dark:bg-dark-surface-container-high font-label text-label-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
                                    Закрыт
                                  </span>
                                )}
                              </span>
                              <span className="font-mono text-mono-sm tabular-nums">{formatMoney(item.total, item.currency || currency)}</span>
                            </div>
                            <div className="w-full h-2 rounded-full bg-light-surface-container-high dark:bg-dark-surface-container-high overflow-hidden">
                              <div className={`h-full rounded-full ${barColor}`} style={{ width: `${Math.min(100, Math.max(0, item.share_percent))}%` }} />
                            </div>
                            <div className="flex items-center justify-between font-mono text-mono-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
                              <span>
                                {item.entries_count} зап. · {item.active_orders_count} активных заказов
                              </span>
                              <span>{item.share_percent.toFixed(1)}%</span>
                            </div>
                          </div>
                        );
                      })
                    )}
                  </div>
                ) : (
                  <div className="flex flex-col gap-md">
                    {workTypeDist.length === 0 ? (
                      <p className="font-body text-body-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
                        За выбранный месяц выполненных работ нет.
                      </p>
                    ) : (
                      workTypeDist.map((wt, idx) => {
                        const barColor =
                          idx % 3 === 0
                            ? 'bg-light-secondary dark:bg-dark-secondary'
                            : idx % 3 === 1
                            ? 'bg-light-primary dark:bg-dark-primary'
                            : 'bg-light-tertiary dark:bg-dark-tertiary';
                        return (
                          <div key={`${wt.work_type_name}-${wt.unit}`} className="flex flex-col gap-xs">
                            <div className="flex items-baseline justify-between gap-sm">
                              <span className="font-body text-body-md">{wt.work_type_name}</span>
                              <span className="font-mono text-mono-sm tabular-nums">{formatMoney(wt.total, currency)}</span>
                            </div>
                            <div className="w-full h-2 rounded-full bg-light-surface-container-high dark:bg-dark-surface-container-high overflow-hidden">
                              <div className={`h-full rounded-full ${barColor}`} style={{ width: `${Math.min(100, Math.max(0, wt.share_percent))}%` }} />
                            </div>
                            <div className="flex items-center justify-between font-mono text-mono-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
                              <span>
                                {formatQty(wt.total_quantity)} {wt.unit} · {formatMoney(wt.avg_unit_price, currency)}/{wt.unit}
                              </span>
                              <span>{wt.share_percent.toFixed(1)}%</span>
                            </div>
                          </div>
                        );
                      })
                    )}
                  </div>
                )}
              </section>
              )}
            </div>
          </>
        ) : null}
      </main>
    </>
  );
};
