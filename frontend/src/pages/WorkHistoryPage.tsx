import React, { useCallback, useEffect, useState } from 'react';
import { api, Order, WorkEntry, WorkHistoryResponse, WorkType } from '../api/client';
import { Modal } from '../components/Modal';
import { ThemeTabs } from '../components/ThemeTabs';
import { WorksExportModal } from '../components/WorksExportModal';
import { useApp } from '../context/AppContext';
import { useDelayedLoading } from '../hooks/useDelayedLoading';
import { formatDateRU, formatMoney, formatMonthPeriod, formatQty, shiftMonth } from '../utils/format';

export const WorkHistoryPage: React.FC<{ embedded?: boolean }> = ({ embedded = false }) => {
  const {
    profiles,
    selectedProfileId,
    selectedMonth,
    setSelectedMonth,
    activeCurrency,
    dataVersion,
    bumpDataVersion,
  } = useApp();
  const currency = activeCurrency;

  const [workTypeFilter, setWorkTypeFilter] = useState<string>('all');
  const [orderFilter, setOrderFilter] = useState<string>('all');
  const [workTypes, setWorkTypes] = useState<WorkType[]>([]);
  const [orders, setOrders] = useState<Order[]>([]);
  const [history, setHistory] = useState<WorkHistoryResponse | null>(null);
  const [loading, setLoading] = useState(true);
  const showLoading = useDelayedLoading(loading && !history);
  const [error, setError] = useState('');
  const [exportOpen, setExportOpen] = useState(false);

  // Edit modal
  const [editing, setEditing] = useState<WorkEntry | null>(null);
  const [editDate, setEditDate] = useState('');
  const [editQty, setEditQty] = useState('');
  const [editObj, setEditObj] = useState('');
  const [editComment, setEditComment] = useState('');
  const [saving, setSaving] = useState(false);

  useEffect(() => {
    let active = true;
    const profIdNum = selectedProfileId !== 'all' ? Number(selectedProfileId) : 0;
    if (profIdNum > 0) {
      Promise.all([
        api.listWorkTypes(profIdNum, false),
        api.listOrders({ profile_id: selectedProfileId }),
      ])
        .then(([wts, ords]) => {
          if (!active) return;
          setWorkTypes(wts);
          setOrders(ords);
        })
        .catch(() => {});
    } else {
      setWorkTypes([]);
      api
        .listOrders({})
        .then((ords) => {
          if (active) setOrders(ords);
        })
        .catch(() => {});
    }
    setWorkTypeFilter('all');
    setOrderFilter('all');
    return () => {
      active = false;
    };
  }, [selectedProfileId]);

  const loadHistory = useCallback(async () => {
    setLoading(true);
    setError('');
    try {
      const res = await api.listWorkEntries({
        month: selectedMonth,
        profile_id: selectedProfileId,
        work_type_id: workTypeFilter,
        order_id: orderFilter !== 'unlinked' ? orderFilter : undefined,
        unlinked: orderFilter === 'unlinked',
      });
      setHistory(res);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Ошибка загрузки истории');
    } finally {
      setLoading(false);
    }
  }, [selectedMonth, selectedProfileId, workTypeFilter, orderFilter, dataVersion]);

  useEffect(() => {
    void loadHistory();
  }, [loadHistory]);

  const handleTogglePaid = async (entry: WorkEntry) => {
    try {
      await api.setWorkEntryPaid(entry.id, !entry.is_paid);
      bumpDataVersion();
      await loadHistory();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Ошибка обновления оплаты');
    }
  };

  const openEdit = (entry: WorkEntry) => {
    setEditing(entry);
    setEditDate(entry.work_date);
    setEditQty(String(entry.quantity));
    setEditObj(entry.object_location);
    setEditComment(entry.comment);
  };

  const handleSaveEdit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!editing) return;
    const qty = Number(editQty.replace(',', '.'));
    if (!qty || qty <= 0) return;
    setSaving(true);
    try {
      await api.updateWorkEntry(editing.id, {
        work_date: editDate,
        quantity: qty,
        object_location: editObj,
        comment: editComment,
      });
      setEditing(null);
      bumpDataVersion();
      await loadHistory();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Ошибка обновления');
    } finally {
      setSaving(false);
    }
  };

  const handleDelete = async (id: number) => {
    if (!window.confirm('Удалить запись о выполненной работе?')) return;
    try {
      await api.deleteWorkEntry(id);
      bumpDataVersion();
      await loadHistory();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Ошибка удаления');
    }
  };

  const [y, m] = selectedMonth.split('-').map(Number);
  const lastDay = y && m ? new Date(y, m, 0).getDate() : 31;
  const periodText = formatMonthPeriod(`${selectedMonth}-01`, `${selectedMonth}-${String(lastDay).padStart(2, '0')}`);

  const activeProfile = profiles.find((p) => String(p.id) === selectedProfileId);
  const showOrdersFilter = activeProfile ? activeProfile.settings.accounting_model.track_orders : true;
  const showCatalogFilter = activeProfile ? (activeProfile.settings.enabled_sections.catalog && activeProfile.settings.accounting_model.track_tariffs) : true;
  const showQtyCol = activeProfile ? activeProfile.settings.accounting_model.track_quantity_units : true;
  const showTariffCol = activeProfile ? activeProfile.settings.accounting_model.track_tariffs : true;

  return (
    <>
      {!embedded && (
      <header className="px-lg md:px-xl py-md md:py-lg border-b border-light-outline-variant dark:border-dark-outline-variant bg-light-surface dark:bg-dark-surface flex flex-wrap items-center justify-between gap-md">
        <div className="flex items-center gap-md">
          <h1 className="font-headline text-headline-lg text-light-on-surface dark:text-dark-on-surface">
            История работ
          </h1>
          <span className="font-mono text-mono-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
            {periodText}
          </span>
        </div>

        <div className="flex flex-wrap items-center gap-md">
          <div className="hidden md:block">
            <ThemeTabs />
          </div>
        </div>
      </header>
      )}

      {(() => {
        const Wrapper: React.ElementType = embedded ? 'div' : 'main';
        return (
      <Wrapper className={embedded ? 'flex flex-col gap-lg w-full' : 'p-lg md:p-xl flex flex-col gap-lg w-full'}>
        {/* Monthly Summary & Filters */}
        <section className="p-lg rounded-md border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-lowest dark:bg-dark-surface-container-low flex flex-wrap items-center justify-between gap-md">
          <div className="flex flex-wrap items-center gap-md">
            <div className="inline-flex items-center gap-xs">
              <button
                type="button"
                onClick={() => setSelectedMonth(shiftMonth(selectedMonth, -1))}
                aria-label="Предыдущий месяц"
                className="w-9 h-9 rounded border border-light-outline-variant dark:border-dark-outline-variant inline-flex items-center justify-center"
              >
                <span className="material-symbols-outlined text-title-md">chevron_left</span>
              </button>
              <input
                type="month"
                value={selectedMonth}
                onChange={(e) => e.target.value && setSelectedMonth(e.target.value)}
                aria-label="Месяц"
                className="h-9 px-sm rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container font-mono text-mono-sm focus:ring-0"
              />
              <button
                type="button"
                onClick={() => setSelectedMonth(shiftMonth(selectedMonth, 1))}
                aria-label="Следующий месяц"
                className="w-9 h-9 rounded border border-light-outline-variant dark:border-dark-outline-variant inline-flex items-center justify-center"
              >
                <span className="material-symbols-outlined text-title-md">chevron_right</span>
              </button>
            </div>

            {showCatalogFilter && selectedProfileId !== 'all' && (
              <select
                aria-label="Вид работы"
                value={workTypeFilter}
                onChange={(e) => setWorkTypeFilter(e.target.value)}
                className="h-9 pl-sm pr-xl rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container font-label text-label-sm focus:ring-0"
              >
                <option value="all">Все виды работ</option>
                {workTypes.map((wt) => (
                  <option key={wt.id} value={String(wt.id)}>
                    {wt.name}
                  </option>
                ))}
              </select>
            )}

            {showOrdersFilter && (
              <select
                aria-label="Заказ"
                value={orderFilter}
                onChange={(e) => setOrderFilter(e.target.value)}
                className="h-9 pl-sm pr-xl rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container font-label text-label-sm focus:ring-0"
              >
                <option value="all">Все заказы</option>
                <option value="unlinked">Без заказа</option>
                {orders.map((o) => (
                  <option key={o.id} value={String(o.id)}>
                    {o.title}
                  </option>
                ))}
              </select>
            )}

            <button
              type="button"
              onClick={() => setExportOpen(true)}
              className="inline-flex items-center gap-xs h-9 px-md rounded border border-light-primary/40 dark:border-dark-primary/40 bg-light-primary/10 dark:bg-dark-primary/10 font-label text-label-sm text-light-primary dark:text-dark-primary hover:bg-light-primary/15 dark:hover:bg-dark-primary/15 transition-colors"
            >
              <span className="material-symbols-outlined text-title-md" aria-hidden="true">download</span>
              <span>Выгрузка</span>
            </button>
          </div>

          <div className="flex items-center gap-lg">
            {showQtyCol && (
              <div className="flex flex-col items-end">
                <span className="font-label text-label-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
                  Единиц ({history?.total_entries ?? 0} зап.)
                </span>
                <span className="font-mono text-mono-md tabular-nums">
                  {formatQty(history?.total_quantity ?? 0)} ед.
                </span>
              </div>
            )}
            <div className="flex flex-col items-end">
              <span className="font-label text-label-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
                Итого за месяц
              </span>
              {(() => {
                const byCur: Record<string, number> = {};
                for (const entry of history?.entries ?? []) {
                  const c = entry.currency || profiles.find((p) => p.id === entry.profile_id)?.settings.payment_rules.currency || currency;
                  byCur[c] = (byCur[c] || 0) + entry.total;
                }
                const entries = Object.entries(byCur);
                if (entries.length > 1) {
                  return (
                    <div className="flex flex-wrap justify-end items-center gap-sm font-mono text-mono-md tabular-nums text-light-primary dark:text-dark-primary">
                      {entries.map(([c, amt]) => (
                        <span key={c}>{formatMoney(amt, c)}</span>
                      ))}
                    </div>
                  );
                }
                return (
                  <span className="font-mono text-mono-lg tabular-nums text-light-primary dark:text-dark-primary">
                    {formatMoney(history?.total_amount ?? 0, entries[0]?.[0] || currency)}
                  </span>
                );
              })()}
            </div>
          </div>
        </section>

        {error && (
          <div role="alert" className="p-md rounded bg-light-error-container text-light-on-error-container font-body text-body-md">
            {error}
          </div>
        )}

        {/* Per-Position Breakdown */}
        {history && history.by_work_type.length > 0 && (
          <section
            aria-label="Статистика по позициям"
            className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-sm"
          >
            {history.by_work_type.map((pos) => (
              <div
                key={`${pos.work_type_name}-${pos.unit}`}
                className="p-md rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-lowest dark:bg-dark-surface-container-low flex flex-col gap-xs"
              >
                <span className="font-title text-title-md truncate">{pos.work_type_name}</span>
                <div className="flex items-baseline justify-between font-mono text-mono-sm">
                  <span className="text-light-on-surface-variant dark:text-dark-on-surface-variant">
                    {formatQty(pos.total_quantity)} {pos.unit} ({pos.entries_count})
                  </span>
                  <span className="text-light-secondary dark:text-dark-secondary">{formatMoney(pos.total, currency)}</span>
                </div>
              </div>
            ))}
          </section>
        )}

        {/* History Table (Desktop) & Cards (Mobile) */}
        <section
          aria-label="Таблица выполненных работ"
          className="min-h-[140px] rounded-md border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-lowest dark:bg-dark-surface-container-low overflow-x-auto"
        >
          {loading && !history ? (
            <div className="p-lg font-body text-body-md text-light-on-surface-variant dark:text-dark-on-surface-variant">
              {showLoading ? 'Загрузка записей...' : 'Обновление...'}
            </div>
          ) : !history || history.entries.length === 0 ? (
            <div className="p-xl text-center font-body text-body-md text-light-on-surface-variant dark:text-dark-on-surface-variant">
              За выбранный период записей не найдено.
            </div>
          ) : (
            <table className="w-full text-left border-collapse">
              <thead>
                <tr className="border-b border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container font-label text-label-sm uppercase text-light-on-surface-variant dark:text-dark-on-surface-variant">
                  <th className="p-md">Дата</th>
                  <th className="p-md">Профиль{showOrdersFilter ? ' / Заказ' : ''}</th>
                  <th className="p-md">Вид работы</th>
                  {showQtyCol && <th className="p-md">Кол-во</th>}
                  {showTariffCol && <th className="p-md">Тариф</th>}
                  <th className="p-md">Оплата</th>
                  <th className="p-md text-right">Сумма</th>
                  <th className="p-md text-right">Действия</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-light-outline-variant dark:divide-dark-outline-variant font-body text-body-md">
                {history.entries.map((entry) => {
                  const rowProf = profiles.find((p) => p.id === entry.profile_id);
                  const rowCurrency = entry.currency || rowProf?.settings.payment_rules.currency || currency;
                  const rowShowOrders = rowProf?.settings.accounting_model.track_orders ?? true;
                  const rowShowObjects = rowProf?.settings.accounting_model.track_trips_objects ?? true;
                  return (
                  <tr key={entry.id}>
                    <td className="p-md font-mono text-mono-sm tabular-nums whitespace-nowrap">
                      {formatDateRU(entry.work_date)}
                    </td>
                    <td className="p-md">
                      <div className="font-label text-label-sm">{entry.profile_name}</div>
                      {(rowShowOrders || (rowShowObjects && entry.object_location)) && (
                        <div className="font-body text-body-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
                          {rowShowOrders ? (entry.order_title || 'Без заказа') : ''}
                          {rowShowObjects && entry.object_location ? `${rowShowOrders ? ' · ' : ''}${entry.object_location}` : ''}
                        </div>
                      )}
                    </td>
                    <td className="p-md">
                      <div>{entry.work_type_name}</div>
                      {entry.comment && (
                        <div className="font-body text-body-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
                          {entry.comment}
                        </div>
                      )}
                    </td>
                    {showQtyCol && (
                      <td className="p-md font-mono text-mono-sm tabular-nums whitespace-nowrap">
                        {formatQty(entry.quantity)} {entry.unit}
                      </td>
                    )}
                    {showTariffCol && (
                      <td className="p-md font-mono text-mono-sm tabular-nums whitespace-nowrap">
                        {formatMoney(entry.unit_price, rowCurrency)}
                      </td>
                    )}
                    <td className="p-md whitespace-nowrap">
                      <button
                        type="button"
                        onClick={() => handleTogglePaid(entry)}
                        className={`px-xs py-0.5 rounded-sm font-label text-label-sm ${
                          entry.is_paid
                            ? 'bg-light-secondary-container text-light-on-secondary-container dark:bg-dark-secondary-container dark:text-dark-on-secondary-container'
                            : 'bg-light-surface-container-high dark:bg-dark-surface-container-high text-light-on-surface-variant dark:text-dark-on-surface-variant'
                        }`}
                      >
                        {entry.is_paid ? 'Выплачено' : 'Не выплачено'}
                      </button>
                    </td>
                    <td className="p-md text-right font-mono text-mono-md tabular-nums whitespace-nowrap">
                      {formatMoney(entry.total, rowCurrency)}
                    </td>
                    <td className="p-md text-right whitespace-nowrap">
                      <button
                        type="button"
                        onClick={() => openEdit(entry)}
                        aria-label="Редактировать"
                        className="p-xs text-light-on-surface-variant dark:text-dark-on-surface-variant hover:text-light-primary dark:hover:text-dark-primary"
                      >
                        <span className="material-symbols-outlined text-title-md">edit</span>
                      </button>
                      <button
                        type="button"
                        onClick={() => handleDelete(entry.id)}
                        aria-label="Удалить"
                        className="p-xs text-light-on-surface-variant dark:text-dark-on-surface-variant hover:text-light-error dark:hover:text-dark-error"
                      >
                        <span className="material-symbols-outlined text-title-md">delete</span>
                      </button>
                    </td>
                  </tr>
                  );
                })}
              </tbody>
            </table>
          )}
        </section>
      </Wrapper>
        );
      })()}

      <Modal open={Boolean(editing)} onClose={() => setEditing(null)} title="Редактировать запись">
        {editing && (
          <form onSubmit={handleSaveEdit} className="flex flex-col gap-md">
            <div className="p-sm rounded bg-light-surface-container-low dark:bg-dark-surface-container font-body text-body-sm">
              <strong>{editing.work_type_name}</strong> · тариф зафиксирован: {formatMoney(editing.unit_price, editing.currency || profiles.find((p) => p.id === editing.profile_id)?.settings.payment_rules.currency || currency)}/{editing.unit}
            </div>
            <div className="grid grid-cols-2 gap-md">
              <div className="flex flex-col gap-xs">
                <label className="font-label text-label-sm">Дата</label>
                <input
                  type="date"
                  required
                  value={editDate}
                  onChange={(e) => setEditDate(e.target.value)}
                  className="h-9 px-sm rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container font-mono text-mono-sm focus:ring-0"
                />
              </div>
              <div className="flex flex-col gap-xs">
                <label className="font-label text-label-sm">Количество ({editing.unit})</label>
                <input
                  type="number"
                  step="any"
                  min="0.01"
                  required
                  value={editQty}
                  onChange={(e) => setEditQty(e.target.value)}
                  className="h-9 px-sm rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container font-mono text-mono-sm focus:ring-0"
                />
              </div>
            </div>
            <div className="flex flex-col gap-xs">
              <label className="font-label text-label-sm">Объект / место</label>
              <input
                type="text"
                value={editObj}
                onChange={(e) => setEditObj(e.target.value)}
                className="h-9 px-sm rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container font-body text-body-sm focus:ring-0"
              />
            </div>
            <div className="flex flex-col gap-xs">
              <label className="font-label text-label-sm">Комментарий</label>
              <textarea
                rows={2}
                value={editComment}
                onChange={(e) => setEditComment(e.target.value)}
                className="p-sm rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container font-body text-body-sm focus:ring-0"
              />
            </div>
            <div className="flex justify-end gap-sm">
              <button
                type="button"
                onClick={() => setEditing(null)}
                className="px-md h-9 rounded border border-light-outline-variant dark:border-dark-outline-variant font-label text-label-sm"
              >
                Отмена
              </button>
              <button
                type="submit"
                disabled={saving}
                className="px-lg h-9 rounded bg-light-primary text-light-on-primary dark:bg-dark-primary dark:text-dark-on-primary font-label text-label-lg"
              >
                {saving ? 'Сохранение...' : 'Сохранить'}
              </button>
            </div>
          </form>
        )}
      </Modal>

      <WorksExportModal
        open={exportOpen}
        onClose={() => setExportOpen(false)}
        defaultMonth={selectedMonth}
        defaultProfileId={selectedProfileId}
        profiles={profiles}
      />
    </>
  );
};
