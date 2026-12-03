package handlers

import (
	"context"
	"testing"
)

// Integration test (dev DB, skipped when unreachable) for the AP "paid in full = locked" rule. Runs in one rolled-back transaction.
func TestAPDocClosed(t *testing.T) {
	pool := cbTestPool(t)
	ctx := context.Background()

	var userID int64
	if err := pool.QueryRow(ctx, `SELECT id FROM users ORDER BY id LIMIT 1`).Scan(&userID); err != nil {
		t.Skipf("fixture missing: %v", err)
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)

	// petty cash of 100.00, one SAVED PROGRESS bill of 60 then 40
	var pc int64
	if err := tx.QueryRow(ctx, `
		INSERT INTO petty_cash_requisition (pc_no, requested_by, created_by, status, total_amount)
		VALUES ('ZZ-APLOCK-' || nextval('stock_txn_seq'), $1, $1, 'APPROVED', 100) RETURNING id`, userID).Scan(&pc); err != nil {
		t.Fatal(err)
	}
	var logID int64
	if err := tx.QueryRow(ctx, `INSERT INTO wo_contractor_log (pc_id) VALUES ($1) RETURNING id`, pc).Scan(&logID); err != nil {
		t.Fatal(err)
	}
	addBill := func(status, line string, amount float64) {
		var b int64
		if err := tx.QueryRow(ctx, `INSERT INTO wo_contractor_log_bill (log_id, bill_type, status) VALUES ($1, 'PROGRESS', $2) RETURNING id`, logID, status).Scan(&b); err != nil {
			t.Fatal(err)
		}
		if _, err := tx.Exec(ctx, `INSERT INTO wo_contractor_log_bill_line (bill_id, line_code, amount) VALUES ($1, $2, $3)`, b, line, amount); err != nil {
			t.Fatal(err)
		}
	}
	closed := func(kind string, id int64) bool {
		c, err := apDocClosed(ctx, tx, kind, id)
		if err != nil {
			t.Fatal(err)
		}
		return c
	}

	if closed("PC", pc) {
		t.Error("no bill yet: must be open")
	}
	addBill("SAVED", "PROGRESS", 60)
	if closed("PC", pc) {
		t.Error("60 of 100 paid: must be open")
	}
	addBill("DRAFT", "PROGRESS", 40)
	if closed("PC", pc) {
		t.Error("a DRAFT bill must not count as paid")
	}
	addBill("SAVED", "PROGRESS", 40)
	if !closed("PC", pc) {
		t.Error("100 of 100 paid: must be closed")
	}

	// WO of 1000: fully paid with no retention -> closed; the same with retention held -> still open
	var wo int64
	if err := tx.QueryRow(ctx, `
		INSERT INTO work_order (wo_no, employer_name, supplier_name, work_system, contract_amount, created_by) VALUES ('ZZ-APLOCK-' || nextval('stock_txn_seq'), 'x', 'x', ARRAY['MS'], 1000, $1) RETURNING id`, userID).Scan(&wo); err != nil {
		t.Skipf("work_order fixture: %v", err)
	}
	var wlog int64
	if err := tx.QueryRow(ctx, `INSERT INTO wo_contractor_log (wo_id) VALUES ($1) RETURNING id`, wo).Scan(&wlog); err != nil {
		t.Fatal(err)
	}
	var wb int64
	if err := tx.QueryRow(ctx, `INSERT INTO wo_contractor_log_bill (log_id, bill_type, status) VALUES ($1, 'PROGRESS', 'SAVED') RETURNING id`, wlog).Scan(&wb); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO wo_contractor_log_bill_line (bill_id, line_code, amount) VALUES ($1, 'PROGRESS', 1000)`, wb); err != nil {
		t.Fatal(err)
	}
	if !closed("WO", wo) {
		t.Error("WO fully paid, no retention: must be closed")
	}
	if _, err := tx.Exec(ctx, `INSERT INTO wo_contractor_log_bill_line (bill_id, line_code, amount) VALUES ($1, 'RETENTION', 50)`, wb); err != nil {
		t.Fatal(err)
	}
	if closed("WO", wo) {
		t.Error("WO holding retention must stay open")
	}
}
