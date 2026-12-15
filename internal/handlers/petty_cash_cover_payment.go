package handlers

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"time"

	"erp-api/internal/middleware"

	"github.com/gofiber/fiber/v2"
)

// Paying a petty cash cover page (ใบปะหน้า) as ONE payment (migration 113): one petty_cash_cover_payment row (one amount,
// date, payer) plus one payment_log row per document, each pointing back through payment_log.cover_payment_id. All the
// documents of the cover are paid in the same transaction: either every unpaid document gets its payment or none does.

type payCoverRequest struct {
	PaidDate *string `json:"paid_date"`
	PaidBy   int64   `json:"paid_by"`
	Remark   *string `json:"remark"`
	// ApVoucherNo is required: a cover is not paid without its AP voucher number.
	ApVoucherNo string `json:"ap_voucher_no"`
}

// PayCover godoc
// @Summary      Pay every unpaid document of a petty cash cover page in one payment
// @Description  Pays each document's full remaining amount (same figure as GET /finance/payments/PC/{id} remaining_to_pay) in one transaction, grouped under one cover payment.
// @Tags         Finance
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Param        id    path  int              true  "cover id"
// @Param        body  body  payCoverRequest  true  "paid_date (optional), paid_by, ap_voucher_no (required), remark"
// @Success      201  {object}  fiber.Map
// @Failure      400  {object}  fiber.Map
// @Router       /finance/pc-covers/{id}/pay [post]
func (h *PettyCashHandler) PayCover(c *fiber.Ctx) error {
	coverID, err := c.ParamsInt("id")
	if err != nil || coverID <= 0 {
		return fiber.NewError(fiber.StatusBadRequest, "รหัสใบปะหน้าไม่ถูกต้อง")
	}
	var req payCoverRequest
	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "ข้อมูลที่ส่งมาไม่ถูกต้อง")
	}
	if req.PaidBy == 0 {
		return fiber.NewError(fiber.StatusBadRequest, "กรุณาระบุผู้จ่ายเงิน")
	}
	voucher := strings.TrimSpace(req.ApVoucherNo)
	if voucher == "" {
		return fiber.NewError(fiber.StatusBadRequest, "กรุณาระบุ Voucher Number ก่อนจ่ายเงิน")
	}
	if len([]rune(voucher)) > 100 {
		return fiber.NewError(fiber.StatusBadRequest, "Voucher Number ยาวเกิน 100 ตัวอักษร")
	}
	paidDate := bangkokNow().Format("2006-01-02")
	if req.PaidDate != nil && *req.PaidDate != "" {
		if _, err := time.Parse("2006-01-02", *req.PaidDate); err != nil {
			return fiber.NewError(fiber.StatusBadRequest, "รูปแบบวันที่จ่ายไม่ถูกต้อง")
		}
		paidDate = *req.PaidDate
	}

	ctx := context.Background()
	claims := middleware.GetClaims(c)
	const failMsg = "ไม่สามารถบันทึกการจ่ายเงินได้ กรุณาลองใหม่อีกครั้ง"

	tx, err := h.db.Begin(ctx)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, failMsg)
	}
	defer tx.Rollback(ctx)

	// Serialize payments of the same cover.
	var exists bool
	if err := tx.QueryRow(ctx, `SELECT TRUE FROM petty_cash_cover WHERE id = $1 FOR UPDATE`, coverID).Scan(&exists); err != nil {
		return fiber.NewError(fiber.StatusNotFound, "ไม่พบใบปะหน้า")
	}

	// Same remaining as GET /finance/payments/PC/{id} (payable value - retention - paid - saved AP bills).
	billsPaidSQL, retentionSQL := payableBillsSQL("PC")
	rows, err := tx.Query(ctx, fmt.Sprintf(`
		SELECT d.id, d.pc_no, d.status, COALESCE(d.net_amount, 0)::float8,
		       (COALESCE(d.total_amount, 0) - COALESCE(d.discount_amount, 0))::float8,
		       COALESCE((SELECT SUM(pl.amount_paid) FROM payment_log pl WHERE pl.doc_type = 'PC' AND pl.doc_id = d.id), 0)::float8,
		       %s, %s
		FROM petty_cash_cover_doc cd
		JOIN petty_cash_requisition d ON d.id = cd.pc_id
		WHERE cd.cover_id = $1
		ORDER BY d.pc_no
		FOR UPDATE OF d`, billsPaidSQL, retentionSQL), coverID)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, failMsg)
	}
	type payItem struct {
		id     int64
		pcNo   string
		amount float64
	}
	var items []payItem
	for rows.Next() {
		var id int64
		var pcNo, status string
		var netAmount, payable, paid, bills, retention float64
		if err := rows.Scan(&id, &pcNo, &status, &netAmount, &payable, &paid, &bills, &retention); err != nil {
			rows.Close()
			return fiber.NewError(fiber.StatusInternalServerError, failMsg)
		}
		if status != "APPROVED" {
			rows.Close()
			return fiber.NewError(fiber.StatusBadRequest, fmt.Sprintf("%s ยังไม่ได้รับการอนุมัติ ไม่สามารถบันทึกการจ่ายเงินได้", pcNo))
		}
		remaining := math.Max(payable-retention-paid-bills, 0)
		satang := int64(math.Round(remaining * 100))
		if satang <= 0 {
			continue // already paid in full
		}
		// Same guard as POST /finance/payments: never more than net_amount - already logged.
		if satang > int64(math.Round(netAmount*100))-int64(math.Round(paid*100)) {
			rows.Close()
			return fiber.NewError(fiber.StatusBadRequest, fmt.Sprintf("%s ยอดจ่ายเกินยอดคงเหลือ กรุณาโหลดข้อมูลใหม่", pcNo))
		}
		items = append(items, payItem{id: id, pcNo: pcNo, amount: float64(satang) / 100})
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, failMsg)
	}
	if len(items) == 0 {
		return fiber.NewError(fiber.StatusBadRequest, "ใบปะหน้านี้จ่ายเงินครบแล้ว")
	}

	var totalSatang int64
	for _, it := range items {
		totalSatang += int64(math.Round(it.amount * 100))
	}
	total := float64(totalSatang) / 100

	var cpID int64
	if err := tx.QueryRow(ctx, `
		INSERT INTO petty_cash_cover_payment (cover_id, paid_date, paid_by, amount, remark, ap_voucher_no, created_by)
		VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING id`,
		coverID, paidDate, req.PaidBy, total, req.Remark, voucher, claims.UserID,
	).Scan(&cpID); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, failMsg)
	}
	for _, it := range items {
		if _, err := tx.Exec(ctx, `
			INSERT INTO payment_log (doc_type, doc_id, doc_no, amount_paid, paid_date, paid_by, remark, created_by, cover_payment_id)
			VALUES ('PC', $1, $2, $3, $4, $5, $6, $7, $8)`,
			it.id, it.pcNo, it.amount, paidDate, req.PaidBy, req.Remark, claims.UserID, cpID,
		); err != nil {
			return fiber.NewError(fiber.StatusInternalServerError, failMsg)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, failMsg)
	}
	return c.Status(fiber.StatusCreated).JSON(fiber.Map{
		"success": true,
		"data":    fiber.Map{"id": cpID, "amount": total, "doc_count": len(items)},
	})
}

type coverPaymentRow struct {
	ID          int64           `json:"id"`
	PaidDate    time.Time       `json:"paid_date"`
	PaidByName  *string         `json:"paid_by_name"`
	Amount      float64         `json:"amount"`
	Remark      *string         `json:"remark"`
	ApVoucherNo *string         `json:"ap_voucher_no"`
	CreatedAt   time.Time       `json:"created_at"`
	Items       json.RawMessage `json:"items"` // [{pc_no, amount, cancelled}]
}

// ListCoverPayments godoc
// @Summary      Payments made on a petty cash cover page (newest first)
// @Description  Each row is one payment of the whole cover, with the documents it paid. cancelled = that document's part was cancelled afterwards on its own payment page.
// @Tags         Finance
// @Security     BearerAuth
// @Param        id  path  int  true  "cover id"
// @Success      200  {object}  fiber.Map
// @Router       /finance/pc-covers/{id}/payments [get]
func (h *PettyCashHandler) ListCoverPayments(c *fiber.Ctx) error {
	coverID, err := c.ParamsInt("id")
	if err != nil || coverID <= 0 {
		return fiber.NewError(fiber.StatusBadRequest, "รหัสใบปะหน้าไม่ถูกต้อง")
	}
	rows, err := h.db.Query(context.Background(), `
		SELECT cp.id, cp.paid_date, u.full_name, cp.amount::float8, cp.remark, cp.ap_voucher_no, cp.created_at,
		       COALESCE((SELECT json_agg(json_build_object(
		                    'pc_no', pl.doc_no, 'amount', pl.amount_paid,
		                    'cancelled', EXISTS (SELECT 1 FROM payment_log r WHERE r.reverses_id = pl.id)) ORDER BY pl.doc_no)
		                 FROM payment_log pl WHERE pl.cover_payment_id = cp.id), '[]'::json)::text
		FROM petty_cash_cover_payment cp
		LEFT JOIN users u ON u.id = cp.paid_by
		WHERE cp.cover_id = $1
		ORDER BY cp.id DESC`, coverID)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, "ไม่สามารถโหลดประวัติการจ่ายเงินได้ กรุณาลองใหม่อีกครั้ง")
	}
	defer rows.Close()
	out := []coverPaymentRow{}
	for rows.Next() {
		var r coverPaymentRow
		var items string
		if err := rows.Scan(&r.ID, &r.PaidDate, &r.PaidByName, &r.Amount, &r.Remark, &r.ApVoucherNo, &r.CreatedAt, &items); err != nil {
			return fiber.NewError(fiber.StatusInternalServerError, "ไม่สามารถโหลดประวัติการจ่ายเงินได้ กรุณาลองใหม่อีกครั้ง")
		}
		r.Items = json.RawMessage(items)
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, "ไม่สามารถโหลดประวัติการจ่ายเงินได้ กรุณาลองใหม่อีกครั้ง")
	}
	return c.JSON(fiber.Map{"success": true, "data": out})
}
