CREATE TABLE IF NOT EXISTS outlet_settings (
    id TEXT PRIMARY KEY,
    nama TEXT NOT NULL,
    alamat TEXT NOT NULL DEFAULT '',
    npwp TEXT,
    pbjt_bp INTEGER NOT NULL DEFAULT 1000,
    service_bp INTEGER NOT NULL DEFAULT 0,
    service_enabled INTEGER NOT NULL DEFAULT 0,
    tax_enabled INTEGER NOT NULL DEFAULT 1,
    cash_rounding INTEGER NOT NULL DEFAULT 100,
    day_cutoff_hour INTEGER NOT NULL DEFAULT 4,
    points_per_amount INTEGER NOT NULL DEFAULT 10000,
    point_value_rp INTEGER NOT NULL DEFAULT 100,
    rev INTEGER NOT NULL DEFAULT 1,
    updated_at INTEGER NOT NULL,
    deleted_at INTEGER
);

CREATE TABLE IF NOT EXISTS stations (
    id TEXT PRIMARY KEY,
    nama TEXT NOT NULL,
    mode TEXT NOT NULL CHECK (mode IN ('printer', 'kds', 'both')),
    printer_ip TEXT,
    printer_port INTEGER NOT NULL DEFAULT 9100,
    rev INTEGER NOT NULL DEFAULT 1,
    updated_at INTEGER NOT NULL,
    deleted_at INTEGER
);

CREATE TABLE IF NOT EXISTS categories (
    id TEXT PRIMARY KEY,
    nama TEXT NOT NULL,
    station_id TEXT NOT NULL REFERENCES stations(id),
    sort INTEGER NOT NULL DEFAULT 0,
    rev INTEGER NOT NULL DEFAULT 1,
    updated_at INTEGER NOT NULL,
    deleted_at INTEGER
);

CREATE TABLE IF NOT EXISTS products (
    id TEXT PRIMARY KEY,
    category_id TEXT NOT NULL REFERENCES categories(id),
    nama TEXT NOT NULL,
    base_price INTEGER NOT NULL,
    active INTEGER NOT NULL DEFAULT 1,
    sort INTEGER NOT NULL DEFAULT 0,
    image_url TEXT,
    rev INTEGER NOT NULL DEFAULT 1,
    updated_at INTEGER NOT NULL,
    deleted_at INTEGER
);

CREATE TABLE IF NOT EXISTS product_variants (
    id TEXT PRIMARY KEY,
    product_id TEXT NOT NULL REFERENCES products(id),
    nama TEXT NOT NULL,
    price_delta INTEGER NOT NULL DEFAULT 0,
    rev INTEGER NOT NULL DEFAULT 1,
    updated_at INTEGER NOT NULL,
    deleted_at INTEGER
);

CREATE TABLE IF NOT EXISTS modifier_groups (
    id TEXT PRIMARY KEY,
    nama TEXT NOT NULL,
    min_select INTEGER NOT NULL DEFAULT 0,
    max_select INTEGER NOT NULL DEFAULT 1,
    rev INTEGER NOT NULL DEFAULT 1,
    updated_at INTEGER NOT NULL,
    deleted_at INTEGER
);

CREATE TABLE IF NOT EXISTS modifiers (
    id TEXT PRIMARY KEY,
    group_id TEXT NOT NULL REFERENCES modifier_groups(id),
    nama TEXT NOT NULL,
    price_delta INTEGER NOT NULL DEFAULT 0,
    rev INTEGER NOT NULL DEFAULT 1,
    updated_at INTEGER NOT NULL,
    deleted_at INTEGER
);

CREATE TABLE IF NOT EXISTS product_modifier_groups (
    product_id TEXT NOT NULL REFERENCES products(id),
    group_id TEXT NOT NULL REFERENCES modifier_groups(id),
    PRIMARY KEY (product_id, group_id)
);

CREATE TABLE IF NOT EXISTS tables (
    id TEXT PRIMARY KEY,
    label TEXT NOT NULL,
    area TEXT,
    rev INTEGER NOT NULL DEFAULT 1,
    updated_at INTEGER NOT NULL,
    deleted_at INTEGER
);

CREATE TABLE IF NOT EXISTS users (
    id TEXT PRIMARY KEY,
    nama TEXT NOT NULL,
    role TEXT NOT NULL CHECK (role IN ('owner', 'supervisor', 'cashier')),
    pin_hash TEXT NOT NULL,
    active INTEGER NOT NULL DEFAULT 1,
    rev INTEGER NOT NULL DEFAULT 1,
    updated_at INTEGER NOT NULL,
    deleted_at INTEGER
);

CREATE TABLE IF NOT EXISTS product_availability (
    product_id TEXT PRIMARY KEY REFERENCES products(id),
    sold_out INTEGER NOT NULL DEFAULT 0,
    updated_at INTEGER NOT NULL,
    updated_by TEXT NOT NULL REFERENCES users(id)
);

CREATE TABLE IF NOT EXISTS devices (
    id TEXT PRIMARY KEY,
    nama TEXT NOT NULL,
    type TEXT NOT NULL CHECK (type IN ('cashier', 'kds', 'admin')),
    station_id TEXT REFERENCES stations(id),
    token_hash TEXT NOT NULL,
    receipt_printer_ip TEXT,
    receipt_printer_port INTEGER NOT NULL DEFAULT 9100,
    paper_width INTEGER NOT NULL DEFAULT 80 CHECK (paper_width IN (58, 80)),
    drawer_enabled INTEGER NOT NULL DEFAULT 0,
    last_seen INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS business_days (
    id TEXT PRIMARY KEY,
    date TEXT NOT NULL,
    opened_at INTEGER NOT NULL,
    closed_at INTEGER,
    order_seq INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE IF NOT EXISTS shifts (
    id TEXT PRIMARY KEY,
    device_id TEXT NOT NULL REFERENCES devices(id),
    user_id TEXT NOT NULL REFERENCES users(id),
    opening_cash INTEGER NOT NULL DEFAULT 0,
    opened_at INTEGER NOT NULL,
    closed_at INTEGER,
    counted_cash INTEGER,
    expected_cash INTEGER,
    difference INTEGER
);

CREATE TABLE IF NOT EXISTS orders (
    id TEXT PRIMARY KEY,
    business_day_id TEXT NOT NULL REFERENCES business_days(id),
    number TEXT NOT NULL,
    shift_id TEXT NOT NULL REFERENCES shifts(id),
    cashier_id TEXT NOT NULL REFERENCES users(id),
    service_type TEXT NOT NULL CHECK (service_type IN ('dine_in', 'takeaway')),
    table_id TEXT REFERENCES tables(id),
    queue_tag TEXT,
    member_id TEXT,
    status TEXT NOT NULL CHECK (status IN ('pending_payment', 'paid', 'voided', 'partially_refunded', 'refunded')),
    subtotal INTEGER NOT NULL,
    item_discount_total INTEGER NOT NULL DEFAULT 0,
    order_discount INTEGER NOT NULL DEFAULT 0,
    points_discount INTEGER NOT NULL DEFAULT 0,
    service_amount INTEGER NOT NULL DEFAULT 0,
    tax_amount INTEGER NOT NULL DEFAULT 0,
    rounding INTEGER NOT NULL DEFAULT 0,
    total INTEGER NOT NULL,
    receipt_token TEXT NOT NULL,
    created_at INTEGER NOT NULL,
    paid_at INTEGER
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_orders_day_number ON orders(business_day_id, number);
CREATE INDEX IF NOT EXISTS idx_orders_created_at ON orders(created_at DESC);

CREATE TABLE IF NOT EXISTS order_items (
    id TEXT PRIMARY KEY,
    order_id TEXT NOT NULL REFERENCES orders(id),
    product_id TEXT NOT NULL REFERENCES products(id),
    product_name TEXT NOT NULL,
    variant_id TEXT,
    variant_name TEXT,
    unit_price INTEGER NOT NULL,
    qty INTEGER NOT NULL CHECK (qty > 0),
    note TEXT NOT NULL DEFAULT '',
    discount_amount INTEGER NOT NULL DEFAULT 0,
    station_id TEXT NOT NULL REFERENCES stations(id),
    category_name TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_order_items_order_id ON order_items(order_id);

CREATE TABLE IF NOT EXISTS order_item_modifiers (
    id TEXT PRIMARY KEY,
    order_item_id TEXT NOT NULL REFERENCES order_items(id),
    modifier_id TEXT NOT NULL,
    group_name TEXT NOT NULL,
    modifier_name TEXT NOT NULL,
    price_delta INTEGER NOT NULL DEFAULT 0
);

CREATE INDEX IF NOT EXISTS idx_order_item_modifiers_item_id ON order_item_modifiers(order_item_id);

CREATE TABLE IF NOT EXISTS payments (
    id TEXT PRIMARY KEY,
    order_id TEXT NOT NULL REFERENCES orders(id),
    method TEXT NOT NULL CHECK (method IN ('cash', 'qris_static', 'qris_dynamic')),
    amount INTEGER NOT NULL,
    tendered INTEGER,
    change INTEGER,
    external_ref TEXT,
    status TEXT NOT NULL CHECK (status IN ('pending', 'settled', 'failed', 'expired', 'cancelled', 'late_settled')),
    created_at INTEGER NOT NULL,
    settled_at INTEGER
);

CREATE INDEX IF NOT EXISTS idx_payments_order_id ON payments(order_id);

CREATE TABLE IF NOT EXISTS idempotency_keys (
    key TEXT PRIMARY KEY,
    endpoint TEXT NOT NULL,
    request_hash TEXT NOT NULL,
    status_code INTEGER NOT NULL,
    response_json TEXT NOT NULL,
    created_at INTEGER NOT NULL
);
