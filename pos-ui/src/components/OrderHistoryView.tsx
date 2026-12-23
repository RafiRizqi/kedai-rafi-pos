import { formatRupiah, type OrderResponse } from '@pos/shared';
import { useQuery } from '@tanstack/react-query';
import { fetchOrders } from '../lib/api.ts';

interface OrderHistoryViewProps {
  activeDayDate: string;
}

function formatTimeWIB(unixMs: number): string {
  return new Intl.DateTimeFormat('id-ID', {
    timeZone: 'Asia/Jakarta',
    hour: '2-digit',
    minute: '2-digit',
    hour12: false,
  }).format(new Date(unixMs));
}

function describeService(order: OrderResponse): string {
  if (order.service_type === 'takeaway') return 'Takeaway';
  if (order.table_label && order.queue_tag) {
    return `Dine-in · Meja ${order.table_label} / ${order.queue_tag}`;
  }
  if (order.table_label) return `Dine-in · Meja ${order.table_label}`;
  if (order.queue_tag) return `Dine-in · Antrian ${order.queue_tag}`;
  return 'Dine-in';
}

export function OrderHistoryView({ activeDayDate }: OrderHistoryViewProps) {
  const { data, isLoading, isError, error, refetch, isFetching } = useQuery({
    queryKey: ['orders', activeDayDate],
    queryFn: () => fetchOrders(activeDayDate),
  });

  const orders = data ?? [];
  const totalSales = orders.reduce((sum, o) => sum + o.total, 0);

  return (
    <section aria-label="Riwayat transaksi hari ini" className="mx-auto max-w-4xl px-4 py-6 sm:px-6">
      <div className="flex flex-wrap items-end justify-between gap-4 border-b border-[var(--border-subtle)] pb-4">
        <div>
          <h2 className="text-xl font-bold text-[var(--ink-primary)]">
            Riwayat Order
          </h2>
          <p className="mt-0.5 text-sm text-[var(--ink-muted)]">
            Hari bisnis {activeDayDate} (WIB)
            {orders.length > 0
              ? ` · ${orders.length} transaksi · Total ${formatRupiah(totalSales)}`
              : ''}
          </p>
        </div>

        <button
          type="button"
          onClick={() => void refetch()}
          disabled={isFetching}
          className="min-h-11 rounded-lg border-[1.5px] border-[var(--border-control)] bg-[var(--bg-surface)] px-4 text-sm font-semibold text-[var(--ink-primary)] hover:bg-[var(--bg-subtle)] disabled:opacity-50"
        >
          {isFetching ? 'Memuat...' : 'Muat Ulang'}
        </button>
      </div>

      {isLoading && (
        <div className="mt-6 space-y-3" role="status" aria-live="polite">
          <p className="text-sm font-medium text-[var(--ink-muted)]">
            Memuat riwayat order dari database lokal...
          </p>
          {[0, 1, 2].map((i) => (
            <div key={i} className="h-24 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-surface)]" />
          ))}
        </div>
      )}

      {isError && (
        <div
          role="alert"
          className="mt-6 rounded-xl border border-[var(--danger-text)] bg-[var(--danger-bg)] p-5"
        >
          <p className="text-sm font-bold text-[var(--danger-text)]">
            Gagal memuat riwayat order
          </p>
          <p className="mt-1 text-sm text-[var(--ink-primary)]">
            {error instanceof Error ? error.message : 'Terjadi kesalahan saat menghubungi hub.'}
          </p>
          <button
            type="button"
            onClick={() => void refetch()}
            className="mt-4 min-h-11 rounded-lg bg-[var(--ink-primary)] px-4 text-sm font-semibold text-white"
          >
            Coba Lagi
          </button>
        </div>
      )}

      {!isLoading && !isError && orders.length === 0 && (
        <div className="mt-8 rounded-xl border border-dashed border-[var(--border-control)] bg-[var(--bg-surface)] px-6 py-12 text-center">
          <p className="text-base font-bold text-[var(--ink-primary)]">
            Belum ada transaksi hari ini
          </p>
          <p className="mt-1 text-sm text-[var(--ink-muted)]">
            Buat pesanan tunai pertama melalui layar Kasir.
          </p>
        </div>
      )}

      {!isLoading && !isError && orders.length > 0 && (
        <div className="mt-5 space-y-4">
          {orders.map((order) => (
            <article
              key={order.id}
              className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-surface)]"
            >
              <div className="flex flex-wrap items-start justify-between gap-3 border-b border-[var(--border-subtle)] px-5 py-3.5">
                <div>
                  <div className="flex items-baseline gap-3">
                    <span className="font-mono-num text-lg font-semibold text-[var(--ink-primary)]">
                      {order.number}
                    </span>
                    <span className="text-sm font-medium text-[var(--ink-muted)]">
                      {formatTimeWIB(order.created_at)} WIB
                    </span>
                  </div>
                  <p className="mt-0.5 text-sm text-[var(--ink-muted)]">
                    {describeService(order)}
                  </p>
                </div>

                <div className="text-right">
                  <p className="font-mono-num text-lg font-semibold text-[var(--accent)]">
                    {formatRupiah(order.total)}
                  </p>
                  <p className="text-xs font-semibold text-[var(--success-text)]">
                    Lunas · Tunai
                  </p>
                </div>
              </div>

              <div className="px-5 py-3.5">
                <ul className="space-y-2 text-sm">
                  {order.items.map((item) => {
                    const modSum = item.modifiers.reduce((s, m) => s + m.price_delta, 0);
                    return (
                      <li key={item.id} className="flex items-start justify-between gap-4">
                        <div className="min-w-0">
                          <p className="font-medium text-[var(--ink-primary)]">
                            {item.qty}x {item.product_name}
                            {item.variant_name ? ` (${item.variant_name})` : ''}
                          </p>
                          {item.modifiers.length > 0 && (
                            <p className="text-xs text-[var(--ink-muted)]">
                              {item.modifiers.map((m) => m.modifier_name).join(', ')}
                            </p>
                          )}
                          {item.note && (
                            <p className="text-xs text-[var(--accent)]">Catatan: {item.note}</p>
                          )}
                        </div>
                        <span className="font-mono-num shrink-0 font-medium text-[var(--ink-primary)]">
                          {formatRupiah((item.unit_price + modSum) * item.qty - item.discount_amount)}
                        </span>
                      </li>
                    );
                  })}
                </ul>

                <dl className="mt-4 grid grid-cols-2 gap-x-6 gap-y-1 border-t border-[var(--border-subtle)] pt-3 text-xs sm:grid-cols-4">
                  <div>
                    <dt className="text-[var(--ink-muted)]">Subtotal</dt>
                    <dd className="font-mono-num font-semibold">{formatRupiah(order.subtotal)}</dd>
                  </div>
                  <div>
                    <dt className="text-[var(--ink-muted)]">Service</dt>
                    <dd className="font-mono-num font-semibold">{formatRupiah(order.service_amount)}</dd>
                  </div>
                  <div>
                    <dt className="text-[var(--ink-muted)]">PBJT</dt>
                    <dd className="font-mono-num font-semibold">{formatRupiah(order.tax_amount)}</dd>
                  </div>
                  <div>
                    <dt className="text-[var(--ink-muted)]">Pembulatan</dt>
                    <dd className="font-mono-num font-semibold">
                      {order.rounding > 0 ? `+${formatRupiah(order.rounding)}` : formatRupiah(order.rounding)}
                    </dd>
                  </div>
                </dl>

                <div className="mt-2.5 flex flex-wrap gap-x-6 gap-y-1 text-xs text-[var(--ink-muted)]">
                  <span>
                    Tunai diterima:{' '}
                    <strong className="font-mono-num text-[var(--ink-primary)]">
                      {formatRupiah(order.payment.tendered ?? order.total)}
                    </strong>
                  </span>
                  <span>
                    Kembalian:{' '}
                    <strong className="font-mono-num text-[var(--ink-primary)]">
                      {formatRupiah(order.payment.change ?? 0)}
                    </strong>
                  </span>
                </div>
              </div>
            </article>
          ))}
        </div>
      )}
    </section>
  );
}
