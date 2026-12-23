import { create } from 'zustand';
import { persist } from 'zustand/middleware';
import {
  generateIdempotencyKey,
  type CartItem,
  type ServiceType,
} from '@pos/shared';

interface CartState {
  items: CartItem[];
  serviceType: ServiceType;
  tableId: string | null;
  queueTag: string;
  idempotencyKey: string;
  addItem: (item: Omit<CartItem, 'cart_id'>) => void;
  updateQty: (cartId: string, delta: number) => void;
  removeItem: (cartId: string) => void;
  setServiceType: (type: ServiceType) => void;
  setTableId: (tableId: string | null) => void;
  setQueueTag: (tag: string) => void;
  clearCart: () => void;
}

function buildCartSignature(item: Omit<CartItem, 'cart_id' | 'qty'>): string {
  const modKey = item.modifiers
    .map((m) => m.id)
    .sort()
    .join(',');
  return `${item.product_id}|${item.variant_id ?? ''}|${modKey}|${item.note.trim()}`;
}

export const useCartStore = create<CartState>()(
  persist(
    (set) => ({
      items: [],
      serviceType: 'dine_in',
      tableId: null,
      queueTag: '',
      idempotencyKey: generateIdempotencyKey(),

      addItem: (newItem) =>
        set((state) => {
          const normalizedNote = newItem.note.trim();
          const candidateSig = buildCartSignature({ ...newItem, note: normalizedNote });
          const existingIndex = state.items.findIndex(
            (it) => buildCartSignature(it) === candidateSig,
          );

          const nextKey =
            state.idempotencyKey && state.idempotencyKey.length > 0
              ? state.idempotencyKey
              : generateIdempotencyKey();

          if (existingIndex >= 0) {
            const updated = [...state.items];
            updated[existingIndex] = {
              ...updated[existingIndex],
              qty: updated[existingIndex].qty + newItem.qty,
            };
            return { items: updated, idempotencyKey: nextKey };
          }

          return {
            items: [
              ...state.items,
              {
                ...newItem,
                note: normalizedNote,
                cart_id: generateIdempotencyKey(),
              },
            ],
            idempotencyKey: nextKey,
          };
        }),

      updateQty: (cartId, delta) =>
        set((state) => {
          const nextItems = state.items
            .map((it) => (it.cart_id === cartId ? { ...it, qty: it.qty + delta } : it))
            .filter((it) => it.qty > 0);
          return { items: nextItems };
        }),

      removeItem: (cartId) =>
        set((state) => ({
          items: state.items.filter((it) => it.cart_id !== cartId),
        })),

      setServiceType: (serviceType) => set({ serviceType }),
      setTableId: (tableId) => set({ tableId }),
      setQueueTag: (queueTag) => set({ queueTag }),

      clearCart: () =>
        set({
          items: [],
          queueTag: '',
          idempotencyKey: generateIdempotencyKey(),
        }),
    }),
    {
      name: 'kedai-rafi-cart-v1',
    },
  ),
);
