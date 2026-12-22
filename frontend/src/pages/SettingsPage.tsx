import React, { useCallback, useEffect, useState } from 'react';
import { api, BackupItem, Profile, ProfileSettings, ProfileSalaryState } from '../api/client';
import { Modal } from '../components/Modal';
import { ThemeTabs } from '../components/ThemeTabs';
import { BackupsSection } from '../components/settings/BackupsSection';
import { CalendarSection } from '../components/settings/CalendarSection';
import { ProfileEditModal } from '../components/settings/ProfileEditModal';
import { ProfilesSection } from '../components/settings/ProfilesSection';
import { emptyProfileSettings, formatWorkdaysLabel } from '../components/settings/settingsHelpers';
import { TelegramSection } from '../components/settings/TelegramSection';
import { NavPage, ProfileSettingsTab, useApp } from '../context/AppContext';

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
  const [archivedProfiles, setArchivedProfiles] = useState<Profile[]>([]);
  const [backups, setBackups] = useState<BackupItem[]>([]);
  const [buildInfo, setBuildInfo] = useState<{ version?: string; commit?: string; built_at?: string } | null>(null);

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

  const loadArchivedProfiles = useCallback(() => {
    api
      .listProfiles(true)
      .then((list) => setArchivedProfiles(list.filter((p) => p.is_archived)))
      .catch(() => {});
  }, []);

  useEffect(() => {
    loadSalaries();
    loadArchivedProfiles();
    api
      .listBackups()
      .then(setBackups)
      .catch(() => {});
    api
      .getHealth()
      .then((h) => setBuildInfo({ version: h.version, commit: h.commit, built_at: h.built_at }))
      .catch(() => {});
  }, [loadSalaries, loadArchivedProfiles]);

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
      loadArchivedProfiles();
      notify('Профиль удалён');
    } catch (e2) {
      notifyErr(e2);
    }
  };

  const handleArchiveProfile = async (p: Profile) => {
    if (!window.confirm(`Отправить профиль «${p.name}» в архив? Данные и история сохранятся.`)) return;
    try {
      await api.updateProfile(p.id, {
        name: p.name,
        description: p.description,
        activity_type: p.activity_type,
        sort_order: p.sort_order,
        is_archived: true,
        settings: p.settings,
      });
      setProfModalOpen(false);
      bumpDataVersion();
      await refreshShell();
      loadArchivedProfiles();
      notify(`Профиль «${p.name}» архивирован`);
    } catch (e2) {
      notifyErr(e2);
    }
  };

  const handleRestoreProfile = async (p: Profile) => {
    try {
      await api.updateProfile(p.id, {
        name: p.name,
        description: p.description,
        activity_type: p.activity_type,
        sort_order: p.sort_order,
        is_archived: false,
        settings: p.settings,
      });
      bumpDataVersion();
      await refreshShell();
      loadArchivedProfiles();
      loadSalaries();
      notify(`Профиль «${p.name}» восстановлен из архива`);
    } catch (e2) {
      notifyErr(e2);
    }
  };

  const handleUpdateCredentials = async (e: React.FormEvent<HTMLFormElement>) => {
    e.preventDefault();
    const formData = new FormData(e.currentTarget);
    const current = String(formData.get('current_password') ?? currentPassword);
    const login = String(formData.get('username') ?? loginInput);
    const next = String(formData.get('new_password') ?? newPassword);
    try {
      await api.updateCredentials({
        current_password: current,
        username: login,
        new_password: next,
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
            className={`fixed bottom-20 left-1/2 -translate-x-1/2 md:left-auto md:bottom-6 md:right-6 md:translate-x-0 z-50 w-[min(92vw,420px)] px-md py-sm rounded-md border shadow-lg flex items-center justify-between gap-sm ${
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
          <ProfilesSection
            profiles={profiles}
            archivedProfiles={archivedProfiles}
            salaryByProfile={salaryByProfile}
            openNewProfile={openNewProfile}
            openEditProfile={openEditProfile}
            handleRestoreProfile={handleRestoreProfile}
            handleDeleteProfile={handleDeleteProfile}
          />
        )}

        {settingsTab === 'system' && (
        <>
        <div className="grid grid-cols-1 lg:grid-cols-2 gap-lg items-start">
          {/* Left Column: Telegram Bot + Account */}
          <div className="flex flex-col gap-lg">

          <TelegramSection
            settingsView={settingsView}
            tgLink={tgLink}
            tgGroupReady={tgGroupReady}
            tgConnected={tgConnected}
            linkCodeInfo={linkCodeInfo}
            botToken={botToken}
            setBotToken={setBotToken}
            notifyDays={notifyDays}
            setNotifyDays={setNotifyDays}
            notifyChatId={notifyChatId}
            setNotifyChatId={setNotifyChatId}
            notifyThreadId={notifyThreadId}
            setNotifyThreadId={setNotifyThreadId}
            testingTg={testingTg}
            handleUnlinkTelegram={handleUnlinkTelegram}
            handleGenerateCode={handleGenerateCode}
            handleSaveTelegram={handleSaveTelegram}
            handleTestTelegram={handleTestTelegram}
          />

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
                    name="username"
                    type="text"
                    required
                    autoComplete="username"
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
                    name="current_password"
                    type="password"
                    required
                    autoComplete="current-password"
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
                    name="new_password"
                    type="password"
                    placeholder="Оставьте пустым"
                    autoComplete="new-password"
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
              </div>
            </form>
          </section>

          <CalendarSection
            settingsView={settingsView}
            refreshShell={refreshShell}
            notify={notify}
            notifyErr={notifyErr}
          />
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

          <BackupsSection
            settingsView={settingsView}
            tgLink={tgLink}
            selectedMonth={selectedMonth}
            backups={backups}
            setBackups={setBackups}
            backupEnabled={backupEnabled}
            setBackupEnabled={setBackupEnabled}
            backupDays={backupDays}
            toggleBackupDay={toggleBackupDay}
            backupTime={backupTime}
            setBackupTime={setBackupTime}
            backupSlots={backupSlots}
            setBackupSlots={setBackupSlots}
            notifyChatId={notifyChatId}
            sendingBackupTg={sendingBackupTg}
            handleSaveTelegram={handleSaveTelegram}
            handleSendBackupToTelegram={handleSendBackupToTelegram}
            refreshShell={refreshShell}
            notify={notify}
            notifyErr={notifyErr}
          />
          </div>
        </div>
        <footer className="pt-sm text-center font-body text-body-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
          <span className="font-mono text-mono-sm">
            Obol {buildInfo?.version || 'v1.3.0'}
            {buildInfo?.commit ? ` (${buildInfo.commit})` : ''}
          </span>
          {buildInfo?.built_at && (
            <> · сборка {new Date(buildInfo.built_at).toLocaleString('ru-RU')}</>
          )}
          {' · '}AVPdev · Software Development &amp; Automation ·{' '}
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

      <ProfileEditModal
        profModalOpen={profModalOpen}
        closeProfileModal={closeProfileModal}
        editingProf={editingProf}
        profTab={profTab}
        setProfTab={setProfTab}
        profName={profName}
        setProfName={setProfName}
        profDesc={profDesc}
        setProfDesc={setProfDesc}
        profType={profType}
        setProfType={setProfType}
        profSettings={profSettings}
        setProfSettings={setProfSettings}
        profBaseSalary={profBaseSalary}
        setProfBaseSalary={setProfBaseSalary}
        profAutoAccrue={profAutoAccrue}
        setProfAutoAccrue={setProfAutoAccrue}
        handleSaveProfile={handleSaveProfile}
        handleArchiveProfile={handleArchiveProfile}
        handleDeleteProfile={handleDeleteProfile}
      />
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
