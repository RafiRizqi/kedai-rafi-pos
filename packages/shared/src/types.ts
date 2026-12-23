export type ServiceType = 'dine_in' | 'takeaway';
export type PaymentMethod = 'cash' | 'qris_static' | 'qris_dynamic';
export type OrderStatus =
  | 'pending_payment'
  | 'paid'
  | 'voided'
  | 'partially_refunded'
  | 'refunded';

export interface OutletSettings {
  id: string;
  nama: string;
  alamat: string;
  npwp: string | null;
  pbjt_bp: number;
  service_bp: number;
  service_enabled: boolean;
  tax_enabled: boolean;
  cash_rounding: number;
  day_cutoff_hour: number;
  points_per_amount: number;
  point_value_rp: number;
}

export interface Station {
  id: string;
  nama: string;
  mode: 'printer' | 'kds' | 'both';
}

export interface Category {
  id: string;
  nama: string;
  station_id: string;
  sort: number;
}

export interface ProductVariant {
  id: string;
  product_id: string;
  nama: string;
  price_delta: number;
}

export interface Modifier {
  id: string;
  group_id: string;
  nama: string;
  price_delta: number;
}

export interface ModifierGroup {
  id: string;
  nama: string;
  min_select: number;
  max_select: number;
  modifiers: Modifier[];
}

export interface Product {
  id: string;
  category_id: string;
  nama: string;
  base_price: number;
  active: boolean;
  sold_out: boolean;
  sort: number;
  image_url: string | null;
  variants: ProductVariant[];
  modifier_group_ids: string[];
}

export interface DiningTable {
  id: string;
  label: string;
  area: string | null;
}

export interface ActiveDay {
  id: string;
  date: string;
  opened_at: number;
  order_seq: number;
}

export interface ActiveShift {
  id: string;
  device_id: string;
  user_id: string;
  opening_cash: number;
  opened_at: number;
}

export interface CashierInfo {
  id: string;
  nama: string;
  role: 'owner' | 'supervisor' | 'cashier';
}

export interface MenuResponse {
  outlet_settings: OutletSettings;
  stations: Station[];
  categories: Category[];
  products: Product[];
  modifier_groups: ModifierGroup[];
  tables: DiningTable[];
  active_day: ActiveDay;
  active_shift: ActiveShift;
  active_cashier: CashierInfo;
}

export interface DiscountInput {
  type: 'percent' | 'amount';
  value: number;
  reason?: string;
  approval_token?: string;
}

export interface OrderItemRequest {
  product_id: string;
  variant_id: string | null;
  modifier_ids: string[];
  qty: number;
  note: string;
  discount: DiscountInput | null;
}

export interface CreateOrderRequest {
  service_type: ServiceType;
  table_id: string | null;
  queue_tag: string | null;
  member_id: string | null;
  redeem_points: number;
  items: OrderItemRequest[];
  order_discount: DiscountInput | null;
  payment: {
    method: 'cash';
    tendered: number;
  };
}

export interface OrderItemModifierSnapshot {
  id: string;
  modifier_id: string;
  group_name: string;
  modifier_name: string;
  price_delta: number;
}

export interface OrderItemSnapshot {
  id: string;
  product_id: string;
  product_name: string;
  variant_id: string | null;
  variant_name: string | null;
  unit_price: number;
  qty: number;
  note: string;
  discount_amount: number;
  station_id: string;
  category_name: string;
  modifiers: OrderItemModifierSnapshot[];
}

export interface PaymentSnapshot {
  id: string;
  method: PaymentMethod;
  amount: number;
  tendered: number | null;
  change: number | null;
  status: string;
}

export interface OrderResponse {
  id: string;
  number: string;
  status: OrderStatus;
  service_type: ServiceType;
  table_id: string | null;
  table_label: string | null;
  queue_tag: string | null;
  subtotal: number;
  item_discount_total: number;
  order_discount: number;
  points_discount: number;
  net: number;
  service_amount: number;
  tax_amount: number;
  rounding: number;
  total: number;
  points_earned: number;
  receipt_token: string;
  payment: PaymentSnapshot;
  items: OrderItemSnapshot[];
  created_at: number;
  paid_at: number | null;
}

export interface CartModifierSelection {
  id: string;
  group_id: string;
  group_name: string;
  nama: string;
  price_delta: number;
}

export interface CartItem {
  cart_id: string;
  product_id: string;
  product_name: string;
  base_price: number;
  variant_id: string | null;
  variant_name: string | null;
  variant_price_delta: number;
  modifiers: CartModifierSelection[];
  qty: number;
  note: string;
}
