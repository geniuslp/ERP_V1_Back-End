package handlers

import (
	"context"
	"strings"
	"testing"

	"erp-api/internal/models"
)

// Integration test (dev DB via DATABASE_URL / ../../.env, skipped when unreachable) for petty cash เข้าคลัง posting.
// Everything runs inside one transaction that is rolled back, so the dev data is never changed.
func TestPettyCashStockInPosting(t *testing.T) {
	pool := cbTestPool(t)
	ctx := context.Background()

	var userID int64
	var normalProject, linkedProject, matCode string
	var costID int64
	for q, dst := range map[string]any{
		`SELECT id FROM users ORDER BY id LIMIT 1`: &userID,
		`SELECT project_code FROM project WHERE linked_warehouse_code IS NULL AND warehouse_code IS NULL ORDER BY project_code LIMIT 1`: &normalProject,
		`SELECT project_code FROM project WHERE linked_warehouse_code IS NOT NULL ORDER BY project_code LIMIT 1`:                        &linkedProject,
		`SELECT si.mat_code FROM stock_item si JOIN material_code mc ON mc.mat_code = si.mat_code ORDER BY si.id LIMIT 1`:               &matCode,
		`SELECT id FROM cost_subgroup WHERE NOT is_head AND NOT is_major ORDER BY id LIMIT 1`:                                           &costID,
	} {
		if err := pool.QueryRow(ctx, q).Scan(dst); err != nil {
			t.Skipf("fixture missing (%s): %v", q, err)
		}
	}

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)

	newDoc := func(project, orderType string, modes ...string) int64 {
		var id int64
		var ot any
		if orderType != "" {
			ot = orderType
		}
		if err := tx.QueryRow(ctx, `
			INSERT INTO petty_cash_requisition (pc_no, requested_by, created_by, status, project_code, order_type)
			VALUES ('ZZ-PCSTK-' || nextval('stock_txn_seq'), $1, $1, 'APPROVED', $2, $3) RETURNING id`,
			userID, project, ot).Scan(&id); err != nil {
			t.Fatal(err)
		}
		for i, m := range modes {
			if _, err := tx.Exec(ctx, `
				INSERT INTO petty_cash_requisition_line (pc_id, line_no, project_code, mat_code, cost_subgroup_id, qty, unit_price, amount, unit, stock_mode)
				VALUES ($1, $2, $3, $4, $5, 4, 25, 100, 'ชิ้น', $6)`, id, i+1, project, matCode, costID, m); err != nil {
				t.Fatal(err)
			}
		}
		return id
	}

	// ── normal project: STOCK_IN -> receipt pool, ISSUE -> nothing ──
	var poolBefore float64
	_ = tx.QueryRow(ctx, `SELECT COALESCE(SUM(qty_received), 0) FROM ic_project_receipt_pool WHERE project_code=$1 AND mat_code=$2 AND cost_subgroup_id=$3`,
		normalProject, matCode, costID).Scan(&poolBefore)
	doc := newDoc(normalProject, "cost", pcStockModeStockIn, pcStockModeIssue)
	if err := postPCStockIn(ctx, tx, doc, "ZZ", userID); err != nil {
		t.Fatalf("pool posting: %v", err)
	}
	var poolAfter, unitCost float64
	if err := tx.QueryRow(ctx, `SELECT qty_received, last_unit_cost FROM ic_project_receipt_pool WHERE project_code=$1 AND mat_code=$2 AND cost_subgroup_id=$3`,
		normalProject, matCode, costID).Scan(&poolAfter, &unitCost); err != nil {
		t.Fatal(err)
	}
	if poolAfter-poolBefore != 4 || unitCost != 25 {
		t.Errorf("pool: received +%v at %v, want +4 at 25", poolAfter-poolBefore, unitCost)
	}
	var poolTxns int
	_ = tx.QueryRow(ctx, `SELECT COUNT(*) FROM ic_project_receipt_pool_transaction WHERE pc_id=$1 AND ref_type='PETTY_CASH' AND txn_type='RECEIVE'`, doc).Scan(&poolTxns)
	if poolTxns != 1 {
		t.Errorf("pool transactions = %d, want 1 (the ISSUE line must not post)", poolTxns)
	}
	ledger, _, _, _, err := queryProjectCostTransactions(ctx, tx, normalProject, models.IcProjectCostTransactionFilter{RefType: "PETTY_CASH"})
	if err != nil {
		t.Fatalf("ledger: %v", err)
	}
	if len(ledger) == 0 || ledger[0].RefNo == nil || !strings.HasPrefix(*ledger[0].RefNo, "ZZ-PCSTK-") || ledger[0].Qty != 4 {
		t.Errorf("ledger of %s: want a PETTY_CASH row of +4 with the document number, got %+v", normalProject, ledger)
	}

	// ── stock order type: STOCK_IN -> stock_item + stock_transaction ──
	var stockBefore float64
	_ = tx.QueryRow(ctx, `SELECT qty FROM stock_item WHERE mat_code=$1`, matCode).Scan(&stockBefore)
	doc2 := newDoc(normalProject, "stock", pcStockModeStockIn)
	if err := postPCStockIn(ctx, tx, doc2, "ZZ", userID); err != nil {
		t.Fatalf("stock posting: %v", err)
	}
	var stockAfter float64
	_ = tx.QueryRow(ctx, `SELECT qty FROM stock_item WHERE mat_code=$1`, matCode).Scan(&stockAfter)
	if stockAfter-stockBefore != 4 {
		t.Errorf("stock_item qty +%v, want +4", stockAfter-stockBefore)
	}
	var stTxns int
	_ = tx.QueryRow(ctx, `SELECT COUNT(*) FROM stock_transaction WHERE ref_doc_type='PETTY_CASH' AND ref_doc_id=$1 AND txn_type='IN' AND qty=4`, doc2).Scan(&stTxns)
	if stTxns != 1 {
		t.Errorf("stock transactions = %d, want 1", stTxns)
	}

	// ── warehouse-linked project, cost order type -> general stock too ──
	doc3 := newDoc(linkedProject, "cost", pcStockModeStockIn)
	if err := postPCStockIn(ctx, tx, doc3, "ZZ", userID); err != nil {
		t.Fatalf("linked posting: %v", err)
	}
	_ = tx.QueryRow(ctx, `SELECT COUNT(*) FROM stock_transaction WHERE ref_doc_type='PETTY_CASH' AND ref_doc_id=$1`, doc3).Scan(&stTxns)
	if stTxns != 1 {
		t.Errorf("linked project: stock transactions = %d, want 1", stTxns)
	}

	// ── checks ──
	if err := requirePCStockInReady(ctx, tx, "", "", []pcStockInLine{{lineNo: 2, matCode: matCode}}); err == nil || !strings.Contains(err.Error(), "รหัสโครงการ") {
		t.Errorf("no header project: got %v", err)
	}
	if err := requirePCStockInReady(ctx, tx, normalProject, "stock", []pcStockInLine{{lineNo: 1, matCode: "ZZ-NO-SUCH-MAT"}}); err == nil || !strings.Contains(err.Error(), "ยังไม่มีในคลังกลาง") {
		t.Errorf("missing stock_item: got %v", err)
	}
	if err := requirePCStockInReady(ctx, tx, normalProject, "cost", nil); err != nil {
		t.Errorf("no เข้าคลัง lines must pass: %v", err)
	}
}
