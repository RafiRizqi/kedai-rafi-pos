package db

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"time"
)

type SeedFile struct {
	OutletSettings       SeedOutletSettings  `json:"outlet_settings"`
	Stations             []SeedStation       `json:"stations"`
	Categories           []SeedCategory      `json:"categories"`
	ModifierGroups       []SeedModifierGroup `json:"modifier_groups"`
	Products             []SeedProduct       `json:"products"`
	Tables               []SeedTable         `json:"tables"`
	DefaultDevice        SeedDevice          `json:"default_device"`
	DefaultUser          SeedUser            `json:"default_user"`
	DefaultShift         SeedShift           `json:"default_shift"`
	DefaultBusinessDayID string              `json:"default_business_day_id"`
}

type SeedOutletSettings struct {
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

type SeedStation struct {
	ID   string `json:"id"`
	Nama string `json:"nama"`
	Mode string `json:"mode"`
}

type SeedCategory struct {
	ID        string `json:"id"`
	Nama      string `json:"nama"`
	StationID string `json:"station_id"`
	Sort      int64  `json:"sort"`
}

type SeedModifierGroup struct {
	ID        string         `json:"id"`
	Nama      string         `json:"nama"`
	MinSelect int64          `json:"min_select"`
	MaxSelect int64          `json:"max_select"`
	Modifiers []SeedModifier `json:"modifiers"`
}

type SeedModifier struct {
	ID         string `json:"id"`
	Nama       string `json:"nama"`
	PriceDelta int64  `json:"price_delta"`
}

type SeedProduct struct {
	ID               string        `json:"id"`
	CategoryID       string        `json:"category_id"`
	Nama             string        `json:"nama"`
	BasePrice        int64         `json:"base_price"`
	Sort             int64         `json:"sort"`
	Variants         []SeedVariant `json:"variants"`
	ModifierGroupIDs []string      `json:"modifier_group_ids"`
}

type SeedVariant struct {
	ID         string `json:"id"`
	Nama       string `json:"nama"`
	PriceDelta int64  `json:"price_delta"`
}

type SeedTable struct {
	ID    string  `json:"id"`
	Label string  `json:"label"`
	Area  *string `json:"area"`
}

type SeedDevice struct {
	ID   string `json:"id"`
	Nama string `json:"nama"`
	Type string `json:"type"`
}

type SeedUser struct {
	ID     string `json:"id"`
	Nama   string `json:"nama"`
	Role   string `json:"role"`
	Active bool   `json:"active"`
}

type SeedShift struct {
	ID          string `json:"id"`
	OpeningCash int64  `json:"opening_cash"`
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func jakartaDate(t time.Time) string {
	loc := time.FixedZone("WIB", 7*3600)
	return t.In(loc).Format("2006-01-02")
}

// SeedIfEmpty loads the M0 JSON seed into SQLite inside a single writer transaction
// whenever outlet_settings has no rows.
func SeedIfEmpty(ctx context.Context, pools *Pools, seedPath string) (bool, error) {
	var count int
	if err := pools.Reader.QueryRowContext(ctx, `SELECT COUNT(*) FROM outlet_settings`).Scan(&count); err != nil {
		return false, fmt.Errorf("check outlet_settings count: %w", err)
	}
	if count > 0 {
		return false, nil
	}

	raw, err := os.ReadFile(seedPath)
	if err != nil {
		return false, fmt.Errorf("read seed file %s: %w", seedPath, err)
	}
	var seed SeedFile
	if err := json.Unmarshal(raw, &seed); err != nil {
		return false, fmt.Errorf("parse seed json: %w", err)
	}

	now := time.Now().UTC()
	nowMs := now.UnixMilli()
	today := jakartaDate(now)

	tx, err := pools.Writer.BeginTx(ctx, nil)
	if err != nil {
		return false, fmt.Errorf("begin seed tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	s := seed.OutletSettings
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO outlet_settings (
			id, nama, alamat, npwp, pbjt_bp, service_bp, service_enabled, tax_enabled,
			cash_rounding, day_cutoff_hour, points_per_amount, point_value_rp, rev, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 1, ?)`,
		s.ID, s.Nama, s.Alamat, s.NPWP, s.PBJTBp, s.ServiceBp,
		boolToInt(s.ServiceEnabled), boolToInt(s.TaxEnabled),
		s.CashRounding, s.DayCutoffHour, s.PointsPerAmount, s.PointValueRp, nowMs,
	); err != nil {
		return false, fmt.Errorf("insert outlet_settings: %w", err)
	}

	for _, st := range seed.Stations {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO stations (id, nama, mode, printer_port, rev, updated_at) VALUES (?, ?, ?, 9100, 1, ?)`,
			st.ID, st.Nama, st.Mode, nowMs,
		); err != nil {
			return false, fmt.Errorf("insert station %s: %w", st.ID, err)
		}
	}

	for _, c := range seed.Categories {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO categories (id, nama, station_id, sort, rev, updated_at) VALUES (?, ?, ?, ?, 1, ?)`,
			c.ID, c.Nama, c.StationID, c.Sort, nowMs,
		); err != nil {
			return false, fmt.Errorf("insert category %s: %w", c.ID, err)
		}
	}

	for _, g := range seed.ModifierGroups {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO modifier_groups (id, nama, min_select, max_select, rev, updated_at) VALUES (?, ?, ?, ?, 1, ?)`,
			g.ID, g.Nama, g.MinSelect, g.MaxSelect, nowMs,
		); err != nil {
			return false, fmt.Errorf("insert modifier_group %s: %w", g.ID, err)
		}
		for _, m := range g.Modifiers {
			if _, err := tx.ExecContext(ctx,
				`INSERT INTO modifiers (id, group_id, nama, price_delta, rev, updated_at) VALUES (?, ?, ?, ?, 1, ?)`,
				m.ID, g.ID, m.Nama, m.PriceDelta, nowMs,
			); err != nil {
				return false, fmt.Errorf("insert modifier %s: %w", m.ID, err)
			}
		}
	}

	// Default user must exist before product_availability FK and shifts FK.
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO users (id, nama, role, pin_hash, active, rev, updated_at) VALUES (?, ?, ?, 'm0-seed-no-pin', ?, 1, ?)`,
		seed.DefaultUser.ID, seed.DefaultUser.Nama, seed.DefaultUser.Role, boolToInt(seed.DefaultUser.Active), nowMs,
	); err != nil {
		return false, fmt.Errorf("insert default user: %w", err)
	}

	for _, p := range seed.Products {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO products (id, category_id, nama, base_price, active, sort, rev, updated_at) VALUES (?, ?, ?, ?, 1, ?, 1, ?)`,
			p.ID, p.CategoryID, p.Nama, p.BasePrice, p.Sort, nowMs,
		); err != nil {
			return false, fmt.Errorf("insert product %s: %w", p.ID, err)
		}
		for _, v := range p.Variants {
			if _, err := tx.ExecContext(ctx,
				`INSERT INTO product_variants (id, product_id, nama, price_delta, rev, updated_at) VALUES (?, ?, ?, ?, 1, ?)`,
				v.ID, p.ID, v.Nama, v.PriceDelta, nowMs,
			); err != nil {
				return false, fmt.Errorf("insert variant %s: %w", v.ID, err)
			}
		}
		for _, gid := range p.ModifierGroupIDs {
			if _, err := tx.ExecContext(ctx,
				`INSERT INTO product_modifier_groups (product_id, group_id) VALUES (?, ?)`,
				p.ID, gid,
			); err != nil {
				return false, fmt.Errorf("insert product_modifier_group %s/%s: %w", p.ID, gid, err)
			}
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO product_availability (product_id, sold_out, updated_at, updated_by) VALUES (?, 0, ?, ?)`,
			p.ID, nowMs, seed.DefaultUser.ID,
		); err != nil {
			return false, fmt.Errorf("insert product_availability %s: %w", p.ID, err)
		}
	}

	for _, tb := range seed.Tables {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO tables (id, label, area, rev, updated_at) VALUES (?, ?, ?, 1, ?)`,
			tb.ID, tb.Label, tb.Area, nowMs,
		); err != nil {
			return false, fmt.Errorf("insert table %s: %w", tb.ID, err)
		}
	}

	if _, err := tx.ExecContext(ctx,
		`INSERT INTO devices (id, nama, type, token_hash, receipt_printer_port, paper_width, drawer_enabled, last_seen) VALUES (?, ?, ?, 'm0-seed-device', 9100, 80, 0, ?)`,
		seed.DefaultDevice.ID, seed.DefaultDevice.Nama, seed.DefaultDevice.Type, nowMs,
	); err != nil {
		return false, fmt.Errorf("insert default device: %w", err)
	}

	if _, err := tx.ExecContext(ctx,
		`INSERT INTO business_days (id, date, opened_at, order_seq) VALUES (?, ?, ?, 0)`,
		seed.DefaultBusinessDayID, today, nowMs,
	); err != nil {
		return false, fmt.Errorf("insert default business_day: %w", err)
	}

	if _, err := tx.ExecContext(ctx,
		`INSERT INTO shifts (id, device_id, user_id, opening_cash, opened_at) VALUES (?, ?, ?, ?, ?)`,
		seed.DefaultShift.ID, seed.DefaultDevice.ID, seed.DefaultUser.ID, seed.DefaultShift.OpeningCash, nowMs,
	); err != nil {
		return false, fmt.Errorf("insert default shift: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return false, fmt.Errorf("commit seed tx: %w", err)
	}
	return true, nil
}
