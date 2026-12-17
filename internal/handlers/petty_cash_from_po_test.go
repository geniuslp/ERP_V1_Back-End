package handlers

import (
	"context"
	"encoding/json"
	"io"
	"net/http/httptest"
	"testing"

	"erp-api/internal/models"

	"github.com/gofiber/fiber/v2"
)

// Integration test (dev database, ZZ- rows removed afterwards): a petty cash line ticked from_po leaves the project
// cost, and the save path keeps the tick.
func TestPettyCashFromPO(t *testing.T) {
	pool := cbTestPool(t)
	ctx := context.Background()
	cbTestCleanup(pool)
	t.Cleanup(func() { cbTestCleanup(pool) })

	one := func(sql string, args ...any) (id int64) {
		t.Helper()
		if err := pool.QueryRow(ctx, sql, args...).Scan(&id); err != nil {
			t.Fatalf("setup: %v\n%s", err, sql)
		}
		return id
	}
	one(`INSERT INTO project (project_code, project_name) VALUES ('ZZ-PL', 'ZZ from po') RETURNING id`)
	pc := one(`INSERT INTO petty_cash_requisition (pc_no, pc_date, requested_by, created_by, status, doc_type)
		VALUES ('ZZ-PC-L', CURRENT_DATE, 1, 1, 'APPROVED', 'PETTY_CASH') RETURNING id`)
	line := func(no int, amount float64, fromPO bool) {
		one(`INSERT INTO petty_cash_requisition_line
			(pc_id, line_no, project_code, description, qty, unit_price, amount, line_discount, line_vat, line_net, from_po)
			VALUES ($1, $2, 'ZZ-PL', 'ZZ line', 1, $3::numeric, $3::numeric, 0, 0, $3::numeric, $4) RETURNING id`,
			pc, no, amount, fromPO)
	}
	line(1, 400, true)
	line(2, 300, false)

	app := fiber.New()
	app.Get("/po/:projectCode/cost-budget-detail", NewPOHandler(pool).CostBudgetDetail)
	resp, err := app.Test(httptest.NewRequest("GET", "/po/ZZ-PL/cost-budget-detail", nil), -1)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	var out struct {
		Data struct {
			Totals struct {
				PC float64 `json:"pc_cost"`
			} `json:"totals"`
		} `json:"data"`
	}
	if err := json.Unmarshal(b, &out); err != nil || resp.StatusCode != 200 || !near(out.Data.Totals.PC, 300) {
		t.Fatalf("pc_cost = %v, want 300 (%d %s)", out.Data.Totals.PC, resp.StatusCode, b)
	}

	// The save path keeps the tick (rolled back, nothing stays).
	lines, _, err := NewPettyCashHandler(pool).resolveLines(ctx, &models.CreatePettyCashRequest{Lines: []models.CreatePettyCashLineItem{
		{ProjectCode: "ZZ-PL", Description: "ZZ", Unit: "x", Qty: 1, UnitPrice: 5, FromPO: true}}})
	if err != nil {
		t.Fatal(err)
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `DELETE FROM petty_cash_requisition_line WHERE pc_id = $1`, pc); err != nil {
		t.Fatal(err)
	}
	if err := insertPCLines(ctx, tx, pc, lines); err != nil {
		t.Fatal(err)
	}
	var saved bool
	if err := tx.QueryRow(ctx, `SELECT from_po FROM petty_cash_requisition_line WHERE pc_id = $1`, pc).Scan(&saved); err != nil || !saved {
		t.Fatalf("saved from_po = %v, %v", saved, err)
	}
}
