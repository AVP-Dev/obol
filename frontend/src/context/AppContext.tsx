import React, { createContext, useCallback, useContext, useEffect, useRef, useState } from 'react';
import { api, ApiError, AppSettingsView, AuthStatus, Order, Profile, WorkType } from '../api/client';
import { currentMonthISO, todayISO } from '../utils/format';

export type NavPage =
  | 'dashboard'
  | 'orders'
  | 'timesheet'
  | 'work-history'
  | 'accruals'
  | 'catalog'
  | 'settings';

export type ThemeMode = 'light' | 'dark' | 'auto';

export interface TimesheetPrefill {
  profileId?: number;
  orderId?: number;
  workDate?: string;
}

export type ProfileSettingsTab = 'general' | 'salary' | 'schedule';

export interface ProfileSettingsTarget {
  profileId: number;
  tab?: ProfileSettingsTab;
  returnPage?: NavPage;
}

export interface QueuedWorkEntry {
  localId: string;
  profile_id: number;
  work_type_id?: number;
  custom_name?: string;
  unit?: string;
  unit_price?: number;
  currency?: string;
  save_to_catalog?: boolean;
  order_id?: number | null;
  work_date: string;
  object_location: string;
  quantity: number;
  comment: string;
  label: string;
}

interface OfflineCache {
  workTypesByProfile: Record<number, WorkType[]>;
  ordersByProfile: Record<number, Order[]>;
}

interface AppContextValue {
  authStatus: AuthStatus | null;
  loadingAuth: boolean;
  page: NavPage;
  setPage: (p: NavPage) => void;
  navigateToTimesheet: (prefill?: TimesheetPrefill) => void;
  timesheetPrefill: TimesheetPrefill | null;
  clearTimesheetPrefill: () => void;
  openProfileSettings: (profileId: number, tab?: ProfileSettingsTab, returnPage?: NavPage) => void;
  profileSettingsTarget: ProfileSettingsTarget | null;
  clearProfileSettingsTarget: () => void;

  quickEntryOpen: boolean;
  quickEntryPrefill: TimesheetPrefill | null;
  openQuickEntry: (prefill?: TimesheetPrefill) => void;
  closeQuickEntry: () => void;

  themeMode: ThemeMode;
  setThemeMode: (mode: ThemeMode) => void;

  profiles: Profile[];
  selectedProfileId: string; // 'all' or numeric string
  setSelectedProfileId: (id: string) => void;
  activeProfile: Profile | undefined;
  activeCurrency: string;

  selectedMonth: string; // YYYY-MM
  setSelectedMonth: (ym: string) => void;
  selectedDate: string; // YYYY-MM-DD
  setSelectedDate: (d: string) => void;

  settingsView: AppSettingsView | null;
  overdueCount: number;
  dataVersion: number;
  bumpDataVersion: () => void;

  isOnline: boolean;
  offlineQueue: QueuedWorkEntry[];
  offlineSyncError: string;
  clearOfflineSyncError: () => void;
  enqueueOfflineWorkEntry: (entry: Omit<QueuedWorkEntry, 'localId'>) => void;
  syncOfflineQueue: () => Promise<number>;
  getCachedProfileCatalog: (profileId: number) => { workTypes: WorkType[]; orders: Order[] };
  cacheProfileCatalog: (profileId: number, workTypes: WorkType[], orders: Order[]) => void;

  refreshAuth: () => Promise<void>;
  refreshShell: () => Promise<void>;
}

const OFFLINE_QUEUE_KEY = 'obol_offline_queue';
const OFFLINE_CACHE_KEY = 'obol_offline_cache';

const AppContext = createContext<AppContextValue | undefined>(undefined);

function applyThemeClass(mode: ThemeMode) {
  const root = document.documentElement;
  const prefersDark =
    typeof window !== 'undefined' &&
    window.matchMedia &&
    window.matchMedia('(prefers-color-scheme: dark)').matches;
  const isDark = mode === 'dark' || (mode === 'auto' && prefersDark);
  root.classList.toggle('dark', isDark);
  root.style.colorScheme = isDark ? 'dark' : 'light';
  const themeMeta = document.querySelector('meta[name="theme-color"]');
  if (themeMeta) {
    themeMeta.setAttribute('content', isDark ? '#17130F' : '#FFF8F5');
  }
}

function readOfflineQueue(): QueuedWorkEntry[] {
  try {
    const raw = localStorage.getItem(OFFLINE_QUEUE_KEY);
    if (!raw) return [];
    const parsed = JSON.parse(raw);
    return Array.isArray(parsed) ? parsed : [];
  } catch {
    return [];
  }
}

function writeOfflineQueue(q: QueuedWorkEntry[]) {
  try {
    localStorage.setItem(OFFLINE_QUEUE_KEY, JSON.stringify(q));
  } catch {
    // ignore
  }
}

function readOfflineCache(): OfflineCache {
  try {
    const raw = localStorage.getItem(OFFLINE_CACHE_KEY);
    if (!raw) return { workTypesByProfile: {}, ordersByProfile: {} };
    const parsed = JSON.parse(raw);
    return {
      workTypesByProfile: parsed?.workTypesByProfile ?? {},
      ordersByProfile: parsed?.ordersByProfile ?? {},
    };
  } catch {
    return { workTypesByProfile: {}, ordersByProfile: {} };
  }
}

export const AppProvider: React.FC<{ children: React.ReactNode }> = ({ children }) => {
  const [authStatus, setAuthStatus] = useState<AuthStatus | null>(null);
  const [loadingAuth, setLoadingAuth] = useState(true);
  const [page, setPage] = useState<NavPage>(() => {
    const hash = window.location.hash.replace('#', '') as NavPage;
    const valid: NavPage[] = ['dashboard', 'orders', 'timesheet', 'work-history', 'accruals', 'catalog', 'settings'];
    return valid.includes(hash) ? hash : 'dashboard';
  });
  const [timesheetPrefill, setTimesheetPrefill] = useState<TimesheetPrefill | null>(null);
  const [profileSettingsTarget, setProfileSettingsTarget] = useState<ProfileSettingsTarget | null>(null);
  const [quickEntryOpen, setQuickEntryOpen] = useState(false);
  const [quickEntryPrefill, setQuickEntryPrefill] = useState<TimesheetPrefill | null>(null);

  const [themeMode, setThemeModeState] = useState<ThemeMode>(() => {
    try {
      const saved = localStorage.getItem('obol_theme') as ThemeMode | null;
      if (saved === 'light' || saved === 'dark' || saved === 'auto') return saved;
    } catch {
      // ignore storage failure
    }
    return 'light';
  });

  const [profiles, setProfiles] = useState<Profile[]>([]);
  const [selectedProfileId, setSelectedProfileIdState] = useState<string>(() => {
    try {
      return localStorage.getItem('obol_selected_profile') || 'all';
    } catch {
      return 'all';
    }
  });
  const [selectedMonth, setSelectedMonth] = useState<string>(currentMonthISO);
  const [selectedDate, setSelectedDate] = useState<string>(todayISO);
  const [settingsView, setSettingsView] = useState<AppSettingsView | null>(null);
  const [overdueCount, setOverdueCount] = useState<number>(0);
  const [dataVersion, setDataVersion] = useState<number>(0);
  const [isOnline, setIsOnline] = useState<boolean>(() => (typeof navigator !== 'undefined' ? navigator.onLine : true));
  const [offlineQueue, setOfflineQueue] = useState<QueuedWorkEntry[]>(readOfflineQueue);
  const [offlineSyncError, setOfflineSyncError] = useState<string>('');
  const offlineCacheRef = useRef<OfflineCache>(readOfflineCache());

  const clearOfflineSyncError = useCallback(() => setOfflineSyncError(''), []);

  const setSelectedProfileId = useCallback((id: string) => {
    setSelectedProfileIdState(id);
    try {
      localStorage.setItem('obol_selected_profile', id);
    } catch {
      // ignore
    }
  }, []);

  const bumpDataVersion = useCallback(() => setDataVersion((v) => v + 1), []);

  const setThemeMode = useCallback((mode: ThemeMode) => {
    setThemeModeState(mode);
    applyThemeClass(mode);
    try {
      localStorage.setItem('obol_theme', mode);
    } catch {
      // ignore
    }
  }, []);

  useEffect(() => {
    applyThemeClass(themeMode);
    if (themeMode !== 'auto' || !window.matchMedia) return;
    const mq = window.matchMedia('(prefers-color-scheme: dark)');
    const onChange = () => applyThemeClass('auto');
    mq.addEventListener('change', onChange);
    return () => mq.removeEventListener('change', onChange);
  }, [themeMode]);

  const handleSetPage = useCallback((p: NavPage) => {
    setPage(p);
    window.history.replaceState(null, '', `#${p}`);
  }, []);

  const navigateToTimesheet = useCallback((prefill?: TimesheetPrefill) => {
    if (prefill) setTimesheetPrefill(prefill);
    setPage('timesheet');
    window.history.replaceState(null, '', '#timesheet');
  }, []);

  const clearTimesheetPrefill = useCallback(() => setTimesheetPrefill(null), []);

  const openProfileSettings = useCallback((profileId: number, tab: ProfileSettingsTab = 'salary', returnPage?: NavPage) => {
    setProfileSettingsTarget({ profileId, tab, returnPage });
    setPage('settings');
    window.history.replaceState(null, '', '#settings');
  }, []);

  const clearProfileSettingsTarget = useCallback(() => setProfileSettingsTarget(null), []);

  const openQuickEntry = useCallback((prefill?: TimesheetPrefill) => {
    setQuickEntryPrefill(prefill ?? null);
    setQuickEntryOpen(true);
  }, []);

  const closeQuickEntry = useCallback(() => {
    setQuickEntryOpen(false);
    setQuickEntryPrefill(null);
  }, []);

  const refreshShell = useCallback(async () => {
    try {
      const [profs, st, dash] = await Promise.all([
        api.listProfiles(false),
        api.getSettings(),
        api.getDashboard({ month: currentMonthISO(), date: todayISO() }),
      ]);
      setProfiles(profs);
      setSettingsView(st);
      setOverdueCount(dash.orders_summary.overdue_count);
      setSelectedProfileIdState((curr) => {
        if (curr === 'all') return curr;
        if (profs.some((p) => String(p.id) === curr)) return curr;
        return 'all';
      });
    } catch {
      // ignore if offline or unauthenticated
    }
  }, []);

  const refreshAuth = useCallback(async () => {
    setLoadingAuth(true);
    try {
      const st = await api.authStatus();
      setAuthStatus(st);
      if (st.authenticated) {
        await refreshShell();
      } else {
        setProfiles([]);
        setSettingsView(null);
        offlineCacheRef.current = { workTypesByProfile: {}, ordersByProfile: {} };
        try {
          localStorage.removeItem(OFFLINE_CACHE_KEY);
        } catch {
          // ignore
        }
      }
    } finally {
      setLoadingAuth(false);
    }
  }, [refreshShell]);

  useEffect(() => {
    void refreshAuth();
  }, [refreshAuth]);

  const enqueueOfflineWorkEntry = useCallback((entry: Omit<QueuedWorkEntry, 'localId'>) => {
    setOfflineQueue((prev) => {
      const next = [...prev, { ...entry, localId: `q_${Date.now()}_${Math.random().toString(36).slice(2, 6)}` }];
      writeOfflineQueue(next);
      return next;
    });
  }, []);

  const syncOfflineQueue = useCallback(async (): Promise<number> => {
    const curr = readOfflineQueue();
    if (curr.length === 0) return 0;
    const remaining: QueuedWorkEntry[] = [];
    const droppedMessages: string[] = [];
    let synced = 0;
    for (const item of curr) {
      try {
        await api.createWorkEntry({
          profile_id: item.profile_id,
          work_type_id: item.work_type_id ?? 0,
          custom_name: item.custom_name,
          unit: item.unit,
          unit_price: item.unit_price,
          currency: item.currency,
          save_to_catalog: item.save_to_catalog,
          order_id: item.order_id,
          work_date: item.work_date,
          object_location: item.object_location,
          quantity: item.quantity,
          comment: item.comment,
        });
        synced++;
      } catch (err) {
        const isTerminalClientErr =
          err instanceof ApiError &&
          err.status >= 400 &&
          err.status < 500 &&
          err.status !== 401 &&
          err.status !== 408 &&
          err.status !== 429;
        if (isTerminalClientErr) {
          droppedMessages.push(`${item.label} (${err.message})`);
        } else {
          remaining.push(item);
        }
      }
    }
    writeOfflineQueue(remaining);
    setOfflineQueue(remaining);
    if (droppedMessages.length > 0) {
      setOfflineSyncError(`Не удалось синхронизировать: ${droppedMessages.join('; ')}`);
    } else if (remaining.length === 0 && synced > 0) {
      setOfflineSyncError('');
    }
    if (synced > 0) {
      bumpDataVersion();
      await refreshShell();
    }
    return synced;
  }, [bumpDataVersion, refreshShell]);

  useEffect(() => {
    const onOnline = () => {
      setIsOnline(true);
      void syncOfflineQueue();
    };
    const onOffline = () => setIsOnline(false);
    window.addEventListener('online', onOnline);
    window.addEventListener('offline', onOffline);
    return () => {
      window.removeEventListener('online', onOnline);
      window.removeEventListener('offline', onOffline);
    };
  }, [syncOfflineQueue]);

  const cacheProfileCatalog = useCallback((profileId: number, workTypes: WorkType[], orders: Order[]) => {
    const prev = offlineCacheRef.current;
    const next: OfflineCache = {
      workTypesByProfile: { ...prev.workTypesByProfile, [profileId]: workTypes },
      ordersByProfile: { ...prev.ordersByProfile, [profileId]: orders },
    };
    offlineCacheRef.current = next;
    try {
      localStorage.setItem(OFFLINE_CACHE_KEY, JSON.stringify(next));
    } catch {
      // ignore
    }
  }, []);

  const getCachedProfileCatalog = useCallback(
    (profileId: number) => ({
      workTypes: offlineCacheRef.current.workTypesByProfile[profileId] ?? [],
      orders: offlineCacheRef.current.ordersByProfile[profileId] ?? [],
    }),
    []
  );

  const activeProfile =
    selectedProfileId !== 'all' ? profiles.find((p) => String(p.id) === selectedProfileId) : undefined;
  const activeCurrency = activeProfile?.settings.payment_rules.currency || settingsView?.currency || 'BYN';

  return (
    <AppContext.Provider
      value={{
        authStatus,
        loadingAuth,
        page,
        setPage: handleSetPage,
        navigateToTimesheet,
        timesheetPrefill,
        clearTimesheetPrefill,
        openProfileSettings,
        profileSettingsTarget,
        clearProfileSettingsTarget,
        quickEntryOpen,
        quickEntryPrefill,
        openQuickEntry,
        closeQuickEntry,
        themeMode,
        setThemeMode,
        profiles,
        selectedProfileId,
        setSelectedProfileId,
        activeProfile,
        activeCurrency,
        selectedMonth,
        setSelectedMonth,
        selectedDate,
        setSelectedDate,
        settingsView,
        overdueCount,
        dataVersion,
        bumpDataVersion,
        isOnline,
        offlineQueue,
        offlineSyncError,
        clearOfflineSyncError,
        enqueueOfflineWorkEntry,
        syncOfflineQueue,
        getCachedProfileCatalog,
        cacheProfileCatalog,
        refreshAuth,
        refreshShell,
      }}
    >
      {children}
    </AppContext.Provider>
  );
};

export function useApp(): AppContextValue {
  const ctx = useContext(AppContext);
  if (!ctx) throw new Error('useApp must be used within AppProvider');
  return ctx;
}
