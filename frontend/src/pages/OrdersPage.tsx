import React, { useCallback, useEffect, useState } from 'react';
import { api, Client, CustomOrderField, Order, OrderDetail } from '../api/client';
import { CurrencySelect } from '../components/CurrencySelect';
import { Modal } from '../components/Modal';
import { useApp } from '../context/AppContext';
import { useDelayedLoading } from '../hooks/useDelayedLoading';
import { currencySymbol, formatDateRU, formatMoney, ORDER_STATUS_LABELS } from '../utils/format';

export const OrdersPage: React.FC = () => {
  const { profiles, selectedProfileId, openQuickEntry, refreshShell, activeCurrency, dataVersion, bumpDataVersion } = useApp();
  const currency = activeCurrency;

  const [statusFilter, setStatusFilter] = useState<string>('all');
  const [clientFilter, setClientFilter] = useState<string>('all');
  const [sortBy, setSortBy] = useState<string>('deadline');
  const [search, setSearch] = useState<string>('');
  const [debouncedSearch, setDebouncedSearch] = useState<string>('');
  const [overdueOnly, setOverdueOnly] = useState<boolean>(false);
  const [clients, setClients] = useState<Client[]>([]);
  const [ordersList, setOrdersList] = useState<Order[]>([]);
  const [loading, setLoading] = useState(true);
  const showLoading = useDelayedLoading(loading && ordersList.length === 0);
  const [error, setError] = useState('');

  useEffect(() => {
    const t = window.setTimeout(() => setDebouncedSearch(search), 250);
    return () => window.clearTimeout(t);
  }, [search]);

  // Create/Edit Modal
  const [modalOpen, setModalOpen] = useState(false);
  const [editingDetail, setEditingDetail] = useState<OrderDetail | null>(null);
  const [formProfileId, setFormProfileId] = useState<number>(0);
  const [formTitle, setFormTitle] = useState('');
  const [formClient, setFormClient] = useState('');
  const [formContact, setFormContact] = useState('');
  const [formDesc, setFormDesc] = useState('');
  const [formDeadline, setFormDeadline] = useState('');
  const [formPrice, setFormPrice] = useState('');
  const [formCurrency, setFormCurrency] = useState('BYN');
  const [formStatus, setFormStatus] = useState<string>('new');
  const [formComments, setFormComments] = useState('');
  const [addingCustomField, setAddingCustomField] = useState(false);
  const [newFieldLabel, setNewFieldLabel] = useState('');
  const [newFieldType, setNewFieldType] = useState<'text' | 'number' | 'date'>('text');
  const [formStatusNote, setFormStatusNote] = useState('');
  const [formCustom, setFormCustom] = useState<Record<string, string>>({});
  const [formError, setFormError] = useState('');
  const [saving, setSaving] = useState(false);

  useEffect(() => {
    setClientFilter('all');
    if (selectedProfileId !== 'all') {
      api
        .listClients(Number(selectedProfileId))
        .then(setClients)
        .catch(() => setClients([]));
    } else {
      setClients([]);
    }
  }, [selectedProfileId]);

  const loadOrders = useCallback(async () => {
    setLoading(true);
    setError('');
    try {
      const list = await api.listOrders({
        profile_id: selectedProfileId,
        status: statusFilter,
        client: clientFilter,
        sort: sortBy,
        search: debouncedSearch,
        overdue: overdueOnly,
      });
      setOrdersList(list);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Ошибка загрузки заказов');
    } finally {
      setLoading(false);
    }
  }, [selectedProfileId, statusFilter, clientFilter, sortBy, debouncedSearch, overdueOnly, dataVersion]);

  useEffect(() => {
    void loadOrders();
  }, [loadOrders]);

  const openCreate = () => {
    const defProf =
      selectedProfileId !== 'all' ? Number(selectedProfileId) : profiles[0]?.id ?? 0;
    const defCur = profiles.find((p) => p.id === defProf)?.settings.payment_rules.currency || activeCurrency || 'BYN';
    setEditingDetail(null);
    setFormProfileId(defProf);
    setFormTitle('');
    setFormClient('');
    setFormContact('');
    setFormDesc('');
    setFormDeadline('');
    setFormPrice('');
    setFormCurrency(defCur);
    setFormStatus('new');
    setFormComments('');
    setFormStatusNote('');
    setFormCustom({});
    setFormError('');
    setModalOpen(true);
  };

  const openEdit = async (orderId: number) => {
    setFormError('');
    try {
      const detail = await api.getOrder(orderId);
      setEditingDetail(detail);
      setFormProfileId(detail.order.profile_id);
      setFormTitle(detail.order.title);
      setFormClient(detail.order.client_name);
      setFormContact(detail.order.contact_info);
      setFormDesc(detail.order.description);
      setFormDeadline(detail.order.deadline ?? '');
      setFormPrice(detail.order.price !== undefined ? String(detail.order.price) : '');
      setFormCurrency(
        detail.order.currency ||
          profiles.find((p) => p.id === detail.order.profile_id)?.settings.payment_rules.currency ||
          activeCurrency ||
          'BYN'
      );
      setFormStatus(detail.order.status);
      setFormComments(detail.order.comments);
      setFormStatusNote('');
      setFormCustom(detail.order.custom_fields ?? {});
      setModalOpen(true);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Не удалось открыть заказ');
    }
  };

  const handleSave = async (e: React.FormEvent) => {
    e.preventDefault();
    setFormError('');
    setSaving(true);
    try {
      const parsedPrice = formPrice.trim() !== '' ? Number(formPrice.replace(',', '.')) : null;
      if (parsedPrice !== null && (Number.isNaN(parsedPrice) || parsedPrice < 0)) {
        setFormError('Укажите корректную стоимость');
        setSaving(false);
        return;
      }

      if (editingDetail) {
        await api.updateOrder(editingDetail.order.id, {
          title: formTitle,
          client_name: formClient,
          contact_info: formContact,
          description: formDesc,
          deadline: formDeadline || null,
          clear_deadline: formDeadline.trim() === '',
          price: parsedPrice,
          clear_price: parsedPrice === null,
          currency: formCurrency,
          status: formStatus,
          comments: formComments,
          status_note: formStatusNote,
          custom_fields: formCustom,
        });
      } else {
        await api.createOrder({
          profile_id: formProfileId,
          title: formTitle,
          client_name: formClient,
          contact_info: formContact,
          description: formDesc,
          deadline: formDeadline || null,
          price: parsedPrice,
          currency: formCurrency,
          status: formStatus,
          comments: formComments,
          custom_fields: formCustom,
        });
      }
      setModalOpen(false);
      bumpDataVersion();
      await Promise.all([loadOrders(), refreshShell()]);
    } catch (err) {
      setFormError(err instanceof Error ? err.message : 'Ошибка сохранения');
    } finally {
      setSaving(false);
    }
  };

  const handleDelete = async (id: number) => {
    if (!window.confirm('Удалить этот заказ? Связанные записи о работах останутся в истории без привязки к заказу.')) return;
    try {
      await api.deleteOrder(id);
      setModalOpen(false);
      bumpDataVersion();
      await Promise.all([loadOrders(), refreshShell()]);
    } catch (err) {
      setFormError(err instanceof Error ? err.message : 'Ошибка удаления');
    }
  };

  const handleQuickStatus = async (orderId: number, status: string) => {
    try {
      await api.updateOrderStatus(orderId, status);
      bumpDataVersion();
      await Promise.all([loadOrders(), refreshShell()]);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Ошибка смены статуса');
    }
  };

  const handleTogglePaid = async (ord: Order) => {
    try {
      await api.setOrderPaid(ord.id, !ord.is_paid);
      bumpDataVersion();
      await loadOrders();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Ошибка обновления оплаты');
    }
  };

  const activeFilterProfile = profiles.find((p) => String(p.id) === selectedProfileId);
  const filterShowClients = activeFilterProfile ? activeFilterProfile.settings.accounting_model.track_clients : true;
  const filterShowDeadlines = activeFilterProfile ? activeFilterProfile.settings.accounting_model.track_deadlines : true;
  const filterShowTimesheet = activeFilterProfile ? activeFilterProfile.settings.enabled_sections.timesheet : true;
  const overdueTotal = ordersList.filter((o) => o.is_overdue).length;
  const activeTotal = ordersList.filter((o) => o.status === 'new' || o.status === 'in_progress').length;
  const selectedProfileObj = profiles.find((p) => p.id === formProfileId);
  const customFieldDefs = selectedProfileObj?.settings.custom_order_fields ?? [];

  const handleAddCustomField = async () => {
    const label = newFieldLabel.trim();
    if (!label || !selectedProfileObj) return;
    const cf: CustomOrderField = {
      key: `field_${Date.now()}`,
      label,
      type: newFieldType,
      required: false,
    };
    try {
      await api.updateProfile(selectedProfileObj.id, {
        name: selectedProfileObj.name,
        description: selectedProfileObj.description,
        activity_type: selectedProfileObj.activity_type,
        sort_order: selectedProfileObj.sort_order,
        is_archived: selectedProfileObj.is_archived,
        settings: {
          ...selectedProfileObj.settings,
          custom_order_fields: [...customFieldDefs, cf],
        },
      });
      await refreshShell();
      setNewFieldLabel('');
      setAddingCustomField(false);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Ошибка добавления поля');
    }
  };

  const handleRemoveCustomField = async (key: string) => {
    if (!selectedProfileObj) return;
    if (!window.confirm('Удалить это поле из настроек профиля?')) return;
    try {
      await api.updateProfile(selectedProfileObj.id, {
        name: selectedProfileObj.name,
        description: selectedProfileObj.description,
        activity_type: selectedProfileObj.activity_type,
        sort_order: selectedProfileObj.sort_order,
        is_archived: selectedProfileObj.is_archived,
        settings: {
          ...selectedProfileObj.settings,
          custom_order_fields: customFieldDefs.filter((f) => f.key !== key),
        },
      });
      await refreshShell();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Ошибка удаления поля');
    }
  };
  const showClients = selectedProfileObj?.settings.accounting_model.track_clients ?? true;
  const showDeadlines = selectedProfileObj?.settings.accounting_model.track_deadlines ?? true;
  const showOrderPrice = selectedProfileObj?.settings.accounting_model.track_order_price ?? true;
  const clientNames =
    clients.length > 0
      ? clients.map((c) => c.name)
      : Array.from(new Set(ordersList.map((o) => o.client_name).filter(Boolean)));

  return (
    <>
      <main className="p-lg md:p-xl flex flex-col gap-lg w-full">
        {/* Filters Bar + New Order */}
        <section
          aria-label="Фильтры заказов"
          className="flex flex-wrap items-center justify-between gap-md p-md rounded-md border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-lowest dark:bg-dark-surface-container-low"
        >
          <div className="flex flex-wrap items-center gap-md">

            <select
              aria-label="Статус заказа"
              value={statusFilter}
              onChange={(e) => setStatusFilter(e.target.value)}
              className="h-9 pl-md pr-xl rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container font-label text-label-sm focus:ring-0"
            >
              <option value="all">Все статусы</option>
              {Object.entries(ORDER_STATUS_LABELS).map(([k, label]) => (
                <option key={k} value={k}>
                  {label}
                </option>
              ))}
            </select>

            {filterShowClients && (
              <select
                aria-label="Клиент"
                value={clientFilter}
                onChange={(e) => setClientFilter(e.target.value)}
                className="h-9 pl-md pr-xl rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container font-label text-label-sm focus:ring-0"
              >
                <option value="all">Все клиенты</option>
                {clientNames.map((cn) => (
                  <option key={cn} value={cn}>
                    {cn}
                  </option>
                ))}
              </select>
            )}

            <select
              aria-label="Сортировка"
              value={sortBy}
              onChange={(e) => setSortBy(e.target.value)}
              className="h-9 pl-md pr-xl rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container font-label text-label-sm focus:ring-0"
            >
              {filterShowDeadlines && <option value="deadline">По дедлайну</option>}
              <option value="newest">Сначала новые</option>
              {filterShowTimesheet && <option value="entries_total">По сумме работ</option>}
            </select>

            <input
              type="search"
              value={search}
              onChange={(e) => setSearch(e.target.value)}
              placeholder={filterShowClients ? 'Поиск по клиенту или названию...' : 'Поиск по названию...'}
              className="h-9 w-full sm:w-56 px-md rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container font-body text-body-sm focus:ring-0"
            />
          </div>

          <div className="flex items-center gap-sm font-mono text-mono-sm">
            {filterShowDeadlines && (
              <button
                type="button"
                onClick={() => setOverdueOnly((v) => !v)}
                className={`px-sm py-xs rounded-sm border transition-colors ${
                  overdueOnly
                    ? 'border-light-error bg-light-error text-light-on-error dark:border-dark-error dark:bg-dark-error dark:text-dark-on-error'
                    : 'border-transparent bg-light-error-container text-light-on-error-container dark:bg-dark-error-container dark:text-dark-on-error-container'
                }`}
              >
                Просрочено: {overdueTotal}
              </button>
            )}
            <span className="px-sm py-xs rounded-sm bg-light-secondary-container text-light-on-secondary-container dark:bg-dark-secondary-container dark:text-dark-on-secondary-container">
              {activeTotal} активных
            </span>
            <button
              type="button"
              onClick={openCreate}
              disabled={profiles.length === 0}
              className="inline-flex items-center justify-center gap-sm h-9 px-lg rounded bg-light-primary text-light-on-primary dark:bg-dark-primary dark:text-dark-on-primary hover:opacity-90 disabled:opacity-50 transition-opacity duration-state-change shrink-0 whitespace-nowrap"
            >
              <span className="material-symbols-outlined text-title-md" aria-hidden="true">add</span>
              <span className="font-label text-label-lg">Новый заказ</span>
            </button>
          </div>
        </section>

        {error && (
          <div role="alert" className="p-md rounded bg-light-error-container text-light-on-error-container font-body text-body-md">
            {error}
          </div>
        )}

        {loading && ordersList.length === 0 ? (
          <div className="p-lg rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-lowest dark:bg-dark-surface-container-low font-body text-body-md text-light-on-surface-variant dark:text-dark-on-surface-variant">
            {showLoading ? 'Загрузка заказов...' : 'Обновление...'}
          </div>
        ) : ordersList.length === 0 ? (
          <div className="p-xl rounded-md border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-lowest dark:bg-dark-surface-container-low text-center flex flex-col items-center gap-sm">
            <p className="font-title text-title-md">Заказов пока нет</p>
            <p className="font-body text-body-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
              Создайте карточку заказа или фиксируйте работы в учёте напрямую без заказа.
            </p>
          </div>
        ) : (
          <section aria-label="Список заказов" className="grid grid-cols-1 lg:grid-cols-2 gap-md items-stretch">
            {ordersList.map((ord) => {
              const isDone = ord.status === 'completed' || ord.status === 'cancelled';
              const ordProf = profiles.find((p) => p.id === ord.profile_id);
              const cardDeadlines = ordProf?.settings.accounting_model.track_deadlines ?? true;
              const cardClients = ordProf?.settings.accounting_model.track_clients ?? true;
              const cardPrice = ordProf?.settings.accounting_model.track_order_price ?? true;
              const cardTimesheet = ordProf?.settings.enabled_sections.timesheet ?? true;
              const cardCurrency = ord.currency || ordProf?.settings.payment_rules.currency || currency;
              return (
                <article
                  key={ord.id}
                  className={`h-full p-lg rounded-md border flex flex-col justify-between gap-md ${
                    cardDeadlines && ord.is_overdue
                      ? 'border-light-error dark:border-dark-error bg-light-surface-container-lowest dark:bg-dark-surface-container-low'
                      : isDone
                      ? 'border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container'
                      : 'border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-lowest dark:bg-dark-surface-container-low'
                  }`}
                >
                  <div className="flex flex-col gap-sm">
                    <div className="flex items-center justify-between gap-sm">
                      <span className="px-sm py-xs rounded-sm bg-light-surface-container-high dark:bg-dark-surface-container-high font-label text-label-sm">
                        {ord.profile_name}
                      </span>
                      {cardDeadlines && (
                        ord.is_overdue && ord.deadline ? (
                          <span className="px-sm py-xs rounded-sm bg-light-error-container text-light-on-error-container dark:bg-dark-error-container dark:text-dark-on-error-container font-label text-label-sm">
                            Просрочен · {formatDateRU(ord.deadline).slice(0, 5)}
                          </span>
                        ) : ord.closed_at && isDone ? (
                          <span className="font-mono text-mono-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
                            Закрыт: {formatDateRU(ord.closed_at)}
                          </span>
                        ) : ord.deadline ? (
                          <span className="font-mono text-mono-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
                            Дедлайн: {formatDateRU(ord.deadline)}
                          </span>
                        ) : (
                          <span className="font-mono text-mono-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
                            Без срока
                          </span>
                        )
                      )}
                    </div>

                    <button
                      type="button"
                      onClick={() => openEdit(ord.id)}
                      className="text-left font-title text-title-md text-light-on-surface dark:text-dark-on-surface hover:text-light-primary dark:hover:text-dark-primary"
                    >
                      {ord.title}
                    </button>

                    {cardClients && (ord.client_name || ord.contact_info) && (
                      <p className="font-body text-body-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
                        {[ord.client_name, ord.contact_info].filter(Boolean).join(' · ')}
                      </p>
                    )}

                    {ord.description && (
                      <p className="font-body text-body-md text-light-on-surface dark:text-dark-on-surface line-clamp-2">
                        {ord.description}
                      </p>
                    )}
                  </div>

                  <footer className="pt-md border-t border-light-outline-variant dark:border-dark-outline-variant flex flex-wrap items-center justify-between gap-sm">
                    <div className="flex flex-wrap items-center gap-sm">
                      {cardPrice && (
                        <span className="font-mono text-mono-md tabular-nums">
                          {ord.price !== undefined ? formatMoney(ord.price, cardCurrency) : 'По факту'}
                        </span>
                      )}
                      {cardTimesheet && (
                        <span className="font-body text-body-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
                          Работы: {ord.work_entries_count} зап.
                          {ord.work_entries_count > 0
                            ? ` (${formatMoney(ord.work_entries_total, cardCurrency)})`
                            : ''}
                        </span>
                      )}
                      <button
                        type="button"
                        onClick={() => handleTogglePaid(ord)}
                        className={`px-xs py-0.5 rounded-sm font-label text-label-sm ${
                          ord.is_paid
                            ? 'bg-light-secondary-container text-light-on-secondary-container dark:bg-dark-secondary-container dark:text-dark-on-secondary-container'
                            : 'bg-light-surface-container-high dark:bg-dark-surface-container-high text-light-on-surface-variant dark:text-dark-on-surface-variant'
                        }`}
                      >
                        {ord.is_paid ? 'Оплачен' : 'Ожидает оплаты'}
                      </button>
                    </div>

                    <div className="flex items-center gap-xs">
                      <select
                        aria-label={`Статус заказа ${ord.title}`}
                        value={ord.status}
                        onChange={(e) => handleQuickStatus(ord.id, e.target.value)}
                        className="h-7 pl-sm pr-lg rounded-sm border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container font-label text-label-sm focus:ring-0"
                      >
                        {Object.entries(ORDER_STATUS_LABELS).map(([k, label]) => (
                          <option key={k} value={k}>
                            {label}
                          </option>
                        ))}
                      </select>

                      {!isDone && cardTimesheet && (
                        <button
                          type="button"
                          onClick={() => openQuickEntry({ profileId: ord.profile_id, orderId: ord.id })}
                          className="px-sm py-xs rounded-sm bg-light-surface-container dark:bg-dark-surface-container font-label text-label-sm hover:bg-light-surface-container-high dark:hover:bg-dark-surface-container-high whitespace-nowrap"
                        >
                          + Записать работу
                        </button>
                      )}
                      <button
                        type="button"
                        onClick={() => openEdit(ord.id)}
                        aria-label="Открыть карточку заказа"
                        className="p-xs rounded-sm text-light-on-surface-variant dark:text-dark-on-surface-variant hover:text-light-primary dark:hover:text-dark-primary"
                      >
                        <span className="material-symbols-outlined text-title-md">edit</span>
                      </button>
                    </div>
                  </footer>
                </article>
              );
            })}
          </section>
        )}
      </main>

      <Modal
        open={modalOpen}
        onClose={() => setModalOpen(false)}
        title={editingDetail ? `Заказ #${editingDetail.order.id}` : 'Новый заказ'}
        maxWidthClass="max-w-2xl"
      >
        <form onSubmit={handleSave} className="flex flex-col gap-md">
          {editingDetail && (editingDetail.order.status === 'completed' || editingDetail.order.status === 'cancelled') && (
            <div className="flex flex-wrap items-center justify-between gap-sm px-md py-sm rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container font-body text-body-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
              <span>
                Заказ {editingDetail.order.status === 'completed' ? 'завершён' : 'отменён'} — его можно свободно отредактировать или вернуть в работу.
              </span>
              {(profiles.find((p) => p.id === editingDetail.order.profile_id)?.settings.enabled_sections.timesheet ?? true) && (
                <button
                  type="button"
                  onClick={() => {
                    const ord = editingDetail.order;
                    setModalOpen(false);
                    openQuickEntry({ profileId: ord.profile_id, orderId: ord.id });
                  }}
                  className="font-label text-label-sm text-light-primary dark:text-dark-primary hover:underline whitespace-nowrap"
                >
                  + Записать работу
                </button>
              )}
            </div>
          )}
          <div className="grid grid-cols-1 sm:grid-cols-2 gap-md">
            <div className="flex flex-col gap-xs">
              <label className="font-label text-label-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
                Рабочий профиль
              </label>
              <select
                value={formProfileId}
                disabled={Boolean(editingDetail)}
                onChange={(e) => setFormProfileId(Number(e.target.value))}
                className="h-9 px-sm rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container font-body text-body-sm focus:ring-0 disabled:opacity-70"
              >
                {profiles.map((p) => (
                  <option key={p.id} value={p.id}>
                    {p.name}
                  </option>
                ))}
              </select>
            </div>

            <div className="flex flex-col gap-xs">
              <label className="font-label text-label-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
                Статус
              </label>
              <select
                value={formStatus}
                onChange={(e) => setFormStatus(e.target.value)}
                className="h-9 px-sm rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container font-body text-body-sm focus:ring-0"
              >
                {Object.entries(ORDER_STATUS_LABELS).map(([k, label]) => (
                  <option key={k} value={k}>
                    {label}
                  </option>
                ))}
              </select>
            </div>
          </div>

          <div className="flex flex-col gap-xs">
            <label className="font-label text-label-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
              Название заказа *
            </label>
            <input
              type="text"
              required
              value={formTitle}
              onChange={(e) => setFormTitle(e.target.value)}
              className="h-9 px-sm rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container font-body text-body-md focus:ring-0"
            />
          </div>

          {showClients && (
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-md">
              <div className="flex flex-col gap-xs">
                <label className="font-label text-label-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
                  Клиент / организация
                </label>
                <input
                  type="text"
                  list="order-clients-list"
                  value={formClient}
                  onChange={(e) => setFormClient(e.target.value)}
                  className="h-9 px-sm rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container font-body text-body-sm focus:ring-0"
                />
                <datalist id="order-clients-list">
                  {clients.map((c) => (
                    <option key={c.id} value={c.name} />
                  ))}
                </datalist>
              </div>
              <div className="flex flex-col gap-xs">
                <label className="font-label text-label-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
                  Контактные данные
                </label>
                <input
                  type="text"
                  value={formContact}
                  onChange={(e) => setFormContact(e.target.value)}
                  className="h-9 px-sm rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container font-body text-body-sm focus:ring-0"
                />
              </div>
            </div>
          )}

          {(showDeadlines || showOrderPrice) && (
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-md">
              {showDeadlines && (
                <div className="flex flex-col gap-xs">
                  <label className="font-label text-label-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
                    Дедлайн
                  </label>
                  <input
                    type="date"
                    value={formDeadline}
                    onChange={(e) => setFormDeadline(e.target.value)}
                    className="h-9 px-sm rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container font-mono text-mono-sm focus:ring-0"
                  />
                </div>
              )}
              {showOrderPrice && (
                <div className="flex flex-col gap-xs">
                  <label className="font-label text-label-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
                    Стоимость ({currencySymbol(selectedProfileObj?.settings.payment_rules.multi_currency ? formCurrency : (selectedProfileObj?.settings.payment_rules.currency || currency))}, необязательно)
                  </label>
                  <input
                    type="number"
                    step="0.01"
                    min="0"
                    placeholder="По факту"
                    value={formPrice}
                    onChange={(e) => setFormPrice(e.target.value)}
                    className="h-9 px-sm rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container font-mono text-mono-sm focus:ring-0"
                  />
                </div>
              )}
              {selectedProfileObj?.settings.payment_rules.multi_currency && (
                <div className="flex flex-col gap-xs">
                  <label className="font-label text-label-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
                    Валюта заказа
                  </label>
                  <CurrencySelect value={formCurrency} onChange={setFormCurrency} />
                </div>
              )}
            </div>
          )}

          <div className="flex flex-col gap-xs">
            <label className="font-label text-label-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
              Описание задачи
            </label>
            <textarea
              rows={2}
              value={formDesc}
              onChange={(e) => setFormDesc(e.target.value)}
              className="p-sm rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container font-body text-body-sm focus:ring-0"
            />
          </div>

          <div className="p-md rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container flex flex-col gap-sm">
            <div className="flex items-center justify-between gap-sm">
              <span className="font-label text-label-sm uppercase text-light-on-surface-variant dark:text-dark-on-surface-variant">
                Дополнительные поля {customFieldDefs.length > 0 ? `(${customFieldDefs.length})` : ''}
              </span>
              {selectedProfileObj && !addingCustomField && (
                <button
                  type="button"
                  onClick={() => setAddingCustomField(true)}
                  className="font-label text-label-sm text-light-primary dark:text-dark-primary hover:underline"
                >
                  + Добавить поле
                </button>
              )}
            </div>

            {customFieldDefs.length > 0 && (
              <div className="grid grid-cols-1 sm:grid-cols-2 gap-sm">
                {customFieldDefs.map((cf) => (
                  <div key={cf.key} className="flex flex-col gap-xs">
                    <div className="flex items-center justify-between gap-xs">
                      <label className="font-label text-label-sm">
                        {cf.label}{cf.required ? ' *' : ''}
                      </label>
                      <button
                        type="button"
                        onClick={() => void handleRemoveCustomField(cf.key)}
                        title="Удалить поле из профиля"
                        className="font-label text-label-sm text-light-on-surface-variant dark:text-dark-on-surface-variant hover:text-light-error dark:hover:text-dark-error"
                      >
                        ×
                      </button>
                    </div>
                    {cf.type === 'select' && cf.options && cf.options.length > 0 ? (
                      <select
                        required={cf.required}
                        value={formCustom[cf.key] ?? ''}
                        onChange={(e) => setFormCustom((prev) => ({ ...prev, [cf.key]: e.target.value }))}
                        className="h-9 px-sm rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-lowest dark:bg-dark-surface-container-low font-body text-body-sm focus:ring-0"
                      >
                        <option value="">Выберите...</option>
                        {cf.options.map((opt) => (
                          <option key={opt} value={opt}>
                            {opt}
                          </option>
                        ))}
                      </select>
                    ) : (
                      <input
                        type={cf.type === 'number' ? 'number' : cf.type === 'date' ? 'date' : 'text'}
                        required={cf.required}
                        value={formCustom[cf.key] ?? ''}
                        onChange={(e) => setFormCustom((prev) => ({ ...prev, [cf.key]: e.target.value }))}
                        className="h-9 px-sm rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-lowest dark:bg-dark-surface-container-low font-body text-body-sm focus:ring-0"
                      />
                    )}
                  </div>
                ))}
              </div>
            )}

            {addingCustomField && (
              <div className="flex flex-wrap items-center gap-sm pt-xs border-t border-light-outline-variant dark:border-dark-outline-variant">
                <input
                  type="text"
                  placeholder="Название (напр. Адрес объекта)"
                  value={newFieldLabel}
                  onChange={(e) => setNewFieldLabel(e.target.value)}
                  className="h-8 flex-1 min-w-[160px] px-sm rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-lowest dark:bg-dark-surface-container-low font-body text-body-sm focus:ring-0"
                />
                <select
                  value={newFieldType}
                  onChange={(e) => setNewFieldType(e.target.value as 'text' | 'number' | 'date')}
                  className="h-8 px-sm rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-lowest dark:bg-dark-surface-container-low font-body text-body-sm focus:ring-0"
                >
                  <option value="text">Текст</option>
                  <option value="number">Число</option>
                  <option value="date">Дата</option>
                </select>
                <button
                  type="button"
                  onClick={() => void handleAddCustomField()}
                  className="h-8 px-md rounded bg-light-primary text-light-on-primary dark:bg-dark-primary dark:text-dark-on-primary font-label text-label-sm"
                >
                  Добавить
                </button>
                <button
                  type="button"
                  onClick={() => {
                    setAddingCustomField(false);
                    setNewFieldLabel('');
                  }}
                  className="h-8 px-sm rounded border border-light-outline-variant dark:border-dark-outline-variant font-label text-label-sm"
                >
                  Отмена
                </button>
              </div>
            )}
          </div>

          <div className="flex flex-col gap-xs">
            <label className="font-label text-label-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
              Комментарии
            </label>
            <textarea
              rows={2}
              value={formComments}
              onChange={(e) => setFormComments(e.target.value)}
              className="p-sm rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container font-body text-body-sm focus:ring-0"
            />
          </div>

          {editingDetail && formStatus !== editingDetail.order.status && (
            <div className="flex flex-col gap-xs">
              <label className="font-label text-label-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
                Комментарий к смене статуса
              </label>
              <input
                type="text"
                value={formStatusNote}
                onChange={(e) => setFormStatusNote(e.target.value)}
                placeholder="Причина или заметка..."
                className="h-9 px-sm rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container font-body text-body-sm focus:ring-0"
              />
            </div>
          )}

          {editingDetail && editingDetail.history.length > 0 && (
            <div className="flex flex-col gap-xs pt-sm border-t border-light-outline-variant dark:border-dark-outline-variant">
              <span className="font-label text-label-sm uppercase text-light-on-surface-variant dark:text-dark-on-surface-variant">
                История статусов
              </span>
              <div className="max-h-36 overflow-y-auto flex flex-col gap-xs">
                {editingDetail.history.map((h) => (
                  <div key={h.id} className="flex items-center justify-between gap-sm font-mono text-mono-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
                    <span>
                      {h.from_status ? `${ORDER_STATUS_LABELS[h.from_status] || h.from_status} → ` : ''}
                      {ORDER_STATUS_LABELS[h.to_status] || h.to_status}
                      {h.comment ? ` (${h.comment})` : ''}
                    </span>
                    <span>{formatDateRU(h.changed_at)}</span>
                  </div>
                ))}
              </div>
            </div>
          )}

          {formError && (
            <div role="alert" className="p-sm rounded bg-light-error-container text-light-on-error-container font-body text-body-sm">
              {formError}
            </div>
          )}

          <div className="flex items-center justify-between gap-md pt-sm">
            {editingDetail ? (
              <button
                type="button"
                onClick={() => handleDelete(editingDetail.order.id)}
                className="px-md h-9 rounded border border-light-error text-light-error dark:border-dark-error dark:text-dark-error font-label text-label-sm"
              >
                Удалить заказ
              </button>
            ) : (
              <span />
            )}
            <div className="flex items-center gap-sm">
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
                className="px-lg h-9 rounded bg-light-primary text-light-on-primary dark:bg-dark-primary dark:text-dark-on-primary font-label text-label-lg disabled:opacity-50"
              >
                {saving ? 'Сохранение...' : 'Сохранить'}
              </button>
            </div>
          </div>
        </form>
      </Modal>
    </>
  );
};
