export interface User {
  id: number;
  username: string;
}

export interface AuthStatus {
  initialized: boolean;
  authenticated: boolean;
  user?: User;
}

export interface EnabledSections {
  dashboard: boolean;
  orders: boolean;
  timesheet: boolean;
  work_history: boolean;
  accruals: boolean;
  catalog: boolean;
}

export interface AccountingModel {
  track_works: boolean;
  track_trips_objects: boolean;
  track_quantity_units: boolean;
  track_tariffs: boolean;
  track_additional_accruals: boolean;
  track_orders: boolean;
  track_clients: boolean;
  track_deadlines: boolean;
  track_order_price: boolean;
  fixed_payment_mode: boolean;
}

export interface PaymentRules {
  has_fixed_salary: boolean;
  currency: string;
  multi_currency?: boolean;
  rate_mode: string;
  show_salary: boolean;
  salary_counted: boolean;
  use_attendance_calendar: boolean;
  use_production_calendar: boolean;
  workdays_mask: string;
  salary_start_date: string;
  sick_pay_percent: number;
  study_pay_percent: number;
  extra_pay_percent: number;
  telegram_poll_enabled: boolean;
  telegram_poll_mode: string;
  telegram_poll_weekday: number;
  telegram_poll_time: string;
  work_remind_enabled?: boolean;
  work_remind_time?: string;
  advance_day: number;
  advance_amount: number;
  advance_next_month?: boolean;
  salary_pay_day: number;
}

export interface CustomOrderField {
  key: string;
  label: string;
  type: 'text' | 'number' | 'date' | 'select';
  required: boolean;
  options?: string[];
}

export interface ProfileSettings {
  enabled_sections: EnabledSections;
  accounting_model: AccountingModel;
  payment_rules: PaymentRules;
  custom_order_fields: CustomOrderField[];
  order_statuses: string[];
}

export interface Profile {
  id: number;
  user_id: number;
  name: string;
  description: string;
  activity_type: string;
  sort_order: number;
  is_archived: boolean;
  settings: ProfileSettings;
  created_at: string;
  updated_at: string;
}

export interface WorkType {
  id: number;
  profile_id: number;
  profile_name?: string;
  name: string;
  unit: string;
  unit_price: number;
  unit_price_cents: number;
  currency?: string;
  description: string;
  is_active: boolean;
}

export interface Order {
  id: number;
  profile_id: number;
  profile_name: string;
  client_id?: number;
  title: string;
  client_name: string;
  contact_info: string;
  description: string;
  deadline?: string;
  price?: number;
  currency?: string;
  status: 'new' | 'in_progress' | 'pending' | 'completed' | 'cancelled';
  is_overdue: boolean;
  comments: string;
  custom_fields: Record<string, string>;
  work_entries_count: number;
  work_entries_total: number;
  is_paid: boolean;
  paid_at?: string;
  created_at: string;
  closed_at?: string;
}

export interface Client {
  id: number;
  profile_id: number;
  name: string;
  contact_info: string;
  notes: string;
  created_at: string;
}

export interface StatusHistoryItem {
  id: number;
  order_id: number;
  from_status: string;
  to_status: string;
  comment: string;
  changed_at: string;
}

export interface OrderDetail {
  order: Order;
  history: StatusHistoryItem[];
}

export interface WorkEntry {
  id: number;
  profile_id: number;
  profile_name: string;
  work_type_id?: number;
  order_id?: number;
  order_title?: string;
  work_date: string;
  work_type_name: string;
  object_location: string;
  quantity: number;
  unit: string;
  unit_price: number;
  total: number;
  currency?: string;
  comment: string;
  is_paid: boolean;
  paid_at?: string;
}

export interface WorkTypeSummary {
  work_type_name: string;
  unit: string;
  entries_count: number;
  total_quantity: number;
  total: number;
}

export interface WorkHistoryResponse {
  entries: WorkEntry[];
  total_entries: number;
  total_quantity: number;
  total_amount: number;
  by_work_type: WorkTypeSummary[];
}

export interface ProfileSalaryState {
  profile_id: number;
  profile_name: string;
  currency: string;
  has_fixed_salary: boolean;
  show_salary: boolean;
  salary_counted: boolean;
  paid_days: number;
  norm_days: number;
  base_salary: number;
  auto_accrue: boolean;
  has_monthly_override: boolean;
  effective_amount: number;
  source: 'manual' | 'auto' | 'none';
  override_note: string;
  is_month_closed: boolean;
}

export interface MonthlyAccrual {
  id: number;
  profile_id: number;
  profile_name: string;
  year_month: string;
  accrual_type: 'bonus' | 'travel' | 'extra' | 'adjustment';
  title: string;
  amount: number;
  currency?: string;
  accrual_date: string;
  comment: string;
  is_paid: boolean;
  paid_at?: string;
}

export interface ClosedMonthInfo {
  profile_id: number;
  profile_name: string;
  year_month: string;
  closed_at: string;
  note: string;
}

export interface SalaryPayout {
  id?: number;
  profile_id: number;
  profile_name: string;
  currency: string;
  year_month: string;
  kind: 'advance' | 'final';
  expected_date?: string;
  planned_amount: number;
  actual_amount: number;
  diff_amount: number;
  status: 'pending' | 'confirmed';
  paid_date?: string;
  note?: string;
}

export interface AccrualsOverview {
  year_month: string;
  salaries: ProfileSalaryState[];
  salary_total: number;
  accruals: MonthlyAccrual[];
  accruals_total: number;
  closed_months: ClosedMonthInfo[];
  payouts: SalaryPayout[];
}

export interface DayEvent {
  id: number;
  work_date: string;
  title: string;
}

export interface AttendanceDay {
  date: string;
  weekday: number;
  scheduled: boolean;
  calendar_kind: number;
  status?: string;
  note?: string;
  events?: DayEvent[];
}

export interface AttendanceCalendar {
  year_month: string;
  profile_id: number;
  days: AttendanceDay[];
  norm_days: number;
  paid_days: number;
  effective_cents: number;
  effective_amount: number;
  calendar_source: string;
  calendar_country?: string;
}

export interface CurrencySubtotal {
  currency: string;
  works: number;
  salary: number;
  accruals: number;
  total: number;
}

export interface PayoutFlowItem {
  profile_id: number;
  profile_name: string;
  currency: string;
  for_month: string;
  kind: 'advance' | 'final';
  status: 'pending' | 'confirmed';
  date: string;
  amount: number;
  amount_cents: number;
}

export interface MonthCashflow {
  earned_received: number;
  earned_remaining: number;
  next_payout_date?: string;
  next_payout_amount?: number;
  received_in_month: number;
  expected_in_month: number;
  from_prev_received: number;
  from_prev_expected: number;
  items: PayoutFlowItem[];
}

export interface MonthPoint {
  year_month: string;
  label: string;
  works: number;
  salary: number;
  accruals: number;
  total: number;
}

export interface PeriodStats {
  from_month: string;
  to_month: string;
  months_count: number;
  works: number;
  salary: number;
  accruals: number;
  total: number;
  avg_monthly: number;
  points: MonthPoint[];
}

export interface DashboardResponse {
  year_month: string;
  start_date: string;
  end_date: string;
  currency: string;
  mixed_currencies: boolean;
  currency_totals: CurrencySubtotal[];
  totals: {
    works: number;
    paid_works: number;
    unpaid_works: number;
    salary: number;
    accruals: number;
    paid_accruals: number;
    unpaid_accruals: number;
    total: number;
    paid_total: number;
    unpaid_total: number;
    entries_count: number;
    total_quantity: number;
  };
  cashflow: MonthCashflow;
  selected_day: {
    date: string;
    amount: number;
    entries_count: number;
  };
  orders_summary: {
    active_count: number;
    pending_count: number;
    overdue_count: number;
    completed_count: number;
  };
  comparison: {
    compare_month: string;
    compare_total: number;
    diff: number;
    diff_percent: number;
  };
  monthly_dynamics: MonthPoint[];
  period_stats: PeriodStats;
  profile_distribution: {
    profile_id: number;
    profile_name: string;
    currency: string;
    works: number;
    salary: number;
    accruals: number;
    total: number;
    entries_count: number;
    active_orders_count: number;
    share_percent: number;
    is_month_closed: boolean;
  }[];
  work_type_distribution: {
    work_type_name: string;
    unit: string;
    avg_unit_price: number;
    total_quantity: number;
    total: number;
    entries_count: number;
    share_percent: number;
  }[];
}

export interface BackupItem {
  name: string;
  size_bytes: number;
  created_at: string;
}

export interface TelegramBackupState {
  next_slot: number;
  message_ids: number[];
  last_sent_date?: string;
  last_sent_at?: string;
  last_error?: string;
}

export interface AppSettingsView {
  currency: string;
  default_theme: 'light' | 'dark' | 'auto';
  calendar_country: string;
  calendar_country_source: 'env' | 'settings' | 'default';
  telegram_bot_configured: boolean;
  telegram_bot_token_masked: string;
  telegram_bot_username: string;
  telegram_notify_chat_id: string;
  telegram_notify_thread_id: string;
  telegram_backup_enabled: boolean;
  telegram_backup_days: number[];
  telegram_backup_time: string;
  telegram_backup_slots: number;
  telegram_backup_state: TelegramBackupState;
  deadline_notify_days: string;
  db_size_bytes: number;
  last_backup_at: string;
  telegram_link: {
    linked: boolean;
    telegram_user_id?: number;
    telegram_username?: string;
    active_profile_id?: number;
    active_profile_name?: string;
    link_code?: string;
    link_code_expires_at?: string;
    notifications_enabled: boolean;
    linked_at?: string;
  };
}

export class ApiError extends Error {
  status: number;
  constructor(status: number, message: string) {
    super(message);
    this.status = status;
  }
}

async function request<T>(path: string, init?: RequestInit): Promise<T> {
  const res = await fetch(path, {
    credentials: 'include',
    headers: {
      'Content-Type': 'application/json',
      ...(init?.headers ?? {}),
    },
    ...init,
  });
  if (!res.ok) {
    let msg = `Ошибка HTTP ${res.status}`;
    try {
      const body = await res.json();
      if (body?.error?.message) msg = body.error.message;
    } catch {
      // ignore non-json error body
    }
    throw new ApiError(res.status, msg);
  }
  return res.json() as Promise<T>;
}

export const api = {
  authStatus: () => request<AuthStatus>('/api/auth/status'),
  authSetup: (payload: { username: string; password: string; seed_demo: boolean }) =>
    request<{ user: User }>('/api/auth/setup', { method: 'POST', body: JSON.stringify(payload) }),
  authLogin: (payload: { username: string; password: string }) =>
    request<{ user: User }>('/api/auth/login', { method: 'POST', body: JSON.stringify(payload) }),
  authLogout: () => request<{ ok: boolean }>('/api/auth/logout', { method: 'POST' }),
  updateCredentials: (payload: { current_password: string; username: string; new_password: string }) =>
    request<{ user: User }>('/api/auth/credentials', { method: 'PATCH', body: JSON.stringify(payload) }),

  listProfiles: (includeArchived = false) =>
    request<Profile[]>(`/api/profiles?include_archived=${includeArchived ? 'true' : 'false'}`),
  createProfile: (payload: Partial<Profile>) =>
    request<Profile>('/api/profiles', { method: 'POST', body: JSON.stringify(payload) }),
  updateProfile: (id: number, payload: Partial<Profile>) =>
    request<Profile>(`/api/profiles/${id}`, { method: 'PUT', body: JSON.stringify(payload) }),
  deleteProfile: (id: number) => request<{ ok: boolean }>(`/api/profiles/${id}`, { method: 'DELETE' }),

  listWorkTypes: (profileId: number | string = 'all', activeOnly = false) => {
    const qs = new URLSearchParams();
    if (profileId !== 'all' && profileId !== '' && profileId !== 0) {
      qs.set('profile_id', String(profileId));
    }
    qs.set('active_only', activeOnly ? 'true' : 'false');
    return request<WorkType[]>(`/api/work-types?${qs.toString()}`);
  },
  createWorkType: (payload: { profile_id: number; name: string; unit: string; unit_price: number; currency?: string; description: string; is_active?: boolean }) =>
    request<WorkType>('/api/work-types', { method: 'POST', body: JSON.stringify(payload) }),
  updateWorkType: (id: number, payload: { name?: string; unit?: string; unit_price?: number; currency?: string; description?: string; is_active?: boolean }) =>
    request<WorkType>(`/api/work-types/${id}`, { method: 'PUT', body: JSON.stringify(payload) }),
  toggleWorkType: (id: number, is_active: boolean) =>
    request<WorkType>(`/api/work-types/${id}/active`, { method: 'PATCH', body: JSON.stringify({ is_active }) }),

  listOrders: (params: { profile_id?: string; status?: string; client?: string; sort?: string; search?: string; overdue?: boolean }) => {
    const qs = new URLSearchParams();
    if (params.profile_id && params.profile_id !== 'all') qs.set('profile_id', params.profile_id);
    if (params.status && params.status !== 'all') qs.set('status', params.status);
    if (params.client && params.client !== 'all') qs.set('client', params.client);
    if (params.sort) qs.set('sort', params.sort);
    if (params.search) qs.set('search', params.search);
    if (params.overdue) qs.set('overdue', 'true');
    return request<Order[]>(`/api/orders?${qs.toString()}`);
  },
  listClients: (profileId: number) => request<Client[]>(`/api/clients?profile_id=${profileId}`),
  getOrder: (id: number) => request<OrderDetail>(`/api/orders/${id}`),
  createOrder: (payload: Record<string, unknown>) =>
    request<OrderDetail>('/api/orders', { method: 'POST', body: JSON.stringify(payload) }),
  updateOrder: (id: number, payload: Record<string, unknown>) =>
    request<OrderDetail>(`/api/orders/${id}`, { method: 'PUT', body: JSON.stringify(payload) }),
  updateOrderStatus: (id: number, status: string, comment = '') =>
    request<OrderDetail>(`/api/orders/${id}/status`, { method: 'PATCH', body: JSON.stringify({ status, comment }) }),
  setOrderPaid: (id: number, is_paid: boolean) =>
    request<OrderDetail>(`/api/orders/${id}/paid`, { method: 'PATCH', body: JSON.stringify({ is_paid }) }),
  deleteOrder: (id: number) => request<{ ok: boolean }>(`/api/orders/${id}`, { method: 'DELETE' }),

  listWorkEntries: (params: { month?: string; date?: string; profile_id?: string; work_type_id?: string; order_id?: string; unlinked?: boolean }) => {
    const qs = new URLSearchParams();
    if (params.month) qs.set('month', params.month);
    if (params.date) qs.set('date', params.date);
    if (params.profile_id && params.profile_id !== 'all') qs.set('profile_id', params.profile_id);
    if (params.work_type_id && params.work_type_id !== 'all') qs.set('work_type_id', params.work_type_id);
    if (params.unlinked) qs.set('unlinked', 'true');
    else if (params.order_id && params.order_id !== 'all') qs.set('order_id', params.order_id);
    return request<WorkHistoryResponse>(`/api/work-entries?${qs.toString()}`);
  },
  createWorkEntry: (payload: {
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
  }) =>
    request<WorkEntry>('/api/work-entries', { method: 'POST', body: JSON.stringify(payload) }),
  updateWorkEntry: (id: number, payload: Record<string, unknown>) =>
    request<WorkEntry>(`/api/work-entries/${id}`, { method: 'PUT', body: JSON.stringify(payload) }),
  setWorkEntryPaid: (id: number, is_paid: boolean) =>
    request<WorkEntry>(`/api/work-entries/${id}/paid`, { method: 'PATCH', body: JSON.stringify({ is_paid }) }),
  deleteWorkEntry: (id: number) => request<{ ok: boolean }>(`/api/work-entries/${id}`, { method: 'DELETE' }),

  getAccruals: (month: string, profileId?: string) => {
    const qs = new URLSearchParams({ month });
    if (profileId && profileId !== 'all') qs.set('profile_id', profileId);
    return request<AccrualsOverview>(`/api/accruals?${qs.toString()}`);
  },
  createAccrual: (payload: { profile_id: number; year_month: string; accrual_type: string; title: string; amount: number; currency?: string; accrual_date: string; comment: string }) =>
    request<MonthlyAccrual>('/api/accruals', { method: 'POST', body: JSON.stringify(payload) }),
  setAccrualPaid: (id: number, is_paid: boolean) =>
    request<MonthlyAccrual>(`/api/accruals/${id}/paid`, { method: 'PATCH', body: JSON.stringify({ is_paid }) }),
  deleteAccrual: (id: number) => request<{ ok: boolean }>(`/api/accruals/${id}`, { method: 'DELETE' }),
  upsertSalarySetting: (payload: { profile_id: number; base_salary: number; auto_accrue: boolean }) =>
    request<{ ok: boolean }>('/api/salary/settings', { method: 'PUT', body: JSON.stringify(payload) }),
  upsertSalaryOverride: (payload: { profile_id: number; year_month: string; amount: number; note: string }) =>
    request<{ ok: boolean }>('/api/salary/override', { method: 'PUT', body: JSON.stringify(payload) }),
  deleteSalaryOverride: (profileId: number, month: string) =>
    request<{ ok: boolean }>(`/api/salary/override?profile_id=${profileId}&month=${encodeURIComponent(month)}`, { method: 'DELETE' }),
  getAttendanceCalendar: (month: string, profileId: number) =>
    request<AttendanceCalendar>(`/api/accruals/calendar?month=${encodeURIComponent(month)}&profile_id=${profileId}`),
  setDayStatus: (payload: { profile_id: number; work_date?: string; from_date?: string; to_date?: string; status: string; note?: string }) =>
    request<{ ok: boolean }>('/api/accruals/calendar/day', { method: 'PUT', body: JSON.stringify(payload) }),
  addDayEvent: (payload: { profile_id: number; work_date: string; title: string }) =>
    request<DayEvent>('/api/accruals/calendar/events', { method: 'POST', body: JSON.stringify(payload) }),
  deleteDayEvent: (eventId: number) =>
    request<{ ok: boolean }>(`/api/accruals/calendar/events/${eventId}`, { method: 'DELETE' }),
  confirmPayout: (payload: { profile_id: number; year_month: string; kind: 'advance' | 'final'; actual_amount?: number; paid_date?: string; note?: string }) =>
    request<SalaryPayout>('/api/accruals/payouts/confirm', { method: 'POST', body: JSON.stringify(payload) }),
  resetPayout: (payload: { profile_id: number; year_month: string; kind: 'advance' | 'final' }) =>
    request<{ ok: boolean }>('/api/accruals/payouts/reset', { method: 'POST', body: JSON.stringify(payload) }),
  closeMonth: (profile_id: number, year_month: string, note = '') =>
    request<{ ok: boolean }>('/api/periods/close', { method: 'POST', body: JSON.stringify({ profile_id, year_month, note }) }),
  reopenMonth: (profileId: number, month: string) =>
    request<{ ok: boolean }>(`/api/periods/close?profile_id=${profileId}&month=${encodeURIComponent(month)}`, { method: 'DELETE' }),

  getDashboard: (params: { month: string; compare_month?: string; from_month?: string; to_month?: string; date: string; profile_id?: string }) => {
    const qs = new URLSearchParams({ month: params.month, date: params.date });
    if (params.compare_month) qs.set('compare_month', params.compare_month);
    if (params.from_month) qs.set('from_month', params.from_month);
    if (params.to_month) qs.set('to_month', params.to_month);
    if (params.profile_id && params.profile_id !== 'all') qs.set('profile_id', params.profile_id);
    return request<DashboardResponse>(`/api/analytics/dashboard?${qs.toString()}`);
  },

  getSettings: () => request<AppSettingsView>('/api/settings'),
  updateSettings: (payload: Record<string, unknown>) =>
    request<AppSettingsView>('/api/settings', { method: 'PATCH', body: JSON.stringify(payload) }),
  generateTelegramLinkCode: () =>
    request<AppSettingsView['telegram_link']>('/api/settings/telegram/link-code', { method: 'POST' }),
  testTelegramNotification: (payload: { chat_id: string; thread_id: string }) =>
    request<{ ok: boolean }>('/api/settings/telegram/test', { method: 'POST', body: JSON.stringify(payload) }),
  sendTelegramBackupNow: (payload: { chat_id: string; thread_id: string; slots: number }) =>
    request<AppSettingsView>('/api/settings/telegram/backup-now', { method: 'POST', body: JSON.stringify(payload) }),
  unlinkTelegram: () => request<{ ok: boolean }>('/api/settings/telegram/link', { method: 'DELETE' }),
  listBackups: () => request<BackupItem[]>('/api/backups'),
  runBackup: () => request<BackupItem[]>('/api/backups/run', { method: 'POST' }),
  getHealth: () => request<{ ok: boolean; version?: string; commit?: string; built_at?: string }>('/api/health'),
};
