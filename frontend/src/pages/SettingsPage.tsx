import React, { useCallback, useEffect, useState } from 'react';
import { api, BackupItem, Profile, ProfileSettings, ProfileSalaryState } from '../api/client';
import { CurrencySelect } from '../components/CurrencySelect';
import { Modal } from '../components/Modal';
import { ThemeTabs } from '../components/ThemeTabs';
import { NavPage, ProfileSettingsTab, useApp } from '../context/AppContext';
import { currencySymbol, formatBytes, formatMoney } from '../utils/format';

function emptyProfileSettings(): ProfileSettings {
  return {
    enabled_sections: {
      dashboard: true,
      orders: true,
      timesheet: true,
      work_history: true,
      accruals: true,
      catalog: true,
    },
    accounting_model: {
      track_works: true,
      track_trips_objects: true,
      track_quantity_units: true,
      track_tariffs: true,
      track_additional_accruals: true,
      track_orders: true,
      track_clients: true,
      track_deadlines: true,
      track_order_price: true,
      fixed_payment_mode: false,
    },
    payment_rules: {
      has_fixed_salary: false,
      currency: 'BYN',
      multi_currency: false,
      rate_mode: 'mixed',
      show_salary: true,
      salary_counted: true,
      use_attendance_calendar: false,
      use_production_calendar: false,
      workdays_mask: '1111100',
      salary_start_date: '',
      sick_pay_percent: 80,
      study_pay_percent: 100,
      extra_pay_percent: 100,
      telegram_poll_enabled: false,
      telegram_poll_mode: 'weekly',
      telegram_poll_weekday: 5,
      telegram_poll_time: '19:00',
      work_remind_enabled: false,
      work_remind_time: '19:00',
      advance_day: 0,
      advance_amount: 0,
      advance_next_month: false,
      salary_pay_day: 0,
    },
    custom_order_fields: [],
    order_statuses: ['new', 'in_progress', 'pending', 'completed', 'cancelled'],
  };
}

export const SettingsPage: React.FC = () => {
  const {
    authStatus,
    profiles,
    settingsView,
    selectedMonth,
    refreshAuth,
    refreshShell,
    setPage,
    bumpDataVersion,
    profileSettingsTarget,
    clearProfileSettingsTarget,
  } = useApp();

  const [settingsTab, setSettingsTab] = useState<'profiles' | 'system'>('profiles');
  const [logoutConfirmOpen, setLogoutConfirmOpen] = useState(false);
  const [msg, setMsg] = useState('');
  const [err, setErr] = useState('');

  // Credentials form
  const [loginInput, setLoginInput] = useState(authStatus?.user?.username || '');
  const [currentPassword, setCurrentPassword] = useState('');
  const [newPassword, setNewPassword] = useState('');

  // Telegram settings
  const [botToken, setBotToken] = useState('');
  const [notifyDays, setNotifyDays] = useState(settingsView?.deadline_notify_days || '1');
  const [notifyChatId, setNotifyChatId] = useState(settingsView?.telegram_notify_chat_id || '');
  const [notifyThreadId, setNotifyThreadId] = useState(settingsView?.telegram_notify_thread_id || '');
  const [backupEnabled, setBackupEnabled] = useState(settingsView?.telegram_backup_enabled ?? false);
  const [backupDays, setBackupDays] = useState<number[]>(settingsView?.telegram_backup_days || [1, 3, 5]);
  const [backupTime, setBackupTime] = useState(settingsView?.telegram_backup_time || '21:00');
  const [backupSlots, setBackupSlots] = useState<number>(settingsView?.telegram_backup_slots || 3);
  const [testingTg, setTestingTg] = useState(false);
  const [sendingBackupTg, setSendingBackupTg] = useState(false);
  const [linkCodeInfo, setLinkCodeInfo] = useState<{ code: string; expires: string } | null>(null);

  useEffect(() => {
    if (!settingsView) return;
    setNotifyDays(settingsView.deadline_notify_days || '1');
    setNotifyChatId(settingsView.telegram_notify_chat_id || '');
    setNotifyThreadId(settingsView.telegram_notify_thread_id || '');
    setBackupEnabled(settingsView.telegram_backup_enabled);
    setBackupDays(settingsView.telegram_backup_days?.length ? settingsView.telegram_backup_days : [1, 3, 5]);
    setBackupTime(settingsView.telegram_backup_time || '21:00');
    setBackupSlots(settingsView.telegram_backup_slots || 3);
  }, [settingsView]);

  // Profile modal
  const [profModalOpen, setProfModalOpen] = useState(false);
  const [profTab, setProfTab] = useState<ProfileSettingsTab>('general');
  const [profReturnPage, setProfReturnPage] = useState<NavPage | null>(null);
  const [editingProf, setEditingProf] = useState<Profile | null>(null);
  const [profName, setProfName] = useState('');
  const [profDesc, setProfDesc] = useState('');
  const [profType, setProfType] = useState('');
  const [profSettings, setProfSettings] = useState<ProfileSettings>(emptyProfileSettings);
  const [profBaseSalary, setProfBaseSalary] = useState('0');
  const [profAutoAccrue, setProfAutoAccrue] = useState(true);
  const [salaryByProfile, setSalaryByProfile] = useState<Record<number, ProfileSalaryState>>({});
  const [backups, setBackups] = useState<BackupItem[]>([]);

  const loadSalaries = useCallback(() => {
    api
      .getAccruals(selectedMonth, 'all')
      .then((res) => {
        const map: Record<number, ProfileSalaryState> = {};
        for (const s of res.salaries) map[s.profile_id] = s;
        setSalaryByProfile(map);
      })
      .catch(() => {});
  }, [selectedMonth]);

  useEffect(() => {
    loadSalaries();
    api
      .listBackups()
      .then(setBackups)
      .catch(() => {});
  }, [loadSalaries]);

  const notify = (text: string) => {
    setErr('');
    setMsg(text);
  };
  const notifyErr = (e: unknown) => {
    setMsg('');
    setErr(e instanceof Error ? e.message : 'Произошла ошибка');
  };

  useEffect(() => {
    if (!msg) return;
    const t = window.setTimeout(() => setMsg(''), 3500);
    return () => window.clearTimeout(t);
  }, [msg]);

  const openNewProfile = () => {
    setEditingProf(null);
    setProfTab('general');
    setProfReturnPage(null);
    setProfName('');
    setProfDesc('');
    setProfType('');
    setProfSettings(emptyProfileSettings());
    setProfBaseSalary('0');
    setProfAutoAccrue(true);
    setProfModalOpen(true);
  };

  const openEditProfile = useCallback(
    (p: Profile, tab: ProfileSettingsTab = 'general', returnPage?: NavPage) => {
      setEditingProf(p);
      setProfTab(tab);
      setProfReturnPage(returnPage ?? null);
      setProfName(p.name);
      setProfDesc(p.description);
      setProfType(p.activity_type);
      setProfSettings(structuredClone(p.settings));
      const sal = salaryByProfile[p.id];
      setProfBaseSalary(sal ? String(sal.base_salary) : '0');
      setProfAutoAccrue(sal ? sal.auto_accrue : true);
      setProfModalOpen(true);
    },
    [salaryByProfile]
  );

  const closeProfileModal = () => {
    setProfModalOpen(false);
    if (profReturnPage) {
      const target = profReturnPage;
      setProfReturnPage(null);
      setPage(target);
    }
  };

  useEffect(() => {
    if (!profileSettingsTarget) return;
    const target = profiles.find((p) => p.id === profileSettingsTarget.profileId);
    if (target) {
      setSettingsTab('profiles');
      openEditProfile(target, profileSettingsTarget.tab || 'salary', profileSettingsTarget.returnPage);
    }
    clearProfileSettingsTarget();
  }, [profileSettingsTarget, profiles, openEditProfile, clearProfileSettingsTarget]);

  const handleSaveProfile = async (e: React.FormEvent) => {
    e.preventDefault();
    try {
      let savedProfileId: number;
      if (editingProf) {
        const updated = await api.updateProfile(editingProf.id, {
          name: profName,
          description: profDesc,
          activity_type: profType,
          sort_order: editingProf.sort_order,
          settings: profSettings,
        });
        savedProfileId = updated.id || editingProf.id;
        notify('Настройки профиля сохранены');
      } else {
        const created = await api.createProfile({
          name: profName,
          description: profDesc,
          activity_type: profType,
          sort_order: profiles.length + 1,
          settings: profSettings,
        });
        savedProfileId = created.id;
        notify('Новый рабочий профиль создан');
      }
      if (profSettings.payment_rules.has_fixed_salary || Number(profBaseSalary.replace(',', '.')) > 0) {
        await api.upsertSalarySetting({
          profile_id: savedProfileId,
          base_salary: Number(profBaseSalary.replace(',', '.')) || 0,
          auto_accrue: profAutoAccrue,
        });
      }
      loadSalaries();
      bumpDataVersion();
      await refreshShell();
      closeProfileModal();
    } catch (e2) {
      notifyErr(e2);
    }
  };

  const handleDeleteProfile = async (id: number) => {
    if (!window.confirm('Удалить рабочий профиль и все связанные с ним данные?')) return;
    try {
      await api.deleteProfile(id);
      setProfModalOpen(false);
      bumpDataVersion();
      await refreshShell();
      notify('Профиль удалён');
    } catch (e2) {
      notifyErr(e2);
    }
  };

  const handleUpdateCredentials = async (e: React.FormEvent) => {
    e.preventDefault();
    try {
      await api.updateCredentials({
        current_password: currentPassword,
        username: loginInput,
        new_password: newPassword,
      });
      setCurrentPassword('');
      setNewPassword('');
      await refreshAuth();
      notify('Учётные данные обновлены');
    } catch (e2) {
      notifyErr(e2);
    }
  };

  const toggleBackupDay = (day: number) => {
    setBackupDays((prev) => {
      if (prev.includes(day)) {
        return prev.length > 1 ? prev.filter((d) => d !== day) : prev;
      }
      return [...prev, day].sort((a, b) => a - b);
    });
  };

  const handleSaveTelegram = async (e: React.FormEvent) => {
    e.preventDefault();
    try {
      const payload: Record<string, unknown> = {
        deadline_notify_days: notifyDays,
        telegram_notify_chat_id: notifyChatId.trim(),
        telegram_notify_thread_id: notifyThreadId.trim(),
        telegram_backup_enabled: backupEnabled,
        telegram_backup_days: backupDays,
        telegram_backup_time: backupTime,
        telegram_backup_slots: backupSlots,
      };
      if (botToken.trim() !== '') payload.telegram_bot_token = botToken.trim();
      await api.updateSettings(payload);
      setBotToken('');
      await refreshShell();
      notify('Настройки Telegram и расписание бэкапа сохранены');
    } catch (e2) {
      notifyErr(e2);
    }
  };

  const handleTestTelegram = async () => {
    setTestingTg(true);
    try {
      await api.testTelegramNotification({
        chat_id: notifyChatId.trim(),
        thread_id: notifyThreadId.trim(),
      });
      notify('Тестовое уведомление отправлено в Telegram');
    } catch (e2) {
      notifyErr(e2);
    } finally {
      setTestingTg(false);
    }
  };

  const handleSendBackupToTelegram = async () => {
    setSendingBackupTg(true);
    try {
      await api.sendTelegramBackupNow({
        chat_id: notifyChatId.trim(),
        thread_id: notifyThreadId.trim(),
        slots: backupSlots,
      });
      await refreshShell();
      notify('Резервная копия SQLite отправлена в Telegram');
    } catch (e2) {
      notifyErr(e2);
    } finally {
      setSendingBackupTg(false);
    }
  };

  const handleGenerateCode = async () => {
    try {
      const info = await api.generateTelegramLinkCode();
      if (info.link_code) {
        setLinkCodeInfo({ code: info.link_code, expires: info.link_code_expires_at || '' });
      }
      await refreshShell();
    } catch (e2) {
      notifyErr(e2);
    }
  };

  const handleUnlinkTelegram = async () => {
    try {
      await api.unlinkTelegram();
      setLinkCodeInfo(null);
      await refreshShell();
      notify('Telegram отвязан');
    } catch (e2) {
      notifyErr(e2);
    }
  };

  const handleToggleProfileReminder = async (p: Profile, enabled: boolean) => {
    try {
      const mask = p.settings.payment_rules.workdays_mask || '1111100';
      await api.updateProfile(p.id, {
        name: p.name,
        description: p.description,
        activity_type: p.activity_type,
        sort_order: p.sort_order,
        is_archived: p.is_archived,
        settings: {
          ...p.settings,
          payment_rules: {
            ...p.settings.payment_rules,
            workdays_mask: mask,
            work_remind_enabled: enabled,
            work_remind_time: p.settings.payment_rules.work_remind_time || '19:00',
          },
        },
      });
      await refreshShell();
      notify(enabled ? `Напоминания включены для «${p.name}»` : `Напоминания отключены для «${p.name}»`);
    } catch (e2) {
      notifyErr(e2);
    }
  };

  const formatWorkdaysLabel = (mask?: string) => {
    const m = (mask || '').padEnd(7, '0');
    const names = ['Пн', 'Вт', 'Ср', 'Чт', 'Пт', 'Сб', 'Вс'];
    const active = names.filter((_, i) => m[i] === '1');
    return active.length > 0 ? active.join(', ') : 'График не задан';
  };

  const handleLogout = async () => {
    await api.authLogout();
    await refreshAuth();
  };

  const tgLink = settingsView?.telegram_link;
  const tgGroupReady = Boolean(settingsView?.telegram_bot_configured && settingsView?.telegram_notify_chat_id);
  const tgConnected = Boolean(tgLink?.linked) || tgGroupReady;

  return (
    <>
      <main className="p-lg md:p-xl flex flex-col gap-lg w-full">
        {/* Mobile-only Theme switcher & Catalog shortcut */}
        <div className="flex flex-wrap items-center justify-between gap-sm md:hidden">
          <button
            type="button"
            onClick={() => setPage('catalog')}
            className="h-10 px-md rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-lowest dark:bg-dark-surface-container-low flex items-center gap-sm font-label text-label-md"
          >
            <span className="material-symbols-outlined text-title-md text-light-secondary dark:text-dark-secondary">category</span>
            <span>Услуги</span>
          </button>
          <ThemeTabs />
        </div>

        {(msg || err) && (
          <div
            role={err ? 'alert' : 'status'}
            className={`fixed top-4 left-1/2 -translate-x-1/2 md:left-auto md:right-6 md:translate-x-0 z-50 w-[min(92vw,420px)] px-md py-sm rounded-md border shadow-lg flex items-center justify-between gap-sm ${
              err
                ? 'border-light-error bg-light-error-container text-light-on-error-container dark:border-dark-error dark:bg-dark-error-container dark:text-dark-on-error-container'
                : 'border-light-outline-variant bg-light-surface-container-lowest text-light-on-surface dark:border-dark-outline-variant dark:bg-dark-surface-container-high dark:text-dark-on-surface'
            }`}
          >
            <div className="flex items-center gap-sm min-w-0">
              <span
                className={`material-symbols-outlined text-title-md shrink-0 ${
                  err ? 'text-light-error dark:text-dark-error' : 'text-light-secondary dark:text-dark-secondary'
                }`}
                aria-hidden="true"
              >
                {err ? 'error' : 'check_circle'}
              </span>
              <span className="font-body text-body-sm">{err || msg}</span>
            </div>
            <button
              type="button"
              onClick={() => {
                setMsg('');
                setErr('');
              }}
              aria-label="Закрыть уведомление"
              className="w-7 h-7 rounded-sm inline-flex items-center justify-center shrink-0 hover:bg-black/5 dark:hover:bg-white/10"
            >
              <span className="material-symbols-outlined text-body-md">close</span>
            </button>
          </div>
        )}

        {/* Top-level Settings Switcher: Profiles vs System + Logout */}
        <div className="flex flex-wrap items-center justify-between gap-sm border-b border-light-outline-variant dark:border-dark-outline-variant pb-sm">
          <div role="tablist" aria-label="Разделы настроек" className="flex flex-wrap items-center gap-xs">
            <button
              type="button"
              role="tab"
              aria-selected={settingsTab === 'profiles'}
              onClick={() => setSettingsTab('profiles')}
              className={`h-9 px-md rounded font-label text-label-md transition-colors ${
                settingsTab === 'profiles'
                  ? 'bg-light-primary text-light-on-primary dark:bg-dark-primary dark:text-dark-on-primary'
                  : 'bg-light-surface-container-low dark:bg-dark-surface-container text-light-on-surface-variant dark:text-dark-on-surface-variant hover:bg-light-surface-container-high dark:hover:bg-dark-surface-container-high'
              }`}
            >
              Рабочие профили ({profiles.length})
            </button>
            <button
              type="button"
              role="tab"
              aria-selected={settingsTab === 'system'}
              onClick={() => setSettingsTab('system')}
              className={`h-9 px-md rounded font-label text-label-md transition-colors ${
                settingsTab === 'system'
                  ? 'bg-light-primary text-light-on-primary dark:bg-dark-primary dark:text-dark-on-primary'
                  : 'bg-light-surface-container-low dark:bg-dark-surface-container text-light-on-surface-variant dark:text-dark-on-surface-variant hover:bg-light-surface-container-high dark:hover:bg-dark-surface-container-high'
              }`}
            >
              Система, Telegram и бэкапы
            </button>
          </div>
          <button
            type="button"
            onClick={() => setLogoutConfirmOpen(true)}
            className="h-9 px-md rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-lowest dark:bg-dark-surface-container-low text-light-error dark:text-dark-error hover:bg-light-error-container/50 dark:hover:bg-dark-error-container/30 inline-flex items-center gap-xs font-label text-label-md shrink-0"
          >
            <span className="material-symbols-outlined text-title-sm" aria-hidden="true">logout</span>
            <span>Выйти</span>
          </button>
        </div>

        {settingsTab === 'profiles' && (
          <section
            aria-label="Управление рабочими профилями"
            className="p-lg rounded-md border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-lowest dark:bg-dark-surface-container-low flex flex-col gap-md"
          >
            <div className="flex flex-wrap items-center justify-between gap-sm">
              <div>
                <h2 className="font-headline text-headline-md">Рабочие профили и организации</h2>
                <p className="font-body text-body-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
                  Все параметры направления в одном месте: разделы, оклад, аванс, дни выплат и график работы.
                </p>
              </div>
              <button
                type="button"
                onClick={openNewProfile}
                className="h-9 px-md rounded bg-light-primary text-light-on-primary dark:bg-dark-primary dark:text-dark-on-primary font-label text-label-sm"
              >
                + Профиль
              </button>
            </div>

            <div className="grid grid-cols-1 md:grid-cols-2 gap-md">
              {profiles.map((p) => {
                const pr = p.settings.payment_rules;
                const cur = pr.currency || 'BYN';
                const sal = salaryByProfile[p.id];
                return (
                  <div
                    key={p.id}
                    className="p-md rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container flex flex-col justify-between gap-md"
                  >
                    <div className="flex flex-col gap-xs">
                      <div className="flex items-center justify-between gap-sm">
                        <div className="font-title text-title-md">{p.name}</div>
                        <span className="px-sm py-xs rounded-sm bg-light-surface-container-high dark:bg-dark-surface-container-high font-mono text-mono-sm">
                          {cur}
                        </span>
                      </div>
                      <div className="font-body text-body-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
                        {[p.activity_type, p.description].filter(Boolean).join(' · ') || 'Направление работы'}
                      </div>
                      {pr.has_fixed_salary ? (
                        <div className="pt-xs font-mono text-mono-sm text-light-on-surface dark:text-dark-on-surface flex flex-wrap gap-x-md gap-y-xs">
                          <span>Оклад: {sal ? formatMoney(sal.base_salary, cur) : '—'}</span>
                          {pr.advance_day > 0 && (
                            <span>Аванс: {pr.advance_day}-го ({formatMoney(pr.advance_amount || 0, cur)})</span>
                          )}
                          {pr.salary_pay_day > 0 && <span>ЗП: {pr.salary_pay_day}-го</span>}
                        </div>
                      ) : (
                        <div className="pt-xs font-body text-body-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
                          Без фиксированного оклада
                        </div>
                      )}
                    </div>
                    <div className="flex flex-wrap items-center gap-md pt-xs border-t border-light-outline-variant dark:border-dark-outline-variant">
                      <button
                        type="button"
                        onClick={() => openEditProfile(p, 'general')}
                        className="font-label text-label-sm text-light-primary dark:text-dark-primary hover:underline"
                      >
                        Настроить профиль
                      </button>
                      <button
                        type="button"
                        onClick={() => openEditProfile(p, 'salary')}
                        className="font-label text-label-sm text-light-tertiary dark:text-dark-tertiary hover:underline"
                      >
                        Оклад и выплаты
                      </button>
                    </div>
                  </div>
                );
              })}
            </div>
          </section>
        )}

        {settingsTab === 'system' && (
        <>
        <div className="grid grid-cols-1 lg:grid-cols-2 gap-lg items-start">
          {/* Left Column: Telegram Bot + Account */}
          <div className="flex flex-col gap-lg">

          {/* Telegram Bot Integration */}
          <section
            aria-label="Привязка Telegram"
            className="p-lg rounded-md border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-lowest dark:bg-dark-surface-container-low flex flex-col gap-md"
          >
            <div className="flex items-center justify-between gap-sm">
              <h2 className="font-headline text-headline-md">Telegram-бот</h2>
              <span
                className={`px-sm py-xs rounded-sm font-label text-label-sm ${
                  tgConnected
                    ? 'bg-light-secondary-container text-light-on-secondary-container dark:bg-dark-secondary-container dark:text-dark-on-secondary-container'
                    : 'bg-light-surface-container-high dark:bg-dark-surface-container-high text-light-on-surface-variant dark:text-dark-on-surface-variant'
                }`}
              >
                {tgConnected ? 'Подключён' : 'Не привязан'}
              </span>
            </div>
            <p className="font-body text-body-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
              Учёт работ, управление заказами, статистика и уведомления о дедлайнах через единый API.
            </p>

            {tgGroupReady && (
              <div className="p-md rounded bg-light-secondary-container/40 dark:bg-dark-secondary-container/40 border border-light-outline-variant dark:border-dark-outline-variant font-mono text-mono-sm">
                Группа: {settingsView?.telegram_notify_chat_id}
                {settingsView?.telegram_notify_thread_id ? ` · Топик #${settingsView.telegram_notify_thread_id}` : ''}
                {settingsView?.telegram_bot_username ? ` · @${settingsView.telegram_bot_username}` : ''}
              </div>
            )}

            {tgLink?.linked ? (
              <div className="p-md rounded bg-light-surface-container-low dark:bg-dark-surface-container border border-light-outline-variant dark:border-dark-outline-variant flex items-center justify-between gap-sm">
                <span className="font-mono text-mono-sm">
                  {tgLink.telegram_username ? `@${tgLink.telegram_username}` : 'Telegram'} · ID {tgLink.telegram_user_id}
                </span>
                <button
                  type="button"
                  onClick={handleUnlinkTelegram}
                  className="font-label text-label-sm text-light-error dark:text-dark-error hover:underline"
                >
                  Отвязать
                </button>
              </div>
            ) : (
              <div className="flex flex-col gap-sm">
                <button
                  type="button"
                  onClick={handleGenerateCode}
                  className="self-start h-9 px-md rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container font-label text-label-sm"
                >
                  Сгенерировать код привязки
                </button>
                {(linkCodeInfo?.code || tgLink?.link_code) && (
                  <div className="p-md rounded bg-light-surface-container-low dark:bg-dark-surface-container border border-light-outline-variant dark:border-dark-outline-variant font-mono text-mono-sm">
                    Отправьте боту {settingsView?.telegram_bot_username ? `@${settingsView.telegram_bot_username} ` : ''}
                    команду: <strong>/link {linkCodeInfo?.code || tgLink?.link_code}</strong>
                  </div>
                )}
              </div>
            )}

            <form onSubmit={handleSaveTelegram} className="flex flex-col gap-sm pt-sm border-t border-light-outline-variant dark:border-dark-outline-variant">
              <div className="grid grid-cols-1 sm:grid-cols-2 gap-sm">
                <div className="flex flex-col gap-xs">
                  <label className="font-label text-label-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
                    Токен бота {settingsView?.telegram_bot_configured ? `(${settingsView.telegram_bot_token_masked || 'сохранён'})` : ''}
                  </label>
                  <input
                    type="password"
                    placeholder={settingsView?.telegram_bot_configured ? '••••••••••••••••••••' : '123456:ABC-...'}
                    value={botToken}
                    onChange={(e) => setBotToken(e.target.value)}
                    className={`h-9 px-sm rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container font-mono text-mono-sm focus:ring-0 ${
                      settingsView?.telegram_bot_configured && !botToken
                        ? 'placeholder:text-light-on-surface dark:placeholder:text-dark-on-surface placeholder:tracking-widest'
                        : ''
                    }`}
                  />
                </div>
                <div className="flex flex-col gap-xs">
                  <label className="font-label text-label-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
                    Уведомлять о дедлайне за (дн.)
                  </label>
                  <input
                    type="number"
                    min="0"
                    max="30"
                    value={notifyDays}
                    onChange={(e) => setNotifyDays(e.target.value)}
                    className="h-9 px-sm rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container font-mono text-mono-sm focus:ring-0"
                  />
                </div>
                <div className="flex flex-col gap-xs">
                  <label className="font-label text-label-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
                    ID группы / чата для уведомлений
                  </label>
                  <input
                    type="text"
                    placeholder="-1001234567890 (необязательно)"
                    value={notifyChatId}
                    onChange={(e) => setNotifyChatId(e.target.value)}
                    className="h-9 px-sm rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container font-mono text-mono-sm focus:ring-0"
                  />
                </div>
                <div className="flex flex-col gap-xs">
                  <label className="font-label text-label-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
                    ID топика / темы в группе
                  </label>
                  <input
                    type="text"
                    placeholder="Например: 42 (необязательно)"
                    value={notifyThreadId}
                    onChange={(e) => setNotifyThreadId(e.target.value)}
                    className="h-9 px-sm rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container font-mono text-mono-sm focus:ring-0"
                  />
                </div>
              </div>
              <p className="font-body text-body-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
                Чтобы узнать ID группы и топика, добавьте бота в нужный топик и отправьте команду <span className="font-mono">/chatid</span>.
              </p>

              <div className="flex flex-wrap items-center gap-sm">
                <button
                  type="submit"
                  className="h-8 px-md rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container font-label text-label-sm"
                >
                  Сохранить параметры бота
                </button>
                <button
                  type="button"
                  disabled={testingTg || !notifyChatId.trim()}
                  onClick={handleTestTelegram}
                  className="h-8 px-md rounded border border-light-outline-variant dark:border-dark-outline-variant font-label text-label-sm disabled:opacity-50"
                >
                  {testingTg ? 'Отправка...' : 'Отправить тест в группу / чат'}
                </button>
              </div>
            </form>
          </section>

          {/* Auth & Security */}
          <section
            aria-label="Логин и пароль"
            className="p-lg rounded-md border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-lowest dark:bg-dark-surface-container-low flex flex-col gap-md"
          >
            <h2 className="font-headline text-headline-md">Учётная запись</h2>
            <form onSubmit={handleUpdateCredentials} className="flex flex-col gap-md">
              <div className="grid grid-cols-1 sm:grid-cols-3 gap-md">
                <div className="flex flex-col gap-xs">
                  <label htmlFor="set-login" className="font-label text-label-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
                    Логин
                  </label>
                  <input
                    id="set-login"
                    type="text"
                    required
                    value={loginInput}
                    onChange={(e) => setLoginInput(e.target.value)}
                    className="h-9 px-sm rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container font-mono text-mono-sm focus:ring-0"
                  />
                </div>
                <div className="flex flex-col gap-xs">
                  <label htmlFor="set-cur-pass" className="font-label text-label-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
                    Текущий пароль *
                  </label>
                  <input
                    id="set-cur-pass"
                    type="password"
                    required
                    value={currentPassword}
                    onChange={(e) => setCurrentPassword(e.target.value)}
                    className="h-9 px-sm rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container font-mono text-mono-sm focus:ring-0"
                  />
                </div>
                <div className="flex flex-col gap-xs">
                  <label htmlFor="set-pass" className="font-label text-label-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
                    Новый пароль
                  </label>
                  <input
                    id="set-pass"
                    type="password"
                    placeholder="••••••••"
                    value={newPassword}
                    onChange={(e) => setNewPassword(e.target.value)}
                    className="h-9 px-sm rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container font-mono text-mono-sm focus:ring-0"
                  />
                </div>
              </div>
              <div className="flex flex-wrap items-center gap-sm">
                <button
                  type="submit"
                  className="self-start h-9 px-lg rounded bg-light-primary text-light-on-primary dark:bg-dark-primary dark:text-dark-on-primary font-label text-label-sm"
                >
                  Обновить доступ
                </button>
                <button
                  type="button"
                  onClick={() => setLogoutConfirmOpen(true)}
                  className="h-9 px-md rounded border border-light-error text-light-error dark:border-dark-error dark:text-dark-error font-label text-label-sm hover:bg-light-error-container/30 dark:hover:bg-dark-error-container/30"
                >
                  Выйти из системы
                </button>
              </div>
            </form>
          </section>
          </div>

          {/* Right Column: Reminders + SQLite Backups & Export */}
          <div className="flex flex-col gap-lg">
            {profiles.length > 0 && (
              <section
                aria-label="Напоминания о работах по профилям"
                className="p-lg rounded-md border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-lowest dark:bg-dark-surface-container-low flex flex-col gap-md"
              >
                <div>
                  <h2 className="font-headline text-headline-md">Напоминания по профилям</h2>
                  <p className="font-body text-body-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
                    Приходят в Telegram только в выбранные рабочие дни, если за день нет записей.
                  </p>
                </div>
                <div className="flex flex-col gap-xs">
                  {profiles.map((p) => {
                    const tracksWork = p.settings.enabled_sections.timesheet || p.settings.accounting_model.track_works;
                    const enabled = Boolean(p.settings.payment_rules.work_remind_enabled);
                    const timeStr = p.settings.payment_rules.work_remind_time || '19:00';
                    return (
                      <div
                        key={p.id}
                        className="p-sm rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container flex items-center justify-between gap-sm"
                      >
                        <div className="min-w-0 flex-1">
                          <div className="font-title text-label-lg truncate">{p.name}</div>
                          {tracksWork ? (
                            <button
                              type="button"
                              onClick={() => openEditProfile(p, 'schedule')}
                              className="inline-flex items-center gap-xs font-body text-body-sm text-light-primary dark:text-dark-primary hover:underline text-left"
                            >
                              <span>{formatWorkdaysLabel(p.settings.payment_rules.workdays_mask)} · {timeStr}</span>
                              <span className="material-symbols-outlined text-[14px]" aria-hidden="true">edit</span>
                            </button>
                          ) : (
                            <div className="font-body text-body-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
                              Учёт работ отключён
                            </div>
                          )}
                        </div>
                        <div className="flex items-center justify-end shrink-0">
                          {tracksWork && (
                            <button
                              type="button"
                              role="switch"
                              aria-checked={enabled}
                              aria-label={`Напоминания для ${p.name}`}
                              onClick={() => void handleToggleProfileReminder(p, !enabled)}
                              className={`relative inline-flex h-6 w-11 shrink-0 cursor-pointer items-center rounded-full border transition-colors duration-state-change focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-light-primary dark:focus-visible:ring-dark-primary ${
                                enabled
                                  ? 'border-light-primary bg-light-primary dark:border-dark-primary dark:bg-dark-primary'
                                  : 'border-light-outline-variant bg-light-surface-container-highest dark:border-dark-outline-variant dark:bg-dark-surface-container-highest'
                              }`}
                            >
                              <span
                                className={`pointer-events-none inline-block h-4 w-4 rounded-full transition-transform duration-state-change ${
                                  enabled
                                    ? 'translate-x-6 bg-light-on-primary dark:bg-dark-on-primary'
                                    : 'translate-x-1 bg-light-on-surface-variant dark:bg-dark-on-surface-variant'
                                }`}
                              />
                            </button>
                          )}
                        </div>
                      </div>
                    );
                  })}
                </div>
              </section>
            )}

          {/* SQLite Backup & Export */}
          <section
            aria-label="Резервное копирование SQLite"
            className="p-lg rounded-md border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-lowest dark:bg-dark-surface-container-low flex flex-col gap-md"
          >
            <h2 className="font-headline text-headline-md">База данных SQLite и бэкапы</h2>
            <p className="font-body text-body-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
              Единая локальная база SQLite ({formatBytes(settingsView?.db_size_bytes ?? 0)}).
              {settingsView?.last_backup_at ? ` Последний бэкап: ${settingsView.last_backup_at.slice(0, 16).replace('T', ' ')} UTC.` : ''}
            </p>
            <div className="flex flex-wrap items-center gap-sm">
              <a
                href="/api/backup/sqlite"
                className="inline-flex items-center h-9 px-md rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container font-label text-label-sm hover:bg-light-surface-container-high dark:hover:bg-dark-surface-container-high"
              >
                Скачать SQLite (.db)
              </a>
              <a
                href={`/api/export/csv?month=${encodeURIComponent(selectedMonth)}`}
                className="inline-flex items-center h-9 px-md rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container font-label text-label-sm hover:bg-light-surface-container-high dark:hover:bg-dark-surface-container-high"
              >
                Экспорт отчёта (CSV)
              </a>
              <button
                type="button"
                onClick={async () => {
                  try {
                    const list = await api.runBackup();
                    setBackups(list);
                    await refreshShell();
                    notify('Локальный снимок SQLite создан');
                  } catch (e2) {
                    notifyErr(e2);
                  }
                }}
                className="inline-flex items-center h-9 px-md rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container font-label text-label-sm hover:bg-light-surface-container-high dark:hover:bg-dark-surface-container-high"
              >
                Создать снимок сейчас
              </button>
            </div>

            {/* Rotating SQLite Backup to Telegram Topic */}
            <form onSubmit={handleSaveTelegram} className="p-md rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container flex flex-col gap-sm">
              <label className="flex items-center gap-sm cursor-pointer">
                <input
                  type="checkbox"
                  checked={backupEnabled}
                  onChange={(e) => setBackupEnabled(e.target.checked)}
                  className="rounded border-light-outline text-light-primary focus:ring-0"
                />
                <span className="font-label text-label-md">
                  Автоотправка SQLite в Telegram
                </span>
              </label>

              <div className="flex flex-wrap items-center gap-xs">
                <span className="font-label text-label-sm text-light-on-surface-variant dark:text-dark-on-surface-variant mr-xs">
                  Дни:
                </span>
                {(
                  [
                    [1, 'Пн'],
                    [2, 'Вт'],
                    [3, 'Ср'],
                    [4, 'Чт'],
                    [5, 'Пт'],
                    [6, 'Сб'],
                    [7, 'Вс'],
                  ] as const
                ).map(([dayNum, label]) => {
                  const active = backupDays.includes(dayNum);
                  return (
                    <button
                      key={dayNum}
                      type="button"
                      onClick={() => toggleBackupDay(dayNum)}
                      className={`px-sm h-7 rounded-sm font-label text-label-sm border transition-colors ${
                        active
                          ? 'border-light-primary bg-light-primary text-light-on-primary dark:border-dark-primary dark:bg-dark-primary dark:text-dark-on-primary'
                          : 'border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-lowest dark:bg-dark-surface-container-low'
                      }`}
                    >
                      {label}
                    </button>
                  );
                })}
              </div>

              <div className="grid grid-cols-1 sm:grid-cols-2 gap-sm">
                <div className="flex flex-col gap-xs">
                  <label className="font-label text-label-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
                    Время отправки
                  </label>
                  <input
                    type="time"
                    value={backupTime}
                    onChange={(e) => setBackupTime(e.target.value)}
                    className="h-9 px-sm rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-lowest dark:bg-dark-surface-container-low font-mono text-mono-sm focus:ring-0"
                  />
                </div>
                <div className="flex flex-col gap-xs">
                  <label className="font-label text-label-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
                    Сообщений в ротации (слотов)
                  </label>
                  <input
                    type="number"
                    min="1"
                    max="10"
                    value={backupSlots}
                    onChange={(e) => setBackupSlots(Math.max(1, Math.min(10, Number(e.target.value) || 3)))}
                    className="h-9 px-sm rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-lowest dark:bg-dark-surface-container-low font-mono text-mono-sm focus:ring-0"
                  />
                </div>
              </div>

              <p className="font-body text-body-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
                Перезаписывает по кругу {backupSlots} сообщений.
                {settingsView?.telegram_backup_state?.last_sent_at && (
                  <> Последний: {new Date(settingsView.telegram_backup_state.last_sent_at).toLocaleString('ru-RU')} (слот {(settingsView.telegram_backup_state.next_slot ?? 0) + 1}/{backupSlots})</>
                )}
              </p>
              {settingsView?.telegram_backup_state?.last_error && (
                <p className="font-body text-body-sm text-light-error dark:text-dark-error">
                  Ошибка авто-бэкапа: {settingsView.telegram_backup_state.last_error}
                </p>
              )}
              <div className="flex flex-wrap items-center gap-sm">
                <button
                  type="submit"
                  className="h-8 px-md rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-lowest dark:bg-dark-surface-container-low font-label text-label-sm"
                >
                  Сохранить расписание
                </button>
                <button
                  type="button"
                  disabled={sendingBackupTg || (!notifyChatId.trim() && !tgLink?.linked)}
                  onClick={handleSendBackupToTelegram}
                  className="h-8 px-md rounded border border-light-outline-variant dark:border-dark-outline-variant font-label text-label-sm disabled:opacity-50"
                >
                  {sendingBackupTg ? 'Отправка...' : 'Отправить в Telegram сейчас'}
                </button>
              </div>
            </form>

            {backups.length > 0 && (
              <div className="pt-sm border-t border-light-outline-variant dark:border-dark-outline-variant flex flex-col gap-xs">
                <span className="font-label text-label-sm uppercase text-light-on-surface-variant dark:text-dark-on-surface-variant">
                  Локальные авто-бэкапы ({backups.length})
                </span>
                {backups.slice(0, 5).map((b) => (
                  <div key={b.name} className="flex items-center justify-between font-mono text-mono-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
                    <span>{b.name}</span>
                    <span>{formatBytes(b.size_bytes)}</span>
                  </div>
                ))}
              </div>
            )}
          </section>
          </div>
        </div>
        <footer className="pt-sm text-center font-body text-body-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
          Obol v1.0.0 · AVPdev · Software Development &amp; Automation ·{' '}
          <a
            href="https://avpdev.com/"
            target="_blank"
            rel="noopener noreferrer"
            className="text-light-primary dark:text-dark-primary hover:underline"
          >
            avpdev.com
          </a>
        </footer>
        </>
        )}
      </main>

      {/* Profile Configuration Modal */}
      <Modal
        open={profModalOpen}
        onClose={closeProfileModal}
        title={editingProf ? `Настройка профиля: ${editingProf.name}` : 'Новый рабочий профиль'}
        maxWidthClass="max-w-2xl"
        panelClassName="h-[min(82dvh,640px)] overflow-hidden"
      >
        <form onSubmit={handleSaveProfile} className="flex-1 min-h-0 flex flex-col gap-md">
          {/* Profile Modal Tabs */}
          <div role="tablist" aria-label="Вкладки настройки профиля" className="shrink-0 flex flex-wrap gap-xs border-b border-light-outline-variant dark:border-dark-outline-variant pb-sm">
            {(
              [
                ['general', 'Основное и разделы'],
                ['salary', 'Оклад, аванс и выплаты'],
                ['schedule', 'График и напоминания'],
              ] as const
            ).map(([tabId, label]) => (
              <button
                key={tabId}
                type="button"
                role="tab"
                aria-selected={profTab === tabId}
                onClick={() => setProfTab(tabId)}
                className={`h-8 px-md rounded font-label text-label-sm transition-colors ${
                  profTab === tabId
                    ? 'bg-light-primary text-light-on-primary dark:bg-dark-primary dark:text-dark-on-primary'
                    : 'bg-light-surface-container-low dark:bg-dark-surface-container text-light-on-surface-variant dark:text-dark-on-surface-variant hover:bg-light-surface-container-high dark:hover:bg-dark-surface-container-high'
                }`}
              >
                {label}
              </button>
            ))}
          </div>

          <div className="flex-1 min-h-0 overflow-y-auto pr-xs flex flex-col gap-md">

          {profTab === 'general' && (
            <div className="flex flex-col gap-md">
              <div className="grid grid-cols-1 sm:grid-cols-2 gap-md">
                <div className="flex flex-col gap-xs">
                  <label className="font-label text-label-sm">Название профиля *</label>
                  <input
                    type="text"
                    required
                    placeholder="Например: Основная работа / IT / Подработка"
                    value={profName}
                    onChange={(e) => setProfName(e.target.value)}
                    className="h-9 px-sm rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container font-body text-body-md focus:ring-0"
                  />
                </div>
                <div className="flex flex-col gap-xs">
                  <label className="font-label text-label-sm">Профессия / должность (необязательно)</label>
                  <input
                    type="text"
                    placeholder="Например: Инженер, Разработчик, Монтажник"
                    value={profType}
                    onChange={(e) => setProfType(e.target.value)}
                    className="h-9 px-sm rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container font-body text-body-sm focus:ring-0"
                  />
                </div>
              </div>

              <div className="grid grid-cols-1 sm:grid-cols-3 gap-md">
                <div className="sm:col-span-2 flex flex-col gap-xs">
                  <label className="font-label text-label-sm">Организация / заметка (необязательно)</label>
                  <input
                    type="text"
                    placeholder="Например: ООО «Вектор» или ИП Иванов"
                    value={profDesc}
                    onChange={(e) => setProfDesc(e.target.value)}
                    className="h-9 px-sm rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container font-body text-body-sm focus:ring-0"
                  />
                </div>
                <div className="flex flex-col gap-xs">
                  <label className="font-label text-label-sm">Валюта профиля</label>
                  <CurrencySelect
                    value={profSettings.payment_rules.currency}
                    onChange={(code) =>
                      setProfSettings((prev) => ({
                        ...prev,
                        payment_rules: { ...prev.payment_rules, currency: code },
                      }))
                    }
                  />
                </div>
              </div>

              <label className="flex items-center gap-sm cursor-pointer">
                <input
                  type="checkbox"
                  checked={Boolean(profSettings.payment_rules.multi_currency)}
                  onChange={(e) =>
                    setProfSettings((prev) => ({
                      ...prev,
                      payment_rules: { ...prev.payment_rules, multi_currency: e.target.checked },
                    }))
                  }
                  className="rounded border-light-outline text-light-primary focus:ring-0"
                />
                <span className="font-body text-body-sm">
                  Мультивалютный профиль (можно выбирать валюту в заказах, работах и тарифах)
                </span>
              </label>

              {/* Simple Profile Mode Selector */}
              <div className="p-md rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container flex flex-col gap-sm">
                <span className="font-label text-label-sm uppercase text-light-on-surface-variant dark:text-dark-on-surface-variant">
                  Режим работы профиля
                </span>
                <div className="grid grid-cols-1 sm:grid-cols-3 gap-sm">
                  {(
                    [
                      {
                        id: 'salary',
                        title: 'Только оклад',
                        desc: 'Оклад, аванс и график работы',
                        active: profSettings.payment_rules.has_fixed_salary && !profSettings.enabled_sections.timesheet && !profSettings.enabled_sections.orders,
                        apply: (prev: ProfileSettings): ProfileSettings => ({
                          ...prev,
                          enabled_sections: { ...prev.enabled_sections, dashboard: true, accruals: true, orders: false, timesheet: false, work_history: false, catalog: false },
                          accounting_model: { ...prev.accounting_model, track_works: false, track_trips_objects: false, track_quantity_units: false, track_tariffs: false, track_orders: false, track_clients: false, track_deadlines: false, track_order_price: false, track_additional_accruals: true, fixed_payment_mode: true },
                          payment_rules: { ...prev.payment_rules, has_fixed_salary: true, show_salary: true, salary_counted: true },
                        }),
                      },
                      {
                        id: 'piecework',
                        title: 'Сдельная / Заказы',
                        desc: 'Работы, заказы, клиенты и тарифы',
                        active: !profSettings.payment_rules.has_fixed_salary && (profSettings.enabled_sections.timesheet || profSettings.enabled_sections.orders),
                        apply: (prev: ProfileSettings): ProfileSettings => ({
                          ...prev,
                          enabled_sections: { ...prev.enabled_sections, dashboard: true, accruals: true, orders: true, timesheet: true, work_history: true, catalog: true },
                          accounting_model: { ...prev.accounting_model, track_works: true, track_trips_objects: true, track_quantity_units: true, track_tariffs: true, track_orders: true, track_clients: true, track_deadlines: true, track_order_price: true, track_additional_accruals: true, fixed_payment_mode: false },
                          payment_rules: { ...prev.payment_rules, has_fixed_salary: false },
                        }),
                      },
                      {
                        id: 'mixed',
                        title: 'Оклад + работы',
                        desc: 'Фиксированный оклад и подработки/заказы',
                        active: profSettings.payment_rules.has_fixed_salary && (profSettings.enabled_sections.timesheet || profSettings.enabled_sections.orders),
                        apply: (prev: ProfileSettings): ProfileSettings => ({
                          ...prev,
                          enabled_sections: { ...prev.enabled_sections, dashboard: true, accruals: true, orders: true, timesheet: true, work_history: true, catalog: true },
                          accounting_model: { ...prev.accounting_model, track_works: true, track_trips_objects: true, track_quantity_units: true, track_tariffs: true, track_orders: true, track_clients: true, track_deadlines: true, track_order_price: true, track_additional_accruals: true, fixed_payment_mode: false },
                          payment_rules: { ...prev.payment_rules, has_fixed_salary: true, show_salary: true, salary_counted: true },
                        }),
                      },
                    ] as const
                  ).map((mode) => (
                    <button
                      key={mode.id}
                      type="button"
                      onClick={() => setProfSettings((prev) => mode.apply(prev))}
                      className={`p-sm rounded border text-left transition-colors ${
                        mode.active
                          ? 'border-light-primary bg-light-primary-container/30 dark:border-dark-primary dark:bg-dark-primary-container/30'
                          : 'border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-lowest dark:bg-dark-surface-container-low hover:bg-light-surface-container-high dark:hover:bg-dark-surface-container-high'
                      }`}
                    >
                      <div className="font-title text-label-lg">{mode.title}</div>
                      <div className="font-body text-body-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">{mode.desc}</div>
                    </button>
                  ))}
                </div>
              </div>

              <details className="p-md rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container">
                <summary className="cursor-pointer font-label text-label-sm uppercase text-light-on-surface-variant dark:text-dark-on-surface-variant">
                  Тонкая настройка разделов и учёта
                </summary>
                <div className="mt-sm grid grid-cols-1 sm:grid-cols-2 gap-md">
                  <div className="flex flex-col gap-xs">
                    <span className="font-label text-label-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
                      Разделы меню
                    </span>
                    {(
                      [
                        ['orders', 'Заказы'],
                        ['timesheet', 'Работы'],
                        ['accruals', 'Выплаты'],
                        ['catalog', 'Услуги'],
                      ] as const
                    ).map(([key, label]) => (
                      <label key={key} className="flex items-center gap-sm cursor-pointer">
                        <input
                          type="checkbox"
                          checked={profSettings.enabled_sections[key]}
                          onChange={(e) =>
                            setProfSettings((prev) => ({
                              ...prev,
                              enabled_sections: {
                                ...prev.enabled_sections,
                                [key]: e.target.checked,
                                ...(key === 'timesheet' ? { work_history: e.target.checked } : {}),
                              },
                            }))
                          }
                          className="rounded border-light-outline text-light-primary focus:ring-0"
                        />
                        <span className="font-body text-body-sm">{label}</span>
                      </label>
                    ))}
                  </div>

                  <div className="flex flex-col gap-xs">
                    <span className="font-label text-label-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
                      Детали учёта
                    </span>
                    {(
                      [
                        ['track_works', 'Учёт выполненных работ'],
                        ['track_trips_objects', 'Выезды и объекты'],
                        ['track_quantity_units', 'Количество и ед. измерения'],
                        ['track_tariffs', 'Тарифы за операции'],
                        ['track_orders', 'Заказы и заявки'],
                        ['track_clients', 'Клиенты и контакты'],
                        ['track_deadlines', 'Контроль дедлайнов'],
                        ['track_order_price', 'Стоимость заказа'],
                      ] as const
                    ).map(([key, label]) => (
                      <label key={key} className="flex items-center gap-sm cursor-pointer">
                        <input
                          type="checkbox"
                          checked={profSettings.accounting_model[key]}
                          onChange={(e) =>
                            setProfSettings((prev) => ({
                              ...prev,
                              accounting_model: { ...prev.accounting_model, [key]: e.target.checked },
                            }))
                          }
                          className="rounded border-light-outline text-light-primary focus:ring-0"
                        />
                        <span className="font-body text-body-sm">{label}</span>
                      </label>
                    ))}
                  </div>
                </div>
              </details>

            </div>
          )}

          {profTab === 'salary' && (
            <div className="flex flex-col gap-md">
              <div className="p-md rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container flex flex-col gap-sm">
                <label className="flex items-center gap-sm cursor-pointer">
                  <input
                    type="checkbox"
                    checked={profSettings.payment_rules.has_fixed_salary}
                    onChange={(e) =>
                      setProfSettings((prev) => ({
                        ...prev,
                        payment_rules: { ...prev.payment_rules, has_fixed_salary: e.target.checked },
                      }))
                    }
                    className="rounded border-light-outline text-light-primary focus:ring-0"
                  />
                  <span className="font-title text-label-lg">Используется фиксированный оклад</span>
                </label>

                {profSettings.payment_rules.has_fixed_salary && (
                  <div className="pt-sm border-t border-light-outline-variant dark:border-dark-outline-variant flex flex-col gap-md">
                    <div className="grid grid-cols-1 sm:grid-cols-2 gap-md items-end">
                      <div className="flex flex-col gap-xs">
                        <label className="font-label text-label-sm">
                          Базовый ежемесячный оклад ({currencySymbol(profSettings.payment_rules.currency || 'BYN')})
                        </label>
                        <input
                          type="number"
                          step="0.01"
                          min="0"
                          value={profBaseSalary}
                          onChange={(e) => setProfBaseSalary(e.target.value)}
                          className="h-9 px-sm rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-lowest dark:bg-dark-surface-container-low font-mono text-mono-sm focus:ring-0"
                        />
                      </div>
                      <label className="flex items-center gap-sm cursor-pointer h-9">
                        <input
                          type="checkbox"
                          checked={profAutoAccrue}
                          onChange={(e) => setProfAutoAccrue(e.target.checked)}
                          className="rounded border-light-outline text-light-primary focus:ring-0"
                        />
                        <span className="font-body text-body-sm">Автоматически начислять каждый месяц</span>
                      </label>
                    </div>

                    <div className="flex flex-wrap gap-md">
                      {(
                        [
                          ['show_salary', 'Отображать оклад'],
                          ['salary_counted', 'Учитывать оклад в итогах'],
                        ] as const
                      ).map(([key, label]) => (
                        <label key={key} className="flex items-center gap-sm cursor-pointer">
                          <input
                            type="checkbox"
                            checked={profSettings.payment_rules[key]}
                            onChange={(e) =>
                              setProfSettings((prev) => ({
                                ...prev,
                                payment_rules: { ...prev.payment_rules, [key]: e.target.checked },
                              }))
                            }
                            className="rounded border-light-outline text-light-primary focus:ring-0"
                          />
                          <span className="font-body text-body-sm">{label}</span>
                        </label>
                      ))}
                    </div>
                  </div>
                )}
              </div>

              {profSettings.payment_rules.has_fixed_salary && (
                <div className="p-md rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container flex flex-col gap-sm">
                  <span className="font-label text-label-sm uppercase text-light-on-surface-variant dark:text-dark-on-surface-variant">
                    Аванс и дни выплат
                  </span>
                  <div className="grid grid-cols-1 sm:grid-cols-2 gap-md items-end">
                    <div className="flex flex-col gap-xs">
                      <label className="font-label text-label-sm">День аванса (1–31, 0 = нет)</label>
                      <input
                        type="number"
                        min={0}
                        max={31}
                        value={profSettings.payment_rules.advance_day ?? 0}
                        onChange={(e) => setProfSettings((prev) => ({ ...prev, payment_rules: { ...prev.payment_rules, advance_day: Number(e.target.value) || 0 } }))}
                        className="h-9 px-sm rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-lowest dark:bg-dark-surface-container-low font-mono text-mono-sm focus:ring-0"
                      />
                    </div>
                    <div className="flex flex-col gap-xs">
                      <label className="font-label text-label-sm">
                        Сумма аванса ({currencySymbol(profSettings.payment_rules.currency || 'BYN')})
                      </label>
                      <input
                        type="number"
                        min={0}
                        step="0.01"
                        value={profSettings.payment_rules.advance_amount ?? 0}
                        onChange={(e) => setProfSettings((prev) => ({ ...prev, payment_rules: { ...prev.payment_rules, advance_amount: Number(e.target.value) || 0 } }))}
                        className="h-9 px-sm rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-lowest dark:bg-dark-surface-container-low font-mono text-mono-sm focus:ring-0"
                      />
                    </div>
                    <div className="flex flex-col gap-xs">
                      <label className="font-label text-label-sm">День основной ЗП (след. мес., 1–31)</label>
                      <input
                        type="number"
                        min={0}
                        max={31}
                        value={profSettings.payment_rules.salary_pay_day ?? 0}
                        onChange={(e) => setProfSettings((prev) => ({ ...prev, payment_rules: { ...prev.payment_rules, salary_pay_day: Number(e.target.value) || 0 } }))}
                        className="h-9 px-sm rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-lowest dark:bg-dark-surface-container-low font-mono text-mono-sm focus:ring-0"
                      />
                    </div>
                    <div className="flex flex-col gap-xs">
                      <label className="font-label text-label-sm">Дата начала работы (необязательно)</label>
                      <input
                        type="date"
                        value={profSettings.payment_rules.salary_start_date || ''}
                        onChange={(e) => setProfSettings((prev) => ({ ...prev, payment_rules: { ...prev.payment_rules, salary_start_date: e.target.value } }))}
                        className="h-9 px-sm rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-lowest dark:bg-dark-surface-container-low font-mono text-mono-sm focus:ring-0"
                      />
                    </div>
                  </div>
                  <label className="flex items-center gap-sm cursor-pointer pt-xs">
                    <input
                      type="checkbox"
                      checked={Boolean(profSettings.payment_rules.advance_next_month)}
                      onChange={(e) =>
                        setProfSettings((prev) => ({
                          ...prev,
                          payment_rules: { ...prev.payment_rules, advance_next_month: e.target.checked },
                        }))
                      }
                      className="rounded border-light-outline text-light-primary focus:ring-0"
                    />
                    <span className="font-body text-body-sm">
                      Аванс за месяц выплачивается в следующем месяце (например, за декабрь — в январе перед ЗП)
                    </span>
                  </label>
                </div>
              )}

              <p className="font-body text-body-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
                Разовые премии, доплаты или корректировку оклада за конкретный месяц добавляйте на странице «Начисления».
              </p>
            </div>
          )}

          {profTab === 'schedule' && (
            <div className="flex flex-col gap-md">
              {/* Workdays & Daily Work Reminder (available for all profiles) */}
              <div className="p-md rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container flex flex-col gap-sm">
                <span className="font-label text-label-sm uppercase text-light-on-surface-variant dark:text-dark-on-surface-variant">
                  Рабочая неделя и напоминания
                </span>
                <div className="flex flex-col gap-xs">
                  <span className="font-label text-label-sm">Рабочие дни недели (напоминания приходят только в эти дни)</span>
                  <div className="flex flex-wrap gap-xs">
                    {['Пн', 'Вт', 'Ср', 'Чт', 'Пт', 'Сб', 'Вс'].map((d, i) => {
                      const mask = (profSettings.payment_rules.workdays_mask || '0000000').padEnd(7, '0');
                      const on = mask[i] === '1';
                      return (
                        <button
                          key={d}
                          type="button"
                          onClick={() => {
                            const next = mask.split('');
                            next[i] = on ? '0' : '1';
                            setProfSettings((prev) => ({ ...prev, payment_rules: { ...prev.payment_rules, workdays_mask: next.join('') } }));
                          }}
                          className={`h-8 px-sm rounded-sm border font-label text-label-sm ${
                            on
                              ? 'border-light-primary bg-light-primary text-light-on-primary dark:border-dark-primary dark:bg-dark-primary dark:text-dark-on-primary'
                              : 'border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-lowest dark:bg-dark-surface-container-low'
                          }`}
                        >
                          {d}
                        </button>
                      );
                    })}
                  </div>
                </div>

                {(profSettings.enabled_sections.timesheet || profSettings.accounting_model.track_works) && (
                  <div className="pt-sm border-t border-light-outline-variant dark:border-dark-outline-variant flex flex-wrap items-center justify-between gap-md">
                    <label className="flex items-center gap-sm cursor-pointer">
                      <input
                        type="checkbox"
                        checked={Boolean(profSettings.payment_rules.work_remind_enabled)}
                        onChange={(e) =>
                          setProfSettings((prev) => ({
                            ...prev,
                            payment_rules: {
                              ...prev.payment_rules,
                              work_remind_enabled: e.target.checked,
                              workdays_mask: prev.payment_rules.workdays_mask || '1111100',
                            },
                          }))
                        }
                        className="rounded border-light-outline text-light-primary focus:ring-0"
                      />
                      <span className="font-body text-body-sm">Напоминать в Telegram, если за день не записана работа</span>
                    </label>
                    {profSettings.payment_rules.work_remind_enabled && (
                      <div className="flex items-center gap-xs">
                        <label className="font-label text-label-sm">Время</label>
                        <input
                          type="time"
                          value={profSettings.payment_rules.work_remind_time || '19:00'}
                          onChange={(e) =>
                            setProfSettings((prev) => ({
                              ...prev,
                              payment_rules: { ...prev.payment_rules, work_remind_time: e.target.value },
                            }))
                          }
                          className="h-8 px-sm rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-lowest dark:bg-dark-surface-container-low font-mono text-mono-sm focus:ring-0"
                        />
                      </div>
                    )}
                  </div>
                )}
              </div>

              {profSettings.payment_rules.has_fixed_salary && (
                <>
                  <div className="p-md rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container flex flex-col gap-sm">
                    <span className="font-label text-label-sm uppercase text-light-on-surface-variant dark:text-dark-on-surface-variant">
                      Табель и коэффициенты оклада
                    </span>
                    <div className="grid grid-cols-1 sm:grid-cols-2 gap-sm">
                      {(
                        [
                          ['use_attendance_calendar', 'Считать оклад по отработанным дням'],
                          ['use_production_calendar', 'Праздники и переносы РБ'],
                        ] as const
                      ).map(([key, label]) => (
                        <label key={key} className="flex items-center gap-sm cursor-pointer">
                          <input
                            type="checkbox"
                            checked={profSettings.payment_rules[key]}
                            onChange={(e) =>
                              setProfSettings((prev) => ({
                                ...prev,
                                payment_rules: { ...prev.payment_rules, [key]: e.target.checked },
                              }))
                            }
                            className="rounded border-light-outline text-light-primary focus:ring-0"
                          />
                          <span className="font-body text-body-sm">{label}</span>
                        </label>
                      ))}
                    </div>

                    <div className="grid grid-cols-1 sm:grid-cols-3 gap-md pt-xs">
                      <div className="flex flex-col gap-xs">
                        <label className="font-label text-label-sm">Больничный, % оплаты</label>
                        <input type="number" min="0" max="100" step="1" value={profSettings.payment_rules.sick_pay_percent}
                          onChange={(e) => setProfSettings((prev) => ({ ...prev, payment_rules: { ...prev.payment_rules, sick_pay_percent: Number(e.target.value) || 0 } }))}
                          className="h-9 px-sm rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-lowest dark:bg-dark-surface-container-low font-mono text-mono-sm focus:ring-0" />
                      </div>
                      <div className="flex flex-col gap-xs">
                        <label className="font-label text-label-sm">Учёба от работы, %</label>
                        <input type="number" min="0" max="100" step="1" value={profSettings.payment_rules.study_pay_percent}
                          onChange={(e) => setProfSettings((prev) => ({ ...prev, payment_rules: { ...prev.payment_rules, study_pay_percent: Number(e.target.value) || 0 } }))}
                          className="h-9 px-sm rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-lowest dark:bg-dark-surface-container-low font-mono text-mono-sm focus:ring-0" />
                      </div>
                      <div className="flex flex-col gap-xs">
                        <label className="font-label text-label-sm">Доп. смена, %</label>
                        <input type="number" min="0" max="300" step="1" value={profSettings.payment_rules.extra_pay_percent}
                          onChange={(e) => setProfSettings((prev) => ({ ...prev, payment_rules: { ...prev.payment_rules, extra_pay_percent: Number(e.target.value) || 0 } }))}
                          className="h-9 px-sm rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-lowest dark:bg-dark-surface-container-low font-mono text-mono-sm focus:ring-0" />
                      </div>
                    </div>
                  </div>

                  <div className="p-md rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container flex flex-col gap-sm">
                    <label className="flex items-center gap-sm cursor-pointer">
                      <input
                        type="checkbox"
                        checked={profSettings.payment_rules.telegram_poll_enabled}
                        onChange={(e) =>
                          setProfSettings((prev) => ({
                            ...prev,
                            payment_rules: { ...prev.payment_rules, telegram_poll_enabled: e.target.checked },
                          }))
                        }
                        className="rounded border-light-outline text-light-primary focus:ring-0"
                      />
                      <span className="font-body text-body-sm">Напоминание-опрос по окладу в Telegram</span>
                    </label>
                    {profSettings.payment_rules.telegram_poll_enabled && (
                      <div className="grid grid-cols-1 sm:grid-cols-3 gap-md">
                        <div className="flex flex-col gap-xs">
                          <label className="font-label text-label-sm">Периодичность</label>
                          <select value={profSettings.payment_rules.telegram_poll_mode}
                            onChange={(e) => setProfSettings((prev) => ({ ...prev, payment_rules: { ...prev.payment_rules, telegram_poll_mode: e.target.value } }))}
                            className="h-9 px-sm rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-lowest dark:bg-dark-surface-container-low font-body text-body-sm focus:ring-0">
                            <option value="weekly">Каждую неделю</option>
                            <option value="monthly">В конце месяца</option>
                          </select>
                        </div>
                        {profSettings.payment_rules.telegram_poll_mode !== 'monthly' && (
                          <div className="flex flex-col gap-xs">
                            <label className="font-label text-label-sm">День недели</label>
                            <select value={profSettings.payment_rules.telegram_poll_weekday}
                              onChange={(e) => setProfSettings((prev) => ({ ...prev, payment_rules: { ...prev.payment_rules, telegram_poll_weekday: Number(e.target.value) } }))}
                              className="h-9 px-sm rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-lowest dark:bg-dark-surface-container-low font-body text-body-sm focus:ring-0">
                              {['Понедельник','Вторник','Среда','Четверг','Пятница','Суббота','Воскресенье'].map((d, i) => (
                                <option key={d} value={i + 1}>{d}</option>
                              ))}
                            </select>
                          </div>
                        )}
                        <div className="flex flex-col gap-xs">
                          <label className="font-label text-label-sm">Время</label>
                          <input type="time" value={profSettings.payment_rules.telegram_poll_time || '19:00'}
                            onChange={(e) => setProfSettings((prev) => ({ ...prev, payment_rules: { ...prev.payment_rules, telegram_poll_time: e.target.value } }))}
                            className="h-9 px-sm rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-lowest dark:bg-dark-surface-container-low font-mono text-mono-sm focus:ring-0" />
                        </div>
                      </div>
                    )}
                  </div>
                </>
              )}
            </div>
          )}

          </div>

          <div className="shrink-0 flex items-center justify-between gap-md pt-sm border-t border-light-outline-variant dark:border-dark-outline-variant">
            {editingProf ? (
              <button
                type="button"
                onClick={() => handleDeleteProfile(editingProf.id)}
                className="px-md h-9 rounded border border-light-error text-light-error dark:border-dark-error dark:text-dark-error font-label text-label-sm"
              >
                Удалить профиль
              </button>
            ) : (
              <span />
            )}
            <div className="flex items-center gap-sm">
              <button
                type="button"
                onClick={closeProfileModal}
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
          </div>
        </form>
      </Modal>
      {/* Logout Confirmation Modal */}
      <Modal
        open={logoutConfirmOpen}
        onClose={() => setLogoutConfirmOpen(false)}
        title="Выйти из системы?"
        maxWidthClass="max-w-sm"
      >
        <div className="flex flex-col gap-md">
          <p className="font-body text-body-md text-light-on-surface-variant dark:text-dark-on-surface-variant">
            Вы действительно хотите завершить текущую сессию? Для повторного входа понадобится логин и пароль.
          </p>
          <div className="flex justify-end gap-sm">
            <button
              type="button"
              onClick={() => setLogoutConfirmOpen(false)}
              className="px-md h-9 rounded border border-light-outline-variant dark:border-dark-outline-variant font-label text-label-sm"
            >
              Отмена
            </button>
            <button
              type="button"
              onClick={() => {
                setLogoutConfirmOpen(false);
                void handleLogout();
              }}
              className="px-lg h-9 rounded bg-light-error text-light-on-error dark:bg-dark-error dark:text-dark-on-error font-label text-label-lg"
            >
              Выйти
            </button>
          </div>
        </div>
      </Modal>
    </>
  );
};
