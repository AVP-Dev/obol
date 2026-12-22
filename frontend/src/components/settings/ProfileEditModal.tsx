import React from 'react';
import { Profile, ProfileSettings } from '../../api/client';
import { CurrencySelect } from '../CurrencySelect';
import { Modal } from '../Modal';
import { ProfileSettingsTab } from '../../context/AppContext';
import { currencySymbol } from '../../utils/format';

interface ProfileEditModalProps {
  profModalOpen: boolean;
  closeProfileModal: () => void;
  editingProf: Profile | null;
  profTab: ProfileSettingsTab;
  setProfTab: (t: ProfileSettingsTab) => void;
  profName: string;
  setProfName: (v: string) => void;
  profDesc: string;
  setProfDesc: (v: string) => void;
  profType: string;
  setProfType: (v: string) => void;
  profSettings: ProfileSettings;
  setProfSettings: React.Dispatch<React.SetStateAction<ProfileSettings>>;
  profBaseSalary: string;
  setProfBaseSalary: (v: string) => void;
  profAutoAccrue: boolean;
  setProfAutoAccrue: (v: boolean) => void;
  handleSaveProfile: (e: React.FormEvent) => void;
  handleArchiveProfile: (p: Profile) => void;
  handleDeleteProfile: (id: number) => void;
}

export const ProfileEditModal: React.FC<ProfileEditModalProps> = ({
  profModalOpen,
  closeProfileModal,
  editingProf,
  profTab,
  setProfTab,
  profName,
  setProfName,
  profDesc,
  setProfDesc,
  profType,
  setProfType,
  profSettings,
  setProfSettings,
  profBaseSalary,
  setProfBaseSalary,
  profAutoAccrue,
  setProfAutoAccrue,
  handleSaveProfile,
  handleArchiveProfile,
  handleDeleteProfile,
}) => (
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

          <div className="shrink-0 flex flex-wrap items-center justify-between gap-md pt-sm border-t border-light-outline-variant dark:border-dark-outline-variant">
            {editingProf ? (
              <div className="flex flex-wrap items-center gap-xs">
                <button
                  type="button"
                  onClick={() => handleArchiveProfile(editingProf)}
                  className="px-md h-9 rounded border border-light-outline-variant dark:border-dark-outline-variant font-label text-label-sm hover:bg-light-surface-container-high dark:hover:bg-dark-surface-container-high"
                >
                  В архив
                </button>
                <button
                  type="button"
                  onClick={() => handleDeleteProfile(editingProf.id)}
                  className="px-md h-9 rounded border border-light-error text-light-error dark:border-dark-error dark:text-dark-error font-label text-label-sm"
                >
                  Удалить профиль
                </button>
              </div>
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
);
