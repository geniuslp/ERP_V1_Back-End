package handlers

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
)

// Central stock has one stock_item row per (mat_code, warehouse_code) (migration 099). These helpers decide which
// warehouse a document works with, so goods go into / come out of the warehouse they belong to.

// defaultStockWarehouse is used by documents that have no warehouse of their own (customer projects, no project).
const defaultStockWarehouse = "FAC-S"

// projectStockWarehouseSQL: the warehouse of a project aliased `alias` (NULL-safe).
func projectStockWarehouseSQL(alias string) string {
	return `COALESCE(NULLIF(` + alias + `.linked_warehouse_code, ''), NULLIF(` + alias + `.warehouse_code, ''), '` + defaultStockWarehouse + `')`
}

// poStockWarehouseSQL is the warehouse of the PO whose id is `poID`: the PO's own warehouse, else its project's.
func poStockWarehouseSQL(poID string) string {
	return `(SELECT COALESCE(NULLIF(wpo.warehouse_code, ''), ` + projectStockWarehouseSQL("wp") + `)
	           FROM purchase_order wpo LEFT JOIN project wp ON wp.project_code = wpo.project_code WHERE wpo.id = ` + poID + `)`
}

func poStockWarehouse(ctx context.Context, q icRowQuerier, poID int64) (string, error) {
	var wh string
	err := q.QueryRow(ctx, `SELECT `+poStockWarehouseSQL("$1::bigint"), poID).Scan(&wh)
	return wh, err
}

func projectStockWarehouse(ctx context.Context, q icRowQuerier, projectCode string) (string, error) {
	wh := defaultStockWarehouse
	if projectCode == "" {
		return wh, nil
	}
	err := q.QueryRow(ctx, `SELECT `+projectStockWarehouseSQL("p")+` FROM project p WHERE p.project_code = $1`, projectCode).Scan(&wh)
	if errors.Is(err, pgx.ErrNoRows) {
		return defaultStockWarehouse, nil
	}
	return wh, err
}
