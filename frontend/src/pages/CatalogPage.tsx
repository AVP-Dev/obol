import React, { useCallback, useEffect, useState } from 'react';
import { api, WorkType } from '../api/client';
import { CurrencySelect } from '../components/CurrencySelect';
import { Modal } from '../components/Modal';
import { useApp } from '../context/AppContext';
import { useDelayedLoading } from '../hooks/useDelayedLoading';
import { currencySymbol, formatMoney } from '../utils/format';

export const CatalogPage: React.FC = () => {
  const { profiles, selectedProfileId, activeCurrency, dataVersion, bumpDataVersion } = useApp();

  const isAllProfiles = selectedProfileId === 'all';
  const currentProfile = !isAllProfiles ? profiles.find((p) => String(p.id) === selectedProfileId) : undefined;
  const currency = currentProfile?.settings.payment_rules.currency || activeCurrency;
  const [items, setItems] = useState<WorkType[]>([]);
  const [loading, setLoading] = useState(true);
  const showLoading = useDelayedLoading(loading && items.length === 0);
  const [error, setError] = useState('');

  // Modal state
  const [modalOpen, setModalOpen] = useState(false);
  const [editing, setEditing] = useState<WorkType | null>(null);
  const [modalProfileId, setModalProfileId] = useState<number>(profiles[0]?.id ?? 0);
  const [name, setName] = useState('');
  const [unit, setUnit] = useState('шт');
  const [unitPrice, setUnitPrice] = useState('');
  const [itemCurrency, setItemCurrency] = useState('BYN');
  const [description, setDescription] = useState('');
  const [isActive, setIsActive] = useState(true);
  const [saving, setSaving] = useState(false);

  const loadItems = useCallback(async () => {
    setLoading(true);
    setError('');
    try {
      const list = await api.listWorkTypes(selectedProfileId, false);
      setItems(list);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Ошибка загрузки справочника');
    } finally {
      setLoading(false);
    }
  }, [selectedProfileId, dataVersion]);

  useEffect(() => {
    void loadItems();
  }, [loadItems]);

  const openCreate = () => {
    const pid = selectedProfileId !== 'all' ? Number(selectedProfileId) : (profiles[0]?.id ?? 0);
    const profCur = profiles.find((p) => p.id === pid)?.settings.payment_rules.currency || activeCurrency || 'BYN';
    setEditing(null);
    setModalProfileId(pid);
    setName('');
    setUnit('шт');
    setUnitPrice('');
    setItemCurrency(profCur);
    setDescription('');
    setIsActive(true);
    setModalOpen(true);
  };

  const openEdit = (wt: WorkType) => {
    const profCur = profiles.find((p) => p.id === wt.profile_id)?.settings.payment_rules.currency || activeCurrency || 'BYN';
    setEditing(wt);
    setModalProfileId(wt.profile_id);
    setName(wt.name);
    setUnit(wt.unit);
    setUnitPrice(String(wt.unit_price));
    setItemCurrency(wt.currency || profCur);
    setDescription(wt.description);
    setIsActive(wt.is_active);
    setModalOpen(true);
  };

  const handleSave = async (e: React.FormEvent) => {
    e.preventDefault();
    const price = Number(unitPrice.replace(',', '.'));
    if (Number.isNaN(price) || price < 0) {
      setError('Укажите корректную стоимость');
      return;
    }
    setSaving(true);
    try {
      if (editing) {
        await api.updateWorkType(editing.id, {
          name,
          unit,
          unit_price: price,
          currency: itemCurrency,
          description,
          is_active: isActive,
        });
      } else {
        await api.createWorkType({
          profile_id: modalProfileId,
          name,
          unit,
          unit_price: price,
          currency: itemCurrency,
          description,
          is_active: isActive,
        });
      }
      setModalOpen(false);
      bumpDataVersion();
      await loadItems();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Ошибка сохранения');
    } finally {
      setSaving(false);
    }
  };

  const handleToggle = async (wt: WorkType) => {
    try {
      await api.toggleWorkType(wt.id, !wt.is_active);
      bumpDataVersion();
      await loadItems();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Ошибка смены статуса');
    }
  };

  return (
    <>
      <main className="p-lg md:p-xl flex flex-col gap-lg w-full">
        <div className="flex flex-wrap items-center justify-between gap-md">
          <p className="font-body text-body-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
            Изменение тарифа сохраняет историю прошлых начислений неизменной
          </p>
          <button
            type="button"
            onClick={openCreate}
            disabled={profiles.length === 0}
            className="inline-flex items-center justify-center gap-sm h-9 px-lg rounded bg-light-primary text-light-on-primary dark:bg-dark-primary dark:text-dark-on-primary font-label text-label-lg shrink-0 whitespace-nowrap disabled:opacity-50"
          >
            <span className="material-symbols-outlined text-title-md" aria-hidden="true">add</span>
            <span>Добавить позицию</span>
          </button>
        </div>

        {error && (
          <div role="alert" className="p-md rounded bg-light-error-container text-light-on-error-container font-body text-body-md">
            {error}
          </div>
        )}

        <section className="rounded-md border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-lowest dark:bg-dark-surface-container-low overflow-x-auto">
          {loading && items.length === 0 ? (
            <div className="p-lg font-body text-body-md text-light-on-surface-variant dark:text-dark-on-surface-variant">
              {showLoading ? 'Загрузка позиций...' : 'Обновление...'}
            </div>
          ) : items.length === 0 ? (
            <div className="p-xl text-center font-body text-body-md text-light-on-surface-variant dark:text-dark-on-surface-variant">
              В этом профиле пока нет видов работ. Добавьте первую позицию.
            </div>
          ) : (
            <table className="w-full text-left border-collapse">
              <thead>
                <tr className="border-b border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container font-label text-label-sm uppercase text-light-on-surface-variant dark:text-dark-on-surface-variant">
                  {isAllProfiles && <th className="p-md">Профиль</th>}
                  <th className="p-md">Название работы</th>
                  <th className="p-md">Ед. изм.</th>
                  <th className="p-md">Стоимость</th>
                  <th className="p-md">Статус</th>
                  <th className="p-md text-right">Действия</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-light-outline-variant dark:divide-dark-outline-variant font-body text-body-md">
                {items.map((wt) => {
                  const rowCurrency = wt.currency || profiles.find((p) => p.id === wt.profile_id)?.settings.payment_rules.currency || currency;
                  return (
                  <tr key={wt.id} className={!wt.is_active ? 'opacity-70' : ''}>
                    {isAllProfiles && (
                      <td className="p-md font-label text-label-sm text-light-on-surface-variant dark:text-dark-on-surface-variant whitespace-nowrap">
                        {wt.profile_name || profiles.find((p) => p.id === wt.profile_id)?.name || ''}
                      </td>
                    )}
                    <td className="p-md">
                      <div className="font-title text-title-md">{wt.name}</div>
                      {wt.description && (
                        <div className="font-body text-body-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
                          {wt.description}
                        </div>
                      )}
                    </td>
                    <td className="p-md font-mono text-mono-sm">{wt.unit}</td>
                    <td className="p-md font-mono text-mono-md tabular-nums whitespace-nowrap">
                      {formatMoney(wt.unit_price, rowCurrency)}
                    </td>
                    <td className="p-md">
                      <span
                        className={`px-sm py-xs rounded-sm font-label text-label-sm ${
                          wt.is_active
                            ? 'bg-light-secondary-container text-light-on-secondary-container dark:bg-dark-secondary-container dark:text-dark-on-secondary-container'
                            : 'bg-light-surface-container-high dark:bg-dark-surface-container-high text-light-on-surface-variant dark:text-dark-on-surface-variant'
                        }`}
                      >
                        {wt.is_active ? 'Активна' : 'Неактивна'}
                      </span>
                    </td>
                    <td className="p-md text-right whitespace-nowrap space-x-3">
                      <button
                        type="button"
                        onClick={() => openEdit(wt)}
                        className="font-label text-label-sm text-light-primary dark:text-dark-primary hover:underline"
                      >
                        Изменить тариф
                      </button>
                      <button
                        type="button"
                        onClick={() => handleToggle(wt)}
                        className="font-label text-label-sm text-light-on-surface-variant dark:text-dark-on-surface-variant hover:underline"
                      >
                        {wt.is_active ? 'Архивировать' : 'Активировать'}
                      </button>
                    </td>
                  </tr>
                  );
                })}
              </tbody>
            </table>
          )}
        </section>
      </main>

      <Modal
        open={modalOpen}
        onClose={() => setModalOpen(false)}
        title={editing ? 'Редактировать вид работы' : 'Новый вид работы'}
      >
        <form onSubmit={handleSave} className="flex flex-col gap-md">
          {!editing && (
            <div className="flex flex-col gap-xs">
              <label className="font-label text-label-sm">Рабочий профиль</label>
              <select
                value={modalProfileId}
                onChange={(e) => setModalProfileId(Number(e.target.value))}
                className="h-9 px-sm rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container font-body text-body-md focus:ring-0"
              >
                {profiles.map((p) => (
                  <option key={p.id} value={p.id}>
                    {p.name} ({currencySymbol(p.settings.payment_rules.currency)})
                  </option>
                ))}
              </select>
            </div>
          )}

          <div className="flex flex-col gap-xs">
            <label className="font-label text-label-sm">Название работы или услуги *</label>
            <input
              type="text"
              required
              placeholder="Например: Замена опоры"
              value={name}
              onChange={(e) => setName(e.target.value)}
              className="h-9 px-sm rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container font-body text-body-md focus:ring-0"
            />
          </div>

          <div className="grid grid-cols-2 gap-md">
            <div className="flex flex-col gap-xs">
              <label className="font-label text-label-sm">Единица измерения *</label>
              <input
                type="text"
                required
                placeholder="шт / ч / м / день"
                value={unit}
                onChange={(e) => setUnit(e.target.value)}
                className="h-9 px-sm rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container font-mono text-mono-sm focus:ring-0"
              />
            </div>

            <div className="flex flex-col gap-xs">
              <label className="font-label text-label-sm">
                Стоимость единицы ({currencySymbol(itemCurrency)}) *
              </label>
              <input
                type="number"
                step="0.01"
                min="0"
                required
                value={unitPrice}
                onChange={(e) => setUnitPrice(e.target.value)}
                className="h-9 px-sm rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container font-mono text-mono-sm focus:ring-0"
              />
            </div>
          </div>

          {profiles.find((p) => p.id === modalProfileId)?.settings.payment_rules.multi_currency && (
            <div className="flex flex-col gap-xs">
              <label className="font-label text-label-sm">Валюта тарифа</label>
              <CurrencySelect value={itemCurrency} onChange={setItemCurrency} />
            </div>
          )}

          <div className="flex flex-col gap-xs">
            <label className="font-label text-label-sm">Описание (необязательно)</label>
            <textarea
              rows={2}
              value={description}
              onChange={(e) => setDescription(e.target.value)}
              className="p-sm rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container font-body text-body-sm focus:ring-0"
            />
          </div>

          <label className="flex items-center gap-sm cursor-pointer">
            <input
              type="checkbox"
              checked={isActive}
              onChange={(e) => setIsActive(e.target.checked)}
              className="rounded border-light-outline text-light-primary focus:ring-0"
            />
            <span className="font-body text-body-sm">Позиция активна (доступна для выбора в учёте работ)</span>
          </label>

          <div className="flex justify-end gap-sm">
            <button
              type="button"
              onClick={() => setModalOpen(false)}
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
      </Modal>
    </>
  );
};
