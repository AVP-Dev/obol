import React, { useEffect, useState } from 'react';

const PRESET_CURRENCIES: { code: string; label: string }[] = [
  { code: 'BYN', label: '\uE000 BYN' },
  { code: 'RUB', label: '₽ RUB' },
  { code: 'USD', label: '$ USD' },
  { code: 'EUR', label: '€ EUR' },
  { code: 'USDT', label: '₮ USDT' },
  { code: 'GBP', label: '£ GBP' },
  { code: 'PLN', label: 'zł PLN' },
  { code: 'UAH', label: '₴ UAH' },
  { code: 'KZT', label: '₸ KZT' },
  { code: 'GEL', label: '₾ GEL' },
];

const PRESET_CODES = PRESET_CURRENCIES.map((c) => c.code);

interface CurrencySelectProps {
  value: string;
  onChange: (code: string) => void;
  className?: string;
  ariaLabel?: string;
}

export const CurrencySelect: React.FC<CurrencySelectProps> = ({
  value,
  onChange,
  className = 'h-9 px-sm rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container font-mono text-mono-sm focus:ring-0',
  ariaLabel = 'Валюта',
}) => {
  const normalized = (value || '').trim().toUpperCase();
  const isPreset = normalized !== '' && PRESET_CODES.includes(normalized);
  const [customMode, setCustomMode] = useState<boolean>(() => normalized !== '' && !PRESET_CODES.includes(normalized));

  useEffect(() => {
    if (normalized !== '' && !PRESET_CODES.includes(normalized)) {
      setCustomMode(true);
    } else if (isPreset) {
      setCustomMode(false);
    }
  }, [normalized, isPreset]);

  const showCustom = customMode || (normalized !== '' && !isPreset);

  return (
    <div className="flex flex-col gap-xs">
      <select
        aria-label={ariaLabel}
        value={showCustom ? 'OTHER' : (normalized || 'BYN')}
        onChange={(e) => {
          const val = e.target.value;
          if (val === 'OTHER') {
            setCustomMode(true);
            if (isPreset) onChange('');
          } else {
            setCustomMode(false);
            onChange(val);
          }
        }}
        className={className}
      >
        {PRESET_CURRENCIES.map((c) => (
          <option key={c.code} value={c.code}>
            {c.label}
          </option>
        ))}
        <option value="OTHER">Другая (ввести код)…</option>
      </select>
      {showCustom && (
        <input
          type="text"
          maxLength={8}
          placeholder="Напр. CHF или AED"
          value={value}
          onChange={(e) => onChange(e.target.value.toUpperCase())}
          className={`${className} uppercase`}
        />
      )}
    </div>
  );
};
