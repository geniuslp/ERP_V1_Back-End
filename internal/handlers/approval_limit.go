package handlers

import (
	"context"
	"log"
	"strconv"

	"erp-api/internal/middleware"

	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5"
)

// Approval limits per user (approval_limit, migrations 104 and 106) for PO, petty cash and WO. The amount compared is
// before VAT and before withholding tax (WO: the contract value). No row or 0 = the user cannot approve; max_amount NULL = unlimited. A limit never grants
// approval by itself: the user must also be an approver in the Approval Matrix (see eligibleApproverCond).

type limitQuerier interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}

var approvalLimitTables = map[string]string{"PO": "purchase_order", "PETTY_CASH": "petty_cash_requisition", "WO": "work_order"}

// approvalLimitAmountSQL is the amount of a document (alias d) that is compared with the limit.
func approvalLimitAmountSQL(docType string) string {
	if docType == "WO" {
		return "COALESCE(d.contract_amount,0)"
	}
	return "COALESCE(d.net_amount,0) - COALESCE(d.vat_amount,0) + COALESCE(d.wht_amount,0)"
}

const msgOverApprovalLimit = "ยอดเอกสาร (ก่อน VAT) เกินวงเงินอนุมัติของผู้อนุมัติ กรุณาเลือกผู้อนุมัติท่านอื่น"

// withinLimitSQL: may user userParam approve amountParam of docParam? Always true for doc types without limits.
func withinLimitSQL(userParam, docParam, amountParam string) string {
	return `(` + docParam + ` NOT IN ('PO','PETTY_CASH','WO') OR EXISTS (SELECT 1 FROM approval_limit al
		WHERE al.user_id = ` + userParam + ` AND al.doc_type = ` + docParam + `
		  AND (al.max_amount IS NULL OR (al.max_amount > 0 AND ` + amountParam + ` <= al.max_amount))))`
}

// documentWithinLimit checks the saved document (call it inside the saving transaction) against the approver's limit.
// Other doc types, and a missing approver or document, pass: those are checked elsewhere.
func documentWithinLimit(ctx context.Context, q limitQuerier, docType string, docID int64, approverID *int64) (bool, error) {
	table, ok := approvalLimitTables[docType]
	if !ok || approverID == nil {
		return true, nil
	}
	var within bool
	err := q.QueryRow(ctx, `SELECT `+withinLimitSQL("$1::bigint", "$2::varchar", approvalLimitAmountSQL(docType))+`
		FROM `+table+` d WHERE d.id = $3`,
		*approverID, docType, docID).Scan(&within)
	if err == pgx.ErrNoRows {
		return true, nil
	}
	return within, err
}

// requireWithinLimit is documentWithinLimit as a request error.
func requireWithinLimit(ctx context.Context, q limitQuerier, docType string, docID int64, approverID *int64) error {
	within, err := documentWithinLimit(ctx, q, docType, docID, approverID)
	if err != nil {
		log.Printf("approval limit %s id=%d: %v", docType, docID, err)
		return fiber.NewError(fiber.StatusInternalServerError, "ไม่สามารถตรวจสอบวงเงินอนุมัติได้ กรุณาลองใหม่อีกครั้ง")
	}
	if !within {
		return fiber.NewError(fiber.StatusBadRequest, msgOverApprovalLimit)
	}
	return nil
}

// approverPickAmount reads the optional amount of GET /master/eligible-approvers.
func approverPickAmount(c *fiber.Ctx) float64 {
	amount, _ := strconv.ParseFloat(c.Query("amount"), 64)
	return amount
}

// requirePendingWithinLimit goes right before a save commits: a document that is (still) waiting for approval must be
// within its approver's limit. Drafts and decided documents pass. docType must be a key of approvalLimitTables.
func requirePendingWithinLimit(ctx context.Context, q limitQuerier, docType string, docID int64) error {
	var approver *int64
	var status string
	err := q.QueryRow(ctx, `SELECT approver_id, status FROM `+approvalLimitTables[docType]+` WHERE id = $1`, docID).Scan(&approver, &status)
	if err != nil {
		log.Printf("approval limit %s id=%d: %v", docType, docID, err)
		return fiber.NewError(fiber.StatusInternalServerError, "ไม่สามารถตรวจสอบวงเงินอนุมัติได้ กรุณาลองใหม่อีกครั้ง")
	}
	if status != "PENDING_APPROVAL" && status != "PENDING_REAPPROVAL" {
		return nil
	}
	return requireWithinLimit(ctx, q, docType, docID, approver)
}

type userApprovalLimit struct {
	DocType   string   `json:"doc_type"`
	MaxAmount *float64 `json:"max_amount"` // null = unlimited
}

// GetApprovalLimits godoc
// @Summary      Approval limits of a user
// @Description  One row per doc type (PO, PETTY_CASH, WO) that has been set. A missing doc type means 0; max_amount null means unlimited.
// @Tags         Users
// @Security     BearerAuth
// @Produce      json
// @Param        id  path  int  true  "User ID"
// @Success      200  {object}  fiber.Map
// @Router       /users/{id}/approval-limits [get]
func (h *UsersHandler) GetApprovalLimits(c *fiber.Ctx) error {
	id, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid id")
	}
	fail := func(err error) error {
		log.Printf("approval limit list user=%d: %v", id, err)
		return fiber.NewError(fiber.StatusInternalServerError, "ไม่สามารถโหลดวงเงินอนุมัติได้ กรุณาลองใหม่อีกครั้ง")
	}
	rows, err := h.db.Query(context.Background(),
		`SELECT doc_type, max_amount::float8 FROM approval_limit WHERE user_id = $1 ORDER BY doc_type`, id)
	if err != nil {
		return fail(err)
	}
	items, err := pgx.CollectRows(rows, pgx.RowToStructByPos[userApprovalLimit])
	if err != nil {
		return fail(err)
	}
	if items == nil {
		items = []userApprovalLimit{}
	}
	return c.JSON(fiber.Map{"success": true, "data": items})
}

// UpdateApprovalLimits godoc
// @Summary      Set the approval limits of a user
// @Description  Upserts the sent doc types (PO, PETTY_CASH, WO); max_amount 0 = cannot approve, null = unlimited.
// @Tags         Users
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Param        id  path  int  true  "User ID"
// @Success      200  {object}  fiber.Map
// @Failure      400  {object}  fiber.Map
// @Router       /users/{id}/approval-limits [put]
func (h *UsersHandler) UpdateApprovalLimits(c *fiber.Ctx) error {
	id, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid id")
	}
	var req struct {
		Limits []userApprovalLimit `json:"limits"`
	}
	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid request body")
	}
	for _, l := range req.Limits {
		if _, ok := approvalLimitTables[l.DocType]; !ok || (l.MaxAmount != nil && *l.MaxAmount < 0) {
			return fiber.NewError(fiber.StatusBadRequest, "ข้อมูลวงเงินอนุมัติไม่ถูกต้อง")
		}
	}

	ctx := context.Background()
	fail := func(err error) error {
		log.Printf("approval limit save user=%d: %v", id, err)
		return fiber.NewError(fiber.StatusInternalServerError, "บันทึกวงเงินอนุมัติไม่สำเร็จ กรุณาลองใหม่อีกครั้ง")
	}
	tx, err := h.db.Begin(ctx)
	if err != nil {
		return fail(err)
	}
	defer tx.Rollback(ctx)

	for _, l := range req.Limits {
		if _, err := tx.Exec(ctx, `
			INSERT INTO approval_limit (user_id, doc_type, max_amount, created_by)
			VALUES ($1, $2, $3, $4)
			ON CONFLICT (user_id, doc_type) DO UPDATE SET max_amount = EXCLUDED.max_amount, created_by = EXCLUDED.created_by`,
			id, l.DocType, l.MaxAmount, middleware.GetClaims(c).UserID); err != nil {
			return fail(err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return fail(err)
	}
	return c.JSON(fiber.Map{"success": true, "message": "approval limits updated"})
}
