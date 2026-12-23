import { useEffect, useId, useState } from 'react';
import {
  formatRupiah,
  type CalcOrderResult,
  type OrderResponse,
} from '@pos/shared';
import { NativeDialog } from './NativeDialog.tsx';

interface CheckoutDialogProps {
  open: boolean;
  totals: CalcOrderResult;
  serviceLabel: string;
  taxLabel: string;
  isSubmitting: boolean;
  submitError: string | null;
  completedOrder: OrderResponse | null;
  onClose: () => void;
  onConfirmPay: (tendered: number) => void;
  onStartNewOrder: () => void;
}

export function CheckoutDialog({
  open,
  totals,
  serviceLabel,
  taxLabel,
  isSubmitting,
  submitError,
  completedOrder,
  onClose,
  onConfirmPay,
  onStartNewOrder,
}: CheckoutDialogProps) {
  const titleId = useId();
  const inputId = useId();
  const errorId = useId();
  const [tenderedRaw, setTenderedRaw] = useState('');
  const [hasBlurred, setHasBlurred] = useState(false);

  useEffect(() => {
    if (open && !completedOrder) {
      setTenderedRaw(String(totals.total));
      setHasBlurred(false);
    }
  }, [open, completedOrder, totals.total]);

  const tendered = Number.parseInt(tenderedRaw, 10);
  const isValidAmount = Number.isFinite(tendered) && tendered >= totals.total;
  const showFieldError = hasBlurred && !isValidAmount;
  const change = isValidAmount ? tendered - totals.total : 0;

  const quickAmounts = [
    { label: 'Uang Pas', value: totals.total },
    { label: 'Rp50.000', value: 50000 },
    { label: 'Rp100.000', value: 100000 },
    { label: 'Rp200.000', value: 200000 },
  ];

  const handleSubmit = (e: React.FormEvent) => {
    e.preventDefault();
    if (!isValidAmount || isSubmitting) return;
    onConfirmPay(tendered);
  };

  return (
    <NativeDialog
      open={open}
      onClose={completedOrder ? onStartNewOrder : onClose}
      labelledBy={titleId}
      closedBy={isSubmitting ? 'none' : 'closerequest'}
    >
      {completedOrder ? (
        <div className="flex flex-col">
          <div className="border-b border-[var(--border-subtle)] bg-[var(--success-bg)] px-6 py-5">
            <p className="text-sm font-semibold text-[var(--success-text)]">
              Pembayaran tunai berhasil
            </p>
            <h1 id={titleId} className="font-mono-num mt-1 text-3xl font-semibold text-[var(--ink-primary)]">
              Order {completedOrder.number}
            </h1>
          </div>

          <div className="space-y-3 px-6 py-5 text-sm">
            <div className="flex items-center justify-between">
              <span className="text-[var(--ink-muted)]">Total tagihan</span>
              <span className="font-mono-num text-base font-semibold">
                {formatRupiah(completedOrder.total)}
              </span>
            </div>
            <div className="flex items-center justify-between">
              <span className="text-[var(--ink-muted)]">Uang diterima</span>
              <span className="font-mono-num font-medium">
                {formatRupiah(completedOrder.payment.tendered ?? completedOrder.total)}
              </span>
            </div>
            <div className="flex items-center justify-between border-t border-[var(--border-subtle)] pt-3">
              <span className="text-base font-bold text-[var(--ink-primary)]">Kembalian</span>
              <span className="font-mono-num text-2xl font-semibold text-[var(--accent)]">
                {formatRupiah(completedOrder.payment.change ?? 0)}
              </span>
            </div>
            <p className="pt-1 text-xs text-[var(--ink-muted)]">
              Tersimpan di SQLite lokal. Estimasi poin: {completedOrder.points_earned} poin.
            </p>
          </div>

          <div className="border-t border-[var(--border-subtle)] bg-[var(--bg-subtle)] px-6 py-4">
            <button
              type="button"
              autoFocus
              onClick={onStartNewOrder}
              className="min-h-12 w-full rounded-lg bg-[var(--accent)] px-4 py-3 text-base font-bold text-white hover:bg-[var(--accent-hover)]"
            >
              Mulai Order Baru
            </button>
          </div>
        </div>
      ) : (
        <form onSubmit={handleSubmit} className="flex flex-col">
          <div className="flex items-center justify-between gap-4 border-b border-[var(--border-subtle)] px-5 py-4">
            <h1 id={titleId} className="text-lg font-bold text-[var(--ink-primary)]">
              Pembayaran Tunai
            </h1>
            <button
              type="button"
              onClick={onClose}
              disabled={isSubmitting}
              aria-label="Tutup dialog pembayaran"
              className="flex min-h-11 min-w-11 items-center justify-center rounded-lg border border-[var(--border-control)] bg-[var(--bg-surface)] text-[var(--ink-primary)] hover:bg-[var(--bg-subtle)] disabled:opacity-45"
            >
              <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2.2" aria-hidden="true">
                <path d="M18 6 6 18M6 6l12 12" />
              </svg>
            </button>
          </div>

          <div className="space-y-4 overflow-y-auto px-5 py-4">
            <div className="space-y-1.5 rounded-lg bg-[var(--bg-subtle)] px-4 py-3 text-sm">
              <div className="flex justify-between">
                <span className="text-[var(--ink-muted)]">Subtotal</span>
                <span className="font-mono-num">{formatRupiah(totals.subtotal)}</span>
              </div>
              {totals.service_amount > 0 && (
                <div className="flex justify-between">
                  <span className="text-[var(--ink-muted)]">{serviceLabel}</span>
                  <span className="font-mono-num">{formatRupiah(totals.service_amount)}</span>
                </div>
              )}
              {totals.tax_amount > 0 && (
                <div className="flex justify-between">
                  <span className="text-[var(--ink-muted)]">{taxLabel}</span>
                  <span className="font-mono-num">{formatRupiah(totals.tax_amount)}</span>
                </div>
              )}
              {totals.rounding !== 0 && (
                <div className="flex justify-between">
                  <span className="text-[var(--ink-muted)]">Pembulatan tunai</span>
                  <span className="font-mono-num">
                    {totals.rounding > 0 ? `+${formatRupiah(totals.rounding)}` : formatRupiah(totals.rounding)}
                  </span>
                </div>
              )}
              <div className="flex items-baseline justify-between border-t border-[var(--border-subtle)] pt-2">
                <span className="font-bold text-[var(--ink-primary)]">Total bayar</span>
                <span className="font-mono-num text-2xl font-semibold text-[var(--ink-primary)]">
                  {formatRupiah(totals.total)}
                </span>
              </div>
            </div>

            <div>
              <label htmlFor={inputId} className="mb-1.5 block text-sm font-semibold text-[var(--ink-primary)]">
                Uang diterima (Rp)
              </label>
              <input
                id={inputId}
                type="number"
                inputMode="numeric"
                min={totals.total}
                step={1}
                required
                autoFocus
                value={tenderedRaw}
                onChange={(e) => setTenderedRaw(e.target.value)}
                onBlur={() => setHasBlurred(true)}
                aria-invalid={showFieldError ? 'true' : 'false'}
                aria-describedby={showFieldError ? errorId : undefined}
                className="input-control font-mono-num text-lg font-semibold"
              />
              <p id={errorId} className="field-error">
                Masukkan nominal minimal {formatRupiah(totals.total)}.
              </p>
            </div>

            <div className="grid grid-cols-2 gap-2 sm:grid-cols-4">
              {quickAmounts.map((q) => (
                <button
                  key={q.label}
                  type="button"
                  onClick={() => setTenderedRaw(String(q.value))}
                  className="min-h-11 rounded-lg border-[1.5px] border-[var(--border-control)] bg-[var(--bg-surface)] px-2 text-xs font-semibold text-[var(--ink-primary)] hover:bg-[var(--bg-subtle)] tabular-nums"
                >
                  {q.label}
                </button>
              ))}
            </div>

            <div className="flex items-center justify-between border-t border-[var(--border-subtle)] pt-3">
              <span className="text-sm font-semibold text-[var(--ink-muted)]">Kembalian</span>
              <span className="font-mono-num text-xl font-semibold text-[var(--accent)]">
                {isValidAmount ? formatRupiah(change) : 'Rp0'}
              </span>
            </div>

            {submitError && (
              <p
                role="alert"
                className="rounded-lg border border-[var(--danger-text)] bg-[var(--danger-bg)] px-3 py-2 text-sm font-medium text-[var(--danger-text)]"
              >
                {submitError}
              </p>
            )}
          </div>

          <div className="flex gap-3 border-t border-[var(--border-subtle)] bg-[var(--bg-subtle)] px-5 py-4">
            <button
              type="button"
              onClick={onClose}
              disabled={isSubmitting}
              className="min-h-11 rounded-lg border-[1.5px] border-[var(--border-control)] bg-[var(--bg-surface)] px-4 text-sm font-semibold text-[var(--ink-primary)] hover:bg-[var(--bg-subtle)] disabled:opacity-45"
            >
              Batal
            </button>
            <button
              type="submit"
              disabled={!isValidAmount || isSubmitting}
              className="min-h-11 flex-1 rounded-lg bg-[var(--accent)] px-4 text-sm font-bold text-white hover:bg-[var(--accent-hover)] disabled:opacity-50"
            >
              {isSubmitting ? 'Memproses...' : 'Selesaikan Pembayaran'}
            </button>
          </div>
        </form>
      )}
    </NativeDialog>
  );
}
