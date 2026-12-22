import React from 'react';
import { Profile, ProfileSalaryState } from '../../api/client';
import { ProfileSettingsTab } from '../../context/AppContext';
import { formatMoney } from '../../utils/format';

interface ProfilesSectionProps {
  profiles: Profile[];
  archivedProfiles: Profile[];
  salaryByProfile: Record<number, ProfileSalaryState>;
  openNewProfile: () => void;
  openEditProfile: (p: Profile, tab?: ProfileSettingsTab) => void;
  handleRestoreProfile: (p: Profile) => void;
  handleDeleteProfile: (id: number) => void;
}

export const ProfilesSection: React.FC<ProfilesSectionProps> = ({
  profiles,
  archivedProfiles,
  salaryByProfile,
  openNewProfile,
  openEditProfile,
  handleRestoreProfile,
  handleDeleteProfile,
}) => (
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
            {archivedProfiles.length > 0 && (
              <details className="rounded-md border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container-low p-md">
                <summary className="cursor-pointer font-label text-label-md text-light-on-surface-variant dark:text-dark-on-surface-variant select-none">
                  Архивные профили ({archivedProfiles.length})
                </summary>
                <div className="mt-md grid grid-cols-1 md:grid-cols-2 gap-sm">
                  {archivedProfiles.map((p) => (
                    <div
                      key={p.id}
                      className="flex flex-wrap items-center justify-between gap-sm p-sm rounded-sm border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-lowest dark:bg-dark-surface-container"
                    >
                      <div className="min-w-0">
                        <div className="font-body text-body-md font-medium truncate opacity-80">
                          {p.name}
                        </div>
                        {p.activity_type && (
                          <div className="font-body text-body-sm text-light-on-surface-variant dark:text-dark-on-surface-variant truncate">
                            {p.activity_type}
                          </div>
                        )}
                      </div>
                      <div className="flex items-center gap-sm shrink-0">
                        <button
                          type="button"
                          onClick={() => handleRestoreProfile(p)}
                          className="font-label text-label-sm px-sm py-xs rounded-sm border border-light-primary dark:border-dark-primary text-light-primary dark:text-dark-primary hover:bg-light-primary/10 dark:hover:bg-dark-primary/10"
                        >
                          Восстановить
                        </button>
                        <button
                          type="button"
                          onClick={() => handleDeleteProfile(p.id)}
                          className="font-label text-label-sm px-sm py-xs rounded-sm border border-light-error/40 dark:border-dark-error/40 text-light-error dark:text-dark-error hover:bg-light-error/10 dark:hover:bg-dark-error/10"
                        >
                          Удалить
                        </button>
                      </div>
                    </div>
                  ))}
                </div>
              </details>
            )}
          </section>
);
