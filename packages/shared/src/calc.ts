import type { DiscountInput, PaymentMethod } from './types.js';

export interface CalcItemInput {
  base_price: number;
  variant_price_delta: number;
  modifier_price_deltas: number[];
  qty: number;
  discount?: DiscountInput | null;
}

export interface CalcOrderInput {
  items: CalcItemInput[];
  order_discount?: DiscountInput | null;
  redeem_points?: number;
  point_value_rp?: number;
  service_enabled: boolean;
  service_bp: number;
  tax_enabled: boolean;
  pbjt_bp: number;
  cash_rounding: number;
  points_per_amount: number;
  payment_method: PaymentMethod;
}

export interface CalcOrderResult {
  line_totals: number[];
  item_discounts: number[];
  subtotal: number;
  item_discount_total: number;
  order_discount: number;
  points_discount: number;
  net: number;
  service_amount: number;
  tax_amount: number;
  total_before_rounding: number;
  rounding: number;
  total: number;
  points_earned: number;
}

export function roundHalfUp(numerator: number, denominator: number): number {
  if (denominator <= 0) return 0;
  if (numerator >= 0) {
    return Math.floor((numerator + Math.floor(denominator / 2)) / denominator);
  }
  return -Math.floor((-numerator + Math.floor(denominator / 2)) / denominator);
}

export function roundCash(amount: number, cashRounding: number): number {
  if (cashRounding <= 1) return amount;
  return roundHalfUp(amount, cashRounding) * cashRounding;
}

function computeDiscount(base: number, discount?: DiscountInput | null): number {
  if (!discount || base <= 0) return 0;
  const raw =
    discount.type === 'percent'
      ? roundHalfUp(base * discount.value, 10000)
      : discount.value;
  if (raw <= 0) return 0;
  return raw > base ? base : raw;
}

export function calculateOrderPreview(input: CalcOrderInput): CalcOrderResult {
  const line_totals: number[] = [];
  const item_discounts: number[] = [];
  let subtotal = 0;
  let item_discount_total = 0;

  for (const item of input.items) {
    const modSum = item.modifier_price_deltas.reduce((sum, d) => sum + d, 0);
    const unitTotal = item.base_price + item.variant_price_delta + modSum;
    const lineGross = unitTotal * item.qty;
    const lineDisc = computeDiscount(lineGross, item.discount);
    const lineNet = lineGross - lineDisc;
    line_totals.push(lineNet);
    item_discounts.push(lineDisc);
    subtotal += lineNet;
    item_discount_total += lineDisc;
  }

  const order_discount = computeDiscount(subtotal, input.order_discount);
  const afterOrderDisc = subtotal - order_discount;
  const rawPointsDisc = (input.redeem_points ?? 0) * (input.point_value_rp ?? 0);
  const points_discount = Math.max(0, Math.min(rawPointsDisc, afterOrderDisc));
  const net = Math.max(0, afterOrderDisc - points_discount);

  const service_amount = input.service_enabled
    ? roundHalfUp(net * input.service_bp, 10000)
    : 0;

  const taxBase = net + service_amount;
  const tax_amount = input.tax_enabled
    ? roundHalfUp(taxBase * input.pbjt_bp, 10000)
    : 0;

  const total_before_rounding = net + service_amount + tax_amount;
  const roundedTotal =
    input.payment_method === 'cash'
      ? roundCash(total_before_rounding, input.cash_rounding)
      : total_before_rounding;
  const rounding = roundedTotal - total_before_rounding;

  const points_earned =
    input.points_per_amount > 0
      ? Math.floor(net / input.points_per_amount)
      : 0;

  return {
    line_totals,
    item_discounts,
    subtotal,
    item_discount_total,
    order_discount,
    points_discount,
    net,
    service_amount,
    tax_amount,
    total_before_rounding,
    rounding,
    total: roundedTotal,
    points_earned,
  };
}

export function formatRupiah(amount: number): string {
  const isNegative = amount < 0;
  const abs = Math.abs(Math.trunc(amount));
  const formatted = abs.toString().replace(/\B(?=(\d{3})+(?!\d))/g, '.');
  return isNegative ? `-Rp${formatted}` : `Rp${formatted}`;
}
