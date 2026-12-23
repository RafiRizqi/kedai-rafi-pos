# Blueprint Sistem POS (Kafe / Restoran)

Dokumen desain teknis yang telah direvisi untuk v1. Semua keputusan fungsional berasal dari sesi brainstorming dan review arsitektur; detail teknis (library, skema tabel, protokol sync, dan kontrak API) menjadi acuan implementasi. Perilaku API pihak ketiga atau perangkat yang belum diuji langsung ditandai **`PERLU DIVERIFIKASI`**.

---

## 1. Ringkasan & Ruang Lingkup

Sistem Point of Sale (POS) ini adalah produk nyata untuk satu bisnis kafe/restoran dengan **satu outlet** dan **1–3 kasir**. Model transaksi adalah **bayar di depan** (*pay-first*) untuk layanan **dine-in** (mendukung nomor meja maupun nomor antrian/*table tent*, dipilih per order) dan **takeaway**. Sistem dirancang **offline-first** menggunakan **local hub** di dalam jaringan lokal outlet sehingga kasir, printer, laci kas, dan layar dapur (KDS) tetap beroperasi penuh saat koneksi internet mati.

### Tabel Ruang Lingkup

| Masuk v1 | Di luar v1 |
| --- | --- |
| 1 outlet, 1–3 kasir, bayar di depan | Multi-outlet / manajemen cabang |
| Dine-in (nomor meja atau antrian/*table tent*) & takeaway | Self-order pelanggan lewat QR meja |
| Menu: kategori, produk, varian, modifier/add-on, catatan | Pesanan ojol (GoFood/GrabFood/ShopeeFood) & harga kanal berbeda |
| Stok sederhana per menu (toggle *sold out* di hub) | Resep & pengurangan bahan baku (gram/ml) |
| Routing pesanan ke stasiun (Dapur/Bar): printer, KDS*, atau keduanya | Promo otomatis (*happy hour*, B1G1, bundle dinamis) |
| Kontrol printer struk & laci kas per perangkat (otomatis & manual) | Kartu EDC terintegrasi & split payment kompleks |
| Pembayaran tunai, QRIS statis (verifikasi manual), QRIS dinamis (Midtrans)* | Midtrans Refund API otomatis (ditunda ke v2) |
| PBJT Makanan & Minuman (UU HKPD, default 10%) & service charge opsional, pembulatan tunai | Multi-bahasa (hanya Bahasa Indonesia) |
| Role (`owner`, `supervisor`, `cashier`), login PIN, approval supervisor | Customer display (layar menghadap pelanggan) |
| Shift & manajemen laci kas (modal awal, kas masuk/keluar, selisih) | WhatsApp Business Cloud API resmi |
| Void (sebelum bayar) & refund sebagian/penuh (tunai atau manual Midtrans Dashboard; butuh approval) | Integrasi API langsung ke software akuntansi |
| Member berbasis nomor HP, poin & penukaran (jalan offline)* | Sistem tier/stamp card digital |
| Struk digital (link publik cloud) via `wa.me` & email (Resend)* | Aplikasi native Android/iOS atau desktop Electron/Tauri |
| Back-office cloud, 6 laporan utama (termasuk PBJT), ekspor Excel/CSV* | — |
| Backup SQLite otomatis ke Vercel Blob & restore dengan replay transaksi | — |

> *Tanda bintang (`*`) menandakan fitur yang **bisa ditunda** pada roadmap solo developer (lihat Bagian 15).*

---

## 2. Arsitektur

```mermaid
flowchart LR
    Cashier["Tablet Kasir (Browser LAN)"]
    KDS["Layar KDS (Browser LAN)"]
    AdminHub["Admin Hub (Browser di PC Hub)"]
    Hub["Hub Lokal (Go + SQLite WAL, Port 8080)"]
    Printer["Printer Thermal ESC/POS + Laci Kas (LAN TCP 9100)"]
    Cloud["Cloud Back-Office & Sync (Next.js di Vercel + Neon Postgres)"]
    Midtrans["Midtrans Core API & Webhook"]
    Resend["Resend (Email Struk)"]
    Blob["Vercel Blob (Backup SQLite)"]

    Cashier -- "HTTP + WebSocket (http://IP-Statis:8080)" --> Hub
    KDS -- "HTTP + WebSocket (http://IP-Statis:8080)" --> Hub
    AdminHub -- "HTTP (M1-M3 Admin, Status)" --> Hub
    Hub -- "TCP Raw 9100" --> Printer
    Hub -- "HTTPS Sync Push/Pull & QRIS" --> Cloud
    Hub -- "Signed Upload (gzip)" --> Blob
    Cloud -- "Charge, Cancel & Status API" --> Midtrans
    Midtrans -- "Webhook Notifikasi" --> Cloud
    Cloud -- "Kirim Struk Digital" --> Resend
```

### Komponen & Stack

- **Hub (`/hub`)**:
  - Satu binary **Go 1.2x** yang dijalankan di Windows mini PC/laptop sebagai Windows Service.
  - Library utama:
    - `chi` — HTTP router REST API.
    - `modernc.org/sqlite` — driver SQLite pure Go (tanpa CGO agar build silang/Windows mudah).
    - `github.com/coder/websocket` — koneksi WebSocket real-time untuk kasir & KDS.
    - `github.com/kardianos/service` — registrasi dan siklus hidup Windows Service (auto-start saat boot).
    - `github.com/grandcat/zeroconf` — opsional (fallback/bonus mDNS `http://pos.local:8080`).
    - Paket standar `embed` — menyematkan hasil build `pos-ui` langsung ke dalam binary.
  - Port default: **`8080`**.
  - **Prioritas jaringan LAN**: standar utama adalah **`http://<IP-statis>:8080`** melalui Static IP atau DHCP Reservation di router. mDNS (`http://pos.local:8080`) hanya digunakan sebagai **fallback/bonus** (bisa ditunda) karena dukungan resolusi `.local` di perangkat Android tidak merata.
  - **Konkurensi SQLite**: pisahkan connection pool menjadi dua agar transaksi kasir, sync, pencetakan, dan backup tidak saling memblokir atau terkena `SQLITE_BUSY`:
    - **`writerDB`**: `SetMaxOpenConns(1)` dengan DSN `_txlock=immediate` (memulai transaksi dengan `BEGIN IMMEDIATE` sehingga menghindari deadlock `SQLITE_BUSY_SNAPSHOT` di mode WAL). Dipakai untuk seluruh operasi tulis.
    - **`readerDB`**: multi-koneksi (mis. `SetMaxOpenConns(4)`–`8`) untuk seluruh query baca dan proses `VACUUM INTO` backup.
    - **PRAGMA wajib lewat DSN** (`_pragma=`) agar berlaku konsisten di setiap koneksi baru:
      - `_pragma=journal_mode(WAL)`
      - `_pragma=busy_timeout(5000)`
      - `_pragma=foreign_keys(1)`
      - `_pragma=synchronous(FULL)` — dipilih sebagai default agar transaksi yang sudah di-commit tidak hilang saat listrik mati mendadak (pada mode `WAL` + `NORMAL`, commit terakhir yang belum di-fsync bisa rollback saat kehilangan daya meskipun database tidak korup). Mode `NORMAL` hanya dipertimbangkan jika PC hub dilindungi **UPS**.

- **pos-ui (`/pos-ui`)**:
  - **React + Vite + TypeScript**, **TanStack Query**, **Zustand**, **Tailwind CSS**.
  - Satu SPA dengan route: `/kasir`, `/kds/:stationId`, `/admin` (admin sementara M1–M3 & pengaturan/status perangkat hub).
  - Di-build statis lalu di-embed ke binary hub (mulai M1; pada M0 dijalankan lewat dev server di localhost).
  - **Keterbatasan HTTP LAN (non-secure context)**:
    - Tidak memakai **service worker** (registrasi butuh HTTPS, sedangkan hub lokal sudah menjamin operasional offline di LAN).
    - **`crypto.randomUUID()` tidak tersedia** di HTTP LAN → pembuatan UUID klien wajib memakai `crypto.getRandomValues()` (tersedia di semua konteks termasuk HTTP).
    - **Screen Wake Lock API (`navigator.wakeLock`) tidak tersedia** di HTTP LAN → anti-sleep KDS memakai SOP perangkat ditambah fallback *silent video loop* (lihat Bagian 6).

- **cloud (`/cloud`)**:
  - **Next.js (App Router)** di **Vercel** (batas default request body Function 4,5 MB; Fluid compute durasi default 300 detik).
  - **Drizzle ORM** dengan driver **`@neondatabase/serverless` WebSocket `Pool`** (`drizzle-orm/neon-serverless`). **Bukan** `neon-http`, karena `neon-http` tidak mendukung *interactive transaction* (`db.transaction()`) yang diperlukan oleh batch sync dan Better Auth.
  - **Better Auth** untuk autentikasi back-office (login `owner` dan `supervisor` memakai email + password).
  - **Vercel Blob** untuk penyimpanan file backup SQLite terkompresi.
  - **Resend** untuk pengiriman struk digital dan alert rekonsiliasi email ke owner.
  - **Penjadwal auto-cancel QRIS 60 detik** (tidak bergantung pada expiry 5 menit Midtrans):
    - **Vercel Pro**: **Vercel Schedules** di `vercel.json` (`schedule: "* * * * *"`, `jitter: 1`, target private `function` dengan `experimentalTriggers: [{ type: "schedule/v1beta" }]` + `handleSchedule` dari `@vercel/schedules`). *(Pada Vercel Hobby, jadwal paling sering adalah setiap 15 menit dengan jitter wajib 15 menit sehingga tidak mencukupi untuk sweep 60 detik.)*
    - **Alternatif tanpa Vercel Pro (plan Hobby)**:
      - *Opsi A (event-driven)*: pesan tunda 60 detik per charge via **Vercel Queues** (`@vercel/queue` `send()` dengan `delaySeconds: 60`; ketersediaan/kuota pada plan Hobby **`PERLU DIVERIFIKASI`**) atau **Upstash QStash** (`Upstash-Delay: 60s`).
      - *Opsi B (external cron)*: Cloudflare Workers Cron Trigger / `cron-job.org` tiap 1 menit memanggil endpoint sweep terproteksi secret (`POST /api/internal/qris-sweep`).

- **packages/shared (`/packages/shared`) & Contract Test**:
  - Sumber kebenaran kontrak payload sync dan event WebSocket menggunakan skema **Zod v4**.
  - Di-generate ke **JSON Schema** menggunakan utilitas bawaan **`z.toJSONSchema()`**.
  - *Pitfall*: `z.bigint()` dan `z.int64()` tidak dapat direpresentasikan oleh `z.toJSONSchema()`, sehingga field uang dan timestamp pada kontrak Zod wajib menggunakan **`z.number().int()`**.
  - Struct Go di `/hub` ditulis manual dan dijaga sinkron dengan perintah terpusat di root monorepo: **`pnpm test:contracts`**, yang menjalankan (1) generator JSON Schema dari Zod dan (2) `go test ./hub/internal/contracts/...` menggunakan `github.com/santhosh-tekuri/jsonschema` terhadap struct Go dan fixture JSON bersama.
  - Dijalankan otomatis pada **pre-commit** memakai **lefthook**.

### Struktur Monorepo (pnpm Workspaces)

```text
POS/
├── hub/                # Server lokal Go (HTTP, WS, SQLite, ESC/POS, Windows service)
├── pos-ui/             # SPA React + Vite (Kasir, KDS, Admin Hub)
├── cloud/              # Next.js App Router (Back-office, Sync API, Midtrans, Struk publik)
├── packages/
│   └── shared/         # Skema Zod v4, hasil generate JSON Schema, fixture, tipe TS bersama
├── docs/               # Dokumentasi operasional, panduan instalasi hub, template ekspor
├── lefthook.yml        # Hook pre-commit (menjalankan pnpm test:contracts)
├── package.json
├── pnpm-workspace.yaml
└── BLUEPRINT.md
```

---

## 3. Konvensi Data

- **ID**: **UUIDv7** (string 36 karakter), dibuat oleh sisi yang memiliki data (hub untuk transaksi dan operasional; cloud untuk master data; pembuatan member baru di hub tetap menggunakan UUIDv7 dari hub).
- **Idempotency Key**: **UUIDv4** yang dibuat klien menggunakan **`crypto.getRandomValues()`** (jangan `crypto.randomUUID()` karena tidak tersedia di HTTP LAN). Disimpan di `localStorage` bersama keranjang/aksi hingga respons sukses diterima atau pengguna membatalkan secara eksplisit, sehingga retry/reload tidak pernah membuat transaksi atau gerakan laci ganda.
- **Uang**: integer rupiah (`int64` di Go/SQLite, `bigint` di Postgres, `z.number().int()` pada kontrak JSON). Tidak menggunakan floating point atau desimal.
- **Persentase**: integer **basis poin** (`bp`), di mana `1000` = `10%`, `500` = `5%`, `10000` = `100%`.
- **Waktu**: selalu disimpan dalam **UTC** (Unix milidetik integer di SQLite; `timestamptz` di Postgres). Penentuan hari bisnis (*business day*) dan pelaporan harian menggunakan zona waktu **`Asia/Jakarta` (WIB, UTC+7)**.
- **Soft Delete**: master data memakai kolom `deleted_at` (nullable) agar referensi historis dan replikasi *pull* tetap konsisten.
- **Immutability Transaksi**: data transaksi tidak pernah dihapus atau diubah nilainya setelah tercatat. Koreksi dilakukan lewat alur `void` (sebelum bayar) atau `refund` (setelah bayar) beserta jejak audit.
- **Snapshot pada Order Item**: setiap baris `order_items` dan `order_item_modifiers` menyimpan salinan nama, varian, harga satuan, modifier, dan `station_id` pada saat transaksi terjadi, sehingga perubahan menu di masa depan tidak merusak laporan historis maupun cetak ulang struk.

---

## 4. Model Data

### Diagram Relasi Entitas Inti

```mermaid
erDiagram
    CATEGORIES ||--o{ PRODUCTS : contains
    STATIONS ||--o{ CATEGORIES : routes
    PRODUCTS ||--o{ PRODUCT_VARIANTS : has
    PRODUCTS ||--o{ PRODUCT_MODIFIER_GROUPS : allows
    MODIFIER_GROUPS ||--o{ MODIFIERS : defines
    MODIFIER_GROUPS ||--o{ PRODUCT_MODIFIER_GROUPS : linked
    PRODUCTS ||--o| PRODUCT_AVAILABILITY : status

    BUSINESS_DAYS ||--o{ ORDERS : groups
    DEVICES ||--o{ SHIFTS : hosts
    SHIFTS ||--o{ ORDERS : records
    SHIFTS ||--o{ CASH_MOVEMENTS : tracks
    USERS ||--o{ SHIFTS : opens
    USERS ||--o{ ORDERS : serves
    MEMBERS ||--o{ ORDERS : places
    MEMBERS ||--o{ POINT_LEDGER : accumulates
    MEMBERS ||--o{ MEMBER_ALIASES : canonical_for

    ORDERS ||--o{ ORDER_ITEMS : contains
    ORDER_ITEMS ||--o{ ORDER_ITEM_MODIFIERS : customizes
    ORDERS ||--o{ PAYMENTS : settled_by
    ORDERS ||--o{ REFUNDS : reversed_by
    REFUNDS ||--o{ REFUND_ITEMS : covers
    ORDERS ||--o{ KITCHEN_TICKETS : dispatches
    KITCHEN_TICKETS ||--o{ KITCHEN_TICKET_ITEMS : lists
```

### A. Tabel Master (Cloud-owned)

Setiap tabel master memiliki kolom standar sinkronisasi: `rev bigint` (monoton naik dan **commit-ordered** dari baris tunggal **`master_rev_counter`**, bukan Postgres `SEQUENCE`), `updated_at`, dan `deleted_at` (nullable).

| Tabel | Kolom Utama & Tipe | Kepemilikan | Catatan |
| --- | --- | --- | --- |
| `outlet_settings` | `id uuid`, `nama text`, `alamat text`, `npwp text?`, `pbjt_bp int` (default `1000`), `service_bp int`, `service_enabled bool`, `tax_enabled bool`, `cash_rounding int` (default `100`), `day_cutoff_hour int` (default `4`, WIB), `points_per_amount bigint` (default `10000`), `point_value_rp bigint` (default `100`) | Cloud-owned | Satu baris aktif; lebar kertas dipindah ke `devices` |
| `stations` | `id uuid`, `nama text`, `mode text` (`printer`\|`kds`\|`both`), `printer_ip text?`, `printer_port int` (default `9100`) | Cloud-owned | Misal: Dapur, Bar |
| `categories` | `id uuid`, `nama text`, `station_id uuid`, `sort int` | Cloud-owned | Menentukan routing stasiun |
| `products` | `id uuid`, `category_id uuid`, `nama text`, `base_price bigint`, `active bool`, `sort int`, `image_url text?` | Cloud-owned | — |
| `product_variants` | `id uuid`, `product_id uuid`, `nama text`, `price_delta bigint` | Cloud-owned | Selisih harga dari `base_price` |
| `modifier_groups` | `id uuid`, `nama text`, `min_select int`, `max_select int` | Cloud-owned | Contoh: Level Gula, Topping |
| `modifiers` | `id uuid`, `group_id uuid`, `nama text`, `price_delta bigint` | Cloud-owned | — |
| `product_modifier_groups` | `product_id uuid`, `group_id uuid` (PK gabungan) | Cloud-owned | Relasi M:N produk & grup modifier |
| `tables` | `id uuid`, `label text`, `area text?` | Cloud-owned | Daftar meja dine-in |
| `users` | `id uuid`, `nama text`, `role text` (`owner`\|`supervisor`\|`cashier`), `pin_hash text` (argon2id), `active bool` | Cloud-owned | Email login back-office dikelola Better Auth di cloud |
| `members` | `id uuid`, `phone text` (unik, E.164), `nama text`, `email text?`, `created_at` | Cloud-owned (create juga boleh di Hub) | Edit hanya di cloud; bentrok nomor HP diselesaikan via `member_aliases` |

### B. Tabel Operasional (Hub-owned)

Data operasional dibuat di hub dan direplikasi satu arah (append/upsert event) ke tabel cermin di cloud.

| Tabel | Kolom Utama & Tipe | Kepemilikan | Catatan |
| --- | --- | --- | --- |
| `product_availability` | `product_id uuid` (PK), `sold_out bool`, `updated_at`, `updated_by uuid` | Hub-owned | Boleh di-toggle cepat oleh kasir/supervisor |
| `devices` | `id uuid`, `nama text`, `type text` (`cashier`\|`kds`\|`admin`), `station_id uuid?`, `token_hash text`, `receipt_printer_ip text?`, `receipt_printer_port int` (default `9100`), `paper_width int` (`58`\|`80`, default `80`), `drawer_enabled bool` (default `false`), `last_seen` | Hub-owned | Konfigurasi printer struk, laporan shift & laci kas per perangkat |
| `business_days` | `id uuid`, `date text` (`YYYY-MM-DD`, Asia/Jakarta), `opened_at`, `closed_at?`, `order_seq int` | Hub-owned | `order_seq` reset ke 0 tiap buka hari baru |
| `shifts` | `id uuid`, `device_id uuid`, `user_id uuid`, `opening_cash bigint`, `opened_at`, `closed_at?`, `counted_cash bigint?`, `expected_cash bigint?`, `difference bigint?` | Hub-owned | — |
| `cash_movements` | `id uuid`, `shift_id uuid`, `type text` (`in`\|`out`), `amount bigint`, `reason text`, `user_id uuid`, `created_at` | Hub-owned | Kas masuk/keluar di luar penjualan |
| `orders` | `id uuid`, `business_day_id uuid`, `number text` (`A001`), `shift_id uuid`, `cashier_id uuid`, `service_type text` (`dine_in`\|`takeaway`), `table_id uuid?`, `queue_tag text?`, `member_id uuid?`, `status text` (`pending_payment`\|`paid`\|`voided`\|`partially_refunded`\|`refunded`), `subtotal bigint`, `item_discount_total bigint`, `order_discount bigint`, `points_discount bigint`, `service_amount bigint`, `tax_amount bigint`, `rounding bigint`, `total bigint`, `receipt_token text`, `created_at`, `paid_at?` | Hub-owned | `total` adalah nilai akhir setelah pajak, service, dan pembulatan tunai (jika berlaku) |
| `order_items` | `id uuid`, `order_id uuid`, `product_id uuid`, `product_name text`, `variant_id uuid?`, `variant_name text?`, `unit_price bigint`, `qty int`, `note text?`, `discount_amount bigint`, `station_id uuid`, `category_name text` | Hub-owned | Snapshot harga = `base_price + variant delta`; `discount_amount` adalah diskon item |
| `order_item_modifiers` | `id uuid`, `order_item_id uuid`, `modifier_id uuid`, `group_name text`, `modifier_name text`, `price_delta bigint` | Hub-owned | Snapshot modifier |
| `discounts` | `id uuid`, `order_id uuid`, `order_item_id uuid?`, `type text` (`percent`\|`amount`), `value bigint` (`bp` jika `percent`, rupiah jika `amount`), `computed_amount bigint`, `approved_by uuid`, `reason text`, `created_at` | Hub-owned | `order_item_id` null berarti diskon level order |
| `payments` | `id uuid`, `order_id uuid`, `method text` (`cash`\|`qris_static`\|`qris_dynamic`), `amount bigint`, `tendered bigint?`, `change bigint?`, `external_ref text?`, `status text` (`pending`\|`settled`\|`failed`\|`expired`\|`cancelled`\|`late_settled`), `created_at`, `settled_at?` | Hub-owned | `late_settled` menandai pembayaran terlambat yang butuh rekonsiliasi |
| `refunds` | `id uuid`, `order_id uuid`, `shift_id uuid`, `method text` (`cash`\|`qris_manual`), `status text` (`completed`\|`pending_manual_refund`), `amount bigint`, `rounding bigint` (default `0`), `cash_out bigint` (default `0`), `reason text`, `approved_by uuid`, `settled_by text?`, `settled_at?`, `created_at` | Hub-owned | `cash_out` = uang fisik keluar laci (`0` untuk `qris_manual`) |
| `refund_items` | `id uuid`, `refund_id uuid`, `order_item_id uuid`, `qty int`, `amount bigint` | Hub-owned | Jumlah & nominal proporsional item yang di-refund |
| `kitchen_tickets` | `id uuid`, `order_id uuid`, `station_id uuid`, `status text` (`new`\|`preparing`\|`ready`\|`done`\|`cancelled`), `created_at`, `preparing_at?`, `ready_at?`, `done_at?`, `cancelled_at?` | Hub-owned | Satu order bisa menghasilkan >1 tiket bila lintas stasiun |
| `kitchen_ticket_items` | `id uuid`, `ticket_id uuid`, `order_item_id uuid`, `qty int`, `cancelled_qty int` (default `0`) | Hub-owned | Melacak pembatalan sebagian/penuh akibat refund |
| `point_ledger` | `id uuid`, `member_id uuid`, `order_id uuid?`, `delta int`, `reason text` (`earn`\|`redeem`\|`redeem_release`\|`redeem_refund`\|`earn_reversal`\|`adjust`), `created_at` | Hub-owned | Append-only; saldo poin = `SUM(delta)` |
| `print_jobs` | `id uuid`, `station_id uuid?`, `device_id uuid?`, `target_ip text`, `target_port int`, `kind text` (`receipt`\|`ticket`\|`ticket_cancel`\|`shift_report`\|`drawer_kick`), `priority int` (default `0`), `payload blob/text`, `status text` (`queued`\|`printing`\|`done`\|`failed`), `attempts int`, `last_error text?`, `created_at`, `updated_at` | Hub-owned | `drawer_kick` memakai prioritas tinggi (`10`) dan **tanpa retry** (`max_attempts = 1`); hanya lokal di hub |
| `idempotency_keys` | `key text PK` (UUIDv4 klien), `endpoint text`, `request_hash text` (SHA-256), `status_code int`, `response_json text`, `created_at` | Hub-owned | Mencegah duplikasi; dibersihkan berkala (> 7 hari); lokal di hub |
| `approvals` | `id uuid`, `action text` (`discount`\|`refund`\|`drawer_open`), `requested_by uuid`, `approved_by uuid`, `order_id uuid?`, `used_at?`, `expires_at`, `created_at` | Hub-owned | Audit penggunaan PIN supervisor |
| `audit_log` | `id uuid`, `actor_id uuid?`, `action text`, `entity text`, `entity_id text?`, `detail json`, `created_at` | Hub-owned | Catatan aktivitas sensitif termasuk buka laci & `late_settled` |
| `sync_outbox` | `seq integer PK autoincrement`, `event_id uuid unique`, `type text`, `payload json`, `created_at`, `acked_at?` | Hub-owned | Antrian push lokal |
| `sync_state` | `id int PK` (selalu `1`), `last_pull_rev bigint`, `last_push_seq bigint`, `master_locked bool`, `hub_id uuid?`, `hub_token_encrypted text?` | Hub-owned | Status sinkronisasi tunggal |

### C. Tabel Cloud Saja

| Tabel | Kolom Utama & Tipe | Catatan |
| --- | --- | --- |
| `hubs` | `id uuid`, `nama text`, `token_hash text`, `revoked_at timestamptz?`, `last_seen timestamptz`, `last_push_seq bigint`, `last_pull_rev bigint`, `created_at` | Kredensial hub terpairing; token lama dicabut saat restore |
| `pairing_codes` | `id uuid`, `code_hash text`, `expires_at timestamptz`, `used_at timestamptz?`, `created_by text` | Kode 8 karakter, berlaku 10 menit, sekali pakai |
| `master_rev_counter` | `id int PK CHECK (id = 1)`, `rev bigint NOT NULL DEFAULT 0` | Counter global serial untuk mencegah *out-of-order commit* saat sync pull |
| `sync_events` | `id bigserial PK`, `hub_id uuid`, `hub_seq bigint`, `event_id uuid unique`, `type text`, `payload jsonb`, `received_at timestamptz` | Unique `(hub_id, hub_seq)`; dipakai untuk audit & **replay saat restore** |
| `member_aliases` | `alias_id uuid PK`, `canonical_id uuid` (FK → `members.id`), `created_at timestamptz` | Pemetaan ID saat bentrok nomor HP member |
| `qris_charges` | `hub_payment_id uuid PK`, `hub_id uuid`, `order_id uuid`, `amount bigint`, `qr_string text`, `status text`, `reconciliation_status text` (`none`\|`needs_refund`\|`resolved`, default `none`), `midtrans_tx_id text?`, `last_polled_at timestamptz`, `expires_at timestamptz`, `cancelled_at timestamptz?`, `hub_acked_at timestamptz?`, `raw_notification jsonb?`, `updated_at` | Pelacak charge Midtrans, auto-cancel, rekonsiliasi & status ack `late_settlement` oleh hub |
| `email_jobs` | `id uuid`, `order_id uuid?`, `kind text` (`receipt`\|`late_settlement_alert`), `to_email text`, `status text` (`queued`\|`sent`\|`failed`), `provider_id text?`, `last_error text?`, `created_at`, `sent_at?` | Antrian pengiriman Resend |
| `backups` | `id uuid`, `hub_id uuid`, `kind text` (`hourly`\|`shift_close`), `blob_url text`, `size_bytes bigint`, `checksum text`, `max_acked_seq bigint`, `created_at` | Metadata backup SQLite |
| *Tabel cermin hub-owned* | Struktur mengikuti Bagian B (`orders`, `order_items`, `order_item_modifiers`, `discounts`, `payments`, `refunds`, `refund_items`, `shifts`, `cash_movements`, `business_days`, `point_ledger`, `product_availability`, `kitchen_tickets`, dll.) | Diisi idempoten oleh `POST /api/sync/push` |

---

## 5. Aturan Perhitungan

Urutan perhitungan wajib identik antara preview di `pos-ui` dan validasi final di `hub` (hub adalah otoritas angka final).

1. **Harga baris** = `(base_price + variant_price_delta + Σ modifier_price_delta) × qty`.
2. **Diskon item**: kurangi diskon pada baris tersebut (jika `%`, dihitung `round_half_up(harga_baris × value_bp / 10000)`).
3. **Subtotal** = jumlah seluruh harga baris setelah diskon item (`subtotal = Σ baris_setelah_diskon_item`). Nilai total diskon item disimpan di `item_discount_total`.
4. **Diskon order manual**: kurangi diskon level order (jika `%`, dihitung `round_half_up(subtotal × value_bp / 10000)`).
5. **Potongan poin**: kurangi nilai tukar poin (`jumlah_poin × point_value_rp`). Penukaran poin diperlakukan sebagai diskon sehingga **mengurangi dasar pajak dan service**.
6. **Net** = `subtotal - order_discount - points_discount` (minimum `0`).
7. **Service charge** = jika `service_enabled`, `round_half_up(Net × service_bp / 10000)`; jika mati, `0`.
8. **PBJT Makanan & Minuman** = jika `tax_enabled`, `round_half_up((Net + Service) × pbjt_bp / 10000)`; jika mati, `0`. (UU No. 1 Tahun 2022 tentang HKPD menetapkan tarif paling tinggi 10% sesuai Perda setempat.)
9. **Total sebelum pembulatan** = `Net + Service + PBJT`.
10. **Pembulatan tunai**: berlaku **hanya** untuk metode pembayaran `cash`. Nilai dibulatkan ke kelipatan `cash_rounding` terdekat (default `Rp100`, *half-up*). Selisih (`total_dibulatkan - total_sebelum_pembulatan`) disimpan di `rounding` (bisa positif atau negatif). Untuk QRIS statis/dinamis, `rounding = 0`.
    - *Ganti metode dari `pending_payment`*: jika order `pending_payment` (sebelumnya `rounding = 0`) dilunasi dengan `cash` lewat `POST /api/orders/:id/payments`, `rounding` dan `total` **dihitung ulang** memakai `cash_rounding`. Jika dilunasi dengan `qris_static`, `rounding` tetap `0`.

### Aturan Poin & Refund

- **Reservasi poin (`redeem`)**: saat `POST /api/orders` (termasuk order `pending_payment`), `redeem_points` langsung ditulis ke `point_ledger` (`reason = redeem`, `delta = -redeem_points`) di dalam transaksi `writerDB` (`SetMaxOpenConns(1)` + `BEGIN IMMEDIATE`) setelah memverifikasi `SUM(delta) >= redeem_points`. Dengan cara ini poin yang sedang dipakai order pending tidak bisa terpakai dua kali.
- **Pelepasan reservasi (`redeem_release`)**: saat order `pending_payment` di-void (termasuk setelah QRIS expired/dibatalkan), tulis `point_ledger` (`reason = redeem_release`, `delta = +redeem_points`).
- **Perolehan poin (`earn`)**: `floor(Net / points_per_amount)`. Dicatat ke `point_ledger` (`reason = earn`) saat order berstatus `paid`.
- **Refund & pembulatan refund tunai**:
  - Nilai refund proporsional (`amount`) dihitung dari proporsi kontribusi baris yang di-refund terhadap `subtotal`, termasuk porsi diskon order/poin, service, dan PBJT terkait.
  - Untuk **`method = cash`**: `cash_out = cash_round(amount)` (kelipatan `cash_rounding` terdekat, *half-up*) dan `rounding = cash_out - amount`. Khusus **refund penuh** (atau refund sisa item terakhir) dengan `method = cash`: hitung sisa dari **`total_dibayar_awal - Σ(semua refund sebelumnya)`**, di mana setiap refund sebelumnya dihitung sebesar `cash_out` (jika `cash`) ditambah `amount` (jika `qris_manual`), lalu terapkan `cash_out = cash_round(sisa)` dan `rounding = cash_out - amount_proporsional_sisa`. (Jika order awal dan seluruh refund sebelumnya bertipe `cash`, nilai sisa sudah berupa kelipatan `cash_rounding` sehingga total kas keluar sama persis dengan uang yang pernah diterima.)
  - Untuk **`method = qris_manual`**: `rounding = 0` dan `cash_out = 0` (tidak mengurangi laci kas).
- **Pengembalian poin yang ditukar (`redeem_refund`)**: saat refund, kembalikan proporsional poin yang dulu ditukar: `delta = +floor(redeem_points_awal × proporsi_refund)`. Refund penuh mengembalikan seluruh sisa poin yang belum dikembalikan.
- **Pembalikan poin yang didapat (`earn_reversal`)**: saat refund, balik proporsional poin yang dulu diperoleh: `delta = -floor(poin_earned_awal × proporsi_refund)`. Refund penuh membalik seluruh sisa poin yang belum dibalik.
- Jika item yang di-refund berstatus `sold_out`, layar konfirmasi menampilkan pengingat untuk mengecek ketersediaan (tidak otomatis mengubah status).

### Contoh Perhitungan Checkout Lengkap

Asumsi pengaturan outlet: `service_enabled = true` (`service_bp = 500` / 5%), `tax_enabled = true` (`pbjt_bp = 1000` / 10%), `cash_rounding = 100`, `points_per_amount = 10000`.

Pesanan (2 item, 1 modifier, diskon order 10%, tanpa tukar poin, bayar tunai Rp100.000):

1. **Baris 1**: Kopi Susu Gula Aren — `base_price` Rp22.000 + varian Large Rp5.000 + modifier Extra Shot Rp6.000 = Rp33.000 × qty 2 = **Rp66.000** (diskon item: Rp0).
2. **Baris 2**: Croissant Butter — `base_price` Rp25.000 × qty 1 = **Rp25.000** (diskon item: Rp0).
3. **Subtotal**: Rp66.000 + Rp25.000 = **Rp91.000**.
4. **Diskon order 10%** (`1000 bp`): `round_half_up(91000 × 1000 / 10000)` = **Rp9.100**.
5. **Potongan poin**: **Rp0**.
6. **Net**: Rp91.000 − Rp9.100 − Rp0 = **Rp81.900**.
7. **Service 5%** (`500 bp`): `round_half_up(81900 × 500 / 10000)` = **Rp4.095**.
8. **Dasar PBJT**: Rp81.900 + Rp4.095 = Rp85.995. **PBJT 10%** (`1000 bp`): `round_half_up(85995 × 1000 / 10000)` = `8599,5` → **Rp8.600**.
9. **Total sebelum pembulatan**: Rp85.995 + Rp8.600 = **Rp94.595**.
10. **Pembulatan tunai (ke Rp100 terdekat)**: Rp94.595 → **Rp94.600** (`rounding = +5`).
11. **Tunai diterima**: Rp100.000 → **Kembalian**: Rp100.000 − Rp94.600 = **Rp5.400**.
12. **Poin didapat (`earn`)**: `floor(81900 / 10000)` = **8 poin**.

### Contoh Refund Sebagian Tunai (Lanjutan dari Contoh di Atas)

Pelanggan me-refund **Baris 2** (Croissant Butter, Rp25.000) dengan metode `cash`:

1. **Proporsi refund**: `25000 / 91000`.
2. **Net proporsional**: `round_half_up(81900 × 25000 / 91000)` = **Rp22.500**.
3. **Service 5%**: `round_half_up(22500 × 500 / 10000)` = **Rp1.125**.
4. **Dasar PBJT**: Rp22.500 + Rp1.125 = Rp23.625. **PBJT 10%**: `round_half_up(23625 × 1000 / 10000)` = `2362,5` → **Rp2.363**.
5. **`amount` (sebelum pembulatan)**: Rp23.625 + Rp2.363 = **Rp25.988**.
6. **Pembulatan refund tunai (`cash_rounding = 100`)**: Rp25.988 → **`cash_out` = Rp26.000** (`rounding = +12`).
7. **Pembalikan poin (`earn_reversal`)**: `-floor(8 × 25000 / 91000)` = **-2 poin**.
8. **Jika Baris 1 kemudian ikut di-refund (menjadi refund penuh)**: `cash_out = 94600 - 26000` = **Rp68.600** (total kas keluar `26000 + 68600 = 94600`, cocok persis dengan uang masuk awal), dan `earn_reversal = -(8 - 2)` = **-6 poin**. *(Catatan: jika sebelumnya ada refund `qris_manual`, nominal `amount`-nya ikut dikurangkan dari `total_dibayar_awal` sebelum dibulatkan.)*

---

## 6. Alur Bisnis Utama

### State Order

```mermaid
stateDiagram-v2
    [*] --> pending_payment : Buat order QRIS dinamis (reservasi poin)
    [*] --> paid : Checkout tunai atau QRIS statis
    pending_payment --> paid : QRIS settlement / ganti metode (tunai atau QRIS statis)
    pending_payment --> voided : Void tanpa PIN (lepas poin & cancel QRIS)
    paid --> partially_refunded : Refund sebagian (PIN supervisor + alasan)
    paid --> refunded : Refund penuh (PIN supervisor + alasan)
    partially_refunded --> partially_refunded : Refund sebagian lanjutan
    partially_refunded --> refunded : Sisa item di-refund semua
    voided --> [*]
    refunded --> [*]
```

- **Void** hanya berlaku untuk order `pending_payment` dan **tidak membutuhkan PIN**. Saat void, charge QRIS aktif dibatalkan dan reservasi poin dilepas (`redeem_release`).
- **Refund** (sebagian atau penuh) berlaku untuk order `paid` / `partially_refunded`, **wajib** memakai approval token PIN supervisor dan mengisi alasan.

### Checkout Tunai / QRIS Statis

1. Keranjang hanya disimpan di state klien (`pos-ui`, Zustand) bersama `Idempotency-Key` (UUIDv4 dari `crypto.getRandomValues()` di `localStorage`).
2. Untuk **tunai**, kasir memasukkan uang diterima; untuk **QRIS statis**, pelanggan memindai QR cetak lalu kasir mengecek notifikasi/mutasi di HP dan menekan **"Sudah diterima"**.
3. Klien memanggil `POST /api/orders` dengan header `Idempotency-Key`.
4. Dalam **satu transaksi `writerDB` (`BEGIN IMMEDIATE`)**, hub memeriksa `idempotency_keys`, menghitung ulang total, menginkrementasi `business_days.order_seq` (`A001`), membuat `orders`, `order_items`, `order_item_modifiers`, `payments` (`settled`), `point_ledger` (`redeem` bila ada & `earn`), `kitchen_tickets`, `print_jobs` (struk, tiket printer, dan **`drawer_kick`** prioritas tinggi jika tunai dan `device.drawer_enabled = true`), menyimpan respons di `idempotency_keys`, serta menulis event `order.paid` (dan `point_ledger.created` bila ada) ke `sync_outbox`.
5. Setelah commit, hub memicu worker cetak dan menyiarkan WebSocket `order.paid` serta `ticket.created`.

### QRIS Dinamis (Midtrans), Ganti Metode & Late Settlement

```mermaid
sequenceDiagram
    participant UI as Tablet Kasir
    participant Hub as Hub Lokal
    participant Cloud as Cloud API
    participant MT as Midtrans

    UI->>Hub: POST /api/orders (pending_payment, reservasi poin, tulis order.created ke outbox)
    Hub-->>UI: order_id, total (rounding 0)
    UI->>Hub: POST /api/orders/:id/payments/qris
    Hub->>Cloud: POST /api/payments/qris (hub_payment_id, order_id, amount)
    Cloud->>MT: Core API charge (payment_type: qris, order_id = hub_payment_id, custom_expiry: 5 menit)
    MT-->>Cloud: qr_string, expiry_time (5 menit)
    Cloud-->>Hub: qr_string, expires_at
    Hub-->>UI: Tampilkan QR code

    loop Setiap 3 detik selama pending
        Hub->>Cloud: GET /api/payments/qris/:hub_payment_id
        Note over Cloud: Update last_polled_at (sweep auto-cancel 60 detik via penjadwal cloud)
        Cloud-->>Hub: status (pending / settlement / expire / cancel)
    end

    MT->>Cloud: POST /api/midtrans/notification (webhook SHA-512)
    Cloud-->>MT: 200 OK

    alt status = settlement (order masih pending_payment)
        Hub->>Hub: Transaksi writerDB: payment settled, order paid, earn poin, tiket, print job, outbox
        Hub-->>UI: WS payment.status_changed + order.paid
    else Ganti metode ke tunai / QRIS statis
        UI->>Hub: POST /api/orders/:id/payments (Idempotency-Key)
        Hub->>Cloud: POST /api/payments/qris/:hub_payment_id/cancel
        Cloud->>MT: POST /v2/{order_id}/cancel
        alt Cancel berhasil
            Hub->>Hub: Payment lama cancelled, hitung ulang rounding & total, order paid
            Hub-->>UI: WS payment.status_changed + order.paid
        else Cancel gagal karena sudah settlement
            Cloud-->>Hub: 409 already_settled
            Hub->>Hub: Tolak tunai/QRIS statis, lunasi order via QRIS
            Hub-->>UI: Alert kasir (QRIS sudah lunas, jangan terima tunai)
        end
    else settlement terlambat atau bayar dobel terdeteksi
        Cloud->>Cloud: reconciliation_status = needs_refund, hub_acked_at = NULL, email alert owner
        Cloud-->>Hub: Kirim ulang late_settlements tiap push sampai di-ack hub (acked_late_settlement_ids)
        Hub->>Hub: Catat payment late_settled + audit_log, kirim ack pada push berikutnya
        Hub-->>UI: WS payment.late_settlement (alert rekonsiliasi)
    end
```

- **Order pending (`order.created`)**: saat `POST /api/orders` membuat order `pending_payment`, hub langsung menulis event `order.created` ke `sync_outbox` dalam transaksi `writerDB` yang sama sehingga order pending ikut tercatat di cloud dan dapat dipulihkan lewat replay saat restore.
- **Auto-cancel 60 detik (tanpa bergantung expiry 5 menit Midtrans)**: `custom_expiry` **5 menit** (`expiry_duration: 5`, `unit: "minute"`) tetap dipasang sebagai batas atas di Midtrans, tetapi pengaman aktifnya adalah penjadwal auto-cancel **60 detik** — setiap polling memperbarui `qris_charges.last_polled_at`, dan charge `pending` yang tidak dipolling selama 60 detik otomatis dibatalkan cloud via Midtrans `POST /v2/{order_id}/cancel`. Penjadwal memakai **Vercel Schedules** (`* * * * *`, jitter 1 menit, private `function` target) di **Vercel Pro**, atau alternatif untuk plan Hobby: **Vercel Queues** (`delaySeconds: 60`, kuota Hobby **`PERLU DIVERIFIKASI`**) / **Upstash QStash** / **external cron 1 menit** (lihat Bagian 2).
- **Signature webhook**: diverifikasi dengan rumus `sha512(order_id + status_code + gross_amount + server_key)`.
- **`order_id` ke Midtrans** menggunakan **`hub_payment_id`** agar selalu unik meski kasir mencoba ulang charge QRIS pada order yang sama.
- **Cancel saat void / ganti metode**: saat hub online dan kasir mengganti metode ke tunai/QRIS statis (`POST /api/orders/:id/payments`), hub memanggil cloud `POST /api/payments/qris/:id/cancel` → Midtrans `POST /v2/{order_id}/cancel` **sebelum** meng-commit pembayaran baru. Jika Cancel gagal karena transaksi Midtrans ternyata sudah **`settlement`** (baik dari respons Cancel API, fallback Status API, maupun `qris_charges.status` di cloud), cloud mengembalikan **`409 Conflict` (`already_settled`)** dan hub **menolak pembayaran tunai/QRIS statis tersebut**, langsung mengubah order menjadi `paid` lewat QRIS (tanpa pembulatan tunai), serta menampilkan peringatan ke kasir (*"QRIS sudah lunas — jangan terima tunai / kembalikan uang tunai ke pelanggan"*). (Kode error spesifik Midtrans saat Cancel dipanggil pada transaksi yang keburu `settlement`: **`PERLU DIVERIFIKASI`** di Sandbox.) Hanya jika panggilan gagal karena jaringan **offline**, barulah hub menandai payment lama `cancelled` secara lokal dan memasukkan event `payment.cancel_requested` ke `sync_outbox`.
- **Deteksi bayar dobel & `late_settled` (dua arah)**:
  1. *Webhook datang belakangan*: webhook `settlement` tiba untuk charge yang sudah `cancelled`/`expired` atau untuk order yang sudah `paid`/`voided`.
  2. *Sync datang belakangan (hub sempat offline)*: saat cloud memproses event **`order.paid`** (dibayar dengan payment lain seperti tunai/QRIS statis) atau **`payment.cancel_requested`** (termasuk bila eksekusi Midtrans Cancel gagal karena sudah `settlement`), cloud mengecek apakah sudah ada `qris_charges` berstatus `settlement` untuk order/charge tersebut.
  - Pada kedua kasus, cloud menandai `qris_charges.status = late_settled`, `reconciliation_status = needs_refund`, `hub_acked_at = NULL`, menampilkan alert di dashboard + mengirim email ke owner lewat Resend, dan **terus mengirim ulang** item tersebut di `late_settlements` pada setiap respons `POST /api/sync/push` (termasuk heartbeat 30 detik) hingga hub meng-ack lewat `acked_late_settlement_ids`. Hub mencatat status `late_settled`, menulis `audit_log`, dan menyiarkan WS `payment.late_settlement` ke kasir/admin untuk tindak lanjut refund manual.
- **Alur refund QRIS dinamis (v1)**: saat me-refund order yang dibayar dengan QRIS dinamis, kasir/supervisor memilih:
  1. **`method = cash`** — uang dikembalikan tunai dari laci kas (menerapkan `cash_rounding`, `drawer_kick`, status refund `completed`), **atau**
  2. **`method = qris_manual`** — tidak memotong laci kas; status refund **`pending_manual_refund`** sampai owner melakukan refund manual di **Dashboard Midtrans** lalu menandainya selesai di back-office. (Otomatisasi Midtrans Refund API ditunda ke v2; dukungan partial refund dan batas waktu on-us 45 hari / off-us 7 hari **`PERLU DIVERIFIKASI`** per acquirer.)
- Jika **internet mati**, tombol QRIS dinamis dinonaktifkan di UI kasir dan mengarahkan kasir untuk beralih ke **QRIS statis**.

### Routing Dapur, KDS (Anti-Sleep) & Pembatalan Tiket Saat Refund

1. Saat order berstatus `paid`, hub mengelompokkan `order_items` berdasarkan `category.station_id`.
2. Untuk tiap stasiun yang memiliki item, dibuat satu `kitchen_ticket` berstatus `new`:
   - Mode `printer`: buat `print_jobs` (`kind = ticket`) untuk IP printer stasiun.
   - Mode `kds`: siarkan event WebSocket `ticket.created` ke klien KDS stasiun terkait.
   - Mode `both`: jalankan keduanya.
3. Transisi status KDS: **`new` → `preparing` → `ready` → `done`**. Saat status berubah menjadi `ready`, hub menyiarkan `ticket.status_changed` ke seluruh layar kasir dan memicu notifikasi visual + bunyi.
4. **Mencegah layar KDS tertidur (HTTP LAN)**: karena Screen Wake Lock API tidak tersedia di non-secure context:
   - *Cara utama (SOP perangkat)*: atur *screen timeout* ke maksimum, aktifkan opsi developer *Stay awake while charging* atau mode kiosk browser, dan pastikan tablet KDS selalu tersambung charger.
   - *Cadangan di aplikasi*: tombol **"Mulai KDS"** (yang sekaligus membuka izin audio browser) memutar `<video>` senyap berukuran kecil secara *loop*. Efektivitas teknik ini berbeda antar perangkat/browser (**`PERLU DIVERIFIKASI`** pada tablet target).
5. **Refund & tiket dapur**: saat refund diproses, untuk setiap `kitchen_ticket` terkait yang statusnya **belum `done`**, hub memperbarui `kitchen_ticket_items.cancelled_qty`. Jika seluruh item dalam tiket dibatalkan, status tiket berubah menjadi **`cancelled`**. Hub menyiarkan WS `ticket.items_cancelled` ke KDS terkait dan mengantrekan `print_jobs` (`kind = ticket_cancel`) ke stasiun printer. Tiket yang sudah `done` tidak diubah di KDS/printer, hanya dicatat di database.

### Hari Bisnis, Shift, Laci Kas & Peringatan Tengah Malam

1. **Buka hari** (`POST /api/days/open`): membuat baris `business_days` baru untuk tanggal `Asia/Jakarta` hari ini dengan `order_seq = 0` (order pertama menjadi `A001`).
2. **Banner hari bisnis basi**: jika waktu `Asia/Jakarta` saat ini telah melewati **`business_days.date + 1 hari` pukul `day_cutoff_hour:00`** (default **`04:00` WIB**), UI kasir menampilkan **banner merah yang tidak bisa ditutup** agar kasir segera menutup shift/hari lama sebelum bertransaksi di hari berikutnya.
3. **Buka shift** (`POST /api/shifts/open`): mencatat modal awal (`opening_cash`) per perangkat/kasir. Bila `drawer_enabled = true`, picu `drawer_kick`.
4. **Kas masuk/keluar** (`POST /api/shifts/:id/cash-movements`): mencatat penambahan atau pengambilan uang tunai dari laci beserta alasan; memicu `drawer_kick` otomatis.
5. **Buka laci manual** (`POST /api/devices/:id/drawer/open`): wajib `approval_token` (aksi `drawer_open`, PIN supervisor/owner) dan dicatat di `audit_log`.
6. **Tutup shift** (`POST /api/shifts/:id/close`):
   - `expected_cash = opening_cash + total_tunai_masuk_order - Σ(refunds.cash_out) + Σ(cash_in) - Σ(cash_out_movements)`.
   - Kasir menginput `counted_cash`; sistem menghitung `difference = counted_cash - expected_cash`.
   - Memicu `drawer_kick`, mengantrekan laporan shift ke printer perangkat kasir (`kind = shift_report`), dan memicu **backup SQLite** ke Vercel Blob.
7. **Tutup hari** (`POST /api/days/close`): hanya bisa dilakukan jika tidak ada shift aktif yang masih terbuka.

### Member & Poin

1. Kasir mencari member berdasarkan nomor HP (`GET /api/members?phone=`). Pencarian dilakukan ke SQLite lokal sehingga tetap berjalan offline.
2. Jika belum terdaftar, kasir mendaftarkan member baru lewat `POST /api/members`. Hub membuat `id` (UUIDv7), menyimpan ke tabel `members` lokal, dan menulis event `member.created` ke `sync_outbox`.
3. Jika terjadi bentrok nomor HP dengan member yang sudah ada di cloud, cloud menggunakan **`member_aliases`** dan mengembalikan `id_mappings` di respons push (lihat Bagian 9).
4. Perubahan profil member atau penyesuaian poin manual **hanya dilakukan di cloud** dan kembali ke hub lewat sinkronisasi *pull*.

---

## 7. Hub API (REST, prefix `/api`)

### Mekanisme Autentikasi & Idempotency Hub

- `Authorization: Bearer <device_token>` — wajib di semua endpoint selain `/api/devices/pair` dan healthcheck.
- `X-Session: <session_token>` — wajib di endpoint yang membutuhkan identitas user aktif (hasil login PIN lewat `POST /api/sessions/pin`). Masa berlaku **12 jam** atau sampai logout (`DELETE /api/sessions`).
- `approval_token` — dikirim di body aksi sensitif. Bersifat **sekali pakai**, berlaku **60 detik**, dan **terikat pada jenis aksi** (`discount`, `refund`, atau `drawer_open`).
- **`Idempotency-Key` (header wajib)** — UUIDv4 yang dibuat klien memakai `crypto.getRandomValues()`. Wajib pada seluruh endpoint penggerak uang/laci:
  - `POST /api/orders`
  - `POST /api/orders/:id/payments`
  - `POST /api/orders/:id/payments/qris`
  - `POST /api/orders/:id/refunds`
  - `POST /api/shifts/:id/cash-movements`
  - `POST /api/devices/:id/drawer/open`
  - Request ulang dengan key sama + hash payload sama → mengembalikan `status_code` dan `response_json` tersimpan. Key sama + hash payload berbeda → **`422 Unprocessable Entity`**.

### Daftar Endpoint

| Method | Path | Role / Device | Deskripsi |
| --- | --- | --- | --- |
| `POST` | `/api/devices/pair` | Publik (kode pairing) | Memasangkan tablet kasir/KDS/admin ke hub, mengembalikan `device_token` |
| `PATCH` | `/api/devices/:id/hardware` | Supervisor / Owner / Admin | Konfigurasi `receipt_printer_ip`, `receipt_printer_port`, `paper_width`, `drawer_enabled` per perangkat |
| `POST` | `/api/devices/:id/drawer/open` | Cashier+ (`approval_token` + `Idempotency-Key`) | Buka laci kas manual (aksi `drawer_open`), tercatat di `audit_log` |
| `POST` | `/api/sessions/pin` | Semua device | Login user memakai PIN; terkunci 5 menit setelah 5x gagal |
| `DELETE` | `/api/sessions` | User login | Logout session PIN aktif |
| `POST` | `/api/approvals` | Cashier+ (verifikasi PIN Supervisor/Owner) | Menerbitkan `approval_token` sekali pakai (60 detik) untuk `discount`, `refund`, atau `drawer_open` |
| `GET` | `/api/menu` | Cashier / Supervisor / Owner / KDS | Menu lengkap, varian, modifier, stasiun, meja, pengaturan pajak/cutoff, dan status `sold_out` |
| `PATCH` | `/api/products/:id/availability` | Cashier+ | Toggle status `sold_out` produk |
| `POST` | `/api/orders` | Cashier+ (`Idempotency-Key`) | Membuat order (tunai/QRIS statis langsung `paid`, QRIS dinamis `pending_payment` + reservasi poin & tulis `order.created` ke `sync_outbox`) |
| `POST` | `/api/orders/:id/payments` | Cashier+ (`Idempotency-Key`) | Melunasi order `pending_payment` dengan `cash` atau `qris_static` (batalkan QRIS aktif, hitung ulang `rounding` & `total`). Bila cloud membalas `409 already_settled`, tolak tunai/QRIS statis, lunasi via QRIS & beri peringatan kasir |
| `POST` | `/api/orders/:id/payments/qris` | Cashier+ (`Idempotency-Key`) | Membuat charge QRIS dinamis lewat cloud (expiry 5 menit) |
| `POST` | `/api/orders/:id/void` | Cashier+ | Void order berstatus `pending_payment` (tanpa PIN; lepas poin & cancel QRIS) |
| `POST` | `/api/orders/:id/refunds` | Cashier+ (`approval_token` + `Idempotency-Key`) | Refund penuh/sebagian (`method: cash\|qris_manual`), pembulatan tunai, koreksi poin, batal tiket dapur belum `done` |
| `GET` | `/api/orders?day=YYYY-MM-DD` | Cashier+ | Daftar order per hari bisnis |
| `GET` | `/api/payments/:id` | Cashier+ | Cek status pembayaran terbaru |
| `POST` | `/api/orders/:id/receipt/print` | Cashier+ | Cetak / cetak ulang struk ke printer perangkat kasir |
| `POST` | `/api/orders/:id/receipt/send` | Cashier+ | Kirim struk digital `{channel: "whatsapp"|"email", to}` |
| `GET` | `/api/tickets?station=:id` | KDS / Cashier+ | Daftar tiket dapur aktif per stasiun |
| `PATCH` | `/api/tickets/:id` | KDS / Cashier+ | Ubah status tiket `{status: "preparing"|"ready"|"done"}` |
| `POST` | `/api/days/open` | Cashier+ | Buka hari bisnis baru (`order_seq` reset ke 0) |
| `POST` | `/api/days/close` | Supervisor / Owner | Tutup hari bisnis aktif |
| `POST` | `/api/shifts/open` | Cashier+ | Buka shift baru dengan `opening_cash` (+ `drawer_kick`) |
| `POST` | `/api/shifts/:id/cash-movements` | Cashier+ (`Idempotency-Key`) | Catat kas masuk atau kas keluar (+ `drawer_kick`) |
| `POST` | `/api/shifts/:id/close` | Cashier+ | Tutup shift, hitung selisih pakai `cash_out`, cetak laporan, `drawer_kick`, picu backup |
| `GET` | `/api/members?phone=...` | Cashier+ | Cari member dan saldo poin berdasarkan nomor HP |
| `POST` | `/api/members` | Cashier+ | Daftar member baru di hub (disinkron ke cloud) |
| `GET` | `/api/print-jobs?status=failed` | Cashier+ / Admin | Daftar print job yang gagal |
| `POST` | `/api/print-jobs/:id/retry` | Cashier+ / Admin | Kirim ulang print job gagal |
| `GET` | `/api/status` | Semua device | Status online/offline, lag sync, `last_pull_rev`, status printer, `master_locked` |
| `*` | `/api/admin/...` | Admin / Owner | CRUD master sementara untuk M1–M3 (kategori, produk, varian, modifier, stasiun, meja, user, pengaturan). **Mengembalikan `409 Conflict` jika `master_locked = true` (sejak M4).** |

### Contoh Request & Response `POST /api/orders`

**Header**:
```http
Authorization: Bearer <device_token>
X-Session: <session_token>
Idempotency-Key: 9b1deb4d-3b7d-4bad-9bdd-2b0d7b3dcb6d
Content-Type: application/json
```

**Request** (sesuai contoh perhitungan PBJT di Bagian 5):

```json
{
  "service_type": "dine_in",
  "table_id": "0195f1a2-0000-7000-8000-000000000012",
  "queue_tag": null,
  "member_id": "0195f1a2-0000-7000-8000-000000000099",
  "redeem_points": 0,
  "items": [
    {
      "product_id": "0195f1a2-0000-7000-8000-000000000101",
      "variant_id": "0195f1a2-0000-7000-8000-000000000201",
      "modifier_ids": ["0195f1a2-0000-7000-8000-000000000301"],
      "qty": 2,
      "note": "Less ice",
      "discount": null
    },
    {
      "product_id": "0195f1a2-0000-7000-8000-000000000102",
      "variant_id": null,
      "modifier_ids": [],
      "qty": 1,
      "note": "Dihangatkan",
      "discount": null
    }
  ],
  "order_discount": {
    "type": "percent",
    "value": 1000,
    "reason": "Promo pembukaan",
    "approval_token": "apr_9f3c2a1b..."
  },
  "payment": {
    "method": "cash",
    "tendered": 100000
  }
}
```

**Response (`201 Created`)**:

```json
{
  "id": "0195f200-1111-7000-8000-000000000501",
  "number": "A001",
  "status": "paid",
  "service_type": "dine_in",
  "table_id": "0195f1a2-0000-7000-8000-000000000012",
  "queue_tag": null,
  "subtotal": 91000,
  "item_discount_total": 0,
  "order_discount": 9100,
  "points_discount": 0,
  "service_amount": 4095,
  "tax_amount": 8600,
  "rounding": 5,
  "total": 94600,
  "points_earned": 8,
  "receipt_token": "k8Pm2xQ9vL4nR7tW1yZ3aB",
  "payment": {
    "id": "0195f200-1111-7000-8000-000000000502",
    "method": "cash",
    "amount": 94600,
    "tendered": 100000,
    "change": 5400,
    "status": "settled"
  },
  "tickets_created": [
    { "id": "0195f200-1111-7000-8000-000000000503", "station_id": "0195f100-0000-7000-8000-000000000002" },
    { "id": "0195f200-1111-7000-8000-000000000504", "station_id": "0195f100-0000-7000-8000-000000000001" }
  ],
  "paid_at": 1798038000000
}
```

---

## 8. Event WebSocket (`/ws`)

Koneksi dibuka dengan autentikasi token perangkat (`ws://<IP-statis-hub>:8080/ws?token=<device_token>`). Server memfilter pengiriman event berdasarkan tipe perangkat dan `station_id` (untuk KDS).

### Format Envelope

```json
{
  "type": "ticket.status_changed",
  "id": "0195f201-2222-7000-8000-000000000001",
  "ts": 1798038120000,
  "data": {
    "ticket_id": "0195f200-1111-7000-8000-000000000503",
    "order_id": "0195f200-1111-7000-8000-000000000501",
    "order_number": "A001",
    "station_id": "0195f100-0000-7000-8000-000000000002",
    "status": "ready"
  }
}
```

### Daftar Event

| Event | Penerima Utama | Keterangan |
| --- | --- | --- |
| `order.paid` | Kasir, Admin | Order berhasil dibayar |
| `order.voided` | Kasir, Admin | Order `pending_payment` dibatalkan |
| `order.refunded` | Kasir, Admin | Refund penuh/sebagian selesai |
| `ticket.created` | KDS (stasiun terkait), Kasir | Tiket baru masuk antrian dapur/bar |
| `ticket.status_changed` | KDS, Kasir | Perubahan status tiket (memicu bunyi di kasir saat `ready`) |
| `ticket.items_cancelled` | KDS (stasiun terkait), Kasir | Item atau seluruh tiket dapur dibatalkan akibat refund |
| `product.availability_changed` | Kasir, Admin | Status `sold_out` berubah |
| `menu.updated` | Semua device | Perubahan master hasil sync pull dari cloud |
| `payment.status_changed` | Kasir | Perubahan status QRIS dinamis (`settled`/`expired`/`cancelled`/`failed`) |
| `payment.late_settlement` | Kasir, Admin | Settlement Midtrans terlambat diterima untuk charge batal/expired atau order sudah lunas/void; memicu alert rekonsiliasi |
| `print_job.failed` | Kasir, Admin | Gagal cetak setelah 3x retry |
| `sync.status_changed` | Kasir, Admin | Perubahan online/offline atau lag sinkronisasi |
| `shift.closed` | Kasir, Admin | Shift telah ditutup |

### Strategi Reconnect

Tidak ada replay event pada WebSocket. Saat koneksi terputus dan tersambung kembali, klien **langsung memanggil ulang endpoint REST** (`/api/menu`, `/api/tickets`, `/api/orders`, `/api/status`) untuk memperoleh state terkini.

---

## 9. Protokol Sinkronisasi Hub ↔ Cloud

### Pairing Hub ke Cloud

1. Owner membuka halaman Perangkat & Hub di back-office cloud dan membuat **kode pairing 8 karakter** (berlaku **10 menit**, sekali pakai).
2. Admin memasukkan kode tersebut di halaman `/admin` hub.
3. Hub memanggil `POST /api/hubs/pair` dengan `{code, hub_name, replace_hub_id?}`. Parameter opsional `replace_hub_id` digunakan saat prosedur restore untuk mencabut `hub_token` milik instalasi hub lama.
4. Cloud memvalidasi hash kode, menandai kode sudah dipakai, lalu mengembalikan `hub_id` dan `hub_token` (plain dikirim sekali; cloud hanya menyimpan hash).
5. Semua request sinkronisasi, QRIS, replay, dan backup dari hub memakai header `Authorization: Bearer <hub_token>`.

### Push (Hub → Cloud)

- Setiap transaksi atau perubahan data hub-owned wajib menulis baris ke `sync_outbox` **dalam transaksi `writerDB` yang sama**.
- Background worker mengirim batch maksimal **50 event atau 1 MB** per request ke `POST /api/sync/push` (menghindari risiko batas body 4,5 MB Vercel dan lonjakan query ke Neon).
- Interval normal: **5 detik** saat online. Bila gagal, gunakan *exponential backoff* maksimal **5 menit**.
- **Heartbeat**: saat `sync_outbox` kosong, worker tetap mengirim request push kosong setiap **30 detik** saat online agar sinyal `late_settlements` dan pembaruan `master_rev` tetap cepat diterima hub.
- **Ack `late_settlements` (at-least-once)**: request `POST /api/sync/push` menyertakan field opsional `acked_late_settlement_ids: string[]` berisi daftar `hub_payment_id` yang sudah disimpan hub ke `payments` (`late_settled`) + `audit_log`. Cloud mengisi `qris_charges.hub_acked_at = NOW()` untuk ID tersebut; selama `hub_acked_at IS NULL`, cloud **terus mengirim ulang** item yang sama di `late_settlements` pada setiap respons push.
- **Deteksi bayar dobel di cloud**: saat memproses event `order.paid` (dibayar selain QRIS charge tersebut) maupun `payment.cancel_requested` (termasuk jika Midtrans Cancel gagal karena transaksi sudah `settlement`), cloud memeriksa `qris_charges` untuk order/charge terkait. Jika ditemukan status `settlement`, cloud menandai `late_settled`, `reconciliation_status = needs_refund`, `hub_acked_at = NULL`, serta mengirim alert dashboard + email owner via Resend.
- Di cloud, satu batch diproses dalam **satu `db.transaction()`** menggunakan driver `neon-serverless` (WebSocket `Pool`) dengan **bulk insert idempoten** (`insert().values([...]).onConflictDoNothing()`) ke `sync_events` (log mentah untuk replay saat restore) dan tabel cermin.
- Respons `POST /api/sync/push`:
  ```json
  {
    "acked_seq": 412,
    "master_rev": 108,
    "id_mappings": [
      {
        "table": "members",
        "alias_id": "0195...",
        "canonical_id": "0194...",
        "canonical_member": {
          "id": "0194...",
          "phone": "+6281234567890",
          "nama": "Budi",
          "email": "budi@example.com",
          "rev": 52,
          "created_at": 1798000000000,
          "updated_at": 1798000000000,
          "deleted_at": null
        }
      }
    ],
    "late_settlements": [
      { "hub_payment_id": "0195...", "order_id": "0195...", "midtrans_tx_id": "...", "amount": 94600 }
    ]
  }
  ```
- Tipe event outbox:
  - `order.created` (snapshot penuh order `pending_payment`, `order_items`, `order_item_modifiers`, `discounts`, serta reservasi `point_ledger` bila ada; `order.paid` dan `order.voided` melakukan upsert/transisi status atas order tersebut, sementara `order.paid` tetap mandiri untuk transaksi tunai/QRIS statis yang langsung lunas)
  - `order.paid` (snapshot penuh: `order`, `order_items`, `order_item_modifiers`, `discounts`, `payments`)
  - `order.voided`
  - `order.refunded`
  - `payment.cancel_requested` (saat void/ganti metode ketika hub offline)
  - `ticket.status_changed` (opsional, untuk analitik durasi penyiapan dapur)
  - `shift.opened`
  - `shift.closed`
  - `cash_movement.created`
  - `drawer.opened_manual`
  - `business_day.opened`
  - `business_day.closed`
  - `member.created`
  - `point_ledger.created`
  - `product_availability.changed`
  - `receipt.email_requested`

### Pull (Cloud → Hub) & Pencegahan Out-of-Order Sequence

Postgres `SEQUENCE` biasa dapat mengalokasikan angka lebih kecil ke transaksi A yang selesai commit lebih lambat daripada transaksi B (berangka lebih besar). Jika hub keburu menarik angka B, baris milik transaksi A akan **terlewat selamanya**.

Untuk mencegah hal tersebut, cloud menggunakan satu baris counter **`master_rev_counter`** (`id = 1`). Di dalam **transaksi yang sama** dengan setiap `INSERT`, `UPDATE`, atau soft-delete master, cloud menjalankan:

```sql
UPDATE master_rev_counter SET rev = rev + 1 WHERE id = 1 RETURNING rev;
```

Kunci baris memaksa commit berjalan serial sehingga urutan `rev` selalu identik dengan urutan commit. Untuk beban tulis back-office satu outlet, pendekatan ini sederhana dan bebas gap.

- Endpoint: `GET /api/sync/pull?since_rev=N&limit=500`.
- Respons:
  ```json
  {
    "rows": [
      { "table": "products", "id": "...", "rev": 104, "deleted": false, "data": {} }
    ],
    "next_rev": 104,
    "has_more": false
  }
  ```
- Interval polling: **30 detik**, ditambah **pull segera** apabila respons push mengembalikan `master_rev > sync_state.last_pull_rev`.
- Hub menerapkan satu halaman pull dalam satu transaksi `writerDB`, memperbarui `last_pull_rev`, lalu menyiarkan WebSocket `menu.updated`.

### Resolusi Bentrok Nomor HP Member (`member_aliases`)

- Seluruh tabel lain punya satu pemilik tunggal sehingga bebas konflik.
- Untuk `members` yang bisa dibuat di dua sisi:
  1. Event dalam satu batch push diproses secara **berurutan**.
  2. Jika `member.created` membawa nomor HP yang sudah terdaftar di cloud dengan `canonical_id` berbeda, cloud menyimpan baris `member_aliases(alias_id → canonical_id)`.
  3. Sebelum insert event `order.paid` atau `point_ledger.created`, cloud me-resolve setiap `member_id` melalui `member_aliases` agar **Foreign Key tidak pernah gagal** meski berada dalam batch yang sama.
  4. Cloud mengembalikan `id_mappings` di respons push **lengkap dengan objek `canonical_member`**.
  5. Hub melakukan **merge atomik dalam satu transaksi `writerDB`** tanpa melanggar `UNIQUE(phone)` maupun Foreign Key:
     - Ubah sementara `phone` baris `alias_id` (mis. `UPDATE members SET phone = 'merging:' || id WHERE id = :alias_id`) untuk membebaskan constraint `UNIQUE(phone)`.
     - `INSERT` atau `UPDATE` baris `canonical_id` memakai data lengkap `canonical_member` (dengan `phone` asli).
     - Perbarui seluruh referensi FK: `UPDATE orders SET member_id = :canonical_id WHERE member_id = :alias_id` dan `UPDATE point_ledger SET member_id = :canonical_id WHERE member_id = :alias_id`.
     - Hapus baris `alias_id`: `DELETE FROM members WHERE id = :alias_id`.
     Event outbox yang belum terkirim tidak perlu ditulis ulang karena cloud tetap me-resolve lewat `member_aliases`.

### Replay untuk Restore

- Endpoint cloud: `GET /api/sync/replay?hub_id=<old_hub_id>&after_seq=N&limit=200`.
- Mengembalikan daftar event mentah dari `sync_events` secara berurutan (`hub_seq > N`) untuk diterapkan kembali ke database hasil restore backup.

### Migrasi Data Awal Saat M4

Selama M1–M3, data master dikelola lewat admin sementara di hub. Saat hub pertama kali dipasangkan ke cloud di M4:
1. Hub mengirim seluruh master lokal lewat `POST /api/sync/bootstrap` (endpoint sekali pakai).
2. Cloud menyimpan master tersebut dengan `rev` berurutan dari `master_rev_counter`.
3. Hub mengaktifkan `sync_state.master_locked = true`. Sejak saat itu semua endpoint tulis di `/api/admin/...` hub mengembalikan `409 Conflict` dan pengelolaan master berpindah sepenuhnya ke back-office cloud.

---

## 10. Pencetakan & Laci Kas

- **Protokol**: perintah **ESC/POS** dikirim lewat koneksi **TCP raw** ke `<printer_ip>:9100`.
- **Sumber konfigurasi**:
  - **Printer struk & laporan shift**: diambil dari konfigurasi perangkat kasir pada tabel **`devices`** (`receipt_printer_ip`, `receipt_printer_port`, `paper_width`).
  - **Printer dapur / bar**: diambil dari tabel **`stations`** (`printer_ip`, `printer_port`).
- **Lebar kertas**: `58mm` = **32 kolom**, `80mm` = **48 kolom**.
- **Antrian `print_jobs`**: worker memproses job berdasarkan **`priority DESC, created_at ASC`**. Retry otomatis **3x** dengan jeda **2 detik, 5 detik, 10 detik** berlaku untuk job cetak (`receipt`, `ticket`, `ticket_cancel`, `shift_report`), **kecuali `kind = drawer_kick` yang dieksekusi sekali kirim tanpa retry (`max_attempts = 1`)**. Jika tetap gagal, status menjadi `failed`, pesan error disimpan di `last_error`, dan hub menyiarkan event `print_job.failed` sehingga kasir dapat menekan **Retry**.

### Laci Kas (Cash Drawer)

- Perintah standar ESC/POS: **`ESC p 0 25 250`** (`0x1B 0x70 0x00 0x19 0xFA`, pulsa ke pin 2). Kecocokan pin (pin 2 vs pin 5) dan durasi pulsa terhadap model printer/laci yang dibeli **`PERLU DIVERIFIKASI`**.
- Dimasukkan ke `print_jobs` dengan **`kind = drawer_kick`**, prioritas tinggi (**`priority = 10`**), dan **tanpa retry (`max_attempts = 1`)** agar laci kas tidak tiba-tiba terbuka tertunda beberapa detik kemudian saat kasir sudah berpindah. Bila gagal, status langsung `failed` dan kasir dapat memicu manual atau membuka dengan kunci fisik.
- **Pemicu otomatis** (bila `devices.drawer_enabled = true`):
  - Pembayaran order tunai (`cash`).
  - Refund tunai (`method = cash`).
  - Catat kas masuk/keluar (`cash_movements`).
  - Buka shift dan tutup shift.
- **Pemicu manual**: `POST /api/devices/:id/drawer/open`, wajib `approval_token` (`drawer_open`) dan dicatat di `audit_log`.

### Isi Struk Pelanggan

1. Header outlet (nama, alamat, NPWP jika ada).
2. Nomor order (`A001`), tanggal/jam WIB, nama kasir, tipe layanan, nomor meja atau nomor antrian/*table tent*.
3. Daftar item: qty × nama, varian, modifier, catatan, harga baris, dan diskon item (jika ada).
4. Ringkasan: subtotal, diskon order, potongan poin, service charge, **PBJT Makanan & Minuman**, pembulatan tunai (jika ada), **Total**.
5. Metode pembayaran, uang diterima, dan kembalian (untuk tunai).
6. QR code yang mengarah ke URL struk digital `https://<domain>/r/<receipt_token>` (saat fitur M6 aktif).
7. Footer ucapan terima kasih.

### Isi Tiket Dapur / Bar (`ticket`)

1. Header stasiun (DAPUR / BAR) & nomor order dengan font tebal/besar.
2. Tipe layanan, nomor meja / nomor antrian, dan jam cetak WIB.
3. Daftar item untuk stasiun tersebut: **qty** + nama produk + varian, daftar modifier, serta catatan khusus yang dicetak menonjol.
4. Tanpa harga.

### Isi Tiket Pembatalan Dapur (`ticket_cancel`)

1. Header besar dan tebal: **`*** BATAL ***`** + nama stasiun.
2. Nomor order, nomor meja / nomor antrian, dan jam cetak WIB.
3. Daftar item + qty yang dibatalkan (akibat refund) beserta alasan singkat.

---

## 11. Struk Digital & Email

- **Token**: `receipt_token` dibuat di hub saat order menjadi `paid` berupa **22 karakter acak base62** (entropi tinggi, tidak bisa ditebak berurutan).
- **Halaman publik cloud**: `https://<domain>/r/<token>`.
  - Menampilkan detail struk setelah event `order.paid` tersinkron ke cloud (menggunakan label pajak **PBJT Makanan & Minuman**).
  - Jika pelanggan memindai QR sebelum sync selesai, halaman menampilkan pesan **"Struk sedang diproses, silakan muat ulang beberapa saat lagi."**
  - Untuk menjaga privasi, halaman tidak menampilkan data pribadi member (nomor HP, email) selain **nama depan** (opsional).
- **WhatsApp**: tombol di UI kasir membuka `https://wa.me/62xxxx?text=<pesan_terencode_beserta_link_struk>` langsung pada perangkat kasir (tanpa biaya API berbayar).
- **Email**: hub menulis event `receipt.email_requested` (`{order_id, receipt_token, to_email}`) ke `sync_outbox`. Begitu cloud menerima event tersebut saat online, cloud membuat baris `email_jobs` dan mengirimkan email lewat **Resend**. Saat offline, permintaan otomatis menunggu di antrian outbox.

---

## 12. Back-Office Cloud

### Daftar Halaman

1. **Login** (Better Auth email + password)
2. **Dashboard** (ringkasan omzet hari ini, jumlah transaksi, status hub online/offline, **panel alert rekonsiliasi QRIS terlambat (`needs_refund`)**, dan daftar **refund manual QRIS menunggu (`pending_manual_refund`)** dengan tombol tandai selesai)
3. **Menu** (kategori, produk, varian, grup modifier, modifier, stasiun)
4. **Meja** (daftar meja dan area)
5. **User & PIN** (manajemen akun kasir/supervisor/owner & reset PIN)
6. **Member & Poin** (daftar member, edit profil, riwayat buku besar poin, penyesuaian manual)
7. **Pengaturan Outlet** (info struk, **PBJT Makanan & Minuman**, service charge, pembulatan tunai, **`day_cutoff_hour`** default `04:00` WIB, rasio poin; lebar kertas diatur per perangkat di hub)
8. **Perangkat & Hub** (pembuatan kode pairing, opsi penggantian hub, status koneksi, `last_seen`, lag sync, daftar device)
9. **Laporan**
10. **Ekspor**
11. **Backup** (daftar snapshot, ukuran, waktu, `max_acked_seq`, unduh)

### Laporan Wajib v1

1. **Penjualan per hari / jam** (tren omzet kotor, bersih, jumlah order, rata-rata struk).
2. **Penjualan per item & kategori** (qty terjual, omzet, kontribusi).
3. **Penjualan per metode pembayaran** (tunai, QRIS statis untuk rekonsiliasi, QRIS dinamis termasuk status `late_settled`).
4. **Laporan shift & selisih kas** (modal awal, kas masuk/keluar, expected vs counted, selisih).
5. **Void, refund & diskon per user** (termasuk pemberi approval supervisor, alasan, pembulatan refund tunai, dan status `qris_manual`).
6. **Pajak & service charge** (rekap dasar pengenaan pajak, service, **PBJT Makanan & Minuman** untuk pelaporan daerah).

### Ekspor Excel (`.xlsx`) & CSV

Tersedia ekspor penjualan per transaksi, penjualan per item, pembayaran, dan shift. Di bawah ini adalah usulan pemetaan kolom untuk siap impor ke **Accurate Online / Jurnal.id**.

> **Catatan:** Verifikasi ulang format dan header kolom template impor Accurate/Jurnal versi terbaru sebelum implementasi M6.

| Kolom Internal | Deskripsi | Usulan Mapping Accurate | Usulan Mapping Jurnal |
| --- | --- | --- | --- |
| `business_date` | Tanggal hari bisnis (`YYYY-MM-DD`) | `Invoice Date` | `Transaction Date` |
| `order_number` | Nomor order harian (atau `YYYYMMDD-A001`) | `Invoice No` | `Invoice Number` |
| `customer_name` | `Pelanggan Umum` atau nama member | `Customer Name` | `Contact Name` |
| `item_name` | Nama produk + varian | `Item Name` / `Description` | `Product Name` |
| `qty` | Jumlah item | `Quantity` | `Quantity` |
| `unit_price` | Harga satuan (sudah termasuk modifier) | `Unit Price` | `Unit Price` |
| `item_discount` | Diskon item / proporsi diskon | `Item Discount` | `Discount` |
| `tax_code` | Kode pajak (`PBJT`) | `Tax Code` | `Tax Name` |
| `tax_amount` | Nominal PBJT | `Tax Amount` | `Tax Amount` |
| `service_amount` | Nominal service charge | Baris item biaya layanan | Baris produk biaya layanan |
| `rounding` | Selisih pembulatan tunai | Akun selisih pembulatan | Akun selisih pembulatan |
| `payment_method` | `Tunai` / `QRIS Statis` / `QRIS Dinamis` | `Deposit Account` | `Payment Method` |
| `total` | Total akhir transaksi | `Total Amount` | `Total` |

---

## 13. Backup & Pemulihan

### Backup Lokal (sejak M1, sebelum Cloud aktif di M4)

- Hub menjalankan `VACUUM INTO` melalui `readerDB` ke direktori backup lokal terpisah (mis. `<backup_dir>/local/` atau drive/USB cadangan) secara otomatis **setiap jam** dan **setiap kali tutup shift**.
- Rotasi lokal: **48 snapshot per jam** dan **14 snapshot harian**.
- Mulai M4, backup cloud ke Vercel Blob berjalan berdampingan dengan backup lokal.

### Mekanisme Backup Cloud

1. Hub menjalankan perintah SQLite **`VACUUM INTO '<data_dir>/tmp/<timestamp>.sqlite'`** melalui **`readerDB`** (aman saat mode WAL aktif tanpa mengunci transaksi penulis).
2. File snapshot dikompresi ke `.sqlite.gz` dan dihitung checksum SHA-256.
3. Hub meminta URL unggah berbatas waktu ke cloud lewat `POST /api/backups/upload-url`.
4. Hub mengunggah file langsung ke **Vercel Blob**, lalu mencatat metadata beserta `max_acked_seq` (nilai `seq` tertinggi di `sync_outbox` yang sudah ter-ack) ke tabel `backups`.
5. **Cleanup file sementara (wajib)**: baik file `.sqlite` maupun `.sqlite.gz` di `<data_dir>/tmp/` **langsung dihapus di blok `defer`** setelah upload selesai (berhasil **maupun** gagal). Sebagai pengaman tambahan, hub membersihkan seluruh sisa file di `<data_dir>/tmp/` setiap kali startup.

### Jadwal & Retensi

- **Jadwal**: otomatis **setiap jam** dan setiap kali **tutup shift**.
- **Retensi**: backup per jam disimpan **48 jam**; backup harian (snapshot terakhir tiap hari) disimpan **30 hari**.

### Prosedur Restore ke PC Hub Baru

1. Pasang binary hub Windows Service di PC mini baru, atur **Static IP / DHCP Reservation** (`http://<IP-statis>:8080`; mDNS opsional).
2. Buat kode pairing baru di back-office cloud.
3. Pada layar setup hub, masukkan kode pairing, pilih opsi **"Restore dari backup terakhir"**, dan kirim `replace_hub_id` milik PC hub lama agar **token lama otomatis dicabut**.
4. Hub mengunduh file `.sqlite.gz` terbaru dari Vercel Blob, memverifikasi checksum, dan mengekstraknya ke lokasi database aktif.
5. Hub membaca **`max_acked_seq`** dari database hasil restore, lalu memanggil **`GET /api/sync/replay?hub_id=<old_hub_id>&after_seq=<max_acked_seq>&limit=200`** untuk menarik dan menerapkan secara berurutan seluruh snapshot transaksi yang lebih baru daripada backup (termasuk event **`order.created`** untuk order `pending_payment`).
6. **Rekonsiliasi pasca-replay**:
   - Set `business_days.order_seq` = nomor urut order tertinggi pada hari bisnis aktif, termasuk order `pending_payment` hasil replay `order.created` (mencegah nomor order `A001` terulang).
   - Untuk setiap order yang masih berstatus `pending_payment` setelah replay selesai, hub otomatis memeriksa status charge QRIS terakhirnya ke cloud (`GET /api/payments/qris/:id`) agar status `settlement`/`expired`/`cancelled` langsung tersinkron sebelum kasir melanjutkan operasional.
   - Hitung ulang `expected_cash` pada shift aktif.
   - Tandai seluruh tiket dapur lama sebelum restore menjadi `done` agar tidak membanjiri KDS atau printer.
7. Jalankan `sync pull` untuk mengambil perubahan master terbaru, lalu hub siap melayani kasir.

### Risiko & Mitigasi

- **Single point of failure**: jika PC hub rusak mendadak, kasir dan KDS ikut berhenti hingga PC pengganti aktif atau backup dipulihkan.
- **Potensi kehilangan data**: hanya transaksi sejak `sync_outbox` terakhir yang **belum sempat tersinkron ke cloud** yang berisiko hilang jika SSD rusak permanen. Mitigasinya adalah worker push tiap **5 detik** saat online, ditambah **replay `sync_events`** saat restore sehingga seluruh transaksi tersinkron setelah backup tetap pulih.

---

## 14. Keamanan

- **PIN**: di-hash menggunakan **argon2id**. Endpoint `POST /api/sessions/pin` dikunci **5 menit** setelah **5 kali** percobaan gagal berturut-turut untuk melindungi dari tebakan PIN.
- **Kontrol laci kas manual**: `POST /api/devices/:id/drawer/open` wajib `approval_token` (`drawer_open`, PIN supervisor/owner) dan dicatat ke `audit_log`.
- **Token & pencabutan saat restore**: `device_token` dan `hub_token` dibuat dengan generator kriptografi acak; server hanya menyimpan **hash**-nya di database. Saat restore menggunakan `replace_hub_id`, token milik hub lama langsung dicabut (`revoked_at`).
- **Rahasia Payment Gateway**: *server key* Midtrans hanya disimpan di environment variable Vercel (cloud), **tidak pernah** diletakkan di hub atau outlet.
- **Webhook Midtrans**: setiap notifikasi wajib lolos verifikasi signature SHA-512 sebelum status pembayaran diubah.
- **Jaringan LAN HTTP**: komunikasi kasir/KDS ke hub menggunakan HTTP biasa (diterima sebagai risiko jaringan lokal tertutup agar tidak perlu memasang sertifikat root di setiap tablet). Mitigasinya: router WiFi kasir dipisah dari WiFi tamu, dan semua endpoint API hub wajib menyertakan `device_token`.
- **Privasi Struk Publik**: halaman `/r/<token>` hanya bisa diakses melalui token acak 22 karakter base62 dan tidak menampilkan nomor HP maupun email pelanggan (paling banyak nama depan member).
- **Audit**: semua approval supervisor, buka laci manual, void, refund, `late_settled`, perubahan harga, dan kas masuk/keluar tercatat di `approvals` dan `audit_log`.

---

## 15. Milestone & Kriteria Selesai

Roadmap disusun ulang untuk **pengerjaan solo** dengan irisan tipis (**M0**) terlebih dahulu. Bagian yang diberi tanda *(bisa ditunda)* tidak menghalangi outlet mulai beroperasi.

| Milestone | Cakupan | Kriteria Terima (dapat diuji) |
| --- | --- | --- |
| **M0 — Irisan Tipis (Localhost)** | Scaffold monorepo, `writerDB` (`MaxOpenConns(1)`, `immediate`, `synchronous=FULL`) + `readerDB`, **seed JSON awal (menu, 1 user kasir default, 1 hari bisnis aktif, 1 shift aktif)**, keranjang, perhitungan PBJT/service/pembulatan, `Idempotency-Key` (`crypto.getRandomValues` + `localStorage` + `idempotency_keys`), checkout tunai, simpan SQLite, riwayat order. *Tanpa printer, Windows service, dan mDNS.* | 1. Aplikasi berjalan di `localhost` dan memuat menu, 1 user kasir default, 1 hari bisnis aktif, serta 1 shift aktif dari file seed JSON sehingga FK SQLite valid.<br>2. Checkout tunai menghitung PBJT, service, dan pembulatan sesuai contoh Bagian 5.<br>3. Pengiriman ulang `POST /api/orders` dengan `Idempotency-Key` sama mengembalikan hasil identik tanpa order ganda; payload beda mengembalikan `422`.<br>4. Riwayat order tampil dari SQLite. |
| **M1 — Siap Operasional Outlet** | Embed UI ke binary Go, Windows service, Static IP / DHCP Reservation (`http://<IP-statis>:8080`), `/admin` CRUD sementara (termasuk konfigurasi hardware printer & laci per perangkat), cetak struk LAN + `drawer_kick` otomatis (**tanpa retry**, `max_attempts = 1`) & buka laci manual (`approval_token` + `audit_log`), **backup SQLite lokal otomatis** (`VACUUM INTO` via `readerDB` tiap jam & tutup shift), login PIN + lockout + role, hari bisnis + shift + kas masuk/keluar + banner `day_cutoff_hour`, pembayaran **QRIS statis**. *(mDNS `http://pos.local:8080` **bisa ditunda**).* | 1. Hub berjalan otomatis sebagai Windows service dan diakses tablet lewat `http://<IP-statis>:8080`.<br>2. Struk tercetak rapi di printer perangkat kasir dan laci terbuka otomatis saat bayar tunai/kas masuk-keluar (`drawer_kick` dieksekusi sekali tanpa retry).<br>3. Buka laci manual ditolak tanpa `approval_token` `drawer_open` dan tercatat di `audit_log`.<br>4. Backup lokal `.sqlite` tercipta otomatis setiap jam & saat tutup shift di folder backup lokal.<br>5. Login PIN terkunci 5 menit setelah 5x salah; banner merah muncul bila melewati `day_cutoff_hour`; QRIS statis langsung `paid` tanpa pembulatan. |
| **M2 — Dapur & Stasiun** | Routing stasiun (`printer`, `kds`, `both`), tiket dapur LAN, toggle `sold_out`, WebSocket `/ws`. *(Layar **KDS** & SOP/fallback anti-sleep **bisa ditunda** jika mulai dengan printer dapur saja).* | 1. Order campuran makanan & minuman terpecah otomatis ke tiket Dapur dan Bar.<br>2. Produk `sold_out` langsung tidak bisa dipesan di seluruh tablet kasir.<br>3. (Jika KDS aktif) Perubahan status KDS (`new` → `preparing` → `ready` → `done`) tampil real-time di kasir dan memicu bunyi saat `ready`. |
| **M3 — Diskon, Void & Refund** | Diskon manual (`approval_token`), void order, refund penuh & sebagian (`cash` dengan `rounding`/`cash_out` + `drawer_kick`, serta dukungan `qris_manual`), pembatalan tiket dapur (`cancelled_qty`, `ticket.items_cancelled`, `ticket_cancel`). | 1. Diskon manual dan refund ditolak tanpa `approval_token` supervisor/owner.<br>2. Refund sebagian tunai menerapkan `cash_rounding` dan `expected_cash` saat tutup shift cocok persis dengan uang fisik di laci.<br>3. Refund atas tiket belum `done` mengirim `ticket.items_cancelled` ke KDS dan mencetak tiket `*** BATAL ***` di stasiun printer. |
| **M4 — Cloud Sync, Back-Office, Laporan & Backup/Restore** | Next.js + Neon (`neon-serverless` Pool) + Better Auth, pairing & `replace_hub_id`, bootstrap + `master_locked`, `master_rev_counter`, push batch ≤ 50 event / 1 MB + heartbeat 30 detik + `sync_events`, back-office & 6 laporan (PBJT), **`pnpm test:contracts` + lefthook**, backup terjadwal (`VACUUM INTO` di `readerDB` + cleanup `defer`) & restore + replay transaksi baru *(dimajukan dari M6 demi keamanan data)*. | 1. Hub berhasil pairing dan setelah bootstrap `/api/admin/...` hub mengembalikan `409 Conflict`.<br>2. Perubahan menu di cloud muncul di kasir ≤ 30 detik tanpa ada baris terlewat.<br>3. `pnpm test:contracts` lulus dan otomatis berjalan di pre-commit lefthook.<br>4. Backup per jam & tutup shift terunggah ke Vercel Blob dan file sementara `.sqlite`/`.sqlite.gz` langsung terhapus (termasuk saat upload gagal).<br>5. Restore ke hub baru dengan `replace_hub_id` memulihkan transaksi lebih baru dari `sync_events` (termasuk `order.created` / order `pending_payment` dan sinkronisasi status QRIS-nya), menaikkan `order_seq` dengan benar, dan mencabut token lama. |
| **M5 — QRIS Dinamis Midtrans *(bisa ditunda)*** | Charge QRIS `custom_expiry` 5 menit, webhook SHA-512 + polling 3 detik + penjadwal auto-cancel cloud 60 detik (Vercel Schedules Pro atau alternatif Queues/QStash/external cron Hobby), ganti metode `POST /api/orders/:id/payments` (tolak jika `409 already_settled`), Midtrans Cancel API, deteksi bayar dobel (`order.paid` / `payment.cancel_requested` / webhook terlambat), pengiriman ulang `late_settlements` sampai `acked_late_settlement_ids`, alert kasir/owner, refund manual Midtrans Dashboard (`qris_manual`). | 1. Charge QRIS dinamis menampilkan QR valid dan otomatis `paid` setelah webhook settlement.<br>2. Ganti metode ditolak bila Midtrans Cancel gagal karena sudah `settlement` (order langsung lunas via QRIS + peringatan kasir).<br>3. Webhook signature invalid ditolak; charge idle 60 detik otomatis dibatalkan penjadwal cloud tanpa bergantung expiry 5 menit Midtrans.<br>4. Simulasi bayar dobel (`order.paid` / `payment.cancel_requested` / webhook terlambat) tercatat `needs_refund`, email alert terkirim, dan `late_settlements` terus dikirim ulang sampai di-ack hub (`acked_late_settlement_ids`). |
| **M6 — Member, Struk Digital & Ekspor *(bisa ditunda)*** | Member & buku besar poin (`redeem`, `redeem_release`, `redeem_refund`, `earn_reversal`, `member_aliases` & `id_mappings`), struk publik `/r/<token>`, WA `wa.me` & email Resend, ekspor Excel/CSV. | 1. Poin ter-reservasi saat order `pending_payment` dan dilepas saat void (`redeem_release`).<br>2. Refund sebagian mengembalikan poin tukar (`redeem_refund`) dan membalik poin dapat (`earn_reversal`) secara proporsional.<br>3. Bentrok nomor HP member tidak memicu error FK; `id_mappings` membawa `canonical_member` dan hub melakukan merge atomik tanpa melanggar `UNIQUE(phone)` maupun FK.<br>4. QR struk membuka `/r/<token>` valid; email Resend terkirim saat hub online; ekspor `.xlsx`/`.csv` terunduh rapi. |

---

## 16. Keputusan Terbuka / Asumsi

Poin-poin berikut perlu dikonfirmasi atau diverifikasi langsung selama implementasi:

1. **Merek/model printer thermal & cash drawer** (lebar kertas `58mm` atau `80mm`, dukungan QR code ESC/POS native, dan kecocokan perintah `ESC p 0 25 250` pin 2 vs pin 5 — **`PERLU DIVERIFIKASI`**).
2. **Domain cloud** yang akan digunakan untuk back-office dan URL struk digital publik (`/r/<token>`).
3. **Akun Midtrans** (apakah sudah ada akun Merchant atau mulai Sandbox terlebih dahulu). Kode error spesifik Midtrans Cancel API ketika transaksi keburu `settlement` **`PERLU DIVERIFIKASI`** di Sandbox; batas waktu refund per acquirer (on-us 45 hari / off-us 7 hari untuk v2) juga **`PERLU DIVERIFIKASI`**.
4. **Nilai tukar poin** (default saat ini: `1 poin` per `Rp10.000` dari `Net`, nilai tukar `1 poin = Rp100`).
5. **Format nomor antrian vs *table tent*** (ikut urutan `A001` atau input bebas nomor *table tent* fisik oleh kasir).
6. **Tarif PBJT Makanan & Minuman** sesuai Perda setempat (UU HKPD menetapkan paling tinggi 10%; default `10%`) dan jam batas hari bisnis (**`day_cutoff_hour`**, default `04:00` WIB).
7. **Perangkat tablet KDS** dan efektivitas fallback *silent video loop* di HTTP LAN — **`PERLU DIVERIFIKASI`** pada perangkat target.
8. **Ketersediaan UPS di PC hub** (tanpa UPS tetap wajib `PRAGMA synchronous = FULL`; bila memakai UPS, dapat dipertimbangkan `NORMAL`).
9. **Plan Vercel (Pro vs Hobby) & penjadwal auto-cancel QRIS 60 detik** — memilih antara **Vercel Schedules** (`* * * * *`, butuh Pro) atau alternatif untuk plan Hobby (**Vercel Queues** `delaySeconds: 60` — ketersediaan/kuota plan Hobby **`PERLU DIVERIFIKASI`** — / **Upstash QStash** / **external cron 1 menit**).
