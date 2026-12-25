const RU_MONTHS = [
  'Январь', 'Февраль', 'Март', 'Апрель', 'Май', 'Июнь',
  'Июль', 'Август', 'Сентябрь', 'Октябрь', 'Ноябрь', 'Декабрь',
];

const RU_MONTHS_GEN = [
  'января', 'февраля', 'марта', 'апреля', 'мая', 'июня',
  'июля', 'августа', 'сентября', 'октября', 'ноября', 'декабря',
];

const RU_MONTHS_SHORT = [
  'янв', 'фев', 'мар', 'апр', 'май', 'июн',
  'июл', 'авг', 'сен', 'окт', 'ноя', 'дек',
];

export function currencySymbol(code: string): string {
  switch ((code || '').trim().toUpperCase()) {
    case 'BYN':
    case 'BLR':
    case '':
      // Private Use Area glyph from the bundled ObolBrSign webfont: the
      // official Belarusian ruble sign (letter Be with a stroke), traced
      // from the official image because it has no Unicode codepoint.
      return '\uE000';
    case 'USD':
      return '$';
    case 'EUR':
      return '€';
    case 'RUB':
      return '₽';
    case 'GBP':
      return '£';
    case 'PLN':
      return 'zł';
    case 'UAH':
      return '₴';
    case 'KZT':
      return '₸';
    case 'GEL':
      return '₾';
    case 'USDT':
      return '₮';
    default:
      return code.toUpperCase();
  }
}

export function formatMoney(amount: number, currency = 'BYN'): string {
  const neg = amount < 0;
  const abs = Math.abs(amount);
  const fixed = abs.toFixed(2);
  const [intPart, decPart] = fixed.split('.');
  const spaced = intPart.replace(/\B(?=(\d{3})+(?!\d))/g, ' ');
  return `${neg ? '-' : ''}${spaced},${decPart} ${currencySymbol(currency)}`;
}

export function formatShortMoney(amount: number): string {
  return Math.round(amount).toString().replace(/\B(?=(\d{3})+(?!\d))/g, ' ');
}

export function formatQty(qty: number): string {
  if (Number.isInteger(qty)) return String(qty);
  return qty.toFixed(2).replace(/\.?0+$/, '');
}

export function formatDateRU(isoDate: string): string {
  if (!isoDate || isoDate.length < 10) return isoDate;
  const [y, m, d] = isoDate.slice(0, 10).split('-');
  return `${d}.${m}.${y}`;
}

export function formatMonthLabel(yearMonth: string): string {
  const [yStr, mStr] = yearMonth.split('-');
  const m = parseInt(mStr, 10);
  if (!m || m < 1 || m > 12) return yearMonth;
  return `${RU_MONTHS[m - 1]} ${yStr}`;
}

export function formatMonthShort(yearMonth: string): string {
  const [, mStr] = yearMonth.split('-');
  const m = parseInt(mStr, 10);
  if (!m || m < 1 || m > 12) return yearMonth;
  return RU_MONTHS_SHORT[m - 1];
}

export function formatCompactPeriod(fromYM: string, toYM: string): string {
  const cap = (s: string) => (s ? s[0].toUpperCase() + s.slice(1) : s);
  const [fy, fm] = fromYM.split('-');
  const [ty, tm] = toYM.split('-');
  const fLabel = cap(formatMonthShort(fromYM));
  const tLabel = cap(formatMonthShort(toYM));
  if (!fy || !fm || !ty || !tm) return `${fromYM} – ${toYM}`;
  const tYearShort = ty.slice(-2);
  if (fromYM === toYM) return `${tLabel} ${tYearShort}`;
  if (fy === ty) return `${fLabel} – ${tLabel} ${tYearShort}`;
  return `${fLabel} ${fy.slice(-2)} – ${tLabel} ${tYearShort}`;
}

export function formatMonthPeriod(startDate: string, endDate: string): string {
  if (!startDate || !endDate) return '';
  const [y, m, d1] = startDate.split('-');
  const [, , d2] = endDate.split('-');
  return `${d1}–${d2}.${m}.${y}`;
}

export function formatMonthGenitive(yearMonth: string): string {
  const [, mStr] = yearMonth.split('-');
  const m = parseInt(mStr, 10);
  if (!m || m < 1 || m > 12) return yearMonth;
  return RU_MONTHS_GEN[m - 1];
}

export function formatMonthName(yearMonth: string): string {
  const [, mStr] = yearMonth.split('-');
  const m = parseInt(mStr, 10);
  if (!m || m < 1 || m > 12) return yearMonth;
  return RU_MONTHS[m - 1].toLowerCase();
}

const RU_MONTHS_PREP = [
  'январе',
  'феврале',
  'марте',
  'апреле',
  'мае',
  'июне',
  'июле',
  'августе',
  'сентябре',
  'октябре',
  'ноябре',
  'декабре',
];

export function formatMonthPrepositional(yearMonth: string): string {
  const [, mStr] = yearMonth.split('-');
  const m = parseInt(mStr, 10);
  if (!m || m < 1 || m > 12) return yearMonth;
  return RU_MONTHS_PREP[m - 1];
}

export function shiftMonth(yearMonth: string, delta: number): string {
  const [yStr, mStr] = yearMonth.split('-');
  const d = new Date(Date.UTC(parseInt(yStr, 10), parseInt(mStr, 10) - 1 + delta, 1));
  const y = d.getUTCFullYear();
  const m = String(d.getUTCMonth() + 1).padStart(2, '0');
  return `${y}-${m}`;
}

export function monthDateRange(yearMonth: string): { from: string; to: string } {
  const [yStr, mStr] = yearMonth.split('-');
  const y = parseInt(yStr, 10);
  const m = parseInt(mStr, 10);
  if (!y || !m || m < 1 || m > 12) {
    return { from: `${yearMonth}-01`, to: `${yearMonth}-31` };
  }
  const lastDay = new Date(Date.UTC(y, m, 0)).getUTCDate();
  return {
    from: `${y}-${String(m).padStart(2, '0')}-01`,
    to: `${y}-${String(m).padStart(2, '0')}-${String(lastDay).padStart(2, '0')}`,
  };
}

export function todayISO(): string {
  const now = new Date();
  const y = now.getFullYear();
  const m = String(now.getMonth() + 1).padStart(2, '0');
  const d = String(now.getDate()).padStart(2, '0');
  return `${y}-${m}-${d}`;
}

export function currentMonthISO(): string {
  return todayISO().slice(0, 7);
}

export function formatBytes(bytes: number): string {
  if (!bytes || bytes <= 0) return '0 КБ';
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} КБ`;
  return `${(bytes / (1024 * 1024)).toFixed(1)} МБ`;
}

export const ORDER_STATUS_LABELS: Record<string, string> = {
  new: 'Новый',
  in_progress: 'В работе',
  pending: 'Ожидает',
  completed: 'Выполнен',
  cancelled: 'Отменён',
};

export const ACCRUAL_TYPE_LABELS: Record<string, string> = {
  bonus: 'Премия',
  travel: 'Командировочные',
  extra: 'Доп. выплата',
  adjustment: 'Корректировка',
};
