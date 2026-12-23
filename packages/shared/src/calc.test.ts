import { describe, expect, it } from 'vitest';
import { calculateOrderPreview, formatRupiah, roundCash, roundHalfUp } from './calc.js';
import { generateIdempotencyKey } from './uuid.js';

describe('calculateOrderPreview (Blueprint Bagian 5)', () => {
  it('matches exact checkout example with 2 items, 1 modifier, 10% discount, 5% service, 10% PBJT, cash rounding', () => {
    const res = calculateOrderPreview({
      items: [
        {
          base_price: 22000,
          variant_price_delta: 5000,
          modifier_price_deltas: [6000],
          qty: 2,
        },
        {
          base_price: 25000,
          variant_price_delta: 0,
          modifier_price_deltas: [],
          qty: 1,
        },
      ],
      order_discount: { type: 'percent', value: 1000 },
      service_enabled: true,
      service_bp: 500,
      tax_enabled: true,
      pbjt_bp: 1000,
      cash_rounding: 100,
      points_per_amount: 10000,
      payment_method: 'cash',
    });

    expect(res.subtotal).toBe(91000);
    expect(res.item_discount_total).toBe(0);
    expect(res.order_discount).toBe(9100);
    expect(res.points_discount).toBe(0);
    expect(res.net).toBe(81900);
    expect(res.service_amount).toBe(4095);
    expect(res.tax_amount).toBe(8600);
    expect(res.total_before_rounding).toBe(94595);
    expect(res.rounding).toBe(5);
    expect(res.total).toBe(94600);
    expect(res.points_earned).toBe(8);
  });

  it('rounds down when remainder is below half of cash_rounding', () => {
    expect(roundCash(94540, 100)).toBe(94500);
    expect(roundHalfUp(94540, 100)).toBe(945);
    expect(roundCash(94550, 100)).toBe(94600);
  });

  it('does not apply cash rounding for non-cash payment methods', () => {
    const res = calculateOrderPreview({
      items: [{ base_price: 22340, variant_price_delta: 0, modifier_price_deltas: [], qty: 1 }],
      service_enabled: false,
      service_bp: 0,
      tax_enabled: false,
      pbjt_bp: 0,
      cash_rounding: 100,
      points_per_amount: 10000,
      payment_method: 'qris_static',
    });
    expect(res.total_before_rounding).toBe(22340);
    expect(res.rounding).toBe(0);
    expect(res.total).toBe(22340);
  });

  it('formats rupiah values cleanly', () => {
    expect(formatRupiah(94600)).toBe('Rp94.600');
    expect(formatRupiah(-40)).toBe('-Rp40');
    expect(formatRupiah(0)).toBe('Rp0');
  });
});

describe('generateIdempotencyKey', () => {
  it('generates valid UUIDv4 strings using getRandomValues without randomUUID', () => {
    const uuidV4Pattern =
      /^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/;
    const a = generateIdempotencyKey();
    const b = generateIdempotencyKey();
    expect(a).toMatch(uuidV4Pattern);
    expect(b).toMatch(uuidV4Pattern);
    expect(a).not.toBe(b);
  });
});
