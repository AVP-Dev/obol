import React, { useEffect, useState } from 'react';
import { api, Order, WorkType } from '../api/client';
import { useApp } from '../context/AppContext';
import { currencySymbol, formatMoney, todayISO } from '../utils/format';
import { CurrencySelect } from './CurrencySelect';
import { Modal } from './Modal';

const LAST_QUICK_ENTRY_KEY = 'obol_last_quick_entry';

interface LastQuickEntry {
  profileId?: number;
  workTypeByProfile?: Record<string, number>;
}

function readLastQuickEntry(): LastQuickEntry {
  try {
    const raw = localStorage.getItem(LAST_QUICK_ENTRY_KEY);
    return raw ? (JSON.parse(raw) as LastQuickEntry) : {};
  } catch {
    return {};
  }
}

function saveLastQuickEntry(profileId: number, workTypeId: number) {
  try {
    const prev = readLastQuickEntry();
    const nextMap = { ...(prev.workTypeByProfile ?? {}) };
    if (workTypeId > 0) {
      nextMap[String(profileId)] = workTypeId;
    }
    localStorage.setItem(
      LAST_QUICK_ENTRY_KEY,
      JSON.stringify({ profileId, workTypeByProfile: nextMap }),
    );
  } catch {
    // ignore storage quota errors
  }
}

const QTY_CHIPS = ['0.5', '1', '2', '4', '8'];

export const QuickWorkDrawer: React.FC = () => {
  const {
    quickEntryOpen,
    quickEntryPrefill,
    closeQuickEntry,
    profiles,
    selectedProfileId,
    bumpDataVersion,
    refreshShell,
    isOnline,
    enqueueOfflineWorkEntry,
    getCachedProfileCatalog,
    cacheProfileCatalog,
  } = useApp();

  const [profileId, setProfileId] = useState<number>(0);
  const [workDate, setWorkDate] = useState<string>(todayISO);
  const [workTypes, setWorkTypes] = useState<WorkType[]>([]);
  const [orders, setOrders] = useState<Order[]>([]);
  const [workTypeId, setWorkTypeId] = useState<number>(0);
  const [customName, setCustomName] = useState<string>('');
  const [customUnit, setCustomUnit] = useState<string>('шт');
  const [customPrice, setCustomPrice] = useState<string>('');
  const [entryCurrencyInput, setEntryCurrencyInput] = useState<string>('BYN');
  const [saveToCatalog, setSaveToCatalog] = useState<boolean>(false);
  const [orderId, setOrderId] = useState<string>('');
  const [objectLocation, setObjectLocation] = useState<string>('');
  const [quantity, setQuantity] = useState<string>('1');
  const [comment, setComment] = useState<string>('');
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState('');

  useEffect(() => {
    if (!quickEntryOpen) return;
    setError('');
    setWorkDate(quickEntryPrefill?.workDate || todayISO());
    setQuantity('1');
    setComment('');
    setObjectLocation('');
    setCustomName('');
    setCustomUnit('шт');
    setCustomPrice('');
    setSaveToCatalog(false);
    if (quickEntryPrefill?.profileId) {
      setProfileId(quickEntryPrefill.profileId);
    } else if (selectedProfileId !== 'all') {
      setProfileId(Number(selectedProfileId));
    } else {
      const last = readLastQuickEntry();
      const matched = last.profileId && profiles.some((p) => p.id === last.profileId) ? last.profileId : undefined;
      setProfileId(matched ?? profiles[0]?.id ?? 0);
    }
    setOrderId(quickEntryPrefill?.orderId ? String(quickEntryPrefill.orderId) : '');
  }, [quickEntryOpen, quickEntryPrefill, selectedProfileId, profiles]);

  useEffect(() => {
    if (!quickEntryOpen || !profileId) return;
    let active = true;
    const lastWtId = readLastQuickEntry().workTypeByProfile?.[String(profileId)];
    const pickDefaultWT = (list: WorkType[]) =>
      (lastWtId && list.some((w) => w.id === lastWtId) ? lastWtId : list[0]?.id ?? 0);
    const cached = getCachedProfileCatalog(profileId);
    if (cached.workTypes.length > 0) {
      setWorkTypes(cached.workTypes);
      setWorkTypeId(pickDefaultWT(cached.workTypes));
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
        setWorkTypeId((prev) => (wts.some((w) => w.id === prev) ? prev : pickDefaultWT(wts)));
        setOrders(openOrds);
        cacheProfileCatalog(profileId, wts, openOrds);
      })
      .catch(() => {});
    return () => {
      active = false;
    };
  }, [quickEntryOpen, profileId, getCachedProfileCatalog, cacheProfileCatalog]);

  const currentProfile = profiles.find((p) => p.id === profileId);
  const profileBaseCurrency = currentProfile?.settings.payment_rules.currency || 'BYN';
  const isMultiCurrency = Boolean(currentProfile?.settings.payment_rules.multi_currency);
  const selectedWT = workTypes.find((w) => w.id === workTypeId);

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

  if (!quickEntryOpen) return null;

  const currency = isMultiCurrency ? (entryCurrencyInput || profileBaseCurrency) : (selectedWT?.currency || profileBaseCurrency);
  const showObject = currentProfile?.settings.accounting_model.track_trips_objects ?? true;
  const showOrders = currentProfile?.settings.accounting_model.track_orders ?? true;
  const showQtyUnits = currentProfile?.settings.accounting_model.track_quantity_units ?? true;
  const showTariffs = currentProfile?.settings.accounting_model.track_tariffs ?? true;
  const showCatalogOption = (currentProfile?.settings.enabled_sections.catalog ?? true) && showTariffs;
  const isCustom = !showTariffs || workTypeId === 0;
  const parsedQty = showQtyUnits ? (Number(quantity.replace(',', '.')) || 0) : 1;
  const parsedCustomPrice = customPrice.trim() === '' ? NaN : Number(customPrice.replace(',', '.'));
  const effectiveUnit = isCustom ? (showQtyUnits ? (customUnit.trim() || 'шт') : 'усл.') : (selectedWT?.unit ?? 'шт');
  const effectivePrice = isCustom
    ? (Number.isFinite(parsedCustomPrice) && parsedCustomPrice >= 0 ? parsedCustomPrice : 0)
    : (selectedWT?.unit_price ?? 0);
  const previewTotal = parsedQty * effectivePrice;

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError('');
    if (!profileId || parsedQty <= 0) {
      setError('Выберите профиль и укажите количество > 0');
      return;
    }
    if (isCustom && (!customName.trim() || !Number.isFinite(parsedCustomPrice) || parsedCustomPrice < 0)) {
      setError('Укажите название новой работы и корректную цену (>= 0)');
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
      currency: isMultiCurrency ? currency : undefined,
      order_id: showOrders && orderId ? Number(orderId) : null,
      work_date: workDate,
      object_location: showObject ? objectLocation : '',
      quantity: parsedQty,
      comment,
    };

    if (!isOnline) {
      saveLastQuickEntry(profileId, isCustom ? 0 : workTypeId);
      enqueueOfflineWorkEntry({
        ...payload,
        label: `${workLabel} · ${parsedQty} ${effectiveUnit}`,
      });
      closeQuickEntry();
      return;
    }

    setSaving(true);
    try {
      const created = await api.createWorkEntry(payload);
      saveLastQuickEntry(profileId, created.work_type_id ?? (isCustom ? 0 : workTypeId));
      bumpDataVersion();
      await refreshShell();
      closeQuickEntry();
    } catch (err) {
      if (!navigator.onLine) {
        saveLastQuickEntry(profileId, isCustom ? 0 : workTypeId);
        enqueueOfflineWorkEntry({
          ...payload,
          label: `${workLabel} · ${parsedQty} ${effectiveUnit}`,
        });
        closeQuickEntry();
        return;
      }
      setError(err instanceof Error ? err.message : 'Ошибка сохранения');
    } finally {
      setSaving(false);
    }
  };

  return (
    <Modal
      open={quickEntryOpen}
      onClose={closeQuickEntry}
      title={`Записать работу${!isOnline ? ' · Офлайн-очередь' : ''}`}
      maxWidthClass="max-w-lg"
    >
      <form onSubmit={handleSubmit} className="flex flex-col gap-md">
          <div className="grid grid-cols-2 gap-sm items-end">
            <div className="flex flex-col gap-xs min-w-0">
              <label className="font-label text-label-sm">Дата</label>
              <input
                type="date"
                required
                value={workDate}
                onChange={(e) => setWorkDate(e.target.value)}
                className="w-full h-9 px-sm rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container font-mono text-mono-sm focus:ring-0"
              />
            </div>

            <div className="flex flex-col gap-xs min-w-0">
              <label className="font-label text-label-sm">Рабочий профиль</label>
              <select
                value={profileId}
                disabled={Boolean(quickEntryPrefill?.profileId)}
                onChange={(e) => {
                  setProfileId(Number(e.target.value));
                  setOrderId('');
                }}
                className="w-full h-9 px-sm rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container font-body text-body-sm focus:ring-0 disabled:opacity-70 truncate"
              >
                {profiles.map((p) => (
                  <option key={p.id} value={p.id}>
                    {p.name} ({currencySymbol(p.settings.payment_rules.currency)})
                  </option>
                ))}
              </select>
            </div>
          </div>

          {showTariffs && (
            <div className="flex flex-col gap-xs">
              <label className="font-label text-label-sm">Вид работы</label>
              <select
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
                <label className="font-label text-label-sm">Название работы *</label>
                <input
                  type="text"
                  required
                  placeholder="Например: Срочная замена блока"
                  value={customName}
                  onChange={(e) => setCustomName(e.target.value)}
                  className="h-9 px-sm rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-lowest dark:bg-dark-surface-container-low font-body text-body-sm focus:ring-0"
                />
              </div>
              <div className={`grid ${showQtyUnits ? 'grid-cols-2' : 'grid-cols-1'} gap-sm`}>
                {showQtyUnits && (
                  <div className="flex flex-col gap-xs">
                    <label className="font-label text-label-sm">Ед. изм.</label>
                    <input
                      type="text"
                      placeholder="шт"
                      value={customUnit}
                      onChange={(e) => setCustomUnit(e.target.value)}
                      className="h-9 px-sm rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-lowest dark:bg-dark-surface-container-low font-body text-body-sm focus:ring-0"
                    />
                  </div>
                )}
                <div className="flex flex-col gap-xs">
                  <label className="font-label text-label-sm">
                    {showQtyUnits ? `Цена за ед. (${currencySymbol(currency)})` : `Сумма (${currencySymbol(currency)})`}
                  </label>
                  <input
                    type="number"
                    min="0"
                    step="any"
                    required
                    placeholder="0"
                    value={customPrice}
                    onChange={(e) => setCustomPrice(e.target.value)}
                    className="h-9 px-sm rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-lowest dark:bg-dark-surface-container-low font-mono text-mono-sm focus:ring-0"
                  />
                </div>
              </div>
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

          {isMultiCurrency && (
            <div className="flex flex-col gap-xs">
              <label className="font-label text-label-sm">Валюта записи</label>
              <CurrencySelect value={entryCurrencyInput} onChange={setEntryCurrencyInput} />
            </div>
          )}

          <div className="flex flex-col gap-sm p-md rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container">
            <div className={`grid ${showQtyUnits ? 'grid-cols-2' : 'grid-cols-1'} gap-sm`}>
              {showQtyUnits && (
                <div className="flex flex-col gap-xs">
                  <label className="font-label text-label-sm">
                    Количество ({effectiveUnit})
                  </label>
                  <input
                    type="number"
                    min="0.01"
                    step="any"
                    required
                    value={quantity}
                    onChange={(e) => setQuantity(e.target.value)}
                    className="h-9 px-sm rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-lowest dark:bg-dark-surface-container-low font-mono text-mono-md focus:ring-0"
                  />
                </div>
              )}

              <div className="flex flex-col gap-xs">
                <span className="font-label text-label-sm">Итого</span>
                <div className="h-9 px-sm flex items-center rounded bg-light-secondary-container text-light-on-secondary-container dark:bg-dark-secondary-container dark:text-dark-on-secondary-container font-mono text-mono-md tabular-nums">
                  {formatMoney(previewTotal, currency)}
                </div>
              </div>
            </div>
            {showQtyUnits && (
              <div className="flex flex-wrap items-center gap-xs">
                {QTY_CHIPS.map((chip) => {
                  const active = quantity.replace(',', '.') === chip;
                  return (
                    <button
                      key={chip}
                      type="button"
                      onClick={() => setQuantity(chip)}
                      className={`h-7 px-sm rounded-sm border font-mono text-mono-sm transition-colors ${
                        active
                          ? 'border-light-primary bg-light-primary text-light-on-primary dark:border-dark-primary dark:bg-dark-primary dark:text-dark-on-primary'
                          : 'border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-lowest dark:bg-dark-surface-container-low hover:bg-light-surface-container-high dark:hover:bg-dark-surface-container-high'
                      }`}
                    >
                      {chip}
                    </button>
                  );
                })}
              </div>
            )}
          </div>

          <details
            open={Boolean(quickEntryPrefill?.orderId || orderId || objectLocation || comment)}
            className="rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low/50 dark:bg-dark-surface-container/50 p-sm"
          >
            <summary className="cursor-pointer font-label text-label-sm text-light-on-surface-variant dark:text-dark-on-surface-variant select-none">
              Детали ({[showOrders && 'заказ', showObject && 'объект', 'комментарий'].filter(Boolean).join(', ')})
            </summary>
            <div className="mt-sm flex flex-col gap-sm">
              {showOrders && (
                <div className="flex flex-col gap-xs">
                  <label className="font-label text-label-sm">Заказ (необязательно)</label>
                  <select
                    value={orderId}
                    onChange={(e) => setOrderId(e.target.value)}
                    className="h-9 px-sm rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-lowest dark:bg-dark-surface-container-low font-body text-body-sm focus:ring-0"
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

              {showObject && (
                <div className="flex flex-col gap-xs">
                  <label className="font-label text-label-sm">Объект / место</label>
                  <input
                    type="text"
                    placeholder="Например: Объект А"
                    value={objectLocation}
                    onChange={(e) => setObjectLocation(e.target.value)}
                    className="h-9 px-sm rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-lowest dark:bg-dark-surface-container-low font-body text-body-sm focus:ring-0"
                  />
                </div>
              )}

              <div className="flex flex-col gap-xs">
                <label className="font-label text-label-sm">Комментарий</label>
                <textarea
                  rows={2}
                  value={comment}
                  onChange={(e) => setComment(e.target.value)}
                  className="p-sm rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-lowest dark:bg-dark-surface-container-low font-body text-body-sm focus:ring-0"
                />
              </div>
            </div>
          </details>

          {error && (
            <div role="alert" className="p-sm rounded bg-light-error-container text-light-on-error-container font-body text-body-sm">
              {error}
            </div>
          )}

          <button
            type="submit"
            disabled={saving}
            className="h-10 px-lg rounded bg-light-primary text-light-on-primary dark:bg-dark-primary dark:text-dark-on-primary font-label text-label-lg disabled:opacity-50"
          >
            {saving ? 'Сохранение...' : isOnline ? 'Сохранить запись' : 'Сохранить в очередь (офлайн)'}
          </button>
        </form>
    </Modal>
  );
};
