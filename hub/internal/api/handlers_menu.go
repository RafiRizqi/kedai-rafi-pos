package api

import (
	"database/sql"
	"net/http"
)

type OutletSettingsDTO struct {
	ID              string  `json:"id"`
	Nama            string  `json:"nama"`
	Alamat          string  `json:"alamat"`
	NPWP            *string `json:"npwp"`
	PBJTBp          int64   `json:"pbjt_bp"`
	ServiceBp       int64   `json:"service_bp"`
	ServiceEnabled  bool    `json:"service_enabled"`
	TaxEnabled      bool    `json:"tax_enabled"`
	CashRounding    int64   `json:"cash_rounding"`
	DayCutoffHour   int64   `json:"day_cutoff_hour"`
	PointsPerAmount int64   `json:"points_per_amount"`
	PointValueRp    int64   `json:"point_value_rp"`
}

type StationDTO struct {
	ID   string `json:"id"`
	Nama string `json:"nama"`
	Mode string `json:"mode"`
}

type CategoryDTO struct {
	ID        string `json:"id"`
	Nama      string `json:"nama"`
	StationID string `json:"station_id"`
	Sort      int64  `json:"sort"`
}

type VariantDTO struct {
	ID         string `json:"id"`
	ProductID  string `json:"product_id"`
	Nama       string `json:"nama"`
	PriceDelta int64  `json:"price_delta"`
}

type ModifierDTO struct {
	ID         string `json:"id"`
	GroupID    string `json:"group_id"`
	Nama       string `json:"nama"`
	PriceDelta int64  `json:"price_delta"`
}

type ModifierGroupDTO struct {
	ID        string        `json:"id"`
	Nama      string        `json:"nama"`
	MinSelect int64         `json:"min_select"`
	MaxSelect int64         `json:"max_select"`
	Modifiers []ModifierDTO `json:"modifiers"`
}

type ProductDTO struct {
	ID               string       `json:"id"`
	CategoryID       string       `json:"category_id"`
	Nama             string       `json:"nama"`
	BasePrice        int64        `json:"base_price"`
	Active           bool         `json:"active"`
	SoldOut          bool         `json:"sold_out"`
	Sort             int64        `json:"sort"`
	ImageURL         *string      `json:"image_url"`
	Variants         []VariantDTO `json:"variants"`
	ModifierGroupIDs []string     `json:"modifier_group_ids"`
}

type TableDTO struct {
	ID    string  `json:"id"`
	Label string  `json:"label"`
	Area  *string `json:"area"`
}

type ActiveDayDTO struct {
	ID       string `json:"id"`
	Date     string `json:"date"`
	OpenedAt int64  `json:"opened_at"`
	OrderSeq int64  `json:"order_seq"`
}

type ActiveShiftDTO struct {
	ID          string `json:"id"`
	DeviceID    string `json:"device_id"`
	UserID      string `json:"user_id"`
	OpeningCash int64  `json:"opening_cash"`
	OpenedAt    int64  `json:"opened_at"`
}

type CashierDTO struct {
	ID   string `json:"id"`
	Nama string `json:"nama"`
	Role string `json:"role"`
}

type MenuResponse struct {
	OutletSettings OutletSettingsDTO  `json:"outlet_settings"`
	Stations       []StationDTO       `json:"stations"`
	Categories     []CategoryDTO      `json:"categories"`
	Products       []ProductDTO       `json:"products"`
	ModifierGroups []ModifierGroupDTO `json:"modifier_groups"`
	Tables         []TableDTO         `json:"tables"`
	ActiveDay      ActiveDayDTO       `json:"active_day"`
	ActiveShift    ActiveShiftDTO     `json:"active_shift"`
	ActiveCashier  CashierDTO         `json:"active_cashier"`
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	if err := s.pools.Reader.PingContext(r.Context()); err != nil {
		writeError(w, http.StatusServiceUnavailable, "db_unavailable", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "milestone": "M0"})
}

func (s *Server) handleGetMenu(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	rdb := s.pools.Reader

	var outlet OutletSettingsDTO
	var svcEnabled, taxEnabled int
	var npwp sql.NullString
	err := rdb.QueryRowContext(ctx, `
		SELECT id, nama, alamat, npwp, pbjt_bp, service_bp, service_enabled, tax_enabled,
		       cash_rounding, day_cutoff_hour, points_per_amount, point_value_rp
		FROM outlet_settings
		WHERE deleted_at IS NULL
		LIMIT 1
	`).Scan(
		&outlet.ID, &outlet.Nama, &outlet.Alamat, &npwp,
		&outlet.PBJTBp, &outlet.ServiceBp, &svcEnabled, &taxEnabled,
		&outlet.CashRounding, &outlet.DayCutoffHour, &outlet.PointsPerAmount, &outlet.PointValueRp,
	)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "outlet_load_failed", "Gagal memuat pengaturan outlet")
		return
	}
	if npwp.Valid {
		outlet.NPWP = &npwp.String
	}
	outlet.ServiceEnabled = svcEnabled == 1
	outlet.TaxEnabled = taxEnabled == 1

	stations := make([]StationDTO, 0)
	stRows, err := rdb.QueryContext(ctx, `SELECT id, nama, mode FROM stations WHERE deleted_at IS NULL ORDER BY nama`)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "stations_load_failed", "Gagal memuat stasiun")
		return
	}
	defer stRows.Close()
	for stRows.Next() {
		var st StationDTO
		if err := stRows.Scan(&st.ID, &st.Nama, &st.Mode); err != nil {
			writeError(w, http.StatusInternalServerError, "stations_scan_failed", "Gagal membaca stasiun")
			return
		}
		stations = append(stations, st)
	}

	categories := make([]CategoryDTO, 0)
	catRows, err := rdb.QueryContext(ctx, `SELECT id, nama, station_id, sort FROM categories WHERE deleted_at IS NULL ORDER BY sort, nama`)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "categories_load_failed", "Gagal memuat kategori")
		return
	}
	defer catRows.Close()
	for catRows.Next() {
		var c CategoryDTO
		if err := catRows.Scan(&c.ID, &c.Nama, &c.StationID, &c.Sort); err != nil {
			writeError(w, http.StatusInternalServerError, "categories_scan_failed", "Gagal membaca kategori")
			return
		}
		categories = append(categories, c)
	}

	variantsByProduct := make(map[string][]VariantDTO)
	vRows, err := rdb.QueryContext(ctx, `SELECT id, product_id, nama, price_delta FROM product_variants WHERE deleted_at IS NULL ORDER BY price_delta, nama`)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "variants_load_failed", "Gagal memuat varian")
		return
	}
	defer vRows.Close()
	for vRows.Next() {
		var v VariantDTO
		if err := vRows.Scan(&v.ID, &v.ProductID, &v.Nama, &v.PriceDelta); err != nil {
			writeError(w, http.StatusInternalServerError, "variants_scan_failed", "Gagal membaca varian")
			return
		}
		variantsByProduct[v.ProductID] = append(variantsByProduct[v.ProductID], v)
	}

	groupIDsByProduct := make(map[string][]string)
	pmgRows, err := rdb.QueryContext(ctx, `SELECT product_id, group_id FROM product_modifier_groups`)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "pmg_load_failed", "Gagal memuat relasi modifier")
		return
	}
	defer pmgRows.Close()
	for pmgRows.Next() {
		var pid, gid string
		if err := pmgRows.Scan(&pid, &gid); err != nil {
			writeError(w, http.StatusInternalServerError, "pmg_scan_failed", "Gagal membaca relasi modifier")
			return
		}
		groupIDsByProduct[pid] = append(groupIDsByProduct[pid], gid)
	}

	products := make([]ProductDTO, 0)
	pRows, err := rdb.QueryContext(ctx, `
		SELECT p.id, p.category_id, p.nama, p.base_price, p.active, COALESCE(pa.sold_out, 0), p.sort, p.image_url
		FROM products p
		LEFT JOIN product_availability pa ON pa.product_id = p.id
		WHERE p.deleted_at IS NULL AND p.active = 1
		ORDER BY p.sort, p.nama
	`)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "products_load_failed", "Gagal memuat produk")
		return
	}
	defer pRows.Close()
	for pRows.Next() {
		var p ProductDTO
		var active, soldOut int
		var img sql.NullString
		if err := pRows.Scan(&p.ID, &p.CategoryID, &p.Nama, &p.BasePrice, &active, &soldOut, &p.Sort, &img); err != nil {
			writeError(w, http.StatusInternalServerError, "products_scan_failed", "Gagal membaca produk")
			return
		}
		p.Active = active == 1
		p.SoldOut = soldOut == 1
		if img.Valid {
			p.ImageURL = &img.String
		}
		if vs, ok := variantsByProduct[p.ID]; ok {
			p.Variants = vs
		} else {
			p.Variants = []VariantDTO{}
		}
		if gs, ok := groupIDsByProduct[p.ID]; ok {
			p.ModifierGroupIDs = gs
		} else {
			p.ModifierGroupIDs = []string{}
		}
		products = append(products, p)
	}

	modsByGroup := make(map[string][]ModifierDTO)
	mRows, err := rdb.QueryContext(ctx, `SELECT id, group_id, nama, price_delta FROM modifiers WHERE deleted_at IS NULL ORDER BY price_delta, nama`)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "modifiers_load_failed", "Gagal memuat modifier")
		return
	}
	defer mRows.Close()
	for mRows.Next() {
		var m ModifierDTO
		if err := mRows.Scan(&m.ID, &m.GroupID, &m.Nama, &m.PriceDelta); err != nil {
			writeError(w, http.StatusInternalServerError, "modifiers_scan_failed", "Gagal membaca modifier")
			return
		}
		modsByGroup[m.GroupID] = append(modsByGroup[m.GroupID], m)
	}

	groups := make([]ModifierGroupDTO, 0)
	gRows, err := rdb.QueryContext(ctx, `SELECT id, nama, min_select, max_select FROM modifier_groups WHERE deleted_at IS NULL ORDER BY nama`)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "modifier_groups_load_failed", "Gagal memuat grup modifier")
		return
	}
	defer gRows.Close()
	for gRows.Next() {
		var g ModifierGroupDTO
		if err := gRows.Scan(&g.ID, &g.Nama, &g.MinSelect, &g.MaxSelect); err != nil {
			writeError(w, http.StatusInternalServerError, "modifier_groups_scan_failed", "Gagal membaca grup modifier")
			return
		}
		if ms, ok := modsByGroup[g.ID]; ok {
			g.Modifiers = ms
		} else {
			g.Modifiers = []ModifierDTO{}
		}
		groups = append(groups, g)
	}

	tables := make([]TableDTO, 0)
	tRows, err := rdb.QueryContext(ctx, `SELECT id, label, area FROM tables WHERE deleted_at IS NULL ORDER BY label`)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "tables_load_failed", "Gagal memuat meja")
		return
	}
	defer tRows.Close()
	for tRows.Next() {
		var tb TableDTO
		var area sql.NullString
		if err := tRows.Scan(&tb.ID, &tb.Label, &area); err != nil {
			writeError(w, http.StatusInternalServerError, "tables_scan_failed", "Gagal membaca meja")
			return
		}
		if area.Valid {
			tb.Area = &area.String
		}
		tables = append(tables, tb)
	}

	var activeDay ActiveDayDTO
	if err := rdb.QueryRowContext(ctx, `
		SELECT id, date, opened_at, order_seq FROM business_days WHERE closed_at IS NULL ORDER BY opened_at DESC LIMIT 1
	`).Scan(&activeDay.ID, &activeDay.Date, &activeDay.OpenedAt, &activeDay.OrderSeq); err != nil {
		writeError(w, http.StatusInternalServerError, "active_day_missing", "Tidak ada hari bisnis aktif")
		return
	}

	var activeShift ActiveShiftDTO
	if err := rdb.QueryRowContext(ctx, `
		SELECT id, device_id, user_id, opening_cash, opened_at FROM shifts WHERE closed_at IS NULL ORDER BY opened_at DESC LIMIT 1
	`).Scan(&activeShift.ID, &activeShift.DeviceID, &activeShift.UserID, &activeShift.OpeningCash, &activeShift.OpenedAt); err != nil {
		writeError(w, http.StatusInternalServerError, "active_shift_missing", "Tidak ada shift aktif")
		return
	}

	var cashier CashierDTO
	if err := rdb.QueryRowContext(ctx, `
		SELECT id, nama, role FROM users WHERE id = ? AND active = 1
	`, activeShift.UserID).Scan(&cashier.ID, &cashier.Nama, &cashier.Role); err != nil {
		writeError(w, http.StatusInternalServerError, "active_cashier_missing", "Kasir aktif tidak ditemukan")
		return
	}

	writeJSON(w, http.StatusOK, MenuResponse{
		OutletSettings: outlet,
		Stations:       stations,
		Categories:     categories,
		Products:       products,
		ModifierGroups: groups,
		Tables:         tables,
		ActiveDay:      activeDay,
		ActiveShift:    activeShift,
		ActiveCashier:  cashier,
	})
}
