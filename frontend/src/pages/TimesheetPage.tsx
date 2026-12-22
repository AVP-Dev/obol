import React, { useCallback, useEffect, useState } from 'react';
import { api, Order, WorkEntry, WorkType } from '../api/client';
import { CurrencySelect } from '../components/CurrencySelect';
import { useApp } from '../context/AppContext';
import { currencySymbol, formatDateRU, formatMoney, formatQty, todayISO } from '../utils/format';
import { WorkHistoryPage } from './WorkHistoryPage';

export const TimesheetPage: React.FC = () => {
  const {
    profiles,
    selectedProfileId,
    setSelectedProfileId,
    timesheetPrefill,
    clearTimesheetPrefill,
    activeCurrency,
    dataVersion,
    bumpDataVersion,
    isOnline,
    enqueueOfflineWorkEntry,
    getCachedProfileCatalog,
    cacheProfileCatalog,
  } = useApp();

  const [worksTab, setWorksTab] = useState<'add' | 'history'>('add');
  const [workDate, setWorkDate] = useState<string>(todayISO);
  const [profileId, setProfileId] = useState<number>(() => {
    if (timesheetPrefill?.profileId) return timesheetPrefill.profileId;
    if (selectedProfileId !== 'all') return Number(selectedProfileId);
    return profiles[0]?.id ?? 0;
  });

  const [workTypes, setWorkTypes] = useState<WorkType[]>([]);
  const [orders, setOrders] = useState<Order[]>([]);
  const [workTypeId, setWorkTypeId] = useState<number>(0);
  const [customName, setCustomName] = useState<string>('');
  const [customUnit, setCustomUnit] = useState<string>('шт');
  const [customPrice, setCustomPrice] = useState<string>('0');
  const [entryCurrencyInput, setEntryCurrencyInput] = useState<string>('BYN');
  const [saveToCatalog, setSaveToCatalog] = useState<boolean>(false);
  const [orderId, setOrderId] = useState<string>(timesheetPrefill?.orderId ? String(timesheetPrefill.orderId) : '');
  const [objectLocation, setObjectLocation] = useState<string>('');
  const [quantity, setQuantity] = useState<string>('1');
  const [comment, setComment] = useState<string>('');

  const [dayEntries, setDayEntries] = useState<WorkEntry[]>([]);
  const [dayTotal, setDayTotal] = useState<number>(0);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState('');
  const [successMsg, setSuccessMsg] = useState('');

  useEffect(() => {
    if (timesheetPrefill) {
      if (timesheetPrefill.profileId) setProfileId(timesheetPrefill.profileId);
      if (timesheetPrefill.orderId) setOrderId(String(timesheetPrefill.orderId));
      clearTimesheetPrefill();
    } else if (selectedProfileId !== 'all') {
      setProfileId(Number(selectedProfileId));
      setOrderId('');
    } else if (profileId === 0 && profiles.length > 0) {
      setProfileId(profiles[0].id);
    }
  }, [timesheetPrefill, clearTimesheetPrefill, profiles, profileId, selectedProfileId]);

  // Load active work types and orders strictly for the chosen profile (with offline fallback cache).
  useEffect(() => {
    if (!profileId) {
      setWorkTypes([]);
      setOrders([]);
      return;
    }
    let active = true;
    const cached = getCachedProfileCatalog(profileId);
    if (cached.workTypes.length > 0) {
      setWorkTypes(cached.workTypes);
      setWorkTypeId(cached.workTypes[0]?.id ?? 0);
      setOrders(cached.orders);
    }
    Promise.all([
      api.listWorkTypes(profileId, true),
      api.listOrders({ profile_id: String(profileId) }),
    ])
      .then(([wts, ords]) => {
        if (!active) return;
        const openOrds = ords.filter((o) => o.status !== 'completed' && o.status !== 'cancelled');
        setWorkTypes(wts);
        setWorkTypeId((prev) => (prev && wts.some((w) => w.id === prev) ? prev : (wts[0]?.id ?? 0)));
        setOrders(openOrds);
        cacheProfileCatalog(profileId, wts, openOrds);
      })
      .catch(() => {});
    return () => {
      active = false;
    };
  }, [profileId, dataVersion, getCachedProfileCatalog, cacheProfileCatalog]);

  const loadDayEntries = useCallback(async () => {
    try {
      const res = await api.listWorkEntries({
        date: workDate,
        profile_id: selectedProfileId !== 'all' ? selectedProfileId : undefined,
      });
      setDayEntries(res.entries);
      setDayTotal(res.total_amount);
    } catch {
      // ignore
    }
  }, [workDate, selectedProfileId, dataVersion]);

  useEffect(() => {
    void loadDayEntries();
  }, [loadDayEntries]);

  const currentProfile = profiles.find((p) => p.id === profileId);
  const currency = currentProfile?.settings.payment_rules.currency || activeCurrency;
  const showObjectField = currentProfile?.settings.accounting_model.track_trips_objects ?? true;
  const showOrdersField = currentProfile?.settings.accounting_model.track_orders ?? true;
  const showQtyUnits = currentProfile?.settings.accounting_model.track_quantity_units ?? true;
  const showTariffs = currentProfile?.settings.accounting_model.track_tariffs ?? true;
  const showCatalogOption = (currentProfile?.settings.enabled_sections.catalog ?? true) && showTariffs;

  const isCustom = !showTariffs || workTypeId === 0;
  const selectedWT = workTypes.find((w) => w.id === workTypeId);
  const profileBaseCurrency = currentProfile?.settings.payment_rules.currency || activeCurrency || 'BYN';
  const isMultiCurrency = Boolean(currentProfile?.settings.payment_rules.multi_currency);
  const activeEntryCurrency = isMultiCurrency ? (entryCurrencyInput || profileBaseCurrency) : profileBaseCurrency;

  useEffect(() => {
    if (selectedWT?.currency) {
      setEntryCurrencyInput(selectedWT.currency);
    } else if (orderId) {
      const ord = orders.find((o) => String(o.id) === orderId);
      setEntryCurrencyInput(ord?.currency || profileBaseCurrency);
    } else {
      setEntryCurrencyInput(profileBaseCurrency);
    }
  }, [workTypeId, orderId, profileId, selectedWT?.currency, orders, profileBaseCurrency]);
  const parsedQty = showQtyUnits ? (Number(quantity.replace(',', '.')) || 0) : 1;
  const parsedCustomPrice = Number(customPrice.replace(',', '.'));
  const effectiveUnit = isCustom ? (showQtyUnits ? (customUnit.trim() || 'шт') : 'усл.') : (selectedWT?.unit ?? 'шт');
  const effectivePrice = isCustom
    ? (Number.isFinite(parsedCustomPrice) && parsedCustomPrice >= 0 ? parsedCustomPrice : 0)
    : (selectedWT?.unit_price ?? 0);
  const previewTotal = parsedQty * effectivePrice;

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError('');
    setSuccessMsg('');
    if (!profileId) {
      setError('Выберите рабочий профиль');
      return;
    }
    if (isCustom && (!customName.trim() || !Number.isFinite(parsedCustomPrice) || parsedCustomPrice < 0)) {
      setError('Укажите название новой работы и корректную цену (>= 0)');
      return;
    }
    if (parsedQty <= 0) {
      setError('Количество должно быть больше нуля');
      return;
    }

    const workLabel = isCustom ? customName.trim() : (selectedWT?.name ?? 'Работа');
    const payload = {
      profile_id: profileId,
      work_type_id: isCustom ? 0 : workTypeId,
      ...(isCustom
        ? {
            custom_name: customName.trim(),
            unit: effectiveUnit,
            unit_price: parsedCustomPrice,
            save_to_catalog: showCatalogOption && saveToCatalog,
          }
        : {}),
      order_id: showOrdersField && orderId ? Number(orderId) : null,
      currency: isMultiCurrency ? entryCurrencyInput : undefined,
      work_date: workDate,
      object_location: showObjectField ? objectLocation : '',
      quantity: parsedQty,
      comment,
    };

    if (!isOnline) {
      enqueueOfflineWorkEntry({
        ...payload,
        label: `${workLabel} · ${parsedQty} ${effectiveUnit}`,
      });
      setComment('');
      setQuantity('1');
      setCustomName('');
      setSuccessMsg('Нет сети: запись добавлена в офлайн-очередь');
      return;
    }

    setSaving(true);
    try {
      await api.createWorkEntry(payload);
      setComment('');
      setQuantity('1');
      if (isCustom) {
        setCustomName('');
        setCustomPrice('0');
        if (saveToCatalog) {
          setSaveToCatalog(false);
          const refreshed = await api.listWorkTypes(profileId, true);
          setWorkTypes(refreshed);
        }
      }
      setSuccessMsg('Запись сохранена');
      bumpDataVersion();
      await loadDayEntries();
    } catch (err) {
      if (!navigator.onLine) {
        enqueueOfflineWorkEntry({
          ...payload,
          label: `${workLabel} · ${parsedQty} ${effectiveUnit}`,
        });
        setComment('');
        setQuantity('1');
        setSuccessMsg('Нет сети: запись добавлена в офлайн-очередь');
        return;
      }
      setError(err instanceof Error ? err.message : 'Ошибка сохранения');
    } finally {
      setSaving(false);
    }
  };

  const handleDelete = async (id: number) => {
    try {
      await api.deleteWorkEntry(id);
      bumpDataVersion();
      await loadDayEntries();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Ошибка удаления');
    }
  };

  return (
    <>
      <main className="p-lg md:p-xl flex flex-col gap-lg w-full">
        <div role="tablist" aria-label="Разделы работ" className="flex flex-wrap items-center gap-xs border-b border-light-outline-variant dark:border-dark-outline-variant pb-sm">
          <button
            type="button"
            role="tab"
            aria-selected={worksTab === 'add'}
            onClick={() => setWorksTab('add')}
            className={`h-9 px-md rounded font-label text-label-md transition-colors ${
              worksTab === 'add'
                ? 'bg-light-primary text-light-on-primary dark:bg-dark-primary dark:text-dark-on-primary'
                : 'bg-light-surface-container-low dark:bg-dark-surface-container text-light-on-surface-variant dark:text-dark-on-surface-variant hover:bg-light-surface-container-high dark:hover:bg-dark-surface-container-high'
            }`}
          >
            Добавить и за день
          </button>
          <button
            type="button"
            role="tab"
            aria-selected={worksTab === 'history'}
            onClick={() => setWorksTab('history')}
            className={`h-9 px-md rounded font-label text-label-md transition-colors ${
              worksTab === 'history'
                ? 'bg-light-primary text-light-on-primary dark:bg-dark-primary dark:text-dark-on-primary'
                : 'bg-light-surface-container-low dark:bg-dark-surface-container text-light-on-surface-variant dark:text-dark-on-surface-variant hover:bg-light-surface-container-high dark:hover:bg-dark-surface-container-high'
            }`}
          >
            История за месяц
          </button>
        </div>

        <div className={worksTab === 'history' ? 'block' : 'hidden'}>
          <WorkHistoryPage embedded />
        </div>
        <div className={worksTab === 'add' ? 'grid grid-cols-1 lg:grid-cols-12 gap-xl w-full items-start' : 'hidden'}>
        {/* Entry Form (5 columns) */}
        <form
          onSubmit={handleSubmit}
          aria-label="Добавить выполненную работу"
          className="lg:col-span-5 p-lg rounded-md border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-lowest dark:bg-dark-surface-container-low flex flex-col gap-md"
        >
          <h2 className="font-headline text-headline-md text-light-on-surface dark:text-dark-on-surface">
            Новая запись работы
          </h2>

          <div className="grid grid-cols-1 sm:grid-cols-2 gap-md">
            <div className="flex flex-col gap-xs">
              <label htmlFor="ts-date" className="font-label text-label-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
                Дата выполнения
              </label>
              <input
                id="ts-date"
                type="date"
                required
                value={workDate}
                onChange={(e) => setWorkDate(e.target.value)}
                className="h-9 px-sm rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container font-mono text-mono-sm focus:ring-0"
              />
            </div>

            <div className="flex flex-col gap-xs">
              <label htmlFor="ts-profile" className="font-label text-label-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
                Рабочий профиль
              </label>
              <select
                id="ts-profile"
                value={profileId}
                onChange={(e) => {
                  const nextId = Number(e.target.value);
                  setProfileId(nextId);
                  setOrderId('');
                  if (selectedProfileId !== 'all') {
                    setSelectedProfileId(String(nextId));
                  }
                }}
                className="h-9 px-sm rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container font-body text-body-sm focus:ring-0"
              >
                {profiles.map((p) => (
                  <option key={p.id} value={p.id}>
                    {p.name}
                  </option>
                ))}
              </select>
            </div>
          </div>

          {showTariffs && (
            <div className="flex flex-col gap-xs">
              <label htmlFor="ts-work-type" className="font-label text-label-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
                Вид работы
              </label>
              <select
                id="ts-work-type"
                value={workTypeId}
                onChange={(e) => setWorkTypeId(Number(e.target.value))}
                className="h-9 px-sm rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container font-body text-body-md focus:ring-0"
              >
                {workTypes.map((wt) => (
                  <option key={wt.id} value={wt.id}>
                    {wt.name} ({formatMoney(wt.unit_price, wt.currency || profileBaseCurrency)}/{wt.unit})
                  </option>
                ))}
                <option value={0}>+ Своя работа (без справочника)</option>
              </select>
            </div>
          )}

          {isCustom && (
            <div className="flex flex-col gap-sm p-sm rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container">
              <div className="flex flex-col gap-xs">
                <label htmlFor="ts-custom-name" className="font-label text-label-sm">
                  Название работы *
                </label>
                <input
                  id="ts-custom-name"
                  type="text"
                  required
                  placeholder="Например: Срочный выезд / настройка"
                  value={customName}
                  onChange={(e) => setCustomName(e.target.value)}
                  className="h-9 px-sm rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-lowest dark:bg-dark-surface-container-low font-body text-body-sm focus:ring-0"
                />
              </div>
              <div className={`grid ${showQtyUnits ? 'grid-cols-2' : 'grid-cols-1'} gap-sm`}>
                {showQtyUnits && (
                  <div className="flex flex-col gap-xs">
                    <label htmlFor="ts-custom-unit" className="font-label text-label-sm">
                      Ед. изм.
                    </label>
                    <input
                      id="ts-custom-unit"
                      type="text"
                      placeholder="шт"
                      value={customUnit}
                      onChange={(e) => setCustomUnit(e.target.value)}
                      className="h-9 px-sm rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-lowest dark:bg-dark-surface-container-low font-body text-body-sm focus:ring-0"
                    />
                  </div>
                )}
                <div className="flex flex-col gap-xs">
                  <label htmlFor="ts-custom-price" className="font-label text-label-sm">
                    {showQtyUnits ? `Цена за ед. (${currencySymbol(activeEntryCurrency)})` : `Сумма (${currencySymbol(activeEntryCurrency)})`}
                  </label>
                  <input
                    id="ts-custom-price"
                    type="number"
                    min="0"
                    step="any"
                    required
                    value={customPrice}
                    onChange={(e) => setCustomPrice(e.target.value)}
                    className="h-9 px-sm rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-lowest dark:bg-dark-surface-container-low font-mono text-mono-sm focus:ring-0"
                  />
                </div>
              </div>
              {isMultiCurrency && (
                <div className="flex flex-col gap-xs">
                  <label className="font-label text-label-sm">Валюта</label>
                  <CurrencySelect value={entryCurrencyInput} onChange={setEntryCurrencyInput} />
                </div>
              )}
              {showCatalogOption && (
                <label className="inline-flex items-center gap-xs cursor-pointer">
                  <input
                    type="checkbox"
                    checked={saveToCatalog}
                    onChange={(e) => setSaveToCatalog(e.target.checked)}
                    className="rounded border-light-outline text-light-primary focus:ring-0"
                  />
                  <span className="font-body text-body-sm">Сохранить этот вид работы в справочник профиля</span>
                </label>
              )}
            </div>
          )}

          {(showOrdersField || showObjectField) && (
          <div className={`grid grid-cols-1 ${showOrdersField && showObjectField ? 'sm:grid-cols-2' : ''} gap-md`}>
            {showOrdersField && (
            <div className="flex flex-col gap-xs">
              <label htmlFor="ts-order" className="font-label text-label-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
                Заказ (необязательно)
              </label>
              <select
                id="ts-order"
                value={orderId}
                onChange={(e) => setOrderId(e.target.value)}
                className="h-9 px-sm rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container font-body text-body-sm focus:ring-0"
              >
                <option value="">Без привязки к заказу</option>
                {orders.map((o) => (
                  <option key={o.id} value={String(o.id)}>
                    {o.title}
                  </option>
                ))}
              </select>
            </div>
            )}

            {showObjectField && (
              <div className="flex flex-col gap-xs">
                <label htmlFor="ts-object" className="font-label text-label-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
                  Объект / место
                </label>
                <input
                  id="ts-object"
                  type="text"
                  placeholder="Например: Склад №4"
                  value={objectLocation}
                  onChange={(e) => setObjectLocation(e.target.value)}
                  className="h-9 px-sm rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container font-body text-body-sm focus:ring-0"
                />
              </div>
            )}
          </div>
          )}

          <div className={`grid ${showQtyUnits ? 'grid-cols-3' : 'grid-cols-1'} gap-sm p-md rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container`}>
            {showQtyUnits && (
              <>
                <div className="flex flex-col gap-xs">
                  <label htmlFor="ts-qty" className="font-label text-label-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
                    Количество
                  </label>
                  <input
                    id="ts-qty"
                    type="number"
                    min="0.01"
                    step="any"
                    required
                    value={quantity}
                    onChange={(e) => setQuantity(e.target.value)}
                    className="h-9 px-sm rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-lowest dark:bg-dark-surface-container-low font-mono text-mono-md tabular-nums focus:ring-0"
                  />
                </div>

                <div className="flex flex-col gap-xs min-w-0">
                  <span className="font-label text-label-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
                    Ед. / Тариф
                  </span>
                  <div className="h-9 px-sm flex items-center rounded bg-light-surface-container-high dark:bg-dark-surface-container-high font-mono text-mono-sm min-w-0">
                    <span className="truncate">
                      {`${formatMoney(effectivePrice, activeEntryCurrency)}/${effectiveUnit}`}
                    </span>
                  </div>
                </div>
              </>
            )}

            <div className="flex flex-col gap-xs min-w-0">
              <span className="font-label text-label-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
                Итого
              </span>
              <div className="h-9 px-sm flex items-center rounded bg-light-secondary-container text-light-on-secondary-container dark:bg-dark-secondary-container dark:text-dark-on-secondary-container font-mono text-mono-md tabular-nums min-w-0">
                <span className="truncate">{formatMoney(previewTotal, activeEntryCurrency)}</span>
              </div>
            </div>
          </div>

          <div className="flex flex-col gap-xs">
            <label htmlFor="ts-comment" className="font-label text-label-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
              Комментарий
            </label>
            <textarea
              id="ts-comment"
              rows={2}
              placeholder="Детали выполненной работы..."
              value={comment}
              onChange={(e) => setComment(e.target.value)}
              className="p-sm rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container font-body text-body-sm focus:ring-0"
            />
          </div>

          {error && (
            <div role="alert" className="p-sm rounded bg-light-error-container text-light-on-error-container font-body text-body-sm">
              {error}
            </div>
          )}
          {successMsg && (
            <div role="status" className="p-sm rounded bg-light-secondary-container text-light-on-secondary-container dark:bg-dark-secondary-container dark:text-dark-on-secondary-container font-body text-body-sm">
              {successMsg}
            </div>
          )}

          <button
            type="submit"
            disabled={saving}
            className="w-full inline-flex items-center justify-center h-10 px-lg rounded bg-light-primary text-light-on-primary dark:bg-dark-primary dark:text-dark-on-primary font-label text-label-lg hover:opacity-90 disabled:opacity-50 transition-opacity duration-state-change"
          >
            {saving ? 'Сохранение...' : 'Сохранить запись'}
          </button>
        </form>

        {/* Day's Entries List (7 columns) */}
        <section
          aria-label="Записи за выбранный день"
          className="lg:col-span-7 p-lg rounded-md border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-lowest dark:bg-dark-surface-container-low flex flex-col gap-md"
        >
          <header className="flex flex-wrap items-center justify-between gap-sm pb-md border-b border-light-outline-variant dark:border-dark-outline-variant">
            <div className="flex flex-col gap-xs">
              <h2 className="font-headline text-headline-md text-light-on-surface dark:text-dark-on-surface">
                Записи за {formatDateRU(workDate)} ({dayEntries.length})
              </h2>
              <p className="font-body text-body-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
                Стоимость каждой записи фиксируется по тарифу на момент создания
              </p>
            </div>
            {(() => {
              const byCur: Record<string, number> = {};
              for (const entry of dayEntries) {
                const c = entry.currency || profiles.find((p) => p.id === entry.profile_id)?.settings.payment_rules.currency || currency;
                byCur[c] = (byCur[c] || 0) + entry.total;
              }
              const entries = Object.entries(byCur);
              if (entries.length > 1) {
                return (
                  <div className="flex flex-wrap items-center gap-sm font-mono text-mono-md tabular-nums text-light-primary dark:text-dark-primary">
                    {entries.map(([c, amt]) => (
                      <span key={c}>{formatMoney(amt, c)}</span>
                    ))}
                  </div>
                );
              }
              return (
                <span className="font-mono text-mono-lg tabular-nums text-light-primary dark:text-dark-primary">
                  {formatMoney(dayTotal, entries[0]?.[0] || currency)}
                </span>
              );
            })()}
          </header>

          {dayEntries.length === 0 ? (
            <p className="py-lg font-body text-body-md text-light-on-surface-variant dark:text-dark-on-surface-variant text-center">
              За {formatDateRU(workDate)} записей пока нет.
            </p>
          ) : (
            <div className="flex flex-col gap-sm">
              {dayEntries.map((entry) => {
                const entryProf = profiles.find((p) => p.id === entry.profile_id);
                const entryShowOrders = entryProf?.settings.accounting_model.track_orders ?? true;
                const entryShowObjects = entryProf?.settings.accounting_model.track_trips_objects ?? true;
                const entryShowQty = entryProf?.settings.accounting_model.track_quantity_units ?? true;
                const entryCurrency = entry.currency || entryProf?.settings.payment_rules.currency || currency;
                return (
                <article
                  key={entry.id}
                  className="p-md rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container flex flex-wrap items-center justify-between gap-md"
                >
                  <div className="flex flex-col gap-xs min-w-0">
                    <div className="flex flex-wrap items-center gap-sm">
                      <span className="px-xs py-xs rounded-sm bg-light-surface-container-high dark:bg-dark-surface-container-high font-label text-label-sm">
                        {entry.profile_name}
                      </span>
                      {(entryShowOrders || (entryShowObjects && entry.object_location)) && (
                        <span className="font-body text-body-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
                          {entryShowOrders ? (entry.order_title || 'Без заказа') : ''}
                          {entryShowObjects && entry.object_location ? `${entryShowOrders ? ' · ' : ''}${entry.object_location}` : ''}
                        </span>
                      )}
                    </div>
                    <p className="font-title text-title-md">{entry.work_type_name}</p>
                    {(entryShowQty || entry.comment) && (
                      <p className="font-body text-body-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
                        {entryShowQty ? `${formatQty(entry.quantity)} ${entry.unit} × ${formatMoney(entry.unit_price, entryCurrency)}/${entry.unit}` : ''}
                        {entry.comment ? `${entryShowQty ? ' · ' : ''}${entry.comment}` : ''}
                      </p>
                    )}
                  </div>

                  <div className="flex items-center gap-md">
                    <span className="font-mono text-mono-md tabular-nums">{formatMoney(entry.total, entryCurrency)}</span>
                    <button
                      type="button"
                      onClick={() => handleDelete(entry.id)}
                      aria-label="Удалить запись"
                      className="w-8 h-8 rounded-sm flex items-center justify-center text-light-on-surface-variant dark:text-dark-on-surface-variant hover:text-light-error dark:hover:text-dark-error"
                    >
                      <span className="material-symbols-outlined text-title-md">delete</span>
                    </button>
                  </div>
                </article>
                );
              })}
            </div>
          )}
        </section>
        </div>
      </main>
    </>
  );
};
