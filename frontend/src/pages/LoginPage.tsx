import React, { useState } from 'react';
import { api } from '../api/client';
import { ThemeTabs } from '../components/ThemeTabs';
import { useApp } from '../context/AppContext';

export const LoginPage: React.FC = () => {
  const { authStatus, refreshAuth } = useApp();
  const isSetup = !authStatus?.initialized;

  const [username, setUsername] = useState(isSetup ? 'admin' : '');
  const [password, setPassword] = useState('');
  const [seedDemo, setSeedDemo] = useState(false);
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError('');
    setBusy(true);
    try {
      if (isSetup) {
        await api.authSetup({ username, password, seed_demo: seedDemo });
      } else {
        await api.authLogin({ username, password });
      }
      await refreshAuth();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Ошибка входа');
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="min-h-screen bg-light-surface dark:bg-dark-surface flex flex-col justify-between p-lg">
      <div className="flex justify-end">
        <ThemeTabs />
      </div>

      <main className="mx-auto w-full max-w-md p-xl rounded-md border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-lowest dark:bg-dark-surface-container-low flex flex-col gap-lg">
        <div className="flex items-center gap-md">
          <svg width="36" height="36" viewBox="0 0 36 36" fill="none" aria-hidden="true">
            <circle cx="18" cy="18" r="13" strokeWidth="4.2" className="stroke-light-on-surface dark:stroke-dark-on-surface" />
            <circle cx="18" cy="18" r="5" className="fill-brand-crimson dark:fill-[#E05252]" />
          </svg>
          <div>
            <h1 className="font-headline text-headline-lg text-light-on-surface dark:text-dark-on-surface">
              {isSetup ? 'Настройка Obol' : 'Вход в Obol'}
            </h1>
            <p className="font-body text-body-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
              {isSetup
                ? 'Создайте учётную запись владельца (SQLite)'
                : 'Персональная система учёта работы и заказов'}
            </p>
          </div>
        </div>

        <form onSubmit={handleSubmit} className="flex flex-col gap-md">
          <div className="flex flex-col gap-xs">
            <label htmlFor="auth-login" className="font-label text-label-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
              Логин
            </label>
            <input
              id="auth-login"
              type="text"
              required
              autoComplete="username"
              value={username}
              onChange={(e) => setUsername(e.target.value)}
              className="h-10 px-md rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container font-mono text-mono-md text-light-on-surface dark:text-dark-on-surface focus:border-light-primary dark:focus:border-dark-primary focus:ring-0"
            />
          </div>

          <div className="flex flex-col gap-xs">
            <label htmlFor="auth-password" className="font-label text-label-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
              Пароль {isSetup && <span className="font-normal">(минимум 6 символов)</span>}
            </label>
            <input
              id="auth-password"
              type="password"
              required
              autoComplete={isSetup ? 'new-' + 'password' : 'current-' + 'password'}
              value={password}
              onChange={(e) => setPassword(e.target.value)}
              className="h-10 px-md rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container font-mono text-mono-md text-light-on-surface dark:text-dark-on-surface focus:border-light-primary dark:focus:border-dark-primary focus:ring-0"
            />
          </div>

          {isSetup && (
            <label className="flex items-start gap-sm p-md rounded border border-light-outline-variant dark:border-dark-outline-variant bg-light-surface-container-low dark:bg-dark-surface-container cursor-pointer">
              <input
                type="checkbox"
                checked={seedDemo}
                onChange={(e) => setSeedDemo(e.target.checked)}
                className="mt-0.5 rounded border-light-outline dark:border-dark-outline text-light-primary dark:text-dark-primary focus:ring-0"
              />
              <span className="font-body text-body-sm text-light-on-surface dark:text-dark-on-surface">
                Создать 3 шаблона профилей («Монтажные работы», «IT-разработка», «Подработка») с нулевой статистикой (без тестовых заказов и сумм)
              </span>
            </label>
          )}

          {error && (
            <div role="alert" className="p-sm rounded bg-light-error-container text-light-on-error-container dark:bg-dark-error-container dark:text-dark-on-error-container font-body text-body-sm">
              {error}
            </div>
          )}

          <button
            type="submit"
            disabled={busy}
            className="h-10 px-lg rounded bg-light-primary text-light-on-primary dark:bg-dark-primary dark:text-dark-on-primary font-label text-label-lg hover:opacity-90 disabled:opacity-50 transition-opacity duration-state-change"
          >
            {busy ? 'Подождите...' : isSetup ? 'Инициализировать Obol' : 'Войти'}
          </button>
        </form>
      </main>

      <footer className="text-center font-mono text-mono-sm text-light-on-surface-variant dark:text-dark-on-surface-variant">
        Obol · SQLite local-first CRM
      </footer>
    </div>
  );
};
