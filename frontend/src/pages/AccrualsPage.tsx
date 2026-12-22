import React, { useCallback, useEffect, useState } from 'react';
import { AccrualsOverview, api, ProfileSalaryState, SalaryPayout } from '../api/client';
import { CurrencySelect } from '../components/CurrencySelect';
import { Modal } from '../components/Modal';
import { useApp } from '../context/AppContext';
import { useDelayedLoading } from '../hooks/useDelayedLoading';
import {
  ACCRUAL_TYPE_LABELS,
  formatDateRU,
  currencySymbol,
  formatMoney,
  formatMonthLabel,
  formatMonthName,
  shiftMonth,
  todayISO,
} from '../utils/format';

export const AccrualsPage: React.FC = () => {
  const { profiles, selectedProfileId, selectedMonth, setSelectedMonth, activeCurrency, dataVersion, bumpDataVersion, openProfileSettings } = useApp();
  const currency = activeCurrency;
  const activeProfile = profiles.find((p) => String(p.id) === selectedProfileId);
  const showFixedSalary = activeProfile ? (activeProfile.settings.payment_rules.has_fixed_salary && activeProfile.settings.payment_rules.show_salary) : true;
  const showAdditionalAccruals = activeProfile ? activeProfile.settings.accounting_model.track_additional_accruals : true;

  const [overview, setOverview] = useState<AccrualsOverview | null>(null);
  const [loading, setLoading] = useState(true);
  const showLoading = useDelayedLoading(loading && !overview);
  const [error, setError] = useState('');

  // Monthly salary override modal (permanent settings live in Settings -> Profile)
  const [salaryTarget, setSalaryTarget] = useState<ProfileSalaryState | null>(null);
  const [overrideAmount, setOverrideAmount] = useState('');
  const [overrideNote, setOverrideNote] = useState('');

  // Payout confirm/edit modal
  const [payoutTarget, setPayoutTarget] = useState<SalaryPayout | null>(null);
  const [payoutActual, setPayoutActual] = useState('');
  const [payoutDate, setPayoutDate] = useState(todayISO);
  const [payoutNote, setPayoutNote] = useState('');

  // Add accrual modal
  const [accrualModalOpen, setAccrualModalOpen] = useState(false);
  const [accProfileId, setAccProfileId] = useState<number>(0);
  const [accType, setAccType] = useState<string>('bonus');
  const [accTitle, setAccTitle] = useState('');
  const [accAmount, setAccAmount] = useState('');
  const [accCurrency, setAccCurrency] = useState('BYN');
  const [accDate, setAccDate] = useState(`${selectedMonth}-01`);
  const [accComment, setAccComment] = useState('');

  const loadData = useCallback(async () => {
    setLoading(true);
    setError('');
    try {
      const res = await api.getAccruals(selectedMonth, selectedProfileId);
      setOverview(res);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Ошибка загрузки начислений');
    } finally {
      setLoading(false);
    }
  }, [selectedMonth, selectedProfileId, dataVersion]);

  useEffect(() => {
    void loadData();
  }, [loadData]);

  const handleToggleCloseMonth = async (st: ProfileSalaryState) => {
    try {
      if (st.is_month_closed) {
        await api.reopenMonth(st.profile_id, selectedMonth);
      } else {
        await api.closeMonth(st.profile_id, selectedMonth);
      }
      bumpDataVersion();
      await loadData();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Ошибка изменения статуса периода');
    }
  };

  const handleToggleAccrualPaid = async (id: number, currentPaid: boolean) => {
    try {
      await api.setAccrualPaid(id, !currentPaid);
      bumpDataVersion();
      await loadData();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Ошибка обновления оплаты');
    }
  };

  const openSalaryModal = (st: ProfileSalaryState) => {
    setSalaryTarget(st);
    setOverrideAmount(st.has_monthly_override ? String(st.effective_amount) : '');
    setOverrideNote(st.override_note || '');
  };

  const handleSaveSalary = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!salaryTarget) return;
    try {
      if (overrideAmount.trim() !== '') {
        await api.upsertSalaryOverride({
          profile_id: salaryTarget.profile_id,
          year_month: selectedMonth,
          amount: Number(overrideAmount.replace(',', '.')) || 0,
          note: overrideNote,
        });
      } else if (salaryTarget.has_monthly_override) {
        await api.deleteSalaryOverride(salaryTarget.profile_id, selectedMonth);
      }

      setSalaryTarget(null);
      bumpDataVersion();
      await loadData();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Ошибка сохранения оклада');
    }
  };

  const openPayoutModal = (po: SalaryPayout) => {
    setPayoutTarget(po);
    setPayoutActual(String(po.status === 'confirmed' ? po.actual_amount : po.planned_amount));
    setPayoutDate(po.paid_date || todayISO());
    setPayoutNote(po.note || '');
  };

  const handleConfirmPayout = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!payoutTarget) return;
    try {
      await api.confirmPayout({
        profile_id: payoutTarget.profile_id,
        year_month: payoutTarget.year_month,
        kind: payoutTarget.kind,
        actual_amount: Number(payoutActual.replace(',', '.')) || 0,
        paid_date: payoutDate,
        note: payoutNote,
      });
      setPayoutTarget(null);
      bumpDataVersion();
      await loadData();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Ошибка подтверждения выплаты');
    }
  };

  const handleResetPayout = async (po: SalaryPayout) => {
    try {
      await api.resetPayout({ profile_id: po.profile_id, year_month: po.year_month, kind: po.kind });
      bumpDataVersion();
      await loadData();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Ошибка сброса выплаты');
    }
  };

  const openAddAccrual = () => {
    const defProf = selectedProfileId !== 'all' ? Number(selectedProfileId) : profiles[0]?.id ?? 0;
    const profCur = profiles.find((p) => p.id === defProf)?.settings.payment_rules.currency || currency || 'BYN';
    setAccProfileId(defProf);
    setAccType('bonus');
    setAccTitle('');
    setAccAmount('');
    setAccCurrency(profCur);
    setAccDate(`${selectedMonth}-01`);
    setAccComment('');
    setAccrualModalOpen(true);
  };

  const handleCreateAccrual = async (e: React.FormEvent) => {
    e.preventDefault();
    try {
      const accProf = profiles.find((p) => p.id === accProfileId);
      await api.createAccrual({
        profile_id: accProfileId,
        year_month: selectedMonth,
        accrual_type: accType,
        title: accTitle,
        amount: Number(accAmount.replace(',', '.')) || 0,
        currency: accProf?.settings.payment_rules.multi_currency ? accCurrency : undefined,
        accrual_date: accDate,
        comment: accComment,
      });
      setAccrualModalOpen(false);
      bumpDataVersion();
      await loadData();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Ошибка добавления начисления');
    }
  };

  const handleDeleteAccrual = async (id: number) => {
    if (!window.confirm('Удалить это начисление?')) return;
    try {
      await api.deleteAccrual(id);
      bumpDataVersion();
      await loadData();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Ошибка удаления');
    }
  };

  return (
    <>
      <main className="p-lg md:p-xl flex flex-col gap-xl w-full">
        <div className="flex flex-wrap items-center justify-between gap-md">
          <div className="inline-flex items-center gap-xs p-xs rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-lowest dark:bg-dark-surface-container-low">
            <button
              type="button"
              onClick={() => setSelectedMonth(shiftMonth(selectedMonth, -1))}
              aria-label="Предыдущий месяц"
              className="w-8 h-8 rounded inline-flex items-center justify-center hover:bg-light-surface-container-high dark:hover:bg-dark-surface-container-high"
            >
              <span className="material-symbols-outlined text-title-md">chevron_left</span>
            </button>
            <span className="font-mono text-mono-sm text-light-on-surface dark:text-dark-on-surface px-sm">
              {formatMonthLabel(selectedMonth)}
            </span>
            <button
              type="button"
              onClick={() => setSelectedMonth(shiftMonth(selectedMonth, 1))}
              aria-label="Следующий месяц"
              className="w-8 h-8 rounded inline-flex items-center justify-center hover:bg-light-surface-container-high dark:hover:bg-dark-surface-container-high"
            >
              <span className="material-symbols-outlined text-title-md">chevron_right</span>
            </button>
          </div>
          {showAdditionalAccruals && (
            <button
              type="button"
              onClick={openAddAccrual}
              disabled={profiles.length === 0}
              className="inline-flex items-center justify-center gap-sm h-9 px-lg rounded bg-light-primary text-light-on-primary dark:bg-dark-primary dark:text-dark-on-primary font-label text-label-lg shrink-0 whitespace-nowrap disabled:opacity-50"
            >
              <span className="material-symbols-outlined text-title-md" aria-hidden="true">add</span>
              <span>Добавить начисление</span>
            </button>
          )}
        </div>
        {error && (
          <div role="alert" className="p-md rounded bg-light-error-container text-light-on-error-container font-body text-body-md">
            {error}
          </div>
        )}

        {loading && !overview ? (
          <div className="p-lg rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-lowest dark:bg-dark-surface-container-low font-body text-body-md text-light-on-surface-variant dark:text-dark-on-surface-variant">
            {showLoading ? 'Загрузка...' : 'Обновление...'}
          </div>
        ) : overview ? (
          <>
            {/* Fixed Salaries per Profile */}
            {showFixedSalary && (
            <section
              aria-label="Фиксированный оклад по профилям"
              className="p-lg rounded-md border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-lowest dark:bg-dark-surface-container-low flex flex-col gap-md"
            >
              <header className="flex flex-wrap items-center justify-between gap-sm">
                <div>
                  <h2 className="font-headline text-headline-md text-light-on-surface dark:text-dark-on-surface">
                    Фиксированный оклад на {formatMonthName(selectedMonth)}
                  </h2>
                  <p className="font-body text-body-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
                    Автоначисление 1-го числа или ручная корректировка суммы для конкретного месяца
                  </p>
                </div>
                {(() => {
                  const visibleSalaries = overview.salaries.filter(
                    (st) => selectedProfileId !== 'all' || st.show_salary || (st.salary_counted && st.effective_amount > 0)
                  );
                  const byCur: Record<string, number> = {};
                  for (const st of visibleSalaries) {
                    if (!st.salary_counted || st.effective_amount === 0) continue;
                    const c = st.currency || currency;
                    byCur[c] = (byCur[c] || 0) + st.effective_amount;
                  }
                  const entries = Object.entries(byCur);
                  if (entries.length > 1) {
                    return (
                      <div className="flex flex-wrap items-center gap-sm font-mono text-mono-md tabular-nums">
                        {entries.map(([c, amt]) => (
                          <span key={c}>{formatMoney(amt, c)}</span>
                        ))}
                      </div>
                    );
                  }
                  return (
                    <span className="font-mono text-mono-lg tabular-nums">
                      {formatMoney(overview.salary_total, entries[0]?.[0] || currency)}
                    </span>
                  );
                })()}
              </header>

              <div className="grid grid-cols-1 md:grid-cols-3 gap-md">
                {overview.salaries
                  .filter((st) => selectedProfileId !== 'all' || st.show_salary || (st.salary_counted && st.effective_amount > 0))
                  .map((st) => (
                  <article
                    key={st.profile_id}
                    className="p-md rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container flex flex-col gap-sm"
                  >
                    <div className="flex items-center justify-between gap-sm">
                      <span className="font-title text-title-md">{st.profile_name}</span>
                      <div className="flex items-center gap-xs">
                        {st.is_month_closed && (
                          <span className="px-xs py-xs rounded-sm bg-light-error-container text-light-on-error-container dark:bg-dark-error-container dark:text-dark-on-error-container font-label text-label-sm">
                            Закрыт
                          </span>
                        )}
                        <span
                          className={`px-xs py-xs rounded-sm font-label text-label-sm ${
                            st.source === 'auto'
                              ? 'bg-light-secondary-container text-light-on-secondary-container dark:bg-dark-secondary-container dark:text-dark-on-secondary-container'
                              : st.source === 'manual'
                              ? 'bg-light-tertiary-container text-light-on-tertiary-container dark:bg-dark-tertiary-container dark:text-dark-on-tertiary-container'
                              : 'bg-light-surface-container-high dark:bg-dark-surface-container-high text-light-on-surface-variant dark:text-dark-on-surface-variant'
                          }`}
                        >
                          {st.source === 'auto' ? 'Авто' : st.source === 'manual' ? 'Вручную' : 'Без оклада'}
                        </span>
                      </div>
                    </div>
                    <span
                      className={`font-mono text-mono-lg tabular-nums ${
                        st.effective_amount === 0 ? 'text-light-on-surface-variant dark:text-dark-on-surface-variant' : ''
                      }`}
                    >
                      {formatMoney(st.effective_amount, st.currency || currency)}
                    </span>
                    {!st.salary_counted && (
                      <span className="font-body text-body-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
                        Оклад не учитывается в итогах
                      </span>
                    )}
                    {st.norm_days > 0 && (
                      <span className="font-body text-body-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
                        Оплачено дней: {st.paid_days} из {st.norm_days}
                      </span>
                    )}
                    <div className="flex flex-wrap items-center justify-between gap-sm">
                      <div className="flex flex-wrap items-center gap-md">
                        <button
                          type="button"
                          disabled={st.is_month_closed}
                          onClick={() => openSalaryModal(st)}
                          className="font-label text-label-sm text-light-primary dark:text-dark-primary hover:underline disabled:opacity-50"
                        >
                          {`Сумма за ${formatMonthName(selectedMonth)}`}
                        </button>
                        <button
                          type="button"
                          onClick={() => openProfileSettings(st.profile_id, 'salary', 'accruals')}
                          className="font-label text-label-sm text-light-tertiary dark:text-dark-tertiary hover:underline"
                        >
                          Настройки оклада
                        </button>
                      </div>
                      <button
                        type="button"
                        onClick={() => handleToggleCloseMonth(st)}
                        className="font-label text-label-sm text-light-on-surface-variant dark:text-dark-on-surface-variant hover:underline"
                      >
                        {st.is_month_closed ? 'Открыть месяц' : 'Закрыть месяц'}
                      </button>
                    </div>
                  </article>
                ))}
              </div>
            </section>
            )}

            {/* Salary Payouts: Plan vs Fact */}
            {showFixedSalary && overview.payouts && overview.payouts.length > 0 && (
              <section
                aria-label="Выплаты: аванс и зарплата"
                className="p-lg rounded-md border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-lowest dark:bg-dark-surface-container-low flex flex-col gap-md"
              >
                <header className="flex flex-wrap items-center justify-between gap-sm">
                  <div>
                    <h2 className="font-headline text-headline-md text-light-on-surface dark:text-dark-on-surface">
                      Выплаты: Аванс и Основная ЗП
                    </h2>
                    <p className="font-body text-body-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
                      Сравнение плана и фактически полученных сумм на руки.
                    </p>
                  </div>
                </header>

                <div className="grid grid-cols-1 md:grid-cols-2 gap-md">
                  {overview.payouts.map((po) => {
                    const isAdvance = po.kind === 'advance';
                    const hasAdvance = overview.payouts.some((x) => x.profile_id === po.profile_id && x.kind === 'advance');
                    const isConfirmed = po.status === 'confirmed';
                    const diffSign = po.diff_amount > 0 ? '+' : '';
                    return (
                      <article
                        key={`${po.profile_id}-${po.kind}`}
                        className="p-md rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container flex flex-col gap-sm"
                      >
                        <div className="flex items-start justify-between gap-sm">
                          <div className="flex flex-col gap-xs">
                            <span className="font-label text-label-lg text-light-on-surface dark:text-dark-on-surface">
                              {isAdvance ? 'Аванс' : hasAdvance ? 'Основная ЗП (за вычетом аванса)' : 'Основная ЗП'}
                            </span>
                            <span className="font-body text-body-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
                              {po.profile_name}
                              {po.expected_date ? ` · План ${formatDateRU(po.expected_date)}` : ''}
                            </span>
                          </div>
                          <span
                            className={`px-sm py-0.5 rounded-sm font-label text-label-sm ${
                              isConfirmed
                                ? 'bg-light-secondary-container text-light-on-secondary-container dark:bg-dark-secondary-container dark:text-dark-on-secondary-container'
                                : 'bg-light-surface-container-high dark:bg-dark-surface-container-high text-light-on-surface-variant dark:text-dark-on-surface-variant'
                            }`}
                          >
                            {isConfirmed ? 'Подтверждено' : 'Ожидает'}
                          </span>
                        </div>

                        <div className="flex flex-wrap items-baseline justify-between gap-sm">
                          <div className="flex flex-col">
                            <span className="font-label text-label-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
                              План: <span className="font-mono">{formatMoney(po.planned_amount, po.currency)}</span>
                            </span>
                            {isConfirmed && (
                              <span className="font-mono text-mono-lg tabular-nums text-light-on-surface dark:text-dark-on-surface">
                                Факт: {formatMoney(po.actual_amount, po.currency)}
                              </span>
                            )}
                          </div>
                          {isConfirmed && po.diff_amount !== 0 && (
                            <span
                              className={`font-mono text-mono-sm tabular-nums ${
                                po.diff_amount > 0
                                  ? 'text-light-secondary dark:text-dark-secondary'
                                  : 'text-light-error dark:text-dark-error'
                              }`}
                            >
                              Разница: {diffSign}{formatMoney(po.diff_amount, po.currency)}
                            </span>
                          )}
                        </div>

                        {isConfirmed && po.note && (
                          <p className="font-body text-body-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
                            Причина / заметка: {po.note}
                          </p>
                        )}

                        <div className="flex flex-wrap items-center gap-md pt-xs">
                          <button
                            type="button"
                            onClick={() => openPayoutModal(po)}
                            className="font-label text-label-sm text-light-primary dark:text-dark-primary hover:underline"
                          >
                            {isConfirmed ? 'Изменить факт' : 'Подтвердить получение'}
                          </button>
                          {isConfirmed && (
                            <button
                              type="button"
                              onClick={() => void handleResetPayout(po)}
                              className="font-label text-label-sm text-light-on-surface-variant dark:text-dark-on-surface-variant hover:underline"
                            >
                              Снять отметку
                            </button>
                          )}
                        </div>
                      </article>
                    );
                  })}
                </div>
              </section>
            )}

            {/* Additional Accruals List */}
            {showAdditionalAccruals && (
            <section
              aria-label="Дополнительные начисления"
              className="p-lg rounded-md border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-lowest dark:bg-dark-surface-container-low flex flex-col gap-md"
            >
              <header className="flex items-center justify-between gap-sm">
                <h2 className="font-headline text-headline-md text-light-on-surface dark:text-dark-on-surface">
                  Премии, командировочные и корректировки
                </h2>
                {(() => {
                  const byCur: Record<string, number> = {};
                  for (const item of overview.accruals) {
                    const c = item.currency || profiles.find((p) => p.id === item.profile_id)?.settings.payment_rules.currency || currency;
                    byCur[c] = (byCur[c] || 0) + item.amount;
                  }
                  const entries = Object.entries(byCur);
                  if (entries.length > 1) {
                    return (
                      <div className="flex flex-wrap items-center gap-sm font-mono text-mono-md tabular-nums text-light-tertiary dark:text-dark-tertiary">
                        {entries.map(([c, amt]) => (
                          <span key={c}>{formatMoney(amt, c)}</span>
                        ))}
                      </div>
                    );
                  }
                  return (
                    <span className="font-mono text-mono-lg tabular-nums text-light-tertiary dark:text-dark-tertiary">
                      {formatMoney(overview.accruals_total, entries[0]?.[0] || currency)}
                    </span>
                  );
                })()}
              </header>

              {overview.accruals.length === 0 ? (
                <p className="py-md font-body text-body-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
                  В этом месяце дополнительных начислений нет.
                </p>
              ) : (
                <div className="flex flex-col gap-sm">
                  {overview.accruals.map((item) => (
                    <div
                      key={item.id}
                      className="p-md rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container flex flex-wrap items-center justify-between gap-md"
                    >
                      <div className="flex flex-col gap-xs">
                        <div className="flex items-center gap-sm">
                          <span className="px-xs py-xs rounded-sm bg-light-surface-container-high dark:bg-dark-surface-container-high font-label text-label-sm">
                            {ACCRUAL_TYPE_LABELS[item.accrual_type] || item.accrual_type}
                          </span>
                          <span className="font-body text-body-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
                            {item.profile_name} · {formatDateRU(item.accrual_date)}
                          </span>
                        </div>
                        <p className="font-title text-title-md">{item.title}</p>
                        {item.comment && (
                          <p className="font-body text-body-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
                            {item.comment}
                          </p>
                        )}
                      </div>

                      <div className="flex items-center gap-sm">
                        <button
                          type="button"
                          onClick={() => handleToggleAccrualPaid(item.id, item.is_paid)}
                          className={`px-xs py-0.5 rounded-sm font-label text-label-sm ${
                            item.is_paid
                              ? 'bg-light-secondary-container text-light-on-secondary-container dark:bg-dark-secondary-container dark:text-dark-on-secondary-container'
                              : 'bg-light-surface-container-high dark:bg-dark-surface-container-high text-light-on-surface-variant dark:text-dark-on-surface-variant'
                          }`}
                        >
                          {item.is_paid ? 'Выплачено' : 'Ожидает'}
                        </button>
                        <span className="font-mono text-mono-md tabular-nums">
                          {formatMoney(
                            item.amount,
                            item.currency || profiles.find((p) => p.id === item.profile_id)?.settings.payment_rules.currency || currency
                          )}
                        </span>
                        <button
                          type="button"
                          onClick={() => handleDeleteAccrual(item.id)}
                          aria-label="Удалить начисление"
                          className="p-xs text-light-on-surface-variant dark:text-dark-on-surface-variant hover:text-light-error dark:hover:text-dark-error"
                        >
                          <span className="material-symbols-outlined text-title-md">delete</span>
                        </button>
                      </div>
                    </div>
                  ))}
                </div>
              )}
            </section>
            )}
          </>
        ) : null}
      </main>

      {/* Monthly Salary Override Modal */}
      <Modal
        open={Boolean(salaryTarget)}
        onClose={() => setSalaryTarget(null)}
        title={salaryTarget ? `Оклад за ${formatMonthName(selectedMonth)}: ${salaryTarget.profile_name}` : 'Оклад за месяц'}
      >
        {salaryTarget && (
          <form onSubmit={handleSaveSalary} className="flex flex-col gap-md">
            <div className="p-md rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container flex items-center justify-between gap-sm">
              <div className="font-body text-body-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
                Базовый оклад в настройках: <span className="font-mono text-light-on-surface dark:text-dark-on-surface">{formatMoney(salaryTarget.base_salary, salaryTarget.currency || currency)}</span>
              </div>
              <button
                type="button"
                onClick={() => {
                  const pid = salaryTarget.profile_id;
                  setSalaryTarget(null);
                  openProfileSettings(pid, 'salary', 'accruals');
                }}
                className="font-label text-label-sm text-light-primary dark:text-dark-primary hover:underline shrink-0"
              >
                Изменить в профиле →
              </button>
            </div>

            <div className="p-md rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container flex flex-col gap-sm">
              <span className="font-label text-label-sm uppercase text-light-on-surface-variant dark:text-dark-on-surface-variant">
                Разовая сумма только за {formatMonthLabel(selectedMonth)}
              </span>
              <div className="flex flex-col gap-xs">
                <label className="font-label text-label-sm">
                  Сумма за месяц ({salaryTarget.currency || currency}, оставьте пустым для автоначисления)
                </label>
                <input
                  type="number"
                  step="0.01"
                  min="0"
                  placeholder="Авто по настройке профиля"
                  value={overrideAmount}
                  onChange={(e) => setOverrideAmount(e.target.value)}
                  className="h-9 px-sm rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-lowest dark:bg-dark-surface-container-low font-mono text-mono-sm focus:ring-0"
                />
              </div>
              <div className="flex flex-col gap-xs">
                <label className="font-label text-label-sm">Примечание</label>
                <input
                  type="text"
                  value={overrideNote}
                  onChange={(e) => setOverrideNote(e.target.value)}
                  className="h-9 px-sm rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-lowest dark:bg-dark-surface-container-low font-body text-body-sm focus:ring-0"
                />
              </div>
            </div>

            <div className="flex justify-end gap-sm">
              <button
                type="button"
                onClick={() => setSalaryTarget(null)}
                className="px-md h-9 rounded border border-light-outline-variant dark:border-dark-outline-variant font-label text-label-sm"
              >
                Отмена
              </button>
              <button
                type="submit"
                className="px-lg h-9 rounded bg-light-primary text-light-on-primary dark:bg-dark-primary dark:text-dark-on-primary font-label text-label-lg"
              >
                Сохранить
              </button>
            </div>
          </form>
        )}
      </Modal>

      {/* Add Accrual Modal */}
      <Modal open={accrualModalOpen} onClose={() => setAccrualModalOpen(false)} title="Новое начисление">
        <form onSubmit={handleCreateAccrual} className="flex flex-col gap-md">
          <div className="grid grid-cols-2 gap-md">
            <div className="flex flex-col gap-xs">
              <label className="font-label text-label-sm">Профиль</label>
              <select
                value={accProfileId}
                onChange={(e) => setAccProfileId(Number(e.target.value))}
                className="h-9 px-sm rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container font-body text-body-sm focus:ring-0"
              >
                {profiles.map((p) => (
                  <option key={p.id} value={p.id}>
                    {p.name}
                  </option>
                ))}
              </select>
            </div>

            <div className="flex flex-col gap-xs">
              <label className="font-label text-label-sm">Вид начисления</label>
              <select
                value={accType}
                onChange={(e) => setAccType(e.target.value)}
                className="h-9 px-sm rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container font-body text-body-sm focus:ring-0"
              >
                {Object.entries(ACCRUAL_TYPE_LABELS).map(([k, label]) => (
                  <option key={k} value={k}>
                    {label}
                  </option>
                ))}
              </select>
            </div>
          </div>

          <div className="flex flex-col gap-xs">
            <label className="font-label text-label-sm">Название / основание *</label>
            <input
              type="text"
              required
              placeholder="Например: Выезд в г. Брест (суточные)"
              value={accTitle}
              onChange={(e) => setAccTitle(e.target.value)}
              className="h-9 px-sm rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container font-body text-body-sm focus:ring-0"
            />
          </div>

          <div className="grid grid-cols-2 gap-md">
            <div className="flex flex-col gap-xs">
              <label className="font-label text-label-sm">
                Сумма ({currencySymbol(profiles.find((p) => p.id === accProfileId)?.settings.payment_rules.multi_currency ? accCurrency : currency)}) *
              </label>
              <input
                type="number"
                step="0.01"
                required
                value={accAmount}
                onChange={(e) => setAccAmount(e.target.value)}
                className="h-9 px-sm rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container font-mono text-mono-sm focus:ring-0"
              />
            </div>
            <div className="flex flex-col gap-xs">
              <label className="font-label text-label-sm">Дата</label>
              <input
                type="date"
                value={accDate}
                onChange={(e) => setAccDate(e.target.value)}
                className="h-9 px-sm rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container font-mono text-mono-sm focus:ring-0"
              />
            </div>
          </div>

          {profiles.find((p) => p.id === accProfileId)?.settings.payment_rules.multi_currency && (
            <div className="flex flex-col gap-xs">
              <label className="font-label text-label-sm">Валюта начисления</label>
              <CurrencySelect value={accCurrency} onChange={setAccCurrency} />
            </div>
          )}

          <div className="flex flex-col gap-xs">
            <label className="font-label text-label-sm">Комментарий</label>
            <textarea
              rows={2}
              value={accComment}
              onChange={(e) => setAccComment(e.target.value)}
              className="p-sm rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container font-body text-body-sm focus:ring-0"
            />
          </div>

          <div className="flex justify-end gap-sm">
            <button
              type="button"
              onClick={() => setAccrualModalOpen(false)}
              className="px-md h-9 rounded border border-light-outline-variant dark:border-dark-outline-variant font-label text-label-sm"
            >
              Отмена
            </button>
            <button
              type="submit"
              className="px-lg h-9 rounded bg-light-primary text-light-on-primary dark:bg-dark-primary dark:text-dark-on-primary font-label text-label-lg"
            >
              Добавить
            </button>
          </div>
        </form>
      </Modal>

      {/* Confirm/Edit Payout Modal */}
      <Modal
        open={Boolean(payoutTarget)}
        onClose={() => setPayoutTarget(null)}
        title={payoutTarget ? `${payoutTarget.kind === 'advance' ? 'Аванс' : 'Основная ЗП'} · ${payoutTarget.profile_name}` : 'Выплата'}
      >
        {payoutTarget && (
          <form onSubmit={handleConfirmPayout} className="flex flex-col gap-md">
            <p className="font-body text-body-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
              По плану ожидалось: <span className="font-mono">{formatMoney(payoutTarget.planned_amount, payoutTarget.currency)}</span>
            </p>
            <div className="grid grid-cols-2 gap-md">
              <div className="flex flex-col gap-xs">
                <label className="font-label text-label-sm">Получено фактически ({payoutTarget.currency})</label>
                <input
                  type="number"
                  step="0.01"
                  min="0"
                  required
                  value={payoutActual}
                  onChange={(e) => setPayoutActual(e.target.value)}
                  className="h-9 px-sm rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container font-mono text-mono-sm focus:ring-0"
                />
              </div>
              <div className="flex flex-col gap-xs">
                <label className="font-label text-label-sm">Дата получения</label>
                <input
                  type="date"
                  value={payoutDate}
                  onChange={(e) => setPayoutDate(e.target.value)}
                  className="h-9 px-sm rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container font-mono text-mono-sm focus:ring-0"
                />
              </div>
            </div>
            <div className="flex flex-col gap-xs">
              <label className="font-label text-label-sm">Комментарий / причина разницы (необязательно)</label>
              <textarea
                rows={2}
                placeholder="Например: удержали за ... или премия больше"
                value={payoutNote}
                onChange={(e) => setPayoutNote(e.target.value)}
                className="p-sm rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container font-body text-body-sm focus:ring-0"
              />
            </div>
            <div className="flex justify-end gap-sm">
              <button
                type="button"
                onClick={() => setPayoutTarget(null)}
                className="px-md h-9 rounded border border-light-outline-variant dark:border-dark-outline-variant font-label text-label-sm"
              >
                Отмена
              </button>
              <button
                type="submit"
                className="px-lg h-9 rounded bg-light-primary text-light-on-primary dark:bg-dark-primary dark:text-dark-on-primary font-label text-label-lg"
              >
                Подтвердить
              </button>
            </div>
          </form>
        )}
      </Modal>
    </>
  );
};
