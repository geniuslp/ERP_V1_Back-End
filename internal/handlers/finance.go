package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"erp-api/internal/middleware"
	"erp-api/internal/models"
)

// FinanceHandler covers Payment Tracking — checking whether PO/WO payments have
// been made and rolling paid amounts up per project. Access control for these
// endpoints is intentionally not wired here (handled separately later).
type FinanceHandler struct{ db *pgxpool.Pool }

func NewFinanceHandler(db *pgxpool.Pool) *FinanceHandler {
	return &FinanceHandler{db: db}
}

// docTable resolves doc_type -> the real table/doc-no-column names. Validated
// against this fixed 3-value allowlist before any use in a query string, so
// building SQL with a dynamic table name here never touches unvalidated input.
func docTable(docType string) (table, noCol string, ok bool) {
	switch docType {
	case "PO":
		return "purchase_order", "po_no", true
	case "WO":
		return "work_order", "wo_no", true
	case "PC":
		// petty cash: payment_log.doc_type is 'PC' (not 'PETTY_CASH', which is used by
		// petty_cash_requisition.doc_type and approval_*). Status stays APPROVED; "paid" is derived.
		return "petty_cash_requisition", "pc_no", true
	default:
		return "", "", false
	}
}

// pcProjectSpentSQL / pcProjectPaidSQL are the petty cash terms added to a project's spent_amount /
// paid_amount (project_handler.go, project_overview.go). They expect the outer project alias `p`.
// Spent = SUM(line_net) (fallback amount) of APPROVED petty cash lines of that project. Paid = the
// document's SUM(payment_log.amount_paid, doc_type 'PC', reversal rows included) split by the
// project's share of the document's line_net total; documents whose line total is 0 are skipped.
const pcProjectSpentSQL = `COALESCE((SELECT SUM(COALESCE(l.line_net, l.amount))
		FROM petty_cash_requisition_line l
		JOIN petty_cash_requisition h ON h.id = l.pc_id
		WHERE h.status = 'APPROVED' AND l.project_code = p.project_code), 0)`

const pcProjectPaidSQL = `COALESCE((SELECT SUM(pp.paid * COALESCE(l.line_net, l.amount) / pt.total)
		FROM petty_cash_requisition_line l
		JOIN (SELECT doc_id, SUM(amount_paid) AS paid FROM payment_log
		      WHERE doc_type = 'PC' GROUP BY doc_id) pp ON pp.doc_id = l.pc_id
		JOIN (SELECT pc_id, SUM(COALESCE(line_net, amount)) AS total
		      FROM petty_cash_requisition_line GROUP BY pc_id
		      HAVING SUM(COALESCE(line_net, amount)) <> 0) pt ON pt.pc_id = l.pc_id
		WHERE l.project_code = p.project_code), 0)`

// payableApprovalStatusSQL maps a document's stored approval status to the two-value form shown on
// the payment-tracking page. Any other stored status passes through unchanged. Needs alias d.
const payableApprovalStatusSQL = `(CASE
		WHEN d.status = 'APPROVED' THEN 'APPROVED'
		WHEN d.status IN ('PENDING_APPROVAL', 'PENDING_REAPPROVAL') THEN 'PENDING_APPROVAL'
		ELSE d.status END)`

// payableStatusClause turns the status query param into a condition on d.status. No $n params:
// the values are fixed literals chosen by a whitelist, so COUNT and SELECT numbering are unaffected.
// Empty = both pending and approved documents. PENDING_REAPPROVAL exists on purchase_order and work_order (edited after approval).
func payableStatusClause(docType, status string) (string, error) {
	pending := `'PENDING_APPROVAL'`
	if docType == "PO" || docType == "WO" {
		pending = `'PENDING_APPROVAL', 'PENDING_REAPPROVAL'`
	}
	switch strings.ToUpper(strings.TrimSpace(status)) {
	case "":
		return `d.status IN ('APPROVED', ` + pending + `)`, nil
	case "APPROVED":
		return `d.status = 'APPROVED'`, nil
	case "PENDING_APPROVAL":
		return `d.status IN (` + pending + `)`, nil
	default:
		return "", fiber.NewError(fiber.StatusBadRequest, "สถานะต้องเป็น PENDING_APPROVAL (รออนุมัติ) หรือ APPROVED (อนุมัติแล้ว) เท่านั้น")
	}
}

// payableProjectSQL returns, for a document alias d: the SQL for the project_code column, an extra
// join condition source for the project name, and the JSON list of distinct projects.
// PO/WO have one header project. A petty cash document spans projects on its LINES; its
// project_code is the header's when set, else the first line's (line_no order).
func payableProjectSQL(docType string) (codeExpr, projectsExpr string) {
	if docType != "PC" {
		return "d.project_code", `NULL::text`
	}
	codeExpr = `COALESCE(d.project_code, (SELECT l.project_code FROM petty_cash_requisition_line l
			WHERE l.pc_id = d.id ORDER BY l.line_no, l.id LIMIT 1))`
	projectsExpr = `(SELECT COALESCE(json_agg(json_build_object('project_code', x.project_code,
				'project_name', x.project_name) ORDER BY x.first_ln), '[]'::json)::text
			FROM (SELECT l.project_code, MIN(pj2.project_name) AS project_name, MIN(l.line_no) AS first_ln
			      FROM petty_cash_requisition_line l
			      LEFT JOIN project pj2 ON pj2.project_code = l.project_code
			      WHERE l.pc_id = d.id AND l.project_code IS NOT NULL GROUP BY l.project_code) x)`
	return codeExpr, projectsExpr
}

// fillPayableProjects sets Projects/ProjectCount. For PC it decodes the JSON list; for PO/WO it is
// the single header project (empty when the document has none).
func fillPayableProjects(p *models.PayableDoc, projectsJSON *string) {
	p.Projects = []models.PayableDocProject{}
	if projectsJSON != nil && *projectsJSON != "" {
		_ = json.Unmarshal([]byte(*projectsJSON), &p.Projects)
	} else if p.ProjectCode != nil && *p.ProjectCode != "" {
		p.Projects = append(p.Projects, models.PayableDocProject{ProjectCode: *p.ProjectCode, ProjectName: p.ProjectName})
	}
	p.ProjectCount = len(p.Projects)
}

// ListPayableDocs godoc
// @Summary      List PO, WO or PC (petty cash) headers with paid/remaining amounts
// @Tags         Finance
// @Security     BearerAuth
// @Produce      json
// @Description  status filters on approval: PENDING_APPROVAL (รออนุมัติ; PO PENDING_REAPPROVAL included) or
// @Description  APPROVED (อนุมัติแล้ว); empty returns both. Any other value -> 400. Each row also carries
// @Description  approval_status (the same two-value form). Recording a payment still requires APPROVED.
// @Description  Each row carries project_code and project_name (LEFT JOIN project; null when the
// @Description  document has no project or the code matches none).
// @Description  An APPROVED PO with is_advance_payment is listed and payable without any receipt.
// @Description  For doc_type=PO, a non-deleted document additionally requires at least one
// @Description  non-CANCELLED line with qty_received > 0 — partial receipt is sufficient. This
// @Description  does not apply to WO. Each PO row carries receiving_status: FULLY_RECEIVED,
// @Description  PARTIALLY_RECEIVED or NOT_RECEIVED (null for WO), computed live from
// @Description  purchase_order_line.qty_received vs qty_ordered, not from grn or status_receive.
// @Param        doc_type      query  string  true   "PO, WO or PC"
// @Param        project_code  query  string  false  "filter project_code"
// @Param        status        query  string  false  "PENDING_APPROVAL | APPROVED (empty = both)"
// @Param        search        query  string  false  "search doc_no"
// @Param        page          query  int     false  "page"
// @Param        page_size     query  int     false  "page size"
// @Success      200  {object}  fiber.Map
// @Failure      400  {object}  fiber.Map
// @Router       /finance/payments [get]
func (h *FinanceHandler) ListPayableDocs(c *fiber.Ctx) error {
	var f models.PayableDocFilter
	if err := c.QueryParser(&f); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid query params")
	}
	table, noCol, ok := docTable(f.DocType)
	if !ok {
		return fiber.NewError(fiber.StatusBadRequest, "doc_type ต้องเป็น PO, WO หรือ PC")
	}
	if f.Page < 1 {
		f.Page = 1
	}
	if f.PageSize < 1 || f.PageSize > 100 {
		f.PageSize = 20
	}

	statusClause, err := payableStatusClause(f.DocType, f.Status)
	if err != nil {
		return err
	}

	ctx := context.Background()

	// buildFilters renders the optional project_code/status/search conditions with
	// placeholders starting at startIdx. Called separately for the count query (which
	// doesn't reference doc_type at all — table is already scoped to PO or WO) and the
	// list query (which reserves $1 for doc_type), so each query's placeholder numbering
	// is self-consistent instead of sharing one counter across two differently-shaped queries.
	buildFilters := func(startIdx int) (clause string, args []any) {
		// status is limited to pending approval / approved (payableStatusClause); recording a payment
		// itself still requires APPROVED (RecordPayment).
		where := []string{statusClause}
		// PO additionally requires that something has actually been received — partial
		// receipt is sufficient. Judged from purchase_order_line.qty_received, NOT from the
		// grn table: receiving now goes through IC (ic.go SubmitReceiveLines) and
		// POST /grn/receive, neither of which writes grn rows (the live grn table is empty),
		// so a "grn exists" check silently hides every PO. Do not revert this to a GRN check.
		// WO has no receiving concept, so this is scoped to doc_type == 'PO' only.
		if f.DocType == "PO" {
			where = append(where, "d.deleted_at IS NULL")
			// Every PO in the list (approved or still awaiting approval / re-approval) must have received something,
			// except an APPROVED advance-payment PO, which is payable before delivery.
			where = append(where, `((d.is_advance_payment AND d.status = 'APPROVED') OR EXISTS (SELECT 1 FROM purchase_order_line pol
				WHERE pol.po_id = d.id AND pol.status <> 'CANCELLED' AND pol.qty_received > 0))`)
		}
		i := startIdx
		if f.ProjectCode != "" {
			if f.DocType == "PC" {
				where = append(where, fmt.Sprintf(`(d.project_code = $%d OR EXISTS (SELECT 1 FROM petty_cash_requisition_line pl2
					WHERE pl2.pc_id = d.id AND pl2.project_code = $%d))`, i, i))
			} else if f.DocType == "WO" {
				// WO tab: free text against the project code / name (or the typed project name).
				where = append(where, fmt.Sprintf(`(d.project_code ILIKE $%d OR d.project_name_text ILIKE $%d OR EXISTS (SELECT 1 FROM project pj3
					WHERE pj3.project_code = d.project_code AND pj3.project_name ILIKE $%d))`, i, i, i))
			} else if f.DocType == "PO" {
				// PO tab: free text against the project code / name.
				where = append(where, fmt.Sprintf(`(d.project_code ILIKE $%d OR EXISTS (SELECT 1 FROM project pj3
					WHERE pj3.project_code = d.project_code AND pj3.project_name ILIKE $%d))`, i, i))
			} else {
				where = append(where, fmt.Sprintf("d.project_code = $%d", i))
			}
			if f.DocType == "WO" || f.DocType == "PO" {
				args = append(args, "%"+f.ProjectCode+"%")
			} else {
				args = append(args, f.ProjectCode)
			}
			i++
		}
		// WO and PO: ร้านค้า (master name; for WO else its own typed name) and AP Voucher No. of the contractor-log bills.
		if (f.DocType == "WO" || f.DocType == "PO") && f.Supplier != "" {
			where = append(where, fmt.Sprintf("%s ILIKE $%d", payableSupplierSQL(f.DocType), i))
			args = append(args, "%"+f.Supplier+"%")
			i++
		}
		if f.DocType == "PC" && f.Requester != "" {
			where = append(where, fmt.Sprintf(`EXISTS (SELECT 1 FROM users ru WHERE ru.id = d.requested_by AND ru.full_name ILIKE $%d)`, i))
			args = append(args, "%"+f.Requester+"%")
			i++
		}
		// PC: ผู้รับเงิน matches what the list shows (the named payee, else the requester) or the payee's employee code.
		if f.DocType == "PC" && f.Payee != "" {
			where = append(where, fmt.Sprintf(`(COALESCE(NULLIF(d.payee_name, ''), (SELECT u.full_name FROM users u WHERE u.id = d.requested_by)) ILIKE $%d
				OR d.payee_emp_code ILIKE $%d)`, i, i))
			args = append(args, "%"+f.Payee+"%")
			i++
		}
		if f.DocType == "PC" && f.Branch != "" {
			where = append(where, fmt.Sprintf("d.branch_code = $%d", i))
			args = append(args, f.Branch)
			i++
		}
		if (f.DocType == "WO" || f.DocType == "PO") && f.ApVoucher != "" {
			logCol := "wo_id"
			if f.DocType == "PO" {
				logCol = "po_id"
			}
			where = append(where, fmt.Sprintf(`EXISTS (SELECT 1 FROM wo_contractor_log lg
				JOIN wo_contractor_log_bill b ON b.log_id = lg.id
				WHERE lg.%s = d.id AND b.ap_voucher_no ILIKE $%d)`, logCol, i))
			args = append(args, "%"+f.ApVoucher+"%")
			i++
		}
		if f.Search != "" {
			where = append(where, fmt.Sprintf("d.%s ILIKE $%d", noCol, i))
			args = append(args, "%"+f.Search+"%")
			i++
		}
		return strings.Join(where, " AND "), args
	}

	countClause, countArgs := buildFilters(1)
	var total int64
	countSQL := fmt.Sprintf(`SELECT COUNT(*) FROM %s d WHERE %s`, table, countClause)
	if err := h.db.QueryRow(ctx, countSQL, countArgs...).Scan(&total); err != nil {
		return err
	}

	listClause, listFilterArgs := buildFilters(2) // $1 reserved for doc_type
	listArgs := append([]any{f.DocType}, listFilterArgs...)
	nextIdx := 2 + len(listFilterArgs)

	offset := (f.Page - 1) * f.PageSize
	listArgs = append(listArgs, f.PageSize, offset)

	// receiving_status is only meaningful for PO (WO has no receiving concept) — computed live
	// from purchase_order_line.qty_received vs qty_ordered (CANCELLED lines ignored). It does
	// NOT use grn/grn_line: receiving goes through IC and POST /grn/receive, which never write
	// grn rows, and it avoids relying on purchase_order.status_receive, which can go stale via
	// the legacy POST /grn/:id/confirm. Output strings are the existing contract.
	receivingStatusSelect := "NULL::text"
	if f.DocType == "PO" {
		receivingStatusSelect = poReceivingStatusSelect
	}

	// AP Voucher No. comes from the contractor-log bills (WO and PO); one document can have several bills.
	apVoucherSelect := "NULL::text"
	if f.DocType == "WO" || f.DocType == "PO" {
		logCol := "wo_id"
		if f.DocType == "PO" {
			logCol = "po_id"
		}
		apVoucherSelect = `(SELECT string_agg(DISTINCT b.ap_voucher_no, ', ' ORDER BY b.ap_voucher_no)
		                    FROM wo_contractor_log l
		                    JOIN wo_contractor_log_bill b ON b.log_id = l.id
		                    WHERE l.` + logCol + ` = d.id AND COALESCE(b.ap_voucher_no, '') <> '')`
	}

	// ผู้ขอเบิก is petty-cash only (requested_by → users; subquery so an unknown user keeps the row).
	requestedBySelect := "NULL::text"
	if f.DocType == "PC" {
		requestedBySelect = `(SELECT u.full_name FROM users u WHERE u.id = d.requested_by)`
	}

	payeeSelect := "NULL::text"
	if f.DocType == "PC" {
		payeeSelect = `COALESCE(NULLIF(d.payee_name, ''), (SELECT u.full_name FROM users u WHERE u.id = d.requested_by))`
	}

	// The value shown / paid against: PO = value received so far, WO = contract value, PC = total less discount (the same
	// figure the AP detail page uses), all without VAT / WHT.
	netSelect := "d.net_amount"
	switch f.DocType {
	case "PO":
		netSelect = poPayableValueSQL
	case "WO":
		netSelect = "COALESCE(d.contract_amount, 0)"
	case "PC":
		netSelect = "(COALESCE(d.total_amount, 0) - COALESCE(d.discount_amount, 0))"
	}
	billsPaidSQL, retentionSQL := payableBillsSQL(f.DocType)
	advanceSelect := payableAdvanceSQL(f.DocType)
	projCode, projectsExpr := payableProjectSQL(f.DocType)
	listSQL :=fmt.Sprintf(`
		SELECT d.id, d.%s, $1 AS doc_type, %s AS project_code, pj.project_name, %s AS net_amount, d.status,
		       COALESCE((SELECT SUM(pl.amount_paid) FROM payment_log pl
		                 WHERE pl.doc_type = $1 AND pl.doc_id = d.id), 0) AS paid_amount,
		       %s AS receiving_status,
		       %s AS projects_json,
		       %s AS approval_status,
		       %s AS supplier_name,
		       %s AS ap_voucher_nos,
		       %s AS requested_by_name,
		       %s AS payee_name,
		       %s AS bills_paid,
		       %s AS retention_amount,
		       %s
		FROM %s d
		LEFT JOIN project pj ON pj.project_code = %s
		WHERE %s
		ORDER BY d.id DESC
		LIMIT $%d OFFSET $%d`, noCol, projCode, netSelect, receivingStatusSelect, projectsExpr, payableApprovalStatusSQL, payableSupplierSQL(f.DocType), apVoucherSelect, requestedBySelect, payeeSelect, billsPaidSQL, retentionSQL, advanceSelect, table, projCode,
		listClause, nextIdx, nextIdx+1)

	rows, err := h.db.Query(ctx, listSQL, listArgs...)
	if err != nil {
		return err
	}
	defer rows.Close()

	items := []models.PayableDoc{}
	for rows.Next() {
		var p models.PayableDoc
		var projectsJSON *string
		if err := rows.Scan(&p.Id, &p.DocNo, &p.DocType, &p.ProjectCode, &p.ProjectName, &p.NetAmount, &p.Status, &p.PaidAmount, &p.ReceivingStatus, &projectsJSON, &p.ApprovalStatus, &p.SupplierName, &p.ApVoucherNos, &p.RequestedByName, &p.PayeeName, &p.BillsPaid, &p.RetentionAmount, &p.IsAdvancePayment, &p.AdvancePaymentNote); err != nil {
			return err
		}
		fillPayableProjects(&p, projectsJSON)
		p.RemainingToPay = math.Max(p.NetAmount-p.RetentionAmount-p.PaidAmount-p.BillsPaid, 0)
		p.CanRecordPayment = p.IsAdvancePayment || canRecordPayment(p.ReceivingStatus)
		items = append(items, p)
	}
	if err := rows.Err(); err != nil {
		return err
	}

	totalPages := int(total)/f.PageSize + 1
	return c.JSON(fiber.Map{
		"success": true,
		"data": models.PaginatedResponse{
			Data: items, Total: total, Page: f.Page,
			PageSize: f.PageSize, TotalPages: totalPages,
		},
	})
}

// GetPaymentLog godoc
// @Summary      Get payment_log history for one PO, WO or PC
// @Tags         Finance
// @Security     BearerAuth
// @Produce      json
// @Param        doc_type  path  string  true  "PO, WO or PC"
// @Param        doc_id    path  int     true  "document id"
// @Success      200  {object}  fiber.Map
// @Failure      400  {object}  fiber.Map
// @Router       /finance/payments/{doc_type}/{doc_id}/log [get]
func (h *FinanceHandler) GetPaymentLog(c *fiber.Ctx) error {
	docType := c.Params("doc_type")
	if _, _, ok := docTable(docType); !ok {
		return fiber.NewError(fiber.StatusBadRequest, "doc_type ต้องเป็น PO, WO หรือ PC")
	}
	docID, err := c.ParamsInt("doc_id")
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid doc_id")
	}

	ctx := context.Background()
	rows, err := h.db.Query(ctx, `
		SELECT pl.id, pl.doc_type, pl.doc_id, pl.doc_no, pl.amount_paid, pl.paid_date,
		       pl.paid_by, u.full_name AS paid_by_name, pl.remark, pl.reverses_id,
		       pl.created_at, pl.created_by, cp.ap_voucher_no
		FROM payment_log pl
		LEFT JOIN users u ON u.id = pl.paid_by
		LEFT JOIN petty_cash_cover_payment cp ON cp.id = pl.cover_payment_id
		WHERE pl.doc_type = $1 AND pl.doc_id = $2
		ORDER BY pl.id ASC`, docType, docID)
	if err != nil {
		return err
	}
	defer rows.Close()

	items := []models.PaymentLog{}
	for rows.Next() {
		var p models.PaymentLog
		if err := rows.Scan(&p.Id, &p.DocType, &p.DocID, &p.DocNo, &p.AmountPaid, &p.PaidDate,
			&p.PaidBy, &p.PaidByName, &p.Remark, &p.ReversesID, &p.CreatedAt, &p.CreatedBy, &p.ApVoucherNo); err != nil {
			return err
		}
		items = append(items, p)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	return c.JSON(fiber.Map{"success": true, "data": items})
}

// RecordPayment godoc
// @Summary      Record a new payment against a PO, WO or PC
// @Description  New payments only (amount_paid > 0). Locks the document row, requires status APPROVED,
// @Description  rejects a fully-paid document and any amount above the remaining balance. Reversals
// @Description  are no longer accepted here (reverses_id -> 400); use POST /finance/payments/{id}/cancel.
// @Description  Optional installment_ids / installment_nos: marks those unpaid payment_installment rows of the
// @Description  same document paid (is_paid, paid_at, paid_by, payment_log_id = new id) in the same transaction.
// @Description  amount_paid is always the client-sent amount (> 0, <= remaining); it is NOT tied to the
// @Description  installments' amounts.
// @Tags         Finance
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Param        body  body  models.RecordPaymentRequest  true  "Payment data"
// @Success      201  {object}  fiber.Map
// @Failure      400  {object}  fiber.Map
// @Router       /finance/payments [post]
func (h *FinanceHandler) RecordPayment(c *fiber.Ctx) error {
	var req models.RecordPaymentRequest
	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "ข้อมูลที่ส่งมาไม่ถูกต้อง")
	}
	if req.ReversesID != nil {
		return fiber.NewError(fiber.StatusBadRequest, "การยกเลิกการจ่ายต้องใช้เมนูยกเลิกการจ่าย")
	}
	table, noCol, ok := docTable(req.DocType)
	if !ok {
		return fiber.NewError(fiber.StatusBadRequest, "doc_type ต้องเป็น PO, WO หรือ PC")
	}
	if req.AmountPaid <= 0 {
		return fiber.NewError(fiber.StatusBadRequest, "จำนวนเงินที่จ่ายต้องมากกว่า 0")
	}
	useInstallments := len(req.InstallmentIDs) > 0 || len(req.InstallmentNos) > 0
	if useInstallments {
		dupID := map[int64]bool{}
		for _, id := range req.InstallmentIDs {
			if id <= 0 || dupID[id] {
				return fiber.NewError(fiber.StatusBadRequest, "รายการงวดที่เลือกไม่ถูกต้องหรือซ้ำกัน")
			}
			dupID[id] = true
		}
		dupNo := map[int]bool{}
		for _, n := range req.InstallmentNos {
			if n <= 0 || dupNo[n] {
				return fiber.NewError(fiber.StatusBadRequest, "เลขงวดที่เลือกไม่ถูกต้องหรือซ้ำกัน")
			}
			dupNo[n] = true
		}
	}
	if req.PaidBy == 0 {
		return fiber.NewError(fiber.StatusBadRequest, "กรุณาระบุผู้จ่ายเงิน")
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

	// Lock the document first so concurrent payments on the same document serialize.
	var docNo, status string
	var netAmount float64
	err = tx.QueryRow(ctx, fmt.Sprintf(
		`SELECT %s, net_amount, status FROM %s WHERE id = $1 FOR UPDATE`, noCol, table), req.DocID,
	).Scan(&docNo, &netAmount, &status)
	if err == pgx.ErrNoRows {
		return fiber.NewError(fiber.StatusNotFound, fmt.Sprintf("ไม่พบเอกสาร %s id %d", req.DocType, req.DocID))
	}
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, failMsg)
	}
	if status != "APPROVED" {
		return fiber.NewError(fiber.StatusBadRequest, "เอกสารนี้ยังไม่ได้รับการอนุมัติ ไม่สามารถบันทึกการจ่ายเงินได้")
	}

	// PO only: goods must have been received (same definition as the finance list). Read-only check;
	// nothing has been written yet, and the PO row is already locked above.
	// An advance-payment PO skips this: it is paid before delivery.
	if req.DocType == "PO" {
		var receiving *string
		var advance bool
		if err := tx.QueryRow(ctx, `SELECT `+poReceivingStatusSelect+`, d.is_advance_payment FROM purchase_order d WHERE d.id = $1`, req.DocID).Scan(&receiving, &advance); err != nil {
			return fiber.NewError(fiber.StatusInternalServerError, failMsg)
		}
		if !advance && !receiptAllowsPayment(receiving) {
			return fiber.NewError(fiber.StatusBadRequest, "ยังไม่ได้รับของ ไม่สามารถบันทึกการจ่ายเงินได้")
		}
	}

	// Installment payment: lock the chosen rows (by id and/or installment_no, this document only).
	// The payment amount stays whatever the client sent; installments are only marked paid.
	var instIDs []int64
	if useInstallments {
		instRows, err := tx.Query(ctx, `
			SELECT id, installment_no, is_paid
			FROM payment_installment
			WHERE doc_type = $1 AND doc_id = $2 AND (id = ANY($3) OR installment_no = ANY($4))
			ORDER BY id FOR UPDATE`, req.DocType, req.DocID, req.InstallmentIDs, req.InstallmentNos)
		if err != nil {
			return fiber.NewError(fiber.StatusInternalServerError, failMsg)
		}
		foundID := map[int64]bool{}
		foundNo := map[int]bool{}
		for instRows.Next() {
			var iid int64
			var ino int
			var ipaid bool
			if err := instRows.Scan(&iid, &ino, &ipaid); err != nil {
				instRows.Close()
				return fiber.NewError(fiber.StatusInternalServerError, failMsg)
			}
			if ipaid {
				instRows.Close()
				return fiber.NewError(fiber.StatusBadRequest, "มีงวดที่จ่ายเงินแล้ว กรุณาโหลดข้อมูลใหม่")
			}
			foundID[iid] = true
			foundNo[ino] = true
			instIDs = append(instIDs, iid)
		}
		instRows.Close()
		if err := instRows.Err(); err != nil {
			return fiber.NewError(fiber.StatusInternalServerError, failMsg)
		}
		for _, id := range req.InstallmentIDs {
			if !foundID[id] {
				return fiber.NewError(fiber.StatusBadRequest, "ไม่พบงวดที่เลือกในเอกสารนี้ กรุณาโหลดข้อมูลใหม่")
			}
		}
		for _, n := range req.InstallmentNos {
			if !foundNo[n] {
				return fiber.NewError(fiber.StatusBadRequest, "ไม่พบงวดที่เลือกในเอกสารนี้ กรุณาโหลดข้อมูลใหม่")
			}
		}
	}

	var paid float64
	if err := tx.QueryRow(ctx, `
		SELECT COALESCE(SUM(amount_paid), 0) FROM payment_log WHERE doc_type = $1 AND doc_id = $2`,
		req.DocType, req.DocID).Scan(&paid); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, failMsg)
	}
	// Compare in satang to avoid float noise on 2-decimal money values.
	remainingSatang := int64(math.Round(netAmount*100)) - int64(math.Round(paid*100))
	if remainingSatang <= 0 {
		return fiber.NewError(fiber.StatusBadRequest, "เอกสารนี้จ่ายเงินครบแล้ว ไม่สามารถบันทึกการจ่ายเพิ่มได้")
	}
	if int64(math.Round(req.AmountPaid*100)) > remainingSatang {
		return fiber.NewError(fiber.StatusBadRequest,
			fmt.Sprintf("ยอดจ่ายเกินยอดคงเหลือ (คงเหลือ %.2f บาท)", float64(remainingSatang)/100))
	}

	var newID int64
	if err := tx.QueryRow(ctx, `
		INSERT INTO payment_log
		    (doc_type, doc_id, doc_no, amount_paid, paid_date, paid_by, remark, created_by)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		RETURNING id`,
		req.DocType, req.DocID, docNo, req.AmountPaid, paidDate, req.PaidBy, req.Remark, claims.UserID,
	).Scan(&newID); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, failMsg)
	}
	if useInstallments {
		if _, err := tx.Exec(ctx, `
			UPDATE payment_installment
			SET is_paid = true, paid_at = $1, paid_by = $2, payment_log_id = $3,
			    updated_at = NOW(), updated_by = $2
			WHERE id = ANY($4) AND doc_type = $5 AND doc_id = $6`,
			bangkokNow(), claims.UserID, newID, instIDs, req.DocType, req.DocID); err != nil {
			return fiber.NewError(fiber.StatusInternalServerError, failMsg)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, failMsg)
	}

	return c.Status(fiber.StatusCreated).JSON(fiber.Map{
		"success": true,
		"data":    fiber.Map{"id": newID, "doc_no": docNo},
	})
}

// CancelPayment godoc
// @Summary      Cancel one payment by inserting a linked negative reversal row
// @Description  The reversal amount is -original.amount_paid taken from the stored row, never from the client.
// @Description  Rejects an empty reason, a payment that is itself a reversal, and a payment already reversed.
// @Tags         Finance
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Param        id    path  int                          true  "payment_log id"
// @Param        body  body  models.CancelPaymentRequest  true  "Reason"
// @Success      201  {object}  fiber.Map
// @Failure      400  {object}  fiber.Map
// @Router       /finance/payments/{id}/cancel [post]
func (h *FinanceHandler) CancelPayment(c *fiber.Ctx) error {
	payID, err := c.ParamsInt("id")
	if err != nil || payID <= 0 {
		return fiber.NewError(fiber.StatusBadRequest, "รหัสรายการจ่ายเงินไม่ถูกต้อง")
	}
	var req models.CancelPaymentRequest
	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "ข้อมูลที่ส่งมาไม่ถูกต้อง")
	}
	reason := strings.TrimSpace(req.Reason)
	if reason == "" {
		return fiber.NewError(fiber.StatusBadRequest, "กรุณาระบุเหตุผลการยกเลิก")
	}

	ctx := context.Background()
	claims := middleware.GetClaims(c)
	const failMsg = "ไม่สามารถยกเลิกการจ่ายเงินได้ กรุณาลองใหม่อีกครั้ง"

	tx, err := h.db.Begin(ctx)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, failMsg)
	}
	defer tx.Rollback(ctx)

	var docType, docNo string
	var docID, paidBy int64
	var amount float64
	var reversesID *int64
	err = tx.QueryRow(ctx, `
		SELECT doc_type, doc_id, doc_no, amount_paid, paid_by, reverses_id
		FROM payment_log WHERE id = $1 FOR UPDATE`, payID,
	).Scan(&docType, &docID, &docNo, &amount, &paidBy, &reversesID)
	if err == pgx.ErrNoRows {
		return fiber.NewError(fiber.StatusNotFound, "ไม่พบรายการจ่ายเงินนี้")
	}
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, failMsg)
	}

	table, _, ok := docTable(docType)
	if !ok {
		return fiber.NewError(fiber.StatusBadRequest, "ประเภทเอกสารของรายการจ่ายเงินไม่ถูกต้อง")
	}
	if _, err := tx.Exec(ctx, fmt.Sprintf(`SELECT 1 FROM %s WHERE id = $1 FOR UPDATE`, table), docID); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, failMsg)
	}

	if reversesID != nil {
		return fiber.NewError(fiber.StatusBadRequest, "ไม่สามารถยกเลิกรายการที่เป็นการยกเลิกอยู่แล้ว")
	}
	var already bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM payment_log WHERE reverses_id = $1)`, payID).Scan(&already); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, failMsg)
	}
	if already {
		return fiber.NewError(fiber.StatusBadRequest, "รายการนี้ถูกยกเลิกไปแล้ว")
	}

	var newID int64
	err = tx.QueryRow(ctx, `
		INSERT INTO payment_log
		    (doc_type, doc_id, doc_no, amount_paid, paid_date, paid_by, remark, reverses_id, created_by)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		RETURNING id`,
		docType, docID, docNo, -amount, bangkokNow().Format("2006-01-02"), paidBy, reason, payID, claims.UserID,
	).Scan(&newID)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return fiber.NewError(fiber.StatusBadRequest, "รายการนี้ถูกยกเลิกไปแล้ว")
		}
		return fiber.NewError(fiber.StatusInternalServerError, failMsg)
	}
	// Reopen any installments that were paid by the reversed payment.
	if _, err := tx.Exec(ctx, `
		UPDATE payment_installment
		SET is_paid = false, paid_at = NULL, paid_by = NULL, payment_log_id = NULL,
		    updated_at = NOW(), updated_by = $2
		WHERE payment_log_id = $1`, payID, claims.UserID); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, failMsg)
	}
	if err := tx.Commit(ctx); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, failMsg)
	}

	return c.Status(fiber.StatusCreated).JSON(fiber.Map{
		"success": true,
		"data":    fiber.Map{"id": newID, "doc_no": docNo, "reversed_id": payID},
	})
}

// GetPayableDoc godoc
// @Summary      Get one PO, WO or PC in the same shape as a ListPayableDocs row
// @Description  No status filter (a non-APPROVED document is returned so the screen can say why it is not payable).
// @Tags         Finance
// @Security     BearerAuth
// @Produce      json
// @Param        doc_type  path  string  true  "PO, WO or PC"
// @Param        doc_id    path  int     true  "document id"
// @Success      200  {object}  fiber.Map
// @Failure      404  {object}  fiber.Map
// @Router       /finance/payments/{doc_type}/{doc_id} [get]
func (h *FinanceHandler) GetPayableDoc(c *fiber.Ctx) error {
	docType := c.Params("doc_type")
	table, noCol, ok := docTable(docType)
	if !ok {
		return fiber.NewError(fiber.StatusBadRequest, "doc_type ต้องเป็น PO, WO หรือ PC")
	}
	docID, err := c.ParamsInt("doc_id")
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "doc_id ไม่ถูกต้อง")
	}
	receiving := "NULL::text"
	if docType == "PO" {
		receiving = poReceivingStatusSelect
	}
	detailNet := "d.net_amount"
	switch docType {
	case "PO":
		detailNet = poPayableValueSQL
	case "WO":
		detailNet = "COALESCE(d.contract_amount, 0)"
	case "PC":
		detailNet = "(COALESCE(d.total_amount, 0) - COALESCE(d.discount_amount, 0))"
	}
	billsPaidSQL, retentionSQL := payableBillsSQL(docType)
	var p models.PayableDoc
	var projectsJSON *string
	projCode, projectsExpr := payableProjectSQL(docType)
	err = h.db.QueryRow(context.Background(), fmt.Sprintf(`
		SELECT d.id, d.%s, $1::text AS doc_type, %s AS project_code, pj.project_name, %s AS net_amount, d.status,
		       COALESCE((SELECT SUM(pl.amount_paid) FROM payment_log pl
		                 WHERE pl.doc_type = $1 AND pl.doc_id = d.id), 0) AS paid_amount,
		       %s AS receiving_status,
		       %s AS projects_json,
		       %s AS approval_status,
		       %s AS supplier_name,
		       %s AS bills_paid,
		       %s AS retention_amount,
		       %s
		FROM %s d
		LEFT JOIN project pj ON pj.project_code = %s
		WHERE d.id = $2`, noCol, projCode, detailNet, receiving, projectsExpr, payableApprovalStatusSQL, payableSupplierSQL(docType), billsPaidSQL, retentionSQL, payableAdvanceSQL(docType), table, projCode), docType, docID,
	).Scan(&p.Id, &p.DocNo, &p.DocType, &p.ProjectCode, &p.ProjectName, &p.NetAmount, &p.Status, &p.PaidAmount, &p.ReceivingStatus, &projectsJSON, &p.ApprovalStatus, &p.SupplierName, &p.BillsPaid, &p.RetentionAmount, &p.IsAdvancePayment, &p.AdvancePaymentNote)
	if err == pgx.ErrNoRows {
		return fiber.NewError(fiber.StatusNotFound, fmt.Sprintf("ไม่พบเอกสาร %s id %d", docType, docID))
	}
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, "ไม่สามารถโหลดข้อมูลเอกสารได้ กรุณาลองใหม่อีกครั้ง")
	}
	fillPayableProjects(&p, projectsJSON)
	p.RemainingToPay = math.Max(p.NetAmount-p.RetentionAmount-p.PaidAmount-p.BillsPaid, 0)
	p.CanRecordPayment = p.IsAdvancePayment || canRecordPayment(p.ReceivingStatus)
	return c.JSON(fiber.Map{"success": true, "data": p})
}

// payableAdvanceSQL: the advance-payment flag and note of a document (alias d); only purchase orders have them.
func payableAdvanceSQL(docType string) string {
	if docType == "PO" {
		return "d.is_advance_payment, d.advance_payment_note"
	}
	return "false, NULL::text"
}

// payableBillsSQL: SQL (alias d) for what the SAVED AP bills of a document paid and the retention they hold.
func payableBillsSQL(docType string) (paid, retention string) {
	col := map[string]string{"WO": "wo_id", "PO": "po_id", "PC": "pc_id"}[docType]
	expr := `CASE l.line_code WHEN 'ADV' THEN l.amount WHEN 'PROGRESS' THEN l.amount WHEN 'ADV_DEDUCT' THEN -l.amount ELSE 0 END`
	if docType == "PC" {
		expr = `CASE l.line_code WHEN 'PROGRESS' THEN l.amount ELSE 0 END`
	}
	from := ` FROM wo_contractor_log lg JOIN wo_contractor_log_bill b ON b.log_id = lg.id AND b.status = 'SAVED'
		JOIN wo_contractor_log_bill_line l ON l.bill_id = b.id WHERE lg.` + col + ` = d.id`
	paid = `COALESCE((SELECT SUM(` + expr + `)` + from + `), 0)::float8`
	retention = `COALESCE((SELECT SUM(CASE WHEN l.line_code = 'RETENTION' THEN l.amount END)` + from + `), 0)::float8`
	return
}

// payableSupplierSQL is the supplier (ร้านค้า) name of a payable document: the supplier master name for PO / WO (WO falls
// back to its own typed supplier_name), NULL for petty cash. Expects the document alias `d`.
func payableSupplierSQL(docType string) string {
	switch docType {
	case "PO":
		return `(SELECT s.supplier_name FROM supplier s WHERE s.id = d.supplier_id)`
	case "WO":
		return `COALESCE((SELECT s.supplier_name FROM supplier s WHERE s.id = d.supplier_id), d.supplier_name)`
	default:
		return `NULL::text`
	}
}

// poReceivingStatusSelect is the live receiving_status subquery shared by the list and the single-document GET.
// poPayableValueSQL is the PO value the AP pages show and pay against (alias d): the plain money amount, i.e. total less
// discount, WITHOUT VAT and WITHOUT withholding tax. A PO that is not fully received only shows what was received so far:
// that amount scaled by the received share of the lines (each line capped at its ordered qty, line value before VAT/WHT).
// An advance-payment PO shows the whole value from the start.
const poPayableValueSQL = `COALESCE((SELECT CASE
		WHEN d.is_advance_payment THEN base.v
		WHEN COUNT(*) > 0 AND BOOL_AND(pol.qty_received >= pol.qty_ordered) THEN base.v
		WHEN SUM(pol.line_net - pol.line_vat + pol.line_wht) > 0 THEN ROUND(base.v * SUM((pol.line_net - pol.line_vat + pol.line_wht) * LEAST(pol.qty_received / pol.qty_ordered, 1)) / SUM(pol.line_net - pol.line_vat + pol.line_wht), 2)
		ELSE base.v END
	FROM purchase_order_line pol
	CROSS JOIN (SELECT COALESCE(d.total_amount, 0) - COALESCE(d.discount_amount, 0) AS v) base
	WHERE pol.po_id = d.id AND pol.status <> 'CANCELLED' GROUP BY base.v), COALESCE(d.total_amount, 0) - COALESCE(d.discount_amount, 0))`

const poReceivingStatusSelect = `(
	SELECT CASE
	    WHEN COUNT(*) > 0 AND BOOL_AND(pol.qty_received >= pol.qty_ordered) THEN 'FULLY_RECEIVED'
	    WHEN COALESCE(BOOL_OR(pol.qty_received > 0), false) THEN 'PARTIALLY_RECEIVED'
	    ELSE 'NOT_RECEIVED'
	END
	FROM purchase_order_line pol
	WHERE pol.po_id = d.id AND pol.status <> 'CANCELLED'
)`

// receiptAllowsPayment is the single receipt rule for recording a payment: only NOT_RECEIVED blocks
// (PARTIALLY_RECEIVED and FULLY_RECEIVED pass; nil = WO/PC, which have no receiving concept).
func receiptAllowsPayment(receiving *string) bool {
	return receiving == nil || *receiving != "NOT_RECEIVED"
}

// canRecordPayment is the list/detail can_record_payment flag: false only when the receipt rule blocks
// payment (PO with receiving_status NOT_RECEIVED), true otherwise. Approval is still enforced
// separately by RecordPayment and exposed via approval_status.
func canRecordPayment(receiving *string) bool {
	return receiptAllowsPayment(receiving)
}
