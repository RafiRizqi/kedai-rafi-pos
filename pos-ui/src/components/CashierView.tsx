import { useId, useMemo, useState } from 'react';
import {
  calculateOrderPreview,
  formatRupiah,
  type MenuResponse,
  type OrderResponse,
  type Product,
} from '@pos/shared';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { createOrder } from '../lib/api.ts';
import { useCartStore } from '../store/cartStore.ts';
import { ItemCustomizeDialog } from './ItemCustomizeDialog.tsx';
import { CheckoutDialog } from './CheckoutDialog.tsx';
import { NativeDialog } from './NativeDialog.tsx';

interface CashierViewProps {
  menu: MenuResponse;
}

export function CashierView({ menu }: CashierViewProps) {
  const queryClient = useQueryClient();
  const searchId = useId();
  const mobileCartTitleId = useId();
  const queueInputId = useId();
  const tableSelectId = useId();

  const [activeCategoryId, setActiveCategoryId] = useState<string>('all');
  const [searchQuery, setSearchQuery] = useState('');
  const [customizingProduct, setCustomizingProduct] = useState<Product | null>(null);
  const [checkoutOpen, setCheckoutOpen] = useState(false);
  const [mobileCartOpen, setMobileCartOpen] = useState(false);
  const [completedOrder, setCompletedOrder] = useState<OrderResponse | null>(null);
  const [cartNotice, setCartNotice] = useState<string | null>(null);

  const {
    items,
    serviceType,
    tableId,
    queueTag,
    idempotencyKey,
    addItem,
    updateQty,
    removeItem,
    setServiceType,
    setTableId,
    setQueueTag,
    clearCart,
  } = useCartStore();

  const filteredProducts = useMemo(() => {
    const q = searchQuery.trim().toLowerCase();
    return menu.products.filter((p) => {
      const catMatch = activeCategoryId === 'all' || p.category_id === activeCategoryId;
      const queryMatch = q === '' || p.nama.toLowerCase().includes(q);
      return catMatch && queryMatch;
    });
  }, [menu.products, activeCategoryId, searchQuery]);

  const categoryNameById = useMemo(() => {
    const m = new Map<string, string>();
    for (const c of menu.categories) m.set(c.id, c.nama);
    return m;
  }, [menu.categories]);

  const settings = menu.outlet_settings;
  const totals = useMemo(
    () =>
      calculateOrderPreview({
        items: items.map((it) => ({
          base_price: it.base_price,
          variant_price_delta: it.variant_price_delta,
          modifier_price_deltas: it.modifiers.map((m) => m.price_delta),
          qty: it.qty,
        })),
        service_enabled: settings.service_enabled,
        service_bp: settings.service_bp,
        tax_enabled: settings.tax_enabled,
        pbjt_bp: settings.pbjt_bp,
        cash_rounding: settings.cash_rounding,
        points_per_amount: settings.points_per_amount,
        payment_method: 'cash',
      }),
    [items, settings],
  );

  const serviceLabel = `Service ${settings.service_bp / 100}%`;
  const taxLabel = `PBJT ${settings.pbjt_bp / 100}%`;
  const totalQty = items.reduce((sum, it) => sum + it.qty, 0);

  const orderMutation = useMutation({
    mutationFn: (tendered: number) =>
      createOrder(
        {
          service_type: serviceType,
          table_id: serviceType === 'dine_in' ? tableId : null,
          queue_tag: serviceType === 'dine_in' && queueTag.trim() ? queueTag.trim() : null,
          member_id: null,
          redeem_points: 0,
          items: items.map((it) => ({
            product_id: it.product_id,
            variant_id: it.variant_id,
            modifier_ids: it.modifiers.map((m) => m.id),
            qty: it.qty,
            note: it.note,
            discount: null,
          })),
          order_discount: null,
          payment: {
            method: 'cash',
            tendered,
          },
        },
        idempotencyKey,
      ),
    onSuccess: (order) => {
      setCompletedOrder(order);
      void queryClient.invalidateQueries({ queryKey: ['orders'] });
    },
  });

  const handleProductClick = (product: Product) => {
    setCartNotice(null);
    if (product.sold_out) return;
    if (product.variants.length === 0 && product.modifier_group_ids.length === 0) {
      addItem({
        product_id: product.id,
        product_name: product.nama,
        base_price: product.base_price,
        variant_id: null,
        variant_name: null,
        variant_price_delta: 0,
        modifiers: [],
        qty: 1,
        note: '',
      });
      return;
    }
    setCustomizingProduct(product);
  };

  const openCheckout = () => {
    if (items.length === 0) return;
    if (serviceType === 'dine_in' && !tableId && !queueTag.trim()) {
      setCartNotice('Pilih nomor meja atau isi nomor antrian untuk pesanan dine-in.');
      return;
    }
    setCartNotice(null);
    setCompletedOrder(null);
    orderMutation.reset();
    setMobileCartOpen(false);
    setCheckoutOpen(true);
  };

  const handleStartNewOrder = () => {
    clearCart();
    setCompletedOrder(null);
    setCheckoutOpen(false);
    orderMutation.reset();
  };

  const cartPanelContent = (
    <div className="flex h-full flex-col">
      <div className="border-b border-[var(--border-subtle)] px-4 py-3.5">
        <div className="flex items-center justify-between gap-2">
          <h2 className="text-base font-bold text-[var(--ink-primary)]">
            Pesanan Saat Ini
          </h2>
          {items.length > 0 && (
            <button
              type="button"
              onClick={() => {
                clearCart();
                setCartNotice(null);
              }}
              className="min-h-11 rounded-lg px-2.5 text-xs font-semibold text-[var(--danger-text)] hover:bg-[var(--danger-bg)]"
            >
              Kosongkan
            </button>
          )}
        </div>

        <div className="mt-3 grid grid-cols-2 gap-2" role="group" aria-label="Tipe layanan">
          <button
            type="button"
            aria-pressed={serviceType === 'dine_in'}
            onClick={() => {
              setServiceType('dine_in');
              setCartNotice(null);
            }}
            className={`min-h-11 rounded-lg border-[1.5px] px-3 text-sm font-semibold ${
              serviceType === 'dine_in'
                ? 'border-[var(--accent)] bg-[var(--accent)] text-white'
                : 'border-[var(--border-control)] bg-[var(--bg-surface)] text-[var(--ink-primary)] hover:bg-[var(--bg-subtle)]'
            }`}
          >
            Dine-in
          </button>
          <button
            type="button"
            aria-pressed={serviceType === 'takeaway'}
            onClick={() => {
              setServiceType('takeaway');
              setCartNotice(null);
            }}
            className={`min-h-11 rounded-lg border-[1.5px] px-3 text-sm font-semibold ${
              serviceType === 'takeaway'
                ? 'border-[var(--accent)] bg-[var(--accent)] text-white'
                : 'border-[var(--border-control)] bg-[var(--bg-surface)] text-[var(--ink-primary)] hover:bg-[var(--bg-subtle)]'
            }`}
          >
            Takeaway
          </button>
        </div>

        {serviceType === 'dine_in' && (
          <div className="mt-3 grid grid-cols-2 gap-2">
            <div>
              <label htmlFor={tableSelectId} className="mb-1 block text-xs font-semibold text-[var(--ink-muted)]">
                Nomor Meja
              </label>
              <select
                id={tableSelectId}
                value={tableId ?? ''}
                onChange={(e) => {
                  setTableId(e.target.value || null);
                  setCartNotice(null);
                }}
                className="input-control text-sm"
              >
                <option value="">Tanpa meja</option>
                {menu.tables.map((t) => (
                  <option key={t.id} value={t.id}>
                    {t.label}
                    {t.area ? ` (${t.area})` : ''}
                  </option>
                ))}
              </select>
            </div>
            <div>
              <label htmlFor={queueInputId} className="mb-1 block text-xs font-semibold text-[var(--ink-muted)]">
                No. Antrian / Tent
              </label>
              <input
                id={queueInputId}
                type="text"
                value={queueTag}
                onChange={(e) => {
                  setQueueTag(e.target.value);
                  setCartNotice(null);
                }}
                placeholder="Misal: T-12"
                maxLength={16}
                className="input-control text-sm"
              />
            </div>
          </div>
        )}
      </div>

      <div className="flex-1 overflow-y-auto px-4 py-3">
        {items.length === 0 ? (
          <div className="flex h-full min-h-36 flex-col items-center justify-center text-center">
            <p className="text-sm font-semibold text-[var(--ink-primary)]">
              Keranjang masih kosong
            </p>
            <p className="mt-1 text-xs text-[var(--ink-muted)]">
              Pilih menu di sebelah kiri untuk mulai mencatat pesanan.
            </p>
          </div>
        ) : (
          <ul className="divide-y divide-[var(--border-subtle)]">
            {items.map((item) => {
              const modTotal = item.modifiers.reduce((sum, m) => sum + m.price_delta, 0);
              const unitTotal = item.base_price + item.variant_price_delta + modTotal;
              return (
                <li key={item.cart_id} className="py-3 first:pt-1">
                  <div className="flex items-start justify-between gap-2">
                    <div className="min-w-0 flex-1">
                      <p className="text-sm font-bold text-[var(--ink-primary)]">
                        {item.product_name}
                        {item.variant_name ? ` (${item.variant_name})` : ''}
                      </p>
                      {item.modifiers.length > 0 && (
                        <p className="mt-0.5 text-xs text-[var(--ink-muted)]">
                          {item.modifiers.map((m) => m.nama).join(', ')}
                        </p>
                      )}
                      {item.note && (
                        <p className="mt-0.5 text-xs font-medium text-[var(--accent)]">
                          Catatan: {item.note}
                        </p>
                      )}
                    </div>
                    <p className="font-mono-num shrink-0 text-sm font-semibold text-[var(--ink-primary)]">
                      {formatRupiah(unitTotal * item.qty)}
                    </p>
                  </div>

                  <div className="mt-2 flex items-center justify-between gap-2">
                    <div className="flex items-center gap-1.5">
                      <button
                        type="button"
                        aria-label={`Kurangi ${item.product_name}`}
                        onClick={() => updateQty(item.cart_id, -1)}
                        className="flex min-h-11 min-w-11 items-center justify-center rounded-lg border border-[var(--border-control)] bg-[var(--bg-surface)] text-base font-bold text-[var(--ink-primary)] hover:bg-[var(--bg-subtle)]"
                      >
                        -
                      </button>
                      <span className="min-w-7 text-center text-sm font-bold tabular-nums">
                        {item.qty}
                      </span>
                      <button
                        type="button"
                        aria-label={`Tambah ${item.product_name}`}
                        onClick={() => updateQty(item.cart_id, 1)}
                        className="flex min-h-11 min-w-11 items-center justify-center rounded-lg border border-[var(--border-control)] bg-[var(--bg-surface)] text-base font-bold text-[var(--ink-primary)] hover:bg-[var(--bg-subtle)]"
                      >
                        +
                      </button>
                    </div>
                    <button
                      type="button"
                      onClick={() => removeItem(item.cart_id)}
                      className="min-h-11 rounded-lg px-2.5 text-xs font-semibold text-[var(--ink-muted)] hover:bg-[var(--danger-bg)] hover:text-[var(--danger-text)]"
                    >
                      Hapus
                    </button>
                  </div>
                </li>
              );
            })}
          </ul>
        )}
      </div>

      <div className="border-t border-[var(--border-subtle)] bg-[var(--bg-subtle)] px-4 py-4">
        {cartNotice && (
          <p
            role="alert"
            className="mb-3 rounded-lg border border-[var(--danger-text)] bg-[var(--danger-bg)] px-3 py-2 text-xs font-semibold text-[var(--danger-text)]"
          >
            {cartNotice}
          </p>
        )}

        <dl className="space-y-1 text-sm">
          <div className="flex justify-between">
            <dt className="text-[var(--ink-muted)]">Subtotal</dt>
            <dd className="font-mono-num">{formatRupiah(totals.subtotal)}</dd>
          </div>
          {settings.service_enabled && (
            <div className="flex justify-between">
              <dt className="text-[var(--ink-muted)]">{serviceLabel}</dt>
              <dd className="font-mono-num">{formatRupiah(totals.service_amount)}</dd>
            </div>
          )}
          {settings.tax_enabled && (
            <div className="flex justify-between">
              <dt className="text-[var(--ink-muted)]">{taxLabel}</dt>
              <dd className="font-mono-num">{formatRupiah(totals.tax_amount)}</dd>
            </div>
          )}
          {totals.rounding !== 0 && (
            <div className="flex justify-between">
              <dt className="text-[var(--ink-muted)]">Pembulatan</dt>
              <dd className="font-mono-num">
                {totals.rounding > 0 ? `+${formatRupiah(totals.rounding)}` : formatRupiah(totals.rounding)}
              </dd>
            </div>
          )}
          <div className="flex items-baseline justify-between border-t border-[var(--border-subtle)] pt-2">
            <dt className="text-base font-bold text-[var(--ink-primary)]">Total</dt>
            <dd className="font-mono-num text-xl font-semibold text-[var(--ink-primary)]">
              {formatRupiah(totals.total)}
            </dd>
          </div>
        </dl>

        <button
          type="button"
          disabled={items.length === 0}
          onClick={openCheckout}
          className="mt-3 min-h-12 w-full rounded-lg bg-[var(--accent)] px-4 py-3 text-base font-bold text-white hover:bg-[var(--accent-hover)] disabled:opacity-45"
        >
          Bayar Tunai
        </button>
      </div>
    </div>
  );

  return (
    <div className="grid min-h-[calc(100dvh-64px)] grid-cols-1 lg:grid-cols-[minmax(0,1fr)_360px] xl:grid-cols-[minmax(0,1fr)_390px]">
      <section aria-label="Daftar menu" className="min-w-0 px-4 pt-4 pb-28 sm:px-6 lg:pb-6">
        <div className="flex flex-col gap-3 sm:flex-row sm:items-end sm:justify-between">
          <div className="w-full sm:max-w-xs">
            <label htmlFor={searchId} className="sr-only">
              Cari menu
            </label>
            <div className="relative">
              <input
                id={searchId}
                type="search"
                value={searchQuery}
                onChange={(e) => setSearchQuery(e.target.value)}
                placeholder="Cari kopi, matcha, roti..."
                className="input-control pr-10 text-sm"
              />
              {searchQuery && (
                <button
                  type="button"
                  onClick={() => setSearchQuery('')}
                  aria-label="Hapus pencarian"
                  className="absolute top-0 right-0 flex min-h-11 min-w-11 items-center justify-center text-[var(--ink-muted)] hover:text-[var(--ink-primary)]"
                >
                  <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2.2" aria-hidden="true">
                    <path d="M18 6 6 18M6 6l12 12" />
                  </svg>
                </button>
              )}
            </div>
          </div>

          <div
            className="flex flex-wrap gap-2"
            role="group"
            aria-label="Filter kategori menu"
          >
            <button
              type="button"
              aria-pressed={activeCategoryId === 'all'}
              onClick={() => setActiveCategoryId('all')}
              className={`min-h-11 rounded-lg border-[1.5px] px-3.5 text-sm font-semibold ${
                activeCategoryId === 'all'
                  ? 'border-[var(--ink-primary)] bg-[var(--ink-primary)] text-white'
                  : 'border-[var(--border-control)] bg-[var(--bg-surface)] text-[var(--ink-primary)] hover:bg-[var(--bg-subtle)]'
              }`}
            >
              Semua
            </button>
            {menu.categories.map((cat) => (
              <button
                key={cat.id}
                type="button"
                aria-pressed={activeCategoryId === cat.id}
                onClick={() => setActiveCategoryId(cat.id)}
                className={`min-h-11 rounded-lg border-[1.5px] px-3.5 text-sm font-semibold ${
                  activeCategoryId === cat.id
                    ? 'border-[var(--ink-primary)] bg-[var(--ink-primary)] text-white'
                    : 'border-[var(--border-control)] bg-[var(--bg-surface)] text-[var(--ink-primary)] hover:bg-[var(--bg-subtle)]'
                }`}
              >
                {cat.nama}
              </button>
            ))}
          </div>
        </div>

        {filteredProducts.length === 0 ? (
          <div className="mt-8 rounded-xl border border-dashed border-[var(--border-control)] bg-[var(--bg-surface)] px-6 py-12 text-center">
            <p className="text-base font-bold text-[var(--ink-primary)]">
              Menu tidak ditemukan
            </p>
            <p className="mt-1 text-sm text-[var(--ink-muted)]">
              Coba kata kunci lain atau tampilkan semua kategori.
            </p>
            <button
              type="button"
              onClick={() => {
                setSearchQuery('');
                setActiveCategoryId('all');
              }}
              className="mt-4 min-h-11 rounded-lg border-[1.5px] border-[var(--border-control)] bg-[var(--bg-surface)] px-4 text-sm font-semibold hover:bg-[var(--bg-subtle)]"
            >
              Reset Filter
            </button>
          </div>
        ) : (
          <div className="mt-5 grid grid-cols-[repeat(auto-fill,minmax(175px,1fr))] gap-3 sm:grid-cols-[repeat(auto-fill,minmax(195px,1fr))] sm:gap-4">
            {filteredProducts.map((product) => {
              const hasOptions =
                product.variants.length > 0 || product.modifier_group_ids.length > 0;
              return (
                <button
                  key={product.id}
                  type="button"
                  disabled={product.sold_out}
                  onClick={() => handleProductClick(product)}
                  className="flex min-h-28 flex-col justify-between rounded-xl border-[1.5px] border-[var(--border-control)] bg-[var(--bg-surface)] p-4 text-left transition-colors hover:border-[var(--accent)] hover:bg-[var(--bg-subtle)] active:bg-[var(--bg-subtle)] disabled:opacity-50"
                >
                  <div>
                    <p className="text-xs font-medium text-[var(--ink-muted)]">
                      {categoryNameById.get(product.category_id) ?? 'Menu'}
                    </p>
                    <h3 className="mt-1 text-base font-bold leading-snug text-[var(--ink-primary)]">
                      {product.nama}
                    </h3>
                  </div>

                  <div className="mt-4 flex items-baseline justify-between gap-2">
                    <span className="font-mono-num text-sm font-semibold text-[var(--accent)]">
                      {formatRupiah(product.base_price)}
                    </span>
                    <span className="text-xs font-medium text-[var(--ink-muted)]">
                      {product.sold_out ? 'Habis' : hasOptions ? 'Pilih opsi' : 'Tambah'}
                    </span>
                  </div>
                </button>
              );
            })}
          </div>
        )}
      </section>

      <aside
        aria-label="Ringkasan pesanan"
        className="hidden border-l border-[var(--border-subtle)] bg-[var(--bg-surface)] lg:sticky lg:top-16 lg:block lg:h-[calc(100dvh-64px)]"
      >
        {cartPanelContent}
      </aside>

      {/* Mobile bottom cart trigger bar */}
      <div className="fixed inset-x-0 bottom-0 z-20 border-t border-[var(--border-control)] bg-[var(--bg-surface)] px-4 py-3 pb-[max(0.75rem,env(safe-area-inset-bottom))] lg:hidden">
        <button
          type="button"
          onClick={() => setMobileCartOpen(true)}
          className="flex min-h-12 w-full items-center justify-between rounded-lg bg-[var(--accent)] px-4 text-white hover:bg-[var(--accent-hover)]"
        >
          <span className="text-sm font-bold">
            {totalQty > 0 ? `Keranjang (${totalQty} item)` : 'Lihat Keranjang'}
          </span>
          <span className="font-mono-num text-base font-semibold">
            {formatRupiah(totals.total)}
          </span>
        </button>
      </div>

      <NativeDialog
        open={mobileCartOpen}
        onClose={() => setMobileCartOpen(false)}
        labelledBy={mobileCartTitleId}
      >
        <div className="flex max-h-[85dvh] flex-col">
          <div className="flex items-center justify-between border-b border-[var(--border-subtle)] px-4 py-3">
            <h1 id={mobileCartTitleId} className="text-base font-bold text-[var(--ink-primary)]">
              Keranjang Pesanan
            </h1>
            <button
              type="button"
              onClick={() => setMobileCartOpen(false)}
              aria-label="Tutup keranjang"
              className="flex min-h-11 min-w-11 items-center justify-center rounded-lg border border-[var(--border-control)] bg-[var(--bg-surface)]"
            >
              <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2.2" aria-hidden="true">
                <path d="M18 6 6 18M6 6l12 12" />
              </svg>
            </button>
          </div>
          <div className="flex-1 overflow-hidden">{cartPanelContent}</div>
        </div>
      </NativeDialog>

      <ItemCustomizeDialog
        product={customizingProduct}
        modifierGroups={menu.modifier_groups}
        onClose={() => setCustomizingProduct(null)}
        onConfirm={(selection) => addItem(selection)}
      />

      <CheckoutDialog
        open={checkoutOpen}
        totals={totals}
        serviceLabel={serviceLabel}
        taxLabel={taxLabel}
        isSubmitting={orderMutation.isPending}
        submitError={orderMutation.error instanceof Error ? orderMutation.error.message : null}
        completedOrder={completedOrder}
        onClose={() => setCheckoutOpen(false)}
        onConfirmPay={(tendered) => orderMutation.mutate(tendered)}
        onStartNewOrder={handleStartNewOrder}
      />
    </div>
  );
}
