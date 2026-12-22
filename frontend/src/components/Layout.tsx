import React, { useEffect, useLayoutEffect, useRef, useState } from 'react';
import { NavPage, useApp } from '../context/AppContext';
import { currencySymbol, formatBytes } from '../utils/format';
import { QuickWorkDrawer } from './QuickWorkDrawer';
import { ThemeTabs } from './ThemeTabs';

interface NavItem {
  id: NavPage;
  label: string;
  mobileLabel: string;
  icon: string;
}

const NAV_ITEMS: NavItem[] = [
  { id: 'dashboard', label: 'Дашборд', mobileLabel: 'Дашборд', icon: 'dashboard' },
  { id: 'orders', label: 'Заказы', mobileLabel: 'Заказы', icon: 'assignment' },
  { id: 'timesheet', label: 'Работы', mobileLabel: 'Работы', icon: 'work' },
  { id: 'accruals', label: 'Выплаты', mobileLabel: 'Выплаты', icon: 'payments' },
  { id: 'catalog', label: 'Услуги', mobileLabel: 'Услуги', icon: 'category' },
  { id: 'settings', label: 'Настройки', mobileLabel: 'Меню', icon: 'settings' },
];

const MOBILE_TABS: NavPage[] = ['dashboard', 'orders', 'timesheet', 'accruals', 'settings'];

export const Layout: React.FC<{ children: React.ReactNode }> = ({ children }) => {
  const {
    page,
    setPage,
    overdueCount,
    settingsView,
    profiles,
    selectedProfileId,
    setSelectedProfileId,
    activeProfile,
    activeCurrency,
    offlineQueue,
    offlineSyncError,
    clearOfflineSyncError,
    syncOfflineQueue,
    isOnline,
    openQuickEntry,
  } = useApp();

  const [sidebarCollapsed, setSidebarCollapsed] = useState<boolean>(() => {
    try {
      return localStorage.getItem('obol_sidebar_collapsed') === '1';
    } catch {
      return false;
    }
  });

  const toggleSidebar = () => {
    setSidebarCollapsed((prev) => {
      const next = !prev;
      try {
        localStorage.setItem('obol_sidebar_collapsed', next ? '1' : '0');
      } catch {
        // ignore
      }
      return next;
    });
  };

  const tgAccountLinked = Boolean(settingsView?.telegram_link?.linked);
  const tgGroupConfigured = Boolean(settingsView?.telegram_bot_configured && settingsView?.telegram_notify_chat_id);
  const tgLinked = tgAccountLinked || tgGroupConfigured;
  const tgStatusLabel = tgAccountLinked ? 'Активен' : tgGroupConfigured ? 'Чат задан' : 'Не привязан';
  const dbSize = settingsView?.db_size_bytes ?? 0;

  const isSectionVisible = (id: NavPage): boolean => {
    if (!activeProfile) return true;
    const sec = activeProfile.settings.enabled_sections;
    switch (id) {
      case 'orders':
        return sec.orders;
      case 'timesheet':
        return sec.timesheet || sec.work_history;
      case 'work-history':
        return sec.work_history;
      case 'accruals':
        return sec.accruals;
      case 'catalog':
        return sec.catalog;
      default:
        return true;
    }
  };

  useEffect(() => {
    if (!activeProfile) return;
    if (!isSectionVisible(page)) {
      setPage('dashboard');
    }
  }, [activeProfile, page, setPage]);

  const mainScrollRef = useRef<HTMLDivElement>(null);
  const [now, setNow] = useState<Date>(() => new Date());

  useEffect(() => {
    const id = window.setInterval(() => setNow(new Date()), 15000);
    return () => window.clearInterval(id);
  }, []);

  const headerDateTime = (() => {
    const wd = ['Вс', 'Пн', 'Вт', 'Ср', 'Чт', 'Пт', 'Сб'][now.getDay()];
    const dd = String(now.getDate()).padStart(2, '0');
    const mm = String(now.getMonth() + 1).padStart(2, '0');
    const yyyy = now.getFullYear();
    const hh = String(now.getHours()).padStart(2, '0');
    const min = String(now.getMinutes()).padStart(2, '0');
    return `${wd} · ${dd}.${mm}.${yyyy} · ${hh}:${min}`;
  })();

  useLayoutEffect(() => {
    if (mainScrollRef.current && mainScrollRef.current.scrollTop > 0) {
      mainScrollRef.current.scrollTop = 0;
    }
    if (window.scrollY > 0) {
      window.scrollTo({ top: 0, behavior: 'auto' });
    }
  }, [page]);

  const visibleNavItems = NAV_ITEMS.filter((item) => isSectionVisible(item.id));
  const visibleMobileTabs = MOBILE_TABS.filter((id) => isSectionVisible(id));

  return (
    <div className="h-[100dvh] overflow-hidden md:h-auto md:min-h-screen md:overflow-visible flex flex-col md:flex-row bg-light-surface dark:bg-dark-surface">
      {/* Desktop Fixed & Collapsible Sidebar */}
      <aside
        className={`hidden md:flex shrink-0 md:sticky md:top-0 md:h-screen overflow-y-auto border-r border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container-low flex-col justify-between transition-[width] duration-state-change ${
          sidebarCollapsed ? 'w-[72px] p-sm' : 'md:w-56 lg:w-64 p-md lg:p-lg'
        }`}
      >
        <div className="flex flex-col gap-lg">
          <div className={`flex items-center ${sidebarCollapsed ? 'flex-col gap-sm' : 'justify-between gap-sm'} px-xs py-xs`}>
            <div className="flex items-center gap-md min-w-0">
              <svg width="32" height="32" viewBox="0 0 36 36" fill="none" aria-hidden="true" className="shrink-0">
                <circle cx="18" cy="18" r="13" strokeWidth="4.2" className="stroke-light-on-surface dark:stroke-dark-on-surface" />
                <circle cx="18" cy="18" r="5" className="fill-brand-crimson dark:fill-[#E05252]" />
              </svg>
              {!sidebarCollapsed && (
                <div className="flex flex-col min-w-0">
                  <span className="font-headline text-title-md text-light-on-surface dark:text-dark-on-surface leading-none">Obol</span>
                  <span className="font-mono text-mono-sm text-light-on-surface-variant dark:text-dark-on-surface-variant truncate">
                    {activeProfile ? `${activeProfile.name} · ${activeCurrency}` : `Все профили · ${activeCurrency}`}
                  </span>
                </div>
              )}
            </div>

            <button
              type="button"
              onClick={toggleSidebar}
              aria-label={sidebarCollapsed ? 'Развернуть боковую панель' : 'Свернуть боковую панель'}
              aria-expanded={!sidebarCollapsed}
              title={sidebarCollapsed ? 'Развернуть панель' : 'Свернуть панель'}
              className="w-8 h-8 rounded-sm inline-flex items-center justify-center shrink-0 text-light-on-surface-variant dark:text-dark-on-surface-variant hover:bg-light-surface-container-high dark:hover:bg-dark-surface-container-high hover:text-light-on-surface dark:hover:text-dark-on-surface focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-light-primary dark:focus-visible:ring-dark-primary"
            >
              <span className="material-symbols-outlined text-title-md" aria-hidden="true">
                {sidebarCollapsed ? 'chevron_right' : 'chevron_left'}
              </span>
            </button>
          </div>

          {/* Global Profile Switcher */}
          {!sidebarCollapsed ? (
            <div className="flex flex-col gap-xs p-sm rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-lowest dark:bg-dark-surface-container">
              <label
                htmlFor="global-profile-select"
                className="font-label text-label-sm uppercase text-light-on-surface-variant dark:text-dark-on-surface-variant"
              >
                Рабочее направление
              </label>
              <select
                id="global-profile-select"
                value={selectedProfileId}
                onChange={(e) => setSelectedProfileId(e.target.value)}
                className="h-8 pl-sm pr-lg rounded-sm border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container-low font-label text-label-sm focus:ring-0"
              >
                <option value="all">Все профили ({profiles.length})</option>
                {profiles.map((p) => (
                  <option key={p.id} value={String(p.id)}>
                    {p.name} ({currencySymbol(p.settings.payment_rules.currency)})
                  </option>
                ))}
              </select>
            </div>
          ) : (
            <button
              type="button"
              onClick={() => {
                if (profiles.length === 0) return;
                if (selectedProfileId === 'all') {
                  setSelectedProfileId(String(profiles[0].id));
                } else {
                  const idx = profiles.findIndex((p) => String(p.id) === selectedProfileId);
                  if (idx === -1 || idx === profiles.length - 1) setSelectedProfileId('all');
                  else setSelectedProfileId(String(profiles[idx + 1].id));
                }
              }}
              title={`Профиль: ${activeProfile ? activeProfile.name : 'Все профили'} (нажмите для переключения)`}
              className="mx-auto w-10 h-9 rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-lowest dark:bg-dark-surface-container font-mono text-mono-sm inline-flex items-center justify-center"
            >
              {activeProfile ? activeProfile.name.slice(0, 2).toUpperCase() : 'ВСЕ'}
            </button>
          )}

          <nav aria-label="Основные разделы" className="flex flex-col gap-xs">
            {visibleNavItems.map((item) => {
              const active = page === item.id;
              return (
                <button
                  key={item.id}
                  type="button"
                  onClick={() => setPage(item.id)}
                  aria-current={active ? 'page' : undefined}
                  aria-label={item.label}
                  title={sidebarCollapsed ? item.label : undefined}
                  className={`relative flex items-center ${
                    sidebarCollapsed ? 'justify-center px-sm' : 'justify-between gap-md px-md'
                  } py-sm rounded text-left transition-colors duration-state-change focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-light-primary dark:focus-visible:ring-dark-primary ${
                    active
                      ? 'bg-light-surface-container-lowest dark:bg-dark-surface-container-highest border border-light-outline-variant dark:border-dark-outline-variant text-light-primary dark:text-dark-primary'
                      : 'text-light-on-surface-variant dark:text-dark-on-surface-variant hover:bg-light-surface-container dark:hover:bg-dark-surface-container hover:text-light-on-surface dark:hover:text-dark-on-surface border border-transparent'
                  }`}
                >
                  <span className={`flex items-center ${sidebarCollapsed ? '' : 'gap-md min-w-0'}`}>
                    <span
                      className="material-symbols-outlined text-title-md shrink-0"
                      style={active ? { fontVariationSettings: "'FILL' 1" } : undefined}
                      aria-hidden="true"
                    >
                      {item.icon}
                    </span>
                    {!sidebarCollapsed && <span className="font-label text-label-lg truncate">{item.label}</span>}
                  </span>
                  {item.id === 'orders' && overdueCount > 0 && (
                    <span
                      className={`${
                        sidebarCollapsed
                          ? 'absolute top-0.5 right-0.5 px-1 rounded-full text-[10px] leading-tight'
                          : 'px-xs py-xs rounded-sm text-mono-sm'
                      } bg-light-error-container text-light-on-error-container dark:bg-dark-error-container dark:text-dark-on-error-container font-mono`}
                    >
                      {overdueCount}
                    </span>
                  )}
                </button>
              );
            })}
          </nav>
        </div>

        {/* System & Sync Status */}
        {sidebarCollapsed ? (
          <div className="flex flex-col items-center gap-sm pt-md border-t border-light-outline-variant dark:border-dark-outline-variant">
            {offlineQueue.length > 0 && (
              <button
                type="button"
                onClick={() => void syncOfflineQueue()}
                title={`Офлайн-очередь: ${offlineQueue.length}`}
                className="px-1.5 py-0.5 rounded-full bg-light-primary text-light-on-primary font-mono text-[10px]"
              >
                {offlineQueue.length}
              </button>
            )}
            <span
              title={`Telegram-бот: ${tgLinked ? 'Активен' : 'Не привязан'}`}
              className={`material-symbols-outlined text-title-md ${
                tgLinked
                  ? 'text-light-secondary dark:text-dark-secondary'
                  : 'text-light-on-surface-variant dark:text-dark-on-surface-variant'
              }`}
              aria-hidden="true"
            >
              send
            </span>
            <span
              title={`SQLite: ${formatBytes(dbSize)}`}
              className="material-symbols-outlined text-title-md text-light-on-surface-variant dark:text-dark-on-surface-variant"
              aria-hidden="true"
            >
              database
            </span>
          </div>
        ) : (
          <div className="flex flex-col gap-sm pt-lg border-t border-light-outline-variant dark:border-dark-outline-variant">
            {offlineQueue.length > 0 && (
              <button
                type="button"
                onClick={() => void syncOfflineQueue()}
                className="w-full px-sm py-xs rounded bg-light-error-container text-light-on-error-container dark:bg-dark-error-container dark:text-dark-on-error-container font-label text-label-sm text-left flex items-center justify-between"
              >
                <span>Ожидают сети: {offlineQueue.length}</span>
                <span>Синхр.</span>
              </button>
            )}
            <div className="flex items-center justify-between gap-sm px-xs">
              <div className="flex items-center gap-xs">
                <span className="material-symbols-outlined text-body-md text-light-secondary dark:text-dark-secondary" aria-hidden="true">
                  send
                </span>
                <span className="font-body text-body-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">Telegram-бот</span>
              </div>
              <span
                className={`inline-flex items-center gap-xs px-sm py-xs rounded-sm font-label text-label-sm ${
                  tgLinked
                    ? 'bg-light-secondary-container text-light-on-secondary-container dark:bg-dark-secondary-container dark:text-dark-on-secondary-container'
                    : 'bg-light-surface-container-high text-light-on-surface-variant dark:bg-dark-surface-container-high dark:text-dark-on-surface-variant'
                }`}
              >
                {tgStatusLabel}
              </span>
            </div>
            <div className="flex items-center justify-between gap-sm px-xs">
              <div className="flex items-center gap-xs">
                <span className="material-symbols-outlined text-body-md text-light-on-surface-variant dark:text-dark-on-surface-variant" aria-hidden="true">
                  database
                </span>
                <span className="font-body text-body-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">SQLite</span>
              </div>
              <span className="font-mono text-mono-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
                {formatBytes(dbSize)}
              </span>
            </div>
          </div>
        )}
      </aside>

      {/* iOS 26/27 Liquid Glass solid top safe-area backing */}
      <div
        aria-hidden="true"
        className="md:hidden fixed top-0 inset-x-0 h-[env(safe-area-inset-top)] bg-light-surface dark:bg-dark-surface pointer-events-none z-30"
      />

      {/* Mobile PWA Top Header */}
      <header className="md:hidden shrink-0 relative z-20 px-md pb-sm pt-[calc(env(safe-area-inset-top)+1.6rem)] border-b border-light-outline-variant dark:border-dark-outline-variant bg-light-surface dark:bg-dark-surface flex items-center justify-between gap-sm">
        <div className="flex items-center gap-sm min-w-0 flex-1">
          <svg width="28" height="28" viewBox="0 0 36 36" fill="none" aria-hidden="true" className="shrink-0">
            <circle cx="18" cy="18" r="13" strokeWidth="4.2" className="stroke-light-on-surface dark:stroke-dark-on-surface" />
            <circle cx="18" cy="18" r="5" className="fill-brand-crimson dark:fill-[#E05252]" />
          </svg>
          <select
            aria-label="Рабочий профиль"
            value={selectedProfileId}
            onChange={(e) => setSelectedProfileId(e.target.value)}
            className="h-10 px-sm rounded-sm border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container font-label text-label-sm flex-1 max-w-xs min-w-0 focus:ring-0"
          >
            <option value="all">Все профили ({profiles.length})</option>
            {profiles.map((p) => (
              <option key={p.id} value={String(p.id)}>
                {p.name}
              </option>
            ))}
          </select>
        </div>

        <div className="flex items-center gap-xs shrink-0">
          {isSectionVisible('timesheet') && (
            <button
              type="button"
              onClick={() => openQuickEntry()}
              aria-label="Быстрая запись работы"
              className="w-10 h-10 rounded-sm inline-flex items-center justify-center bg-light-primary text-light-on-primary dark:bg-dark-primary dark:text-dark-on-primary active:scale-95 transition-transform duration-100"
            >
              <span className="material-symbols-outlined text-title-md">add</span>
            </button>
          )}
        </div>
      </header>

      {/* Main Content */}
      <div ref={mainScrollRef} className="flex-1 flex flex-col min-w-0 overflow-y-auto overscroll-contain md:overflow-visible">
        {/* Unified Desktop Top Bar (stable across all pages) */}
        <header className="hidden md:flex sticky top-0 z-20 shrink-0 h-16 px-xl border-b border-light-outline-variant dark:border-dark-outline-variant bg-light-surface dark:bg-dark-surface items-center justify-between gap-md">
          <h1 className="font-headline text-headline-lg text-light-on-surface dark:text-dark-on-surface truncate">
            {NAV_ITEMS.find((n) => n.id === page)?.label ?? 'Obol'}
          </h1>
          <div className="flex items-center gap-md shrink-0">
            <span className="px-md py-xs rounded-sm bg-light-secondary-container/60 text-light-on-secondary-container dark:bg-dark-secondary-container/60 dark:text-dark-on-secondary-container border border-light-outline-variant dark:border-dark-outline-variant font-mono text-mono-sm tabular-nums whitespace-nowrap">
              {headerDateTime}
            </span>
            <ThemeTabs />
          </div>
        </header>

        {!isOnline && (
          <div className="px-lg py-xs bg-light-error-container text-light-on-error-container dark:bg-dark-error-container dark:text-dark-on-error-container font-label text-label-sm">
            Нет соединения — новые записи работ сохраняются в локальную очередь
          </div>
        )}
        {offlineSyncError && (
          <div role="alert" className="px-lg py-xs bg-light-error-container text-light-on-error-container dark:bg-dark-error-container dark:text-dark-on-error-container font-label text-label-sm flex items-center justify-between gap-sm">
            <span>{offlineSyncError}</span>
            <button
              type="button"
              onClick={clearOfflineSyncError}
              aria-label="Закрыть сообщение об ошибке синхронизации"
              className="underline shrink-0"
            >
              Закрыть
            </button>
          </div>
        )}
        {children}
      </div>

      <QuickWorkDrawer />

      {/* Mobile PWA Bottom Tab Bar */}
      <nav
        aria-label="Нижняя навигация"
        style={{ gridTemplateColumns: `repeat(${visibleMobileTabs.length}, minmax(0, 1fr))` }}
        className="md:hidden shrink-0 z-20 border-t border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-lowest dark:bg-dark-surface-container-low px-sm py-xs grid pb-[max(0.25rem,env(safe-area-inset-bottom))] [transform:translateZ(0)] [backface-visibility:hidden]"
      >
        {visibleMobileTabs.map((id) => {
          const item = NAV_ITEMS.find((n) => n.id === id)!;
          const active = page === id;
          return (
            <button
              key={id}
              type="button"
              onClick={() => setPage(id)}
              aria-current={active ? 'page' : undefined}
              className={`relative flex flex-col items-center gap-0.5 py-xs active:scale-95 transition-transform duration-100 ${
                active ? 'text-light-primary dark:text-dark-primary' : 'text-light-on-surface-variant dark:text-dark-on-surface-variant'
              }`}
            >
              <span
                className={`px-md py-0.5 rounded-full transition-colors ${
                  active ? 'bg-light-primary/10 dark:bg-dark-primary/15' : 'bg-transparent'
                }`}
              >
                <span
                  className="material-symbols-outlined text-title-md"
                  aria-hidden="true"
                >
                  {id === 'settings' ? 'tune' : item.icon}
                </span>
              </span>
              <span className="font-label text-label-sm">{item.mobileLabel}</span>
              {id === 'orders' && overdueCount > 0 && (
                <span className="absolute top-0 right-3 px-1 rounded-full bg-light-error text-light-on-error font-mono text-[10px] leading-tight">
                  {overdueCount}
                </span>
              )}
            </button>
          );
        })}
      </nav>
    </div>
  );
};
