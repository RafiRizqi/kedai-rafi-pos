import { useEffect, useId, useMemo, useState } from 'react';
import {
  formatRupiah,
  type CartModifierSelection,
  type ModifierGroup,
  type Product,
} from '@pos/shared';
import { NativeDialog } from './NativeDialog.tsx';

interface ItemCustomizeDialogProps {
  product: Product | null;
  modifierGroups: ModifierGroup[];
  onClose: () => void;
  onConfirm: (selection: {
    product_id: string;
    product_name: string;
    base_price: number;
    variant_id: string | null;
    variant_name: string | null;
    variant_price_delta: number;
    modifiers: CartModifierSelection[];
    qty: number;
    note: string;
  }) => void;
}

export function ItemCustomizeDialog({
  product,
  modifierGroups,
  onClose,
  onConfirm,
}: ItemCustomizeDialogProps) {
  const titleId = useId();
  const noteId = useId();
  const [variantId, setVariantId] = useState<string | null>(null);
  const [selectedModIds, setSelectedModIds] = useState<string[]>([]);
  const [qty, setQty] = useState(1);
  const [note, setNote] = useState('');
  const [validationError, setValidationError] = useState('');

  useEffect(() => {
    if (!product) return;
    setVariantId(product.variants.length > 0 ? product.variants[0].id : null);
    setSelectedModIds([]);
    setQty(1);
    setNote('');
    setValidationError('');
  }, [product]);

  const productGroups = useMemo(() => {
    if (!product) return [];
    const allowed = new Set(product.modifier_group_ids);
    return modifierGroups.filter((g) => allowed.has(g.id));
  }, [product, modifierGroups]);

  const selectedVariant = product?.variants.find((v) => v.id === variantId) ?? null;

  const selectedModifiers: CartModifierSelection[] = useMemo(() => {
    const out: CartModifierSelection[] = [];
    for (const g of productGroups) {
      for (const m of g.modifiers) {
        if (selectedModIds.includes(m.id)) {
          out.push({
            id: m.id,
            group_id: g.id,
            group_name: g.nama,
            nama: m.nama,
            price_delta: m.price_delta,
          });
        }
      }
    }
    return out;
  }, [productGroups, selectedModIds]);

  const unitPrice = product
    ? product.base_price +
      (selectedVariant?.price_delta ?? 0) +
      selectedModifiers.reduce((sum, m) => sum + m.price_delta, 0)
    : 0;
  const lineTotal = unitPrice * qty;

  const toggleModifier = (group: ModifierGroup, modId: string) => {
    setValidationError('');
    setSelectedModIds((prev) => {
      const inGroup = group.modifiers.map((m) => m.id);
      const selectedInGroup = prev.filter((id) => inGroup.includes(id));

      if (group.max_select === 1) {
        const others = prev.filter((id) => !inGroup.includes(id));
        if (selectedInGroup.includes(modId)) {
          return group.min_select === 0 ? others : prev;
        }
        return [...others, modId];
      }

      if (prev.includes(modId)) {
        return prev.filter((id) => id !== modId);
      }
      if (group.max_select > 0 && selectedInGroup.length >= group.max_select) {
        setValidationError(
          `Maksimal ${group.max_select} pilihan untuk ${group.nama}.`,
        );
        return prev;
      }
      return [...prev, modId];
    });
  };

  const handleSubmit = (e: React.FormEvent) => {
    e.preventDefault();
    if (!product) return;

    for (const g of productGroups) {
      const count = g.modifiers.filter((m) => selectedModIds.includes(m.id)).length;
      if (count < g.min_select) {
        setValidationError(`Pilih minimal ${g.min_select} opsi pada ${g.nama}.`);
        return;
      }
    }

    onConfirm({
      product_id: product.id,
      product_name: product.nama,
      base_price: product.base_price,
      variant_id: selectedVariant?.id ?? null,
      variant_name: selectedVariant?.nama ?? null,
      variant_price_delta: selectedVariant?.price_delta ?? 0,
      modifiers: selectedModifiers,
      qty,
      note: note.trim(),
    });
    onClose();
  };

  return (
    <NativeDialog open={product !== null} onClose={onClose} labelledBy={titleId}>
      {product && (
        <form onSubmit={handleSubmit} className="flex max-h-[calc(100dvh-2rem)] flex-col">
          <div className="flex items-start justify-between gap-4 border-b border-[var(--border-subtle)] px-5 py-4">
            <div>
              <h1 id={titleId} className="text-lg font-bold text-[var(--ink-primary)]">
                {product.nama}
              </h1>
              <p className="mt-0.5 text-sm text-[var(--ink-muted)] tabular-nums">
                Harga dasar {formatRupiah(product.base_price)}
              </p>
            </div>
            <button
              type="button"
              onClick={onClose}
              aria-label="Tutup dialog opsi menu"
              className="flex min-h-11 min-w-11 shrink-0 items-center justify-center rounded-lg border border-[var(--border-control)] bg-[var(--bg-surface)] text-[var(--ink-primary)] hover:bg-[var(--bg-subtle)]"
            >
              <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2.2" aria-hidden="true">
                <path d="M18 6 6 18M6 6l12 12" />
              </svg>
            </button>
          </div>

          <div className="flex-1 space-y-5 overflow-y-auto px-5 py-4">
            {product.variants.length > 0 && (
              <fieldset className="space-y-2">
                <legend className="text-sm font-semibold text-[var(--ink-primary)]">
                  Ukuran / Varian
                </legend>
                <div className="grid grid-cols-2 gap-2">
                  {product.variants.map((v) => {
                    const active = variantId === v.id;
                    return (
                      <label
                        key={v.id}
                        className={`flex min-h-11 items-center justify-between gap-2 rounded-lg border-[1.5px] px-3 py-2 text-sm font-medium ${
                          active
                            ? 'border-[var(--accent)] bg-[var(--bg-subtle)] text-[var(--ink-primary)]'
                            : 'border-[var(--border-control)] bg-[var(--bg-surface)] text-[var(--ink-primary)] hover:bg-[var(--bg-subtle)]'
                        }`}
                      >
                        <span className="flex items-center gap-2">
                          <input
                            type="radio"
                            name="variant"
                            checked={active}
                            onChange={() => setVariantId(v.id)}
                            className="h-4 w-4 accent-[var(--accent)]"
                          />
                          <span>{v.nama}</span>
                        </span>
                        <span className="tabular-nums text-[var(--ink-muted)]">
                          {v.price_delta > 0 ? `+${formatRupiah(v.price_delta)}` : 'Standar'}
                        </span>
                      </label>
                    );
                  })}
                </div>
              </fieldset>
            )}

            {productGroups.map((group) => {
              const single = group.max_select === 1;
              return (
                <fieldset key={group.id} className="space-y-2">
                  <legend className="text-sm font-semibold text-[var(--ink-primary)]">
                    {group.nama}
                    <span className="ml-2 font-normal text-[var(--ink-muted)]">
                      {single ? 'Pilih maksimal 1' : `Pilih maksimal ${group.max_select}`}
                    </span>
                  </legend>
                  <div className="grid grid-cols-1 gap-2 sm:grid-cols-2">
                    {group.modifiers.map((mod) => {
                      const checked = selectedModIds.includes(mod.id);
                      return (
                        <label
                          key={mod.id}
                          className={`flex min-h-11 items-center justify-between gap-2 rounded-lg border-[1.5px] px-3 py-2 text-sm font-medium ${
                            checked
                              ? 'border-[var(--accent)] bg-[var(--bg-subtle)] text-[var(--ink-primary)]'
                              : 'border-[var(--border-control)] bg-[var(--bg-surface)] text-[var(--ink-primary)] hover:bg-[var(--bg-subtle)]'
                          }`}
                        >
                          <span className="flex items-center gap-2">
                            <input
                              type="checkbox"
                              checked={checked}
                              onChange={() => toggleModifier(group, mod.id)}
                              className="h-4 w-4 accent-[var(--accent)]"
                            />
                            <span>{mod.nama}</span>
                          </span>
                          {mod.price_delta > 0 && (
                            <span className="tabular-nums text-[var(--ink-muted)]">
                              +{formatRupiah(mod.price_delta)}
                            </span>
                          )}
                        </label>
                      );
                    })}
                  </div>
                </fieldset>
              );
            })}

            <div>
              <label htmlFor={noteId} className="mb-1.5 block text-sm font-semibold text-[var(--ink-primary)]">
                Catatan khusus (opsional)
              </label>
              <input
                id={noteId}
                type="text"
                value={note}
                onChange={(e) => setNote(e.target.value)}
                placeholder="Contoh: Less ice, pisah gula"
                className="input-control"
                maxLength={120}
              />
            </div>

            {validationError && (
              <p
                role="alert"
                className="rounded-lg border border-[var(--danger-text)] bg-[var(--danger-bg)] px-3 py-2 text-sm font-medium text-[var(--danger-text)]"
              >
                {validationError}
              </p>
            )}
          </div>

          <div className="flex flex-wrap items-center justify-between gap-3 border-t border-[var(--border-subtle)] bg-[var(--bg-subtle)] px-5 py-4">
            <div className="flex items-center gap-2">
              <button
                type="button"
                aria-label="Kurangi jumlah"
                onClick={() => setQty((q) => Math.max(1, q - 1))}
                disabled={qty <= 1}
                className="flex min-h-11 min-w-11 items-center justify-center rounded-lg border-[1.5px] border-[var(--border-control)] bg-[var(--bg-surface)] text-lg font-bold text-[var(--ink-primary)] disabled:opacity-45"
              >
                -
              </button>
              <span className="min-w-8 text-center text-base font-bold tabular-nums">{qty}</span>
              <button
                type="button"
                aria-label="Tambah jumlah"
                onClick={() => setQty((q) => q + 1)}
                className="flex min-h-11 min-w-11 items-center justify-center rounded-lg border-[1.5px] border-[var(--border-control)] bg-[var(--bg-surface)] text-lg font-bold text-[var(--ink-primary)]"
              >
                +
              </button>
            </div>

            <button
              type="submit"
              autoFocus
              className="min-h-11 flex-1 rounded-lg bg-[var(--accent)] px-4 py-2.5 text-sm font-bold text-white hover:bg-[var(--accent-hover)] sm:flex-none sm:min-w-52 tabular-nums"
            >
              Tambahkan {formatRupiah(lineTotal)}
            </button>
          </div>
        </form>
      )}
    </NativeDialog>
  );
}
