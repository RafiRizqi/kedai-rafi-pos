import { useState } from 'react';
import { useQuery } from '@tanstack/react-query';
import { fetchMenu } from './lib/api.ts';
import { CashierView } from './components/CashierView.tsx';
import { OrderHistoryView } from './components/OrderHistoryView.tsx';

type ViewMode = 'kasir' | 'riwayat';

export default function App() {
  const [view, setView] = useState<ViewMode>('kasir');
  const { data: menu, isLoading, isError, error, refetch } = useQuery({
    queryKey: ['menu'],
    queryFn: fetchMenu,
  });

  const outletName = menu?.outlet_settings.nama ?? 'Kedai Rafi';

  return (
    <div className="min-h-dvh bg-[var(--bg-canvas)] text-[var(--ink-primary)]">
      <header className="sticky top-0 z-30 flex min-h-16 items-center justify-between gap-4 border-b border-[var(--border-subtle)] bg-[var(--bg-surface)] px-4 sm:px-6">
        <div className="min-w-0">
          <h1 className="truncate text-lg font-extrabold tracking-tight text-[var(--ink-primary)]">
            {outletName}
          </h1>
          {menu && (
            <p className="truncate text-xs font-medium text-[var(--ink-muted)]">
              {menu.active_cashier.nama} · {menu.active_day.date}
            </p>
          )}
        </div>

        <nav aria-label="Navigasi utama" className="flex shrink-0 gap-2">
          <button
            type="button"
            aria-current={view === 'kasir' ? 'page' : undefined}
            onClick={() => setView('kasir')}
            className={`min-h-11 rounded-lg border-[1.5px] px-3.5 text-sm font-semibold sm:px-4 ${
              view === 'kasir'
                ? 'border-[var(--accent)] bg-[var(--accent)] text-white'
                : 'border-[var(--border-control)] bg-[var(--bg-surface)] text-[var(--ink-primary)] hover:bg-[var(--bg-subtle)]'
            }`}
          >
            Kasir
          </button>
          <button
            type="button"
            aria-current={view === 'riwayat' ? 'page' : undefined}
            onClick={() => setView('riwayat')}
            className={`min-h-11 rounded-lg border-[1.5px] px-3.5 text-sm font-semibold sm:px-4 ${
              view === 'riwayat'
                ? 'border-[var(--accent)] bg-[var(--accent)] text-white'
                : 'border-[var(--border-control)] bg-[var(--bg-surface)] text-[var(--ink-primary)] hover:bg-[var(--bg-subtle)]'
            }`}
          >
            Riwayat Order
          </button>
        </nav>
      </header>

      <main>
        {isLoading && (
          <div className="mx-auto max-w-2xl px-4 py-12 text-center" role="status" aria-live="polite">
            <p className="text-base font-semibold text-[var(--ink-primary)]">
              Memuat menu dari hub lokal...
            </p>
            <p className="mt-1 text-sm text-[var(--ink-muted)]">
              Pastikan hub Go berjalan di port 8080.
            </p>
          </div>
        )}

        {isError && (
          <div
            role="alert"
            className="mx-auto mt-10 max-w-lg rounded-xl border border-[var(--danger-text)] bg-[var(--danger-bg)] p-6 text-center"
          >
            <h2 className="text-lg font-bold text-[var(--danger-text)]">
              Tidak dapat terhubung ke hub lokal
            </h2>
            <p className="mt-2 text-sm text-[var(--ink-primary)]">
              {error instanceof Error ? error.message : 'Koneksi ke server lokal gagal.'}
            </p>
            <button
              type="button"
              onClick={() => void refetch()}
              className="mt-4 min-h-11 rounded-lg bg-[var(--ink-primary)] px-5 text-sm font-semibold text-white"
            >
              Muat Ulang
            </button>
          </div>
        )}

        {menu && view === 'kasir' && <CashierView menu={menu} />}
        {menu && view === 'riwayat' && <OrderHistoryView activeDayDate={menu.active_day.date} />}
      </main>
    </div>
  );
}
