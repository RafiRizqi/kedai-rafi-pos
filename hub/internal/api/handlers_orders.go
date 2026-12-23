package api

import (
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"pos/hub/internal/calc"
)

const base62Chars = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"

type OrderItemRequest struct {
	ProductID   string              `json:"product_id"`
	VariantID   *string             `json:"variant_id"`
	ModifierIDs []string            `json:"modifier_ids"`
	Qty         int64               `json:"qty"`
	Note        string              `json:"note"`
	Discount    *calc.DiscountInput `json:"discount"`
}

type PaymentRequest struct {
	Method   string `json:"method"`
	Tendered int64  `json:"tendered"`
}

type CreateOrderRequest struct {
	ServiceType   string              `json:"service_type"`
	TableID       *string             `json:"table_id"`
	QueueTag      *string             `json:"queue_tag"`
	MemberID      *string             `json:"member_id"`
	RedeemPoints  int64               `json:"redeem_points"`
	Items         []OrderItemRequest  `json:"items"`
	OrderDiscount *calc.DiscountInput `json:"order_discount"`
	Payment       PaymentRequest      `json:"payment"`
}

type OrderItemModifierSnapshot struct {
	ID           string `json:"id"`
	ModifierID   string `json:"modifier_id"`
	GroupName    string `json:"group_name"`
	ModifierName string `json:"modifier_name"`
	PriceDelta   int64  `json:"price_delta"`
}

type OrderItemSnapshot struct {
	ID             string                      `json:"id"`
	ProductID      string                      `json:"product_id"`
	ProductName    string                      `json:"product_name"`
	VariantID      *string                     `json:"variant_id"`
	VariantName    *string                     `json:"variant_name"`
	UnitPrice      int64                       `json:"unit_price"`
	Qty            int64                       `json:"qty"`
	Note           string                      `json:"note"`
	DiscountAmount int64                       `json:"discount_amount"`
	StationID      string                      `json:"station_id"`
	CategoryName   string                      `json:"category_name"`
	Modifiers      []OrderItemModifierSnapshot `json:"modifiers"`
}

type PaymentSnapshot struct {
	ID       string `json:"id"`
	Method   string `json:"method"`
	Amount   int64  `json:"amount"`
	Tendered *int64 `json:"tendered"`
	Change   *int64 `json:"change"`
	Status   string `json:"status"`
}

type OrderResponse struct {
	ID                string              `json:"id"`
	Number            string              `json:"number"`
	Status            string              `json:"status"`
	ServiceType       string              `json:"service_type"`
	TableID           *string             `json:"table_id"`
	TableLabel        *string             `json:"table_label"`
	QueueTag          *string             `json:"queue_tag"`
	Subtotal          int64               `json:"subtotal"`
	ItemDiscountTotal int64               `json:"item_discount_total"`
	OrderDiscount     int64               `json:"order_discount"`
	PointsDiscount    int64               `json:"points_discount"`
	Net               int64               `json:"net"`
	ServiceAmount     int64               `json:"service_amount"`
	TaxAmount         int64               `json:"tax_amount"`
	Rounding          int64               `json:"rounding"`
	Total             int64               `json:"total"`
	PointsEarned      int64               `json:"points_earned"`
	ReceiptToken      string              `json:"receipt_token"`
	Payment           PaymentSnapshot     `json:"payment"`
	Items             []OrderItemSnapshot `json:"items"`
	CreatedAt         int64               `json:"created_at"`
	PaidAt            *int64              `json:"paid_at"`
}

func newUUIDv7() string {
	return uuid.Must(uuid.NewV7()).String()
}

func generateReceiptToken(length int) (string, error) {
	b := make([]byte, length)
	max := big.NewInt(int64(len(base62Chars)))
	for i := range b {
		n, err := rand.Int(rand.Reader, max)
		if err != nil {
			return "", err
		}
		b[i] = base62Chars[n.Int64()]
	}
	return string(b), nil
}

func normalizeAndHashRequest(req *CreateOrderRequest) (string, error) {
	if req.QueueTag != nil {
		trimmed := strings.TrimSpace(*req.QueueTag)
		if trimmed == "" {
			req.QueueTag = nil
		} else {
			req.QueueTag = &trimmed
		}
	}
	if req.TableID != nil && strings.TrimSpace(*req.TableID) == "" {
		req.TableID = nil
	}
	if req.MemberID != nil && strings.TrimSpace(*req.MemberID) == "" {
		req.MemberID = nil
	}
	for i := range req.Items {
		req.Items[i].Note = strings.TrimSpace(req.Items[i].Note)
		if req.Items[i].VariantID != nil && strings.TrimSpace(*req.Items[i].VariantID) == "" {
			req.Items[i].VariantID = nil
		}
		if req.Items[i].ModifierIDs == nil {
			req.Items[i].ModifierIDs = []string{}
		} else {
			sortedMods := make([]string, len(req.Items[i].ModifierIDs))
			copy(sortedMods, req.Items[i].ModifierIDs)
			sort.Strings(sortedMods)
			req.Items[i].ModifierIDs = sortedMods
		}
	}
	canonical, err := json.Marshal(req)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(canonical)
	return hex.EncodeToString(sum[:]), nil
}

type resolvedItem struct {
	req       OrderItemRequest
	productID string
	prodName  string
	catName   string
	stationID string
	varID     *string
	varName   *string
	basePrice int64
	varDelta  int64
	mods      []OrderItemModifierSnapshot
}

func (s *Server) handleCreateOrder(w http.ResponseWriter, r *http.Request) {
	idemKey := strings.TrimSpace(r.Header.Get("Idempotency-Key"))
	if idemKey == "" || len(idemKey) > 64 {
		writeError(w, http.StatusBadRequest, "missing_idempotency_key", "Header Idempotency-Key wajib diisi (UUID)")
		return
	}
	if _, err := uuid.Parse(idemKey); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_idempotency_key", "Format Idempotency-Key harus UUID valid")
		return
	}

	var req CreateOrderRequest
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	if err := dec.Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", "Payload JSON tidak valid")
		return
	}

	reqHash, err := normalizeAndHashRequest(&req)
	if err != nil {
		writeError(w, http.StatusBadRequest, "hash_failed", "Gagal memproses payload")
		return
	}

	ctx := r.Context()
	tx, err := s.pools.Writer.BeginTx(ctx, nil)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "tx_begin_failed", "Gagal memulai transaksi database")
		return
	}
	defer func() { _ = tx.Rollback() }()

	// 1. Check idempotency key inside writer transaction (BEGIN IMMEDIATE).
	var existingEndpoint, existingHash, existingResp string
	var existingStatus int
	err = tx.QueryRowContext(ctx,
		`SELECT endpoint, request_hash, status_code, response_json FROM idempotency_keys WHERE key = ?`,
		idemKey,
	).Scan(&existingEndpoint, &existingHash, &existingStatus, &existingResp)
	if err == nil {
		if existingEndpoint != "POST /api/orders" || existingHash != reqHash {
			writeError(w, http.StatusUnprocessableEntity, "idempotency_key_conflict", "Idempotency-Key sudah digunakan dengan payload berbeda")
			return
		}
		writeRawJSON(w, existingStatus, existingResp)
		return
	}
	if !errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusInternalServerError, "idempotency_check_failed", "Gagal memeriksa idempotency key")
		return
	}

	// 2. Basic request validation.
	if req.ServiceType != "dine_in" && req.ServiceType != "takeaway" {
		writeError(w, http.StatusBadRequest, "invalid_service_type", "Tipe layanan harus dine_in atau takeaway")
		return
	}
	if req.Payment.Method != "cash" {
		writeError(w, http.StatusBadRequest, "unsupported_payment_method", "M0 hanya mendukung pembayaran tunai (cash)")
		return
	}
	if len(req.Items) == 0 {
		writeError(w, http.StatusBadRequest, "empty_items", "Pesanan harus berisi minimal satu item")
		return
	}

	var tableLabel *string
	if req.ServiceType == "dine_in" {
		hasTable := req.TableID != nil && *req.TableID != ""
		hasQueue := req.QueueTag != nil && *req.QueueTag != ""
		if !hasTable && !hasQueue {
			writeError(w, http.StatusBadRequest, "missing_table_or_queue", "Dine-in wajib memilih meja atau mengisi nomor antrian")
			return
		}
		if hasTable {
			var label string
			if err := tx.QueryRowContext(ctx, `SELECT label FROM tables WHERE id = ? AND deleted_at IS NULL`, *req.TableID).Scan(&label); err != nil {
				writeError(w, http.StatusBadRequest, "invalid_table", "Meja tidak ditemukan")
				return
			}
			tableLabel = &label
		}
	} else {
		req.TableID = nil
	}

	// 3. Load outlet settings, active business day, and active shift.
	var pbjtBp, serviceBp, cashRounding, pointsPerAmount, pointValueRp int64
	var svcEnabledInt, taxEnabledInt int
	if err := tx.QueryRowContext(ctx, `
		SELECT pbjt_bp, service_bp, service_enabled, tax_enabled, cash_rounding, points_per_amount, point_value_rp
		FROM outlet_settings WHERE deleted_at IS NULL LIMIT 1
	`).Scan(&pbjtBp, &serviceBp, &svcEnabledInt, &taxEnabledInt, &cashRounding, &pointsPerAmount, &pointValueRp); err != nil {
		writeError(w, http.StatusInternalServerError, "outlet_settings_missing", "Pengaturan outlet tidak ditemukan")
		return
	}

	var dayID string
	var orderSeq int64
	if err := tx.QueryRowContext(ctx, `
		SELECT id, order_seq FROM business_days WHERE closed_at IS NULL ORDER BY opened_at DESC LIMIT 1
	`).Scan(&dayID, &orderSeq); err != nil {
		writeError(w, http.StatusConflict, "no_active_day", "Tidak ada hari bisnis aktif")
		return
	}

	var shiftID, cashierID string
	if err := tx.QueryRowContext(ctx, `
		SELECT id, user_id FROM shifts WHERE closed_at IS NULL ORDER BY opened_at DESC LIMIT 1
	`).Scan(&shiftID, &cashierID); err != nil {
		writeError(w, http.StatusConflict, "no_active_shift", "Tidak ada shift aktif")
		return
	}

	// 4. Validate and snapshot every item, variant, and modifier.
	resolved := make([]resolvedItem, 0, len(req.Items))
	calcItems := make([]calc.ItemInput, 0, len(req.Items))

	for _, it := range req.Items {
		if it.Qty <= 0 {
			writeError(w, http.StatusBadRequest, "invalid_qty", "Jumlah item harus lebih dari 0")
			return
		}

		var ri resolvedItem
		ri.req = it
		var activeInt, soldOutInt int
		if err := tx.QueryRowContext(ctx, `
			SELECT p.id, p.nama, p.base_price, p.active, COALESCE(pa.sold_out, 0), c.nama, c.station_id
			FROM products p
			JOIN categories c ON c.id = p.category_id
			LEFT JOIN product_availability pa ON pa.product_id = p.id
			WHERE p.id = ? AND p.deleted_at IS NULL
		`, it.ProductID).Scan(&ri.productID, &ri.prodName, &ri.basePrice, &activeInt, &soldOutInt, &ri.catName, &ri.stationID); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_product", "Produk tidak ditemukan")
			return
		}
		if activeInt != 1 || soldOutInt == 1 {
			writeError(w, http.StatusConflict, "product_unavailable", fmt.Sprintf("Produk %s sedang tidak tersedia", ri.prodName))
			return
		}

		if it.VariantID != nil {
			var vName string
			var vDelta int64
			if err := tx.QueryRowContext(ctx, `
				SELECT nama, price_delta FROM product_variants
				WHERE id = ? AND product_id = ? AND deleted_at IS NULL
			`, *it.VariantID, ri.productID).Scan(&vName, &vDelta); err != nil {
				writeError(w, http.StatusBadRequest, "invalid_variant", fmt.Sprintf("Varian tidak valid untuk %s", ri.prodName))
				return
			}
			vid := *it.VariantID
			ri.varID = &vid
			ri.varName = &vName
			ri.varDelta = vDelta
		}

		// Load allowed modifier groups for this product.
		allowedGroups := make(map[string]struct {
			minSelect int64
			maxSelect int64
		})
		gRows, err := tx.QueryContext(ctx, `
			SELECT mg.id, mg.min_select, mg.max_select
			FROM product_modifier_groups pmg
			JOIN modifier_groups mg ON mg.id = pmg.group_id
			WHERE pmg.product_id = ? AND mg.deleted_at IS NULL
		`, ri.productID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "modifier_groups_query_failed", "Gagal memeriksa grup modifier")
			return
		}
		for gRows.Next() {
			var gid string
			var minS, maxS int64
			if err := gRows.Scan(&gid, &minS, &maxS); err != nil {
				_ = gRows.Close()
				writeError(w, http.StatusInternalServerError, "modifier_groups_scan_failed", "Gagal membaca grup modifier")
				return
			}
			allowedGroups[gid] = struct {
				minSelect int64
				maxSelect int64
			}{minSelect: minS, maxSelect: maxS}
		}
		_ = gRows.Close()

		groupCounts := make(map[string]int64)
		modDeltas := make([]int64, 0, len(it.ModifierIDs))
		seenMods := make(map[string]bool)
		ri.mods = make([]OrderItemModifierSnapshot, 0, len(it.ModifierIDs))

		for _, mid := range it.ModifierIDs {
			if seenMods[mid] {
				continue
			}
			seenMods[mid] = true
			var gid, gName, mName string
			var mDelta int64
			if err := tx.QueryRowContext(ctx, `
				SELECT m.group_id, mg.nama, m.nama, m.price_delta
				FROM modifiers m
				JOIN modifier_groups mg ON mg.id = m.group_id
				WHERE m.id = ? AND m.deleted_at IS NULL AND mg.deleted_at IS NULL
			`, mid).Scan(&gid, &gName, &mName, &mDelta); err != nil {
				writeError(w, http.StatusBadRequest, "invalid_modifier", "Modifier tidak ditemukan")
				return
			}
			if _, ok := allowedGroups[gid]; !ok {
				writeError(w, http.StatusBadRequest, "modifier_not_allowed", fmt.Sprintf("Modifier %s tidak berlaku untuk %s", mName, ri.prodName))
				return
			}
			groupCounts[gid]++
			modDeltas = append(modDeltas, mDelta)
			ri.mods = append(ri.mods, OrderItemModifierSnapshot{
				ID:           newUUIDv7(),
				ModifierID:   mid,
				GroupName:    gName,
				ModifierName: mName,
				PriceDelta:   mDelta,
			})
		}

		for gid, rule := range allowedGroups {
			cnt := groupCounts[gid]
			if cnt < rule.minSelect || (rule.maxSelect > 0 && cnt > rule.maxSelect) {
				writeError(w, http.StatusBadRequest, "modifier_selection_invalid", "Pilihan modifier tidak sesuai ketentuan minimal/maksimal")
				return
			}
		}

		resolved = append(resolved, ri)
		calcItems = append(calcItems, calc.ItemInput{
			BasePrice:           ri.basePrice,
			VariantPriceDelta:   ri.varDelta,
			ModifierPriceDeltas: modDeltas,
			Qty:                 it.Qty,
			Discount:            it.Discount,
		})
	}

	// 5. Calculate totals server-side (hub is authoritative).
	totals := calc.CalculateOrder(calc.OrderInput{
		Items:           calcItems,
		OrderDiscount:   req.OrderDiscount,
		RedeemPoints:    req.RedeemPoints,
		PointValueRp:    pointValueRp,
		ServiceEnabled:  svcEnabledInt == 1,
		ServiceBp:       serviceBp,
		TaxEnabled:      taxEnabledInt == 1,
		PBJTBp:          pbjtBp,
		CashRounding:    cashRounding,
		PointsPerAmount: pointsPerAmount,
		PaymentMethod:   "cash",
	})

	if req.Payment.Tendered < totals.Total {
		writeError(w, http.StatusBadRequest, "insufficient_payment", "Uang tunai yang diterima kurang dari total tagihan")
		return
	}

	// 6. Increment daily sequence and persist order + snapshots + payment + idempotency key.
	newSeq := orderSeq + 1
	orderNumber := fmt.Sprintf("A%03d", newSeq)
	if _, err := tx.ExecContext(ctx, `UPDATE business_days SET order_seq = ? WHERE id = ?`, newSeq, dayID); err != nil {
		writeError(w, http.StatusInternalServerError, "seq_update_failed", "Gagal memperbarui nomor urut order")
		return
	}

	nowMs := time.Now().UTC().UnixMilli()
	orderID := newUUIDv7()
	receiptToken, err := generateReceiptToken(22)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "token_failed", "Gagal membuat token struk")
		return
	}

	if _, err := tx.ExecContext(ctx, `
		INSERT INTO orders (
			id, business_day_id, number, shift_id, cashier_id, service_type, table_id, queue_tag, member_id,
			status, subtotal, item_discount_total, order_discount, points_discount, service_amount, tax_amount,
			rounding, total, receipt_token, created_at, paid_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, 'paid', ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`,
		orderID, dayID, orderNumber, shiftID, cashierID, req.ServiceType, req.TableID, req.QueueTag, req.MemberID,
		totals.Subtotal, totals.ItemDiscountTotal, totals.OrderDiscount, totals.PointsDiscount,
		totals.ServiceAmount, totals.TaxAmount, totals.Rounding, totals.Total, receiptToken, nowMs, nowMs,
	); err != nil {
		writeError(w, http.StatusInternalServerError, "order_insert_failed", "Gagal menyimpan order")
		return
	}

	itemSnapshots := make([]OrderItemSnapshot, 0, len(resolved))
	for i, ri := range resolved {
		orderItemID := newUUIDv7()
		unitPrice := ri.basePrice + ri.varDelta
		itemDisc := totals.ItemDiscounts[i]

		if _, err := tx.ExecContext(ctx, `
			INSERT INTO order_items (
				id, order_id, product_id, product_name, variant_id, variant_name,
				unit_price, qty, note, discount_amount, station_id, category_name
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		`,
			orderItemID, orderID, ri.productID, ri.prodName, ri.varID, ri.varName,
			unitPrice, ri.req.Qty, ri.req.Note, itemDisc, ri.stationID, ri.catName,
		); err != nil {
			writeError(w, http.StatusInternalServerError, "order_item_insert_failed", "Gagal menyimpan item order")
			return
		}

		for _, m := range ri.mods {
			if _, err := tx.ExecContext(ctx, `
				INSERT INTO order_item_modifiers (
					id, order_item_id, modifier_id, group_name, modifier_name, price_delta
				) VALUES (?, ?, ?, ?, ?, ?)
			`, m.ID, orderItemID, m.ModifierID, m.GroupName, m.ModifierName, m.PriceDelta); err != nil {
				writeError(w, http.StatusInternalServerError, "order_mod_insert_failed", "Gagal menyimpan modifier order")
				return
			}
		}

		itemSnapshots = append(itemSnapshots, OrderItemSnapshot{
			ID:             orderItemID,
			ProductID:      ri.productID,
			ProductName:    ri.prodName,
			VariantID:      ri.varID,
			VariantName:    ri.varName,
			UnitPrice:      unitPrice,
			Qty:            ri.req.Qty,
			Note:           ri.req.Note,
			DiscountAmount: itemDisc,
			StationID:      ri.stationID,
			CategoryName:   ri.catName,
			Modifiers:      ri.mods,
		})
	}

	paymentID := newUUIDv7()
	tendered := req.Payment.Tendered
	change := tendered - totals.Total
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO payments (id, order_id, method, amount, tendered, change, status, created_at, settled_at)
		VALUES (?, ?, 'cash', ?, ?, ?, 'settled', ?, ?)
	`, paymentID, orderID, totals.Total, tendered, change, nowMs, nowMs); err != nil {
		writeError(w, http.StatusInternalServerError, "payment_insert_failed", "Gagal menyimpan pembayaran")
		return
	}

	paidAt := nowMs
	resp := OrderResponse{
		ID:                orderID,
		Number:            orderNumber,
		Status:            "paid",
		ServiceType:       req.ServiceType,
		TableID:           req.TableID,
		TableLabel:        tableLabel,
		QueueTag:          req.QueueTag,
		Subtotal:          totals.Subtotal,
		ItemDiscountTotal: totals.ItemDiscountTotal,
		OrderDiscount:     totals.OrderDiscount,
		PointsDiscount:    totals.PointsDiscount,
		Net:               totals.Net,
		ServiceAmount:     totals.ServiceAmount,
		TaxAmount:         totals.TaxAmount,
		Rounding:          totals.Rounding,
		Total:             totals.Total,
		PointsEarned:      totals.PointsEarned,
		ReceiptToken:      receiptToken,
		Payment: PaymentSnapshot{
			ID:       paymentID,
			Method:   "cash",
			Amount:   totals.Total,
			Tendered: &tendered,
			Change:   &change,
			Status:   "settled",
		},
		Items:     itemSnapshots,
		CreatedAt: nowMs,
		PaidAt:    &paidAt,
	}

	respBytes, err := json.Marshal(resp)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "response_encode_failed", "Gagal menyusun respons")
		return
	}

	if _, err := tx.ExecContext(ctx, `
		INSERT INTO idempotency_keys (key, endpoint, request_hash, status_code, response_json, created_at)
		VALUES (?, 'POST /api/orders', ?, ?, ?, ?)
	`, idemKey, reqHash, http.StatusCreated, string(respBytes), nowMs); err != nil {
		writeError(w, http.StatusInternalServerError, "idempotency_insert_failed", "Gagal menyimpan idempotency key")
		return
	}

	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "tx_commit_failed", "Gagal menyimpan transaksi")
		return
	}

	writeRawJSON(w, http.StatusCreated, string(respBytes))
}

func (s *Server) handleListOrders(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	rdb := s.pools.Reader

	dayFilter := strings.TrimSpace(r.URL.Query().Get("day"))
	var dayID string
	var err error
	if dayFilter != "" {
		err = rdb.QueryRowContext(ctx, `SELECT id FROM business_days WHERE date = ? ORDER BY opened_at DESC LIMIT 1`, dayFilter).Scan(&dayID)
		if errors.Is(err, sql.ErrNoRows) {
			writeJSON(w, http.StatusOK, []OrderResponse{})
			return
		}
	} else {
		err = rdb.QueryRowContext(ctx, `SELECT id FROM business_days WHERE closed_at IS NULL ORDER BY opened_at DESC LIMIT 1`).Scan(&dayID)
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "day_lookup_failed", "Gagal memuat hari bisnis")
		return
	}

	var pointsPerAmount int64
	_ = rdb.QueryRowContext(ctx, `SELECT points_per_amount FROM outlet_settings WHERE deleted_at IS NULL LIMIT 1`).Scan(&pointsPerAmount)

	rows, err := rdb.QueryContext(ctx, `
		SELECT o.id, o.number, o.status, o.service_type, o.table_id, t.label, o.queue_tag,
		       o.subtotal, o.item_discount_total, o.order_discount, o.points_discount,
		       o.service_amount, o.tax_amount, o.rounding, o.total, o.receipt_token,
		       o.created_at, o.paid_at,
		       p.id, p.method, p.amount, p.tendered, p.change, p.status
		FROM orders o
		LEFT JOIN tables t ON t.id = o.table_id
		LEFT JOIN payments p ON p.order_id = o.id
		WHERE o.business_day_id = ?
		ORDER BY o.created_at DESC
	`, dayID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "orders_query_failed", "Gagal memuat daftar order")
		return
	}
	defer rows.Close()

	orders := make([]OrderResponse, 0)
	orderIndex := make(map[string]int)

	for rows.Next() {
		var o OrderResponse
		var tableID, tableLabel, queueTag sql.NullString
		var paidAt, tendered, change sql.NullInt64
		if err := rows.Scan(
			&o.ID, &o.Number, &o.Status, &o.ServiceType, &tableID, &tableLabel, &queueTag,
			&o.Subtotal, &o.ItemDiscountTotal, &o.OrderDiscount, &o.PointsDiscount,
			&o.ServiceAmount, &o.TaxAmount, &o.Rounding, &o.Total, &o.ReceiptToken,
			&o.CreatedAt, &paidAt,
			&o.Payment.ID, &o.Payment.Method, &o.Payment.Amount, &tendered, &change, &o.Payment.Status,
		); err != nil {
			writeError(w, http.StatusInternalServerError, "orders_scan_failed", "Gagal membaca data order")
			return
		}
		if tableID.Valid {
			o.TableID = &tableID.String
		}
		if tableLabel.Valid {
			o.TableLabel = &tableLabel.String
		}
		if queueTag.Valid {
			o.QueueTag = &queueTag.String
		}
		if paidAt.Valid {
			o.PaidAt = &paidAt.Int64
		}
		if tendered.Valid {
			o.Payment.Tendered = &tendered.Int64
		}
		if change.Valid {
			o.Payment.Change = &change.Int64
		}
		o.Net = o.Subtotal - o.OrderDiscount - o.PointsDiscount
		if o.Net < 0 {
			o.Net = 0
		}
		if pointsPerAmount > 0 {
			o.PointsEarned = o.Net / pointsPerAmount
		}
		o.Items = []OrderItemSnapshot{}
		orderIndex[o.ID] = len(orders)
		orders = append(orders, o)
	}
	if len(orders) == 0 {
		writeJSON(w, http.StatusOK, orders)
		return
	}

	itemRows, err := rdb.QueryContext(ctx, `
		SELECT oi.id, oi.order_id, oi.product_id, oi.product_name, oi.variant_id, oi.variant_name,
		       oi.unit_price, oi.qty, oi.note, oi.discount_amount, oi.station_id, oi.category_name
		FROM order_items oi
		JOIN orders o ON o.id = oi.order_id
		WHERE o.business_day_id = ?
	`, dayID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "order_items_query_failed", "Gagal memuat item order")
		return
	}
	defer itemRows.Close()

	itemOrderPos := make(map[string][2]int)
	for itemRows.Next() {
		var it OrderItemSnapshot
		var orderID string
		var varID, varName sql.NullString
		if err := itemRows.Scan(
			&it.ID, &orderID, &it.ProductID, &it.ProductName, &varID, &varName,
			&it.UnitPrice, &it.Qty, &it.Note, &it.DiscountAmount, &it.StationID, &it.CategoryName,
		); err != nil {
			writeError(w, http.StatusInternalServerError, "order_items_scan_failed", "Gagal membaca item order")
			return
		}
		if varID.Valid {
			it.VariantID = &varID.String
		}
		if varName.Valid {
			it.VariantName = &varName.String
		}
		it.Modifiers = []OrderItemModifierSnapshot{}
		if idx, ok := orderIndex[orderID]; ok {
			pos := len(orders[idx].Items)
			orders[idx].Items = append(orders[idx].Items, it)
			itemOrderPos[it.ID] = [2]int{idx, pos}
		}
	}

	modRows, err := rdb.QueryContext(ctx, `
		SELECT oim.id, oim.order_item_id, oim.modifier_id, oim.group_name, oim.modifier_name, oim.price_delta
		FROM order_item_modifiers oim
		JOIN order_items oi ON oi.id = oim.order_item_id
		JOIN orders o ON o.id = oi.order_id
		WHERE o.business_day_id = ?
	`, dayID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "order_mods_query_failed", "Gagal memuat modifier order")
		return
	}
	defer modRows.Close()

	for modRows.Next() {
		var m OrderItemModifierSnapshot
		var itemID string
		if err := modRows.Scan(&m.ID, &itemID, &m.ModifierID, &m.GroupName, &m.ModifierName, &m.PriceDelta); err != nil {
			writeError(w, http.StatusInternalServerError, "order_mods_scan_failed", "Gagal membaca modifier order")
			return
		}
		if loc, ok := itemOrderPos[itemID]; ok {
			orders[loc[0]].Items[loc[1]].Modifiers = append(orders[loc[0]].Items[loc[1]].Modifiers, m)
		}
	}

	writeJSON(w, http.StatusOK, orders)
}
