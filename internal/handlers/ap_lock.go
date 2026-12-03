package handlers

import (
	"context"
	"errors"
	"log"
	"strconv"
	"strings"

	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5"

	"erp-api/internal/middleware"
)

// ── AP: เอกสารจ่ายครบแล้ว = ล็อก ─────────────────────────────────────────────────────────────────────────────────
//
// Once a PO / petty cash document is paid in full, no bill can be added or changed any more; only a Finance Manager
// (role ROLE_M_FINANCE) may, and must give a reason (kept in ap_override_log). A WO behaves the same, except that a WO
// which holds retention (เงินประกันผลงาน) is NOT closed at 100%: the retention is still owed, so it stays open.
//
// "Paid in full" is the same figure the AP page shows as คงเหลือต้องจ่าย:
//   contract value (PO / PC: total - discount, WO: contract_amount) - retention - (bills paid + payment_log paid) <= 0
// where bills paid = SAVED bills' ADV + PROGRESS - ADV_DEDUCT (petty cash: PROGRESS only).

const financeManagerRole = "ROLE_M_FINANCE"

// apKind normalises the path / log kind to the doc_type stored in payment_log ('PO' | 'WO' | 'PC').
func apKind(kind string) (string, bool) {
	switch strings.ToUpper(strings.TrimSpace(kind)) {
	case "PO":
		return "PO", true
	case "WO":
		return "WO", true
	case "PC":
		return "PC", true
	}
	return "", false
}

// apDocClosed reports whether the document is paid in full (and so locked). A missing document or a zero contract
// value is "not closed".
func apDocClosed(ctx context.Context, q icRowQuerier, docType string, docID int64) (bool, error) {
	var contract float64
	var err error
	switch docType {
	case "WO":
		err = q.QueryRow(ctx, `SELECT COALESCE(contract_amount, 0)::float8 FROM work_order WHERE id = $1`, docID).Scan(&contract)
	case "PO":
		// the value received so far; a PO that is not fully received is never closed (more goods are still to come)
		var receiving *string
		err = q.QueryRow(ctx, `SELECT (`+poPayableValueSQL+`)::float8, `+poReceivingStatusSelect+` FROM purchase_order d WHERE d.id = $1`, docID).Scan(&contract, &receiving)
		if err == nil && (receiving == nil || *receiving != "FULLY_RECEIVED") {
			return false, nil
		}
	case "PC":
		err = q.QueryRow(ctx, `SELECT (COALESCE(total_amount, 0) - COALESCE(discount_amount, 0))::float8 FROM petty_cash_requisition WHERE id = $1`, docID).Scan(&contract)
	default:
		return false, nil
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if contract <= 0 {
		return false, nil
	}

	col := map[string]string{"WO": "wo_id", "PO": "po_id", "PC": "pc_id"}[docType]
	paidExpr := `CASE l.line_code WHEN 'ADV' THEN l.amount WHEN 'PROGRESS' THEN l.amount WHEN 'ADV_DEDUCT' THEN -l.amount ELSE 0 END`
	if docType == "PC" {
		paidExpr = `CASE l.line_code WHEN 'PROGRESS' THEN l.amount ELSE 0 END`
	}
	var billsPaid, retention, logPaid float64
	if err := q.QueryRow(ctx, `
		SELECT COALESCE(SUM(`+paidExpr+`), 0)::float8,
		       COALESCE(SUM(CASE WHEN l.line_code = 'RETENTION' THEN l.amount END), 0)::float8
		FROM wo_contractor_log lg
		JOIN wo_contractor_log_bill b ON b.log_id = lg.id AND b.status = 'SAVED'
		JOIN wo_contractor_log_bill_line l ON l.bill_id = b.id
		WHERE lg.`+col+` = $1`, docID).Scan(&billsPaid, &retention); err != nil {
		return false, err
	}
	if err := q.QueryRow(ctx, `SELECT COALESCE(SUM(amount_paid), 0)::float8 FROM payment_log WHERE doc_type = $1 AND doc_id = $2`,
		docType, docID).Scan(&logPaid); err != nil {
		return false, err
	}

	retention = woRound2(retention)
	if docType == "WO" && retention > 0 {
		return false, nil // retention is still owed
	}
	return woRound2(contract-retention-billsPaid-logPaid) <= 0, nil
}

// isFinanceManager reports whether the user holds ROLE_M_FINANCE.
func isFinanceManager(ctx context.Context, q icRowQuerier, userID int64) (bool, error) {
	var ok bool
	err := q.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM user_roles ur JOIN roles r ON r.id = ur.role_id
		               WHERE ur.user_id = $1 AND r.role_code = $2)`, userID, financeManagerRole).Scan(&ok)
	return ok, err
}

// apLogDoc resolves a contractor log to its document (kind + id).
func apLogDoc(ctx context.Context, q icRowQuerier, logID int64) (string, int64, error) {
	var wo, po, pc *int64
	if err := q.QueryRow(ctx, `SELECT wo_id, po_id, pc_id FROM wo_contractor_log WHERE id = $1`, logID).Scan(&wo, &po, &pc); err != nil {
		return "", 0, err
	}
	switch {
	case po != nil:
		return "PO", *po, nil
	case pc != nil:
		return "PC", *pc, nil
	case wo != nil:
		return "WO", *wo, nil
	}
	return "", 0, pgx.ErrNoRows
}

// requireAPOpen is called before a bill is created / changed. It returns overridden = true when the document is
// closed but a Finance Manager gave a reason (the caller records it via logAPOverride once the save succeeded).
func (h *WOContractorLogHandler) requireAPOpen(c *fiber.Ctx, logID int64, reason string) (docType string, docID int64, overridden bool, err error) {
	ctx := context.Background()
	docType, docID, err = apLogDoc(ctx, h.db, logID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", 0, false, fiber.NewError(fiber.StatusNotFound, "record not found")
	}
	if err != nil {
		return "", 0, false, err
	}
	closed, err := apDocClosed(ctx, h.db, docType, docID)
	if err != nil {
		return "", 0, false, err
	}
	if !closed {
		return docType, docID, false, nil
	}
	claims := middleware.GetClaims(c)
	if claims == nil {
		return "", 0, false, fiber.NewError(fiber.StatusUnauthorized, "unauthorized")
	}
	mgr, err := isFinanceManager(ctx, h.db, claims.UserID)
	if err != nil {
		return "", 0, false, err
	}
	if !mgr {
		return "", 0, false, fiber.NewError(fiber.StatusForbidden, "เอกสารนี้จ่ายครบแล้ว แก้ไขได้เฉพาะ Finance Manager")
	}
	if strings.TrimSpace(reason) == "" {
		return "", 0, false, fiber.NewError(fiber.StatusBadRequest, "เอกสารนี้จ่ายครบแล้ว กรุณาระบุเหตุผลในการแก้ไข")
	}
	return docType, docID, true, nil
}

// logAPOverride records a Finance Manager edit of a closed document (best effort: the edit itself already succeeded).
func (h *WOContractorLogHandler) logAPOverride(userID int64, docType string, docID int64, billID *int64, action, reason string) {
	if _, err := h.db.Exec(context.Background(), `
		INSERT INTO ap_override_log (doc_type, doc_id, bill_id, action, reason, created_by)
		VALUES ($1, $2, $3, $4, $5, $6)`, docType, docID, billID, action, strings.TrimSpace(reason), userID); err != nil {
		log.Printf("ap_override_log insert: %v", err)
	}
}

// GetLock godoc
// @Summary      AP: is the document paid in full (locked)?
// @Description  closed = paid in full (a WO holding retention is never closed); can_override = the caller is a Finance Manager (ROLE_M_FINANCE) and may still edit with a reason.
// @Tags         WOContractorLog
// @Security     BearerAuth
// @Produce      json
// @Param        kind   path  string  true  "po | wo | pc"
// @Param        docId  path  int     true  "document id"
// @Success      200  {object}  fiber.Map
// @Router       /wo-contractor-log/lock/{kind}/{docId} [get]
func (h *WOContractorLogHandler) GetLock(c *fiber.Ctx) error {
	docType, ok := apKind(c.Params("kind"))
	if !ok {
		return fiber.NewError(fiber.StatusBadRequest, "invalid kind")
	}
	docID, err := strconv.ParseInt(c.Params("docId"), 10, 64)
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid docId")
	}
	claims := middleware.GetClaims(c)
	if claims == nil {
		return fiber.NewError(fiber.StatusUnauthorized, "unauthorized")
	}
	ctx := context.Background()
	closed, err := apDocClosed(ctx, h.db, docType, docID)
	if err != nil {
		return err
	}
	mgr, err := isFinanceManager(ctx, h.db, claims.UserID)
	if err != nil {
		return err
	}
	return c.JSON(fiber.Map{"success": true, "data": fiber.Map{"closed": closed, "can_override": mgr}})
}
