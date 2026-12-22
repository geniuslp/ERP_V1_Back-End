package handlers

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5"
)

// ── ใบเบิกเงินสดย่อย: ตัดเบิก / เข้าคลัง ──────────────────────────────────────────────────────────────────────────
//
// Every line is either ตัดเบิก (ISSUE: the cost goes to the project budget, nothing else) or เข้าคลัง (STOCK_IN: the
// cost still goes to the budget, and when the document is APPROVED the item is received into stock). The budget side
// is unchanged for both (po_cost_budget_* reads every APPROVED line). Where a STOCK_IN line goes follows the IC PO
// receive rule, keyed on the document header's project (tab "รายละเอียดเอกสาร"):
//   - header order_type 'stock', or a warehouse-linked project (project.linked_warehouse_code) -> general stock:
//     stock_item.qty += qty and a stock_transaction 'IN' row (ref_doc_type 'PETTY_CASH', ref_doc_id = document id);
//   - any other project -> the project's receipt pool (ic_project_receipt_pool, per material + cost code) and an
//     ic_project_receipt_pool_transaction 'RECEIVE' row (ref_type 'PETTY_CASH', pc_id / pc_line_id).
// The quantity is the line qty, the unit cost the line amount (before VAT) / qty.

const pcStockRefType = "PETTY_CASH"

// pcStockInLine is a เข้าคลัง line as the checks / posting need it. lineNo is the number shown to the user.
type pcStockInLine struct {
	lineID         int64
	lineNo         int
	matCode        string
	costSubgroupID *int64
	qty, amount    float64
}

// pcStockInToGeneralStock reports whether the document's เข้าคลัง lines go to the general stock (true) or to the
// project's receipt pool (false). projectCode must exist.
func pcStockInToGeneralStock(ctx context.Context, q icRowQuerier, projectCode, orderType string) (bool, error) {
	if orderType == "stock" {
		return true, nil
	}
	wh, err := linkedWarehouseCode(ctx, q, projectCode)
	if err != nil {
		return false, err
	}
	return wh != "", nil
}

// requirePCStockInReady is the submit / approve check for the เข้าคลัง lines: the header must name a project, and a
// line going to the general stock needs its material's stock_item row (the receipt pool row is created on demand; the
// cost code every line needs to go to approval is already enforced by requireSubmittable). No เข้าคลัง line = no check.
func requirePCStockInReady(ctx context.Context, q icRowQuerier, projectCode, orderType string, lines []pcStockInLine) error {
	if len(lines) == 0 {
		return nil
	}
	if strings.TrimSpace(projectCode) == "" {
		return fiber.NewError(fiber.StatusBadRequest, fmt.Sprintf(
			"รายการที่ %d เลือกเข้าคลัง กรุณาระบุรหัสโครงการในแท็บรายละเอียดเอกสาร", lines[0].lineNo))
	}
	toStock, err := pcStockInToGeneralStock(ctx, q, projectCode, orderType)
	if errors.Is(err, pgx.ErrNoRows) {
		return fiber.NewError(fiber.StatusBadRequest, "ไม่พบโครงการที่ระบุในแท็บรายละเอียดเอกสาร")
	}
	if err != nil {
		return err
	}
	for _, l := range lines {
		if l.matCode == "" {
			return fiber.NewError(fiber.StatusBadRequest, fmt.Sprintf("รายการที่ %d เลือกเข้าคลัง ต้องระบุรหัสวัสดุ (MatCode)", l.lineNo))
		}
		if !toStock {
			continue
		}
		var ok bool
		if err := q.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM stock_item WHERE mat_code = $1)`, l.matCode).Scan(&ok); err != nil {
			return err
		}
		if !ok {
			return fiber.NewError(fiber.StatusBadRequest, fmt.Sprintf(
				"รายการที่ %d: รหัสวัสดุ %s ยังไม่มีในคลังกลาง จึงเลือกเข้าคลังไม่ได้", l.lineNo, l.matCode))
		}
	}
	return nil
}

// queryRower is satisfied by both the pool and a transaction (Query + QueryRow).
type queryRower interface {
	pgQuerier
	icRowQuerier
}

// loadPCStockInLines reads the header project / order type and the เข้าคลัง lines of a stored document.
func loadPCStockInLines(ctx context.Context, q queryRower, pcID int64) (projectCode, orderType string, lines []pcStockInLine, err error) {
	var proj, ot *string
	if err = q.QueryRow(ctx, `SELECT project_code, order_type FROM petty_cash_requisition WHERE id = $1`, pcID).Scan(&proj, &ot); err != nil {
		return
	}
	if proj != nil {
		projectCode = strings.TrimSpace(*proj)
	}
	if ot != nil {
		orderType = strings.TrimSpace(*ot)
	}
	rows, err := q.Query(ctx, `
		SELECT id, line_no, COALESCE(mat_code, ''), cost_subgroup_id, qty, COALESCE(amount, qty * unit_price)
		FROM petty_cash_requisition_line
		WHERE pc_id = $1 AND stock_mode = 'STOCK_IN'
		ORDER BY line_no, id`, pcID)
	if err != nil {
		return
	}
	defer rows.Close()
	for rows.Next() {
		var l pcStockInLine
		if err = rows.Scan(&l.lineID, &l.lineNo, &l.matCode, &l.costSubgroupID, &l.qty, &l.amount); err != nil {
			return
		}
		lines = append(lines, l)
	}
	err = rows.Err()
	return
}

// postPCStockIn receives every เข้าคลัง line of the document into stock. Call inside the approval transaction, after
// the document became APPROVED (each document is approved once, so it posts once). pcNo goes into the remarks.
func postPCStockIn(ctx context.Context, tx pgx.Tx, pcID int64, pcNo string, userID int64) error {
	projectCode, orderType, lines, err := loadPCStockInLines(ctx, tx, pcID)
	if err != nil {
		return err
	}
	if err := requirePCStockInReady(ctx, tx, projectCode, orderType, lines); err != nil {
		return err
	}
	if len(lines) == 0 {
		return nil
	}
	toStock, err := pcStockInToGeneralStock(ctx, tx, projectCode, orderType)
	if err != nil {
		return err
	}
	for _, l := range lines {
		qty := l.qty
		if qty <= 0 {
			qty = 1
		}
		unitCost := l.amount / qty
		remark := fmt.Sprintf("เบิกเงินสดย่อย %s รายการที่ %d", pcNo, l.lineNo)
		if toStock {
			if err := pcReceiveToGeneralStock(ctx, tx, pcID, projectCode, l, qty, unitCost, remark, userID); err != nil {
				return err
			}
			continue
		}
		if l.costSubgroupID == nil || *l.costSubgroupID <= 0 {
			return fiber.NewError(fiber.StatusBadRequest, fmt.Sprintf("รายการที่ %d ยังไม่ได้ระบุรหัสต้นทุน จึงเข้าคลังโครงการไม่ได้", l.lineNo))
		}
		poolID, err := icEnsureReceiptPool(ctx, tx, projectCode, l.matCode, *l.costSubgroupID)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			UPDATE ic_project_receipt_pool
			SET qty_received = qty_received + $1, last_unit_cost = $2, updated_at = NOW() WHERE id = $3`,
			qty, unitCost, poolID,
		); err != nil {
			return fmt.Errorf("line %d: failed to update ic_project_receipt_pool: %w", l.lineNo, err)
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO ic_project_receipt_pool_transaction (receipt_pool_id, txn_type, qty, ref_type, pc_id, pc_line_id, created_by)
			VALUES ($1, 'RECEIVE', $2, $3, $4, $5, $6)`,
			poolID, qty, pcStockRefType, pcID, l.lineID, userID,
		); err != nil {
			return fmt.Errorf("line %d: failed to insert ic_project_receipt_pool_transaction: %w", l.lineNo, err)
		}
	}
	return nil
}

// pcReceiveToGeneralStock is icReceiveToStock for a petty cash line: stock_item.qty += qty (unit_cost = this line's) and
// a stock_transaction 'IN' row pointing at the document. Like the PO receive, the line's cost code goes onto the
// material master when the master has none (an existing master code is never replaced).
func pcReceiveToGeneralStock(ctx context.Context, tx pgx.Tx, pcID int64, projectCode string, l pcStockInLine, qty, unitCost float64, remark string, userID int64) error {
	var itemID int64
	var location *string
	var qtyBefore float64
	whCode, err := projectStockWarehouse(ctx, tx, projectCode)
	if err != nil {
		return err
	}
	itemID, _, err = findOrCreateStockItemAtWarehouse(ctx, tx, l.matCode, whCode, userID)
	if err == nil {
		err = tx.QueryRow(ctx, `SELECT location_code, qty FROM stock_item WHERE id = $1 FOR UPDATE`, itemID).Scan(&location, &qtyBefore)
	}
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return fiber.NewError(fiber.StatusBadRequest, fmt.Sprintf(
				"รายการที่ %d: รหัสวัสดุ %s ยังไม่มีในคลังกลาง จึงเข้าคลังไม่ได้", l.lineNo, l.matCode))
		}
		return err
	}
	if l.costSubgroupID != nil && *l.costSubgroupID > 0 {
		if _, err := tx.Exec(ctx, `UPDATE material_code SET cost_subgroup_id = $1 WHERE mat_code = $2 AND cost_subgroup_id IS NULL`,
			*l.costSubgroupID, l.matCode); err != nil {
			return fmt.Errorf("mat_code %s: failed to set cost_subgroup_id: %w", l.matCode, err)
		}
	}
	qtyAfter := qtyBefore + qty
	if _, err := tx.Exec(ctx, `UPDATE stock_item SET qty = $1, unit_cost = $2, updated_at = NOW() WHERE id = $3`,
		qtyAfter, unitCost, itemID); err != nil {
		return fmt.Errorf("mat_code %s: failed to update stock_item qty: %w", l.matCode, err)
	}
	txnNo, err := generateTxnNo(ctx, tx)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO stock_transaction (txn_no, txn_type, item_id, qty, qty_before, qty_after, ref_doc_type, ref_doc_id, to_location, remarks, txn_date, created_by)
		VALUES ($1, 'IN', $2, $3, $4, $5, $6, $7, $8, $9, CURRENT_DATE, $10)`,
		txnNo, itemID, qty, qtyBefore, qtyAfter, pcStockRefType, pcID, location, remark, userID,
	); err != nil {
		return fmt.Errorf("mat_code %s: failed to insert stock_transaction: %w", l.matCode, err)
	}
	return nil
}

// reversePCStockIn takes back what approving the document put into stock (see postPCStockIn). General stock: an
// ADJUST_MINUS per item for the net quantity still counted against this document. Project receipt pool: qty_received
// goes down and the document's RECEIVE rows are removed (they point at lines an edit replaces). 409 when the goods
// are no longer there.
func reversePCStockIn(ctx context.Context, tx pgx.Tx, pcID int64, pcNo string, userID int64) error {
	used := fiber.NewError(fiber.StatusConflict, "ของที่รับเข้าคลังจากเอกสารนี้ถูกเบิกใช้ไปแล้ว จึงแก้ไขไม่ได้")
	type move struct {
		id  int64
		qty float64
	}
	load := func(sql string, args ...any) ([]move, error) {
		rows, err := tx.Query(ctx, sql, args...)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		out := []move{}
		for rows.Next() {
			var m move
			if err := rows.Scan(&m.id, &m.qty); err != nil {
				return nil, err
			}
			out = append(out, m)
		}
		return out, rows.Err()
	}

	items, err := load(`
		SELECT item_id, SUM(qty)::float8 FROM stock_transaction
		WHERE ref_doc_type = $1 AND ref_doc_id = $2 AND txn_type = 'IN' AND reversed_at IS NULL
		GROUP BY item_id ORDER BY item_id`, pcStockRefType, pcID)
	if err != nil {
		return err
	}
	for _, m := range items {
		if m.qty <= 0 {
			continue
		}
		var before float64
		if err := tx.QueryRow(ctx, `SELECT qty::float8 FROM stock_item WHERE id = $1 FOR UPDATE`, m.id).Scan(&before); err != nil {
			return err
		}
		if before < m.qty-0.000001 {
			return used
		}
		if _, err := tx.Exec(ctx, `UPDATE stock_item SET qty = qty - $1, updated_at = NOW() WHERE id = $2`, m.qty, m.id); err != nil {
			return err
		}
		txnNo, err := generateTxnNo(ctx, tx)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO stock_transaction (txn_no, txn_type, item_id, qty, qty_before, qty_after, ref_doc_type, ref_doc_id, remarks, txn_date, created_by)
			VALUES ($1, 'ADJUST_MINUS', $2, $3, $4, $5, $6, $7, $8, CURRENT_DATE, $9)`,
			txnNo, m.id, m.qty, before, before-m.qty, pcStockRefType, pcID, "ยกเลิกรับเข้า เปิดแก้ไขใบเงินสดย่อย "+pcNo, userID,
		); err != nil {
			return err
		}
	}

	if _, err := tx.Exec(ctx, `
		UPDATE stock_transaction SET reversed_at = NOW()
		WHERE ref_doc_type = $1 AND ref_doc_id = $2 AND txn_type = 'IN' AND reversed_at IS NULL`, pcStockRefType, pcID); err != nil {
		return err
	}

	pools, err := load(`
		SELECT receipt_pool_id, SUM(qty)::float8 FROM ic_project_receipt_pool_transaction
		WHERE pc_id = $1 AND txn_type = 'RECEIVE' GROUP BY receipt_pool_id ORDER BY receipt_pool_id`, pcID)
	if err != nil {
		return err
	}
	for _, m := range pools {
		tag, err := tx.Exec(ctx, `
			UPDATE ic_project_receipt_pool SET qty_received = qty_received - $1, updated_at = NOW()
			WHERE id = $2 AND qty_received - qty_issued >= $1`, m.qty, m.id)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return used
		}
	}
	_, err = tx.Exec(ctx, `DELETE FROM ic_project_receipt_pool_transaction WHERE pc_id = $1 AND txn_type = 'RECEIVE'`, pcID)
	return err
}
