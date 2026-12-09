package handlers

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"testing"

	"erp-api/internal/auth"
	"erp-api/internal/middleware"
	"erp-api/internal/models"

	"github.com/gofiber/fiber/v2"
	"github.com/valyala/fasthttp"
)

// Integration test (dev DB, skipped when unreachable; one rolled-back transaction): an ISSUE document draws from the
// project's cost-item balance (goods transferred in) first and then the receipt pool, like TRANSFER - it used to take
// from the pool only, so transferred-in goods could never be issued and stayed on the stock page.
func TestIssueDrawsFromCostItemThenPool(t *testing.T) {
	pool := cbTestPool(t)
	ctx := context.Background()

	var project, jobCode, matCode string
	var costSub, userID int64
	if err := pool.QueryRow(ctx, `
		SELECT i.project_code, i.mat_code, i.cost_subgroup_id, COALESCE(p.job_codes[1], 'MS')
		FROM ic_project_cost_item i JOIN project p ON p.project_code = i.project_code
		WHERE i.qty_on_hand > 0 AND NULLIF(p.linked_warehouse_code, '') IS NULL
		ORDER BY i.id LIMIT 1`).Scan(&project, &matCode, &costSub, &jobCode); err != nil {
		t.Skipf("fixture missing: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT id FROM users ORDER BY id LIMIT 1`).Scan(&userID); err != nil {
		t.Skipf("no user: %v", err)
	}

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)

	// Known balances: cost item 5, pool 3 (received 3, issued 0) for this (project, material, cost code).
	if _, err := tx.Exec(ctx, `UPDATE ic_project_cost_item SET qty_on_hand = 5 WHERE project_code=$1 AND mat_code=$2 AND cost_subgroup_id=$3`, project, matCode, costSub); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO ic_project_receipt_pool (project_code, mat_code, cost_subgroup_id, item_name, unit, qty_received, qty_issued, last_unit_cost)
		VALUES ($1, $2, $3, 'x', 'u', 3, 0, 1)
		ON CONFLICT (project_code, mat_code, cost_subgroup_id) DO UPDATE SET qty_received = 3, qty_issued = 0`, project, matCode, costSub); err != nil {
		t.Fatal(err)
	}

	h := NewIcProjectMovementHandler(pool)
	app := fiber.New()
	post := func(qty float64) error {
		var movID int64
		if err := tx.QueryRow(ctx, `
			INSERT INTO ic_project_movement (doc_no, doc_type, project_code, job_code, requested_by, status, created_by)
			VALUES ('ZZ-ISS-' || nextval('stock_txn_seq'), 'ISSUE', $1, $2, $3, 'DRAFT', $3) RETURNING id`, project, jobCode, userID).Scan(&movID); err != nil {
			t.Fatal(err)
		}
		fctx := app.AcquireCtx(&fasthttp.RequestCtx{})
		defer app.ReleaseCtx(fctx)
		fctx.Locals(middleware.ClaimsKey, &auth.Claims{UserID: userID, Username: "t", Roles: []string{"ADMIN"}})
		return h.postMovementTx(fctx, ctx, tx, project, movID, func() ([]models.CreateIcProjectMovementLineRequest, error) {
			return []models.CreateIcProjectMovementLineRequest{{MatCode: matCode, CostSubgroupID: costSub, Qty: qty}}, nil
		})
	}
	balances := func() (item, poolRemaining float64) {
		_ = tx.QueryRow(ctx, `SELECT qty_on_hand FROM ic_project_cost_item WHERE project_code=$1 AND mat_code=$2 AND cost_subgroup_id=$3`, project, matCode, costSub).Scan(&item)
		_ = tx.QueryRow(ctx, `SELECT qty_received - qty_issued FROM ic_project_receipt_pool WHERE project_code=$1 AND mat_code=$2 AND cost_subgroup_id=$3`, project, matCode, costSub).Scan(&poolRemaining)
		return
	}

	// issue 6: 5 from the cost item, 1 from the pool
	if err := post(6); err != nil {
		t.Fatalf("issue 6: %v", err)
	}
	if item, pl := balances(); item != 0 || pl != 2 {
		t.Fatalf("after issuing 6: cost item=%v (want 0), pool remaining=%v (want 2)", item, pl)
	}
	// issue 3 more than the 2 left in total -> rejected, nothing changes
	if err := post(3); err == nil {
		t.Fatal("issuing more than the whole stock must fail")
	}
	// issue the last 2 from the pool
	if err := post(2); err != nil {
		t.Fatalf("issue 2: %v", err)
	}
	if item, pl := balances(); item != 0 || pl != 0 {
		t.Fatalf("after issuing everything: cost item=%v pool=%v (want 0, 0)", item, pl)
	}
}

// The ISSUE material picker must list goods that sit only in the cost item (transferred in, pool empty) -
// before the change it listed the receipt pool only, so such goods were "not found" when issuing.
func TestIssuePickerListsCostItemOnlyStock(t *testing.T) {
	pool := cbTestPool(t)
	ctx := context.Background()

	var project, matCode, jobCode string
	if err := pool.QueryRow(ctx, `
		SELECT i.project_code, i.mat_code, ''
		FROM ic_project_cost_item i JOIN project p ON p.project_code = i.project_code
		WHERE i.qty_on_hand > 0 AND NULLIF(p.linked_warehouse_code, '') IS NULL
		  AND NOT EXISTS (SELECT 1 FROM ic_project_receipt_pool r WHERE r.project_code = i.project_code AND r.mat_code = i.mat_code AND r.cost_subgroup_id = i.cost_subgroup_id AND r.qty_received - r.qty_issued > 0)
		ORDER BY i.id LIMIT 1`).Scan(&project, &matCode, &jobCode); err != nil {
		t.Skipf("fixture missing: %v", err)
	}

	h := NewIcProjectMovementHandler(pool)
	app := fiber.New()
	app.Get("/p/:projectCode", func(c *fiber.Ctx) error { return h.availableMaterials(c, c.Params("projectCode"), "ISSUE") })
	req := httptest.NewRequest("GET", "/p/"+project+"?q="+matCode, nil)
	resp, err := app.Test(req, -1)
	if err != nil {
		t.Fatal(err)
	}
	var body struct {
		Data []struct {
			MatCode   string  `json:"mat_code"`
			QtyOnHand float64 `json:"qty_on_hand"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	for _, r := range body.Data {
		if r.MatCode == matCode && r.QtyOnHand > 0 {
			return
		}
	}
	t.Fatalf("ISSUE picker of %s does not list %s although the cost item holds it: %+v", project, matCode, body.Data)
}
