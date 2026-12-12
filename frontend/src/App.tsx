import React, { useEffect, useState } from 'react';
import { Layout } from './components/Layout';
import { AppProvider, NavPage, useApp } from './context/AppContext';
import { AccrualsPage } from './pages/AccrualsPage';
import { CatalogPage } from './pages/CatalogPage';
import { DashboardPage } from './pages/DashboardPage';
import { LoginPage } from './pages/LoginPage';
import { OrdersPage } from './pages/OrdersPage';
import { SettingsPage } from './pages/SettingsPage';
import { TimesheetPage } from './pages/TimesheetPage';
import { WorkHistoryPage } from './pages/WorkHistoryPage';

interface ErrorBoundaryState {
  errorMessage: string | null;
}

class AppErrorBoundary extends React.Component<{ children: React.ReactNode }, ErrorBoundaryState> {
  state: ErrorBoundaryState = { errorMessage: null };

  static getDerivedStateFromError(error: Error): ErrorBoundaryState {
    return { errorMessage: error?.message || 'Непредвиденная ошибка интерфейса' };
  }

  render() {
    if (this.state.errorMessage) {
      return (
        <div className="min-h-screen bg-light-surface dark:bg-dark-surface text-light-on-surface dark:text-dark-on-surface flex items-center justify-center p-lg">
          <div className="max-w-md w-full p-lg rounded-md border border-light-error dark:border-dark-error bg-light-surface-container-lowest dark:bg-dark-surface-container-low flex flex-col gap-md">
            <h1 className="font-headline text-headline-md">Ошибка отображения</h1>
            <p className="font-mono text-mono-sm text-light-error dark:text-dark-error">{this.state.errorMessage}</p>
            <button
              type="button"
              onClick={() => window.location.reload()}
              className="self-start h-9 px-lg rounded bg-light-primary text-light-on-primary dark:bg-dark-primary dark:text-dark-on-primary font-label text-label-sm"
            >
              Обновить страницу
            </button>
          </div>
        </div>
      );
    }
    return this.props.children;
  }
}

const PAGE_COMPONENTS: Record<NavPage, React.FC> = {
  dashboard: DashboardPage,
  orders: OrdersPage,
  timesheet: TimesheetPage,
  'work-history': WorkHistoryPage,
  accruals: AccrualsPage,
  catalog: CatalogPage,
  settings: SettingsPage,
};

const AuthenticatedShell: React.FC = () => {
  const { page } = useApp();
  const [visitedPages, setVisitedPages] = useState<NavPage[]>(() => [page]);

  useEffect(() => {
    setVisitedPages((prev) => (prev.includes(page) ? prev : [...prev, page]));
  }, [page]);

  const pagesToRender = visitedPages.includes(page) ? visitedPages : [...visitedPages, page];

  return (
    <Layout>
      {pagesToRender.map((p) => {
        const PageComponent = PAGE_COMPONENTS[p];
        const active = page === p;
        return (
          <div key={p} className={active ? 'block' : 'hidden'} aria-hidden={!active}>
            <PageComponent />
          </div>
        );
      })}
    </Layout>
  );
};

const AppRouter: React.FC = () => {
  const { authStatus, loadingAuth } = useApp();

  if (loadingAuth && !authStatus) {
    return (
      <div className="min-h-screen bg-light-surface dark:bg-dark-surface flex items-center justify-center font-body text-body-md text-light-on-surface-variant dark:text-dark-on-surface-variant">
        Загрузка Obol...
      </div>
    );
  }

  if (!authStatus?.authenticated) {
    return <LoginPage />;
  }

  return <AuthenticatedShell />;
};

export const App: React.FC = () => (
  <AppErrorBoundary>
    <AppProvider>
      <AppRouter />
    </AppProvider>
  </AppErrorBoundary>
);

export default App;
