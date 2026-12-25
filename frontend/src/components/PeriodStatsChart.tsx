import React from 'react';
import { PeriodStats } from '../api/client';
import { formatMoney, formatShortMoney, shiftMonth } from '../utils/format';

interface PeriodStatsChartProps {
  stats: PeriodStats;
  selectedMonth: string;
  currency: string;
  mixedCurrencies: boolean;
  fromMonth: string;
  toMonth: string;
  onChangeRange: (from: string, to: string) => void;
  onSelectMonth: (ym: string) => void;
}

export const PeriodStatsChart: React.FC<PeriodStatsChartProps> = ({
  stats,
  selectedMonth,
  currency,
  mixedCurrencies,
  fromMonth,
  toMonth,
  onChangeRange,
  onSelectMonth,
}) => {
  const points = stats.points ?? [];
  const maxBarTotal = points.length > 0 ? Math.max(1, ...points.map((p) => p.total)) : 1;

  const yearStart = `${toMonth.slice(0, 4)}-01`;
  const presets: { label: string; from: string; to: string }[] = [
    { label: '3 мес', from: shiftMonth(toMonth, -2), to: toMonth },
    { label: '6 мес', from: shiftMonth(toMonth, -5), to: toMonth },
    { label: '12 мес', from: shiftMonth(toMonth, -11), to: toMonth },
    { label: 'Год', from: yearStart, to: toMonth },
  ];

  const handleFromChange = (nextFrom: string) => {
    if (!nextFrom) return;
    if (nextFrom > toMonth) {
      onChangeRange(nextFrom, nextFrom);
    } else {
      onChangeRange(nextFrom, toMonth);
    }
  };

  const handleToChange = (nextTo: string) => {
    if (!nextTo) return;
    if (nextTo < fromMonth) {
      onChangeRange(nextTo, nextTo);
    } else {
      onChangeRange(fromMonth, nextTo);
    }
  };

  return (
    <section
      aria-label="Статистика за период"
      className="lg:col-span-7 p-lg rounded-md border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-lowest dark:bg-dark-surface-container-low flex flex-col justify-between gap-lg"
    >
      <header className="flex flex-col gap-sm">
        <div className="flex flex-wrap items-center justify-between gap-sm">
          <h2 className="font-headline text-headline-md text-light-on-surface dark:text-dark-on-surface">
            Статистика за период
          </h2>
          <div className="flex flex-wrap items-center gap-xs">
            {presets.map((pr) => {
              const active = fromMonth === pr.from && toMonth === pr.to;
              return (
                <button
                  key={pr.label}
                  type="button"
                  onClick={() => onChangeRange(pr.from, pr.to)}
                  className={`h-7 px-sm rounded-sm border font-label text-label-sm transition-colors ${
                    active
                      ? 'border-light-primary bg-light-primary text-light-on-primary dark:border-dark-primary dark:bg-dark-primary dark:text-dark-on-primary'
                      : 'border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container text-light-on-surface-variant dark:text-dark-on-surface-variant hover:bg-light-surface-container-high dark:hover:bg-dark-surface-container-high'
                  }`}
                >
                  {pr.label}
                </button>
              );
            })}
          </div>
        </div>

        <div className="flex flex-wrap items-center gap-sm">
          <label className="inline-flex items-center gap-xs font-body text-body-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
            <span>С:</span>
            <input
              type="month"
              value={fromMonth}
              max={toMonth}
              onChange={(e) => handleFromChange(e.target.value)}
              aria-label="Начало периода"
              className="h-8 px-sm rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container font-mono text-mono-sm text-light-on-surface dark:text-dark-on-surface focus:ring-0"
            />
          </label>
          <label className="inline-flex items-center gap-xs font-body text-body-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
            <span>По:</span>
            <input
              type="month"
              value={toMonth}
              min={fromMonth}
              onChange={(e) => handleToChange(e.target.value)}
              aria-label="Окончание периода"
              className="h-8 px-sm rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container font-mono text-mono-sm text-light-on-surface dark:text-dark-on-surface focus:ring-0"
            />
          </label>
        </div>

        {/* Period Totals Strip */}
        <div className="flex flex-wrap items-center justify-between gap-x-md gap-y-xs px-md py-sm rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container font-mono text-mono-sm tabular-nums">
          <div className="flex flex-wrap items-center gap-x-md gap-y-xs">
            <span className="whitespace-nowrap">
              <span className="font-body text-body-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">Итого: </span>
              <strong>{formatMoney(stats.total, currency)}</strong>
            </span>
            <span className="whitespace-nowrap">
              <span className="font-body text-body-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">В среднем: </span>
              {formatMoney(stats.avg_monthly, currency)}/мес
            </span>
          </div>
          <div className="flex items-center gap-sm whitespace-nowrap">
            <span className="text-light-secondary dark:text-dark-secondary" title="Работы">{formatMoney(stats.works, currency)}</span>
            <span className="text-light-primary dark:text-dark-primary" title="Оклад">{formatMoney(stats.salary, currency)}</span>
            <span className="text-light-tertiary dark:text-dark-tertiary" title="Начисления">{formatMoney(stats.accruals, currency)}</span>
          </div>
        </div>
        {mixedCurrencies && (
          <p className="font-body text-body-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
            Суммы включают направления с разными валютами без конвертации. Выберите конкретный профиль для точной суммы.
          </p>
        )}
      </header>

      {/* Stacked Bar Chart */}
      <div className="overflow-x-auto pb-xs">
        <div
          className="grid gap-sm md:gap-md items-end pt-md h-52 border-b border-light-outline-variant dark:border-dark-outline-variant pb-sm"
          style={{
            gridTemplateColumns: `repeat(${Math.max(1, points.length)}, minmax(${points.length > 8 ? '52px' : '0px'}, 1fr))`,
            minWidth: points.length > 8 ? `${points.length * 60}px` : undefined,
          }}
        >
          {points.map((pt) => {
            const isCurrent = pt.year_month === selectedMonth;
            const barHeightPct = pt.total > 0 ? Math.max(12, Math.round((pt.total / maxBarTotal) * 84)) : 4;
            const wPct = pt.total > 0 ? (pt.works / pt.total) * 100 : 0;
            const sPct = pt.total > 0 ? (pt.salary / pt.total) * 100 : 0;
            const aPct = pt.total > 0 ? (pt.accruals / pt.total) * 100 : 0;
            const tooltip = `${pt.year_month}: ${formatMoney(pt.total, currency)} (Работы: ${formatMoney(pt.works, currency)}, Оклад: ${formatMoney(pt.salary, currency)}, Начисления: ${formatMoney(pt.accruals, currency)})`;
            return (
              <button
                key={pt.year_month}
                type="button"
                onClick={() => onSelectMonth(pt.year_month)}
                title={tooltip}
                className="flex flex-col items-center gap-xs h-full justify-end rounded-sm focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-light-primary dark:focus-visible:ring-dark-primary group"
              >
                <span
                  className={`font-mono text-[11px] leading-none tabular-nums whitespace-nowrap ${
                    isCurrent
                      ? 'text-light-primary dark:text-dark-primary font-semibold'
                      : 'text-light-on-surface-variant dark:text-dark-on-surface-variant'
                  }`}
                >
                  {formatShortMoney(pt.total)}
                </span>
                <div
                  className={`w-full max-w-12 flex flex-col gap-0.5 justify-end transition-opacity group-hover:opacity-85 ${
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
                  className={`font-label text-label-sm whitespace-nowrap ${
                    isCurrent
                      ? 'text-light-primary dark:text-dark-primary'
                      : 'text-light-on-surface-variant dark:text-dark-on-surface-variant'
                  }`}
                >
                  {pt.label}
                </span>
              </button>
            );
          })}
        </div>
      </div>

      <div className="flex flex-wrap items-center justify-between gap-sm">
        <div className="flex flex-wrap items-center gap-md">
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
        <span className="font-body text-body-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
          Клик по столбцу открывает месяц
        </span>
      </div>
    </section>
  );
};
