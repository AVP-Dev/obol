import React, { useState } from 'react';
import { PeriodStats } from '../api/client';
import { formatCompactPeriod, formatMoney, formatShortMoney, shiftMonth } from '../utils/format';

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
  const [rangeOpen, setRangeOpen] = useState(false);

  const points = stats.points ?? [];
  const maxBarTotal = points.length > 0 ? Math.max(1, ...points.map((p) => p.total)) : 1;

  const yearStart = `${toMonth.slice(0, 4)}-01`;
  const presets: { label: string; from: string; to: string }[] = [
    { label: '3м', from: shiftMonth(toMonth, -2), to: toMonth },
    { label: '6м', from: shiftMonth(toMonth, -5), to: toMonth },
    { label: '12м', from: shiftMonth(toMonth, -11), to: toMonth },
    { label: 'Год', from: yearStart, to: toMonth },
  ];

  const handleFromChange = (nextFrom: string) => {
    if (!nextFrom) return;
    onChangeRange(nextFrom, nextFrom > toMonth ? nextFrom : toMonth);
  };

  const handleToChange = (nextTo: string) => {
    if (!nextTo) return;
    onChangeRange(nextTo < fromMonth ? nextTo : fromMonth, nextTo);
  };

  const compactPeriod = formatCompactPeriod(fromMonth, toMonth);

  return (
    <section
      aria-label="Статистика за период"
      className="lg:col-span-7 p-md md:p-lg rounded-md border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-lowest dark:bg-dark-surface-container-low flex flex-col gap-sm"
    >
      {/* Compact single-row toolbar */}
      <header className="flex flex-col gap-xs">
        <div className="flex flex-wrap items-center justify-between gap-sm">
          <div className="flex flex-wrap items-center gap-sm">
            <h2 className="font-headline text-headline-md text-light-on-surface dark:text-dark-on-surface whitespace-nowrap">
              Статистика
            </h2>
            <button
              type="button"
              onClick={() => setRangeOpen((v) => !v)}
              aria-expanded={rangeOpen}
              aria-label="Выбрать произвольный период"
              className={`h-7 px-sm rounded border inline-flex items-center gap-1 font-mono text-mono-sm whitespace-nowrap transition-colors ${
                rangeOpen
                  ? 'border-light-primary bg-light-primary/10 text-light-primary dark:border-dark-primary dark:bg-dark-primary/10 dark:text-dark-primary'
                  : 'border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container text-light-on-surface-variant dark:text-dark-on-surface-variant hover:border-light-primary/50 dark:hover:border-dark-primary/50'
              }`}
            >
              <span>{compactPeriod}</span>
              <span className="material-symbols-outlined text-[16px] leading-none" aria-hidden="true">
                {rangeOpen ? 'expand_less' : 'date_range'}
              </span>
            </button>
          </div>

          <div className="inline-flex items-center p-0.5 rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container">
            {presets.map((pr) => {
              const active = fromMonth === pr.from && toMonth === pr.to;
              return (
                <button
                  key={pr.label}
                  type="button"
                  onClick={() => {
                    onChangeRange(pr.from, pr.to);
                    setRangeOpen(false);
                  }}
                  className={`h-6 px-sm rounded-sm font-label text-label-sm whitespace-nowrap transition-colors ${
                    active
                      ? 'bg-light-primary text-light-on-primary dark:bg-dark-primary dark:text-dark-on-primary'
                      : 'text-light-on-surface-variant dark:text-dark-on-surface-variant hover:text-light-on-surface dark:hover:text-dark-on-surface'
                  }`}
                >
                  {pr.label}
                </button>
              );
            })}
          </div>
        </div>

        {/* Collapsible custom range inputs */}
        {rangeOpen && (
          <div className="flex flex-wrap items-center gap-sm pt-xs">
            <label className="inline-flex items-center gap-xs font-label text-label-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
              <span>С</span>
              <input
                type="month"
                value={fromMonth}
                max={toMonth}
                onChange={(e) => handleFromChange(e.target.value)}
                aria-label="Начало периода"
                className="h-8 px-sm rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container font-mono text-mono-sm text-light-on-surface dark:text-dark-on-surface focus:ring-0"
              />
            </label>
            <label className="inline-flex items-center gap-xs font-label text-label-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
              <span>По</span>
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
        )}

        {/* Merged compact summary + inline legend */}
        <div className="flex flex-wrap items-baseline justify-between gap-x-md gap-y-xs pt-xs pb-sm border-b border-light-outline-variant/60 dark:border-dark-outline-variant/60">
          <div className="flex flex-wrap items-baseline gap-x-sm gap-y-0.5 tabular-nums">
            <span className="font-mono text-mono-lg font-semibold text-light-on-surface dark:text-dark-on-surface whitespace-nowrap">
              {formatMoney(stats.total, currency)}
            </span>
            <span className="font-mono text-mono-sm text-light-on-surface-variant dark:text-dark-on-surface-variant whitespace-nowrap" title="Среднее за месяц">
              ~{formatShortMoney(stats.avg_monthly)}/мес
            </span>
          </div>

          <div className="flex flex-wrap items-center gap-x-md gap-y-0.5 font-mono text-mono-sm tabular-nums">
            <span className="inline-flex items-center gap-1 whitespace-nowrap" title={`Работы: ${formatMoney(stats.works, currency)}`}>
              <span className="w-2 h-2 rounded-full bg-light-secondary dark:bg-dark-secondary shrink-0" aria-hidden="true" />
              <span className="font-body text-body-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">Раб.</span>
              <span className="text-light-on-surface dark:text-dark-on-surface">{formatShortMoney(stats.works)}</span>
            </span>
            <span className="inline-flex items-center gap-1 whitespace-nowrap" title={`Оклад: ${formatMoney(stats.salary, currency)}`}>
              <span className="w-2 h-2 rounded-full bg-light-primary dark:bg-dark-primary shrink-0" aria-hidden="true" />
              <span className="font-body text-body-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">Окл.</span>
              <span className="text-light-on-surface dark:text-dark-on-surface">{formatShortMoney(stats.salary)}</span>
            </span>
            <span className="inline-flex items-center gap-1 whitespace-nowrap" title={`Начисления: ${formatMoney(stats.accruals, currency)}`}>
              <span className="w-2 h-2 rounded-full bg-light-tertiary dark:bg-dark-tertiary shrink-0" aria-hidden="true" />
              <span className="font-body text-body-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">Нач.</span>
              <span className="text-light-on-surface dark:text-dark-on-surface">{formatShortMoney(stats.accruals)}</span>
            </span>
          </div>
        </div>

        {mixedCurrencies && (
          <p className="font-body text-body-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
            Без конвертации валют — выберите профиль для точной суммы.
          </p>
        )}
      </header>

      {/* Main Chart Area */}
      <div className="overflow-x-auto flex-1 flex flex-col justify-end pt-sm">
        <div className="relative w-full h-[260px] md:h-[290px]">
          {/* Subtle guide lines */}
          <div className="pointer-events-none absolute inset-x-0 top-5 bottom-7 flex flex-col justify-between" aria-hidden="true">
            <div className="border-t border-dashed border-light-outline-variant/50 dark:border-dark-outline-variant/40" />
            <div className="border-t border-dashed border-light-outline-variant/50 dark:border-dark-outline-variant/40" />
            <div className="border-t border-light-outline-variant dark:border-dark-outline-variant" />
          </div>

          <div
            className="relative grid gap-xs md:gap-sm items-end h-full pt-5 pb-1"
            style={{
              gridTemplateColumns: `repeat(${Math.max(1, points.length)}, minmax(${points.length > 8 ? '48px' : '0px'}, 1fr))`,
              minWidth: points.length > 8 ? `${points.length * 54}px` : undefined,
            }}
          >
            {points.map((pt) => {
              const isCurrent = pt.year_month === selectedMonth;
              const barHeightPct = pt.total > 0 ? Math.max(10, Math.round((pt.total / maxBarTotal) * 84)) : 3;
              const wPct = pt.total > 0 ? (pt.works / pt.total) * 100 : 0;
              const sPct = pt.total > 0 ? (pt.salary / pt.total) * 100 : 0;
              const aPct = pt.total > 0 ? (pt.accruals / pt.total) * 100 : 0;
              const tooltip = `${pt.label}: ${formatMoney(pt.total, currency)} · Работы ${formatMoney(pt.works, currency)} · Оклад ${formatMoney(pt.salary, currency)} · Начисления ${formatMoney(pt.accruals, currency)}`;
              return (
                <button
                  key={pt.year_month}
                  type="button"
                  onClick={() => onSelectMonth(pt.year_month)}
                  title={tooltip}
                  className={`flex flex-col items-center gap-1 h-full justify-end px-0.5 pt-1 rounded-sm transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-light-primary dark:focus-visible:ring-dark-primary group ${
                    isCurrent
                      ? 'bg-light-primary/5 dark:bg-dark-primary/10'
                      : 'hover:bg-light-surface-container-low/80 dark:hover:bg-dark-surface-container/60'
                  }`}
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
                    className={`w-full max-w-14 flex flex-col gap-0.5 justify-end transition-opacity group-hover:opacity-85 ${
                      isCurrent ? 'ring-1 ring-light-primary/60 dark:ring-dark-primary/70 ring-offset-1 ring-offset-transparent rounded-sm' : ''
                    }`}
                    style={{ height: `${barHeightPct}%` }}
                  >
                    {aPct > 0 && (
                      <div className="w-full rounded-[3px] bg-light-tertiary dark:bg-dark-tertiary" style={{ height: `${Math.max(6, aPct)}%` }} />
                    )}
                    {sPct > 0 && (
                      <div className="w-full rounded-[3px] bg-light-primary dark:bg-dark-primary" style={{ height: `${Math.max(6, sPct)}%` }} />
                    )}
                    {wPct > 0 && (
                      <div className="w-full rounded-[3px] bg-light-secondary dark:bg-dark-secondary" style={{ height: `${Math.max(6, wPct)}%` }} />
                    )}
                    {pt.total <= 0 && (
                      <div className="w-full h-1 rounded-sm bg-light-surface-container-high dark:bg-dark-surface-container-high" />
                    )}
                  </div>
                  <span
                    className={`font-label text-[11px] leading-tight whitespace-nowrap mt-0.5 ${
                      isCurrent
                        ? 'text-light-primary dark:text-dark-primary font-semibold'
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
      </div>
    </section>
  );
};
