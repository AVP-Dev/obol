import { ProfileSettings } from '../../api/client';

export function emptyProfileSettings(): ProfileSettings {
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

export function formatWorkdaysLabel(mask?: string): string {
  const m = (mask || '').padEnd(7, '0');
  const names = ['Пн', 'Вт', 'Ср', 'Чт', 'Пт', 'Сб', 'Вс'];
  const active = names.filter((_, i) => m[i] === '1');
  return active.length > 0 ? active.join(', ') : 'График не задан';
}
