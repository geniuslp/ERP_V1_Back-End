package handlers

import (
	"context"
	"fmt"
	"math"
	"strconv"
	"strings"
	"unicode/utf8"

	"erp-api/internal/middleware"

	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5/pgxpool"
)

// MemoReportHandler serves the "รายงาน MEMO" pages. Only the memo reduction page (รายการลดยอด MEMO) exists so far.
// It mirrors OFReportHandler's PR reduction (of_report_pr_reduce.go).
type MemoReportHandler struct{ db *pgxpool.Pool }

func NewMemoReportHandler(db *pgxpool.Pool) *MemoReportHandler { return &MemoReportHandler{db: db} }

// memoReduceReasonMax is the longest reason accepted (the form shows a counter of this size).
const memoReduceReasonMax = 500

// sqlMemoLineUsedQty: quantity of the memo line `ml` already taken by a live PR (not CANCELLED, not soft-deleted).
// A memo line is claimed by at most one live PR line (claimMemoLines), so this is that line's qty_requested, or 0.
const sqlMemoLineUsedQty = `COALESCE((
	SELECT SUM(prl.qty_requested)
	FROM purchase_request_line prl
	JOIN purchase_request pr ON pr.id = prl.pr_id
	WHERE prl.memo_line_id = ml.id AND pr.status <> 'CANCELLED' AND pr.deleted_at IS NULL), 0)`

// sqlMemoLineBalance: what can still be reduced on line `ml` = memo quantity not yet taken into a PR.
const sqlMemoLineBalance = `GREATEST(ml.quantity - ` + sqlMemoLineUsedQty + `, 0)`

// sqlMemoHasBalance: memo `m` has at least one line with something left to reduce.
const sqlMemoHasBalance = `EXISTS (SELECT 1 FROM memo_line ml WHERE ml.memo_id = m.id AND ` + sqlMemoLineBalance + ` > 0)`

// ListMemos  GET /reports/memo/reduce/memos
// Approved memos that still have at least one line with a balance (not taken by a PR, or taken for less).
// show_all=true also returns the fully used ones. search_by = doc_no (default) | project.
func (h *MemoReportHandler) ListMemos(c *fiber.Ctx) error {
	claims := middleware.GetClaims(c)
	if claims == nil {
		return fiber.NewError(fiber.StatusUnauthorized, "unauthorized")
	}
	page := max(c.QueryInt("page", 1), 1)
	limit := min(max(c.QueryInt("limit", 20), 1), 200)
	showAll := c.QueryBool("show_all", false)
	search := strings.TrimSpace(c.Query("search"))
	searchBy := c.Query("search_by", "doc_no")
	if searchBy != "doc_no" && searchBy != "project" {
		return fiber.NewError(fiber.StatusBadRequest, "search_by must be doc_no or project")
	}

	where := ` WHERE m.status = 'APPROVED'`
	args := []any{}
	if !showAll {
		where += " AND " + sqlMemoHasBalance
	}
	if search != "" {
		args = append(args, search)
		p := fmt.Sprintf("$%d", len(args))
		if searchBy == "doc_no" {
			where += " AND m.memo_no ILIKE '%' || " + p + " || '%'"
		} else {
			where += " AND (m.project_code ILIKE '%' || " + p + " || '%' OR pj.project_name ILIKE '%' || " + p + " || '%')"
		}
	}
	// Same visibility rule as GET /memo: a restricted project-department user only sees their projects (and own memos).
	args = append(args, claims.UserID)
	up := fmt.Sprintf("$%d", len(args))
	where += " AND " + projectScopeSQL(up, "m.project_code", "m.requested_by = "+up)

	from := ` FROM memo m
		LEFT JOIN project pj ON pj.project_code = m.project_code
		LEFT JOIN users u1 ON u1.id = m.requested_by`

	ctx := context.Background()
	var total int64
	if err := h.db.QueryRow(ctx, `SELECT COUNT(*)`+from+where, args...).Scan(&total); err != nil {
		return err
	}

	listArgs := append(append([]any{}, args...), limit, (page-1)*limit)
	rows, err := h.db.Query(ctx, `
		SELECT m.id, m.memo_no, m.created_at::date::text, m.job_code, m.project_code, pj.project_name,
		       COALESCE(NULLIF(u1.full_name, ''), u1.username, ''), m.note, `+sqlMemoHasBalance+` AS has_remaining`+from+where+`
		ORDER BY m.created_at DESC, m.id DESC
		LIMIT $`+strconv.Itoa(len(args)+1)+` OFFSET $`+strconv.Itoa(len(args)+2), listArgs...)
	if err != nil {
		return err
	}
	defer rows.Close()

	type item struct {
		ID           int64   `json:"id"`
		MemoNo       string  `json:"memo_no"`
		MemoDate     string  `json:"memo_date"`
		JobCode      *string `json:"job_code"`
		ProjectCode  *string `json:"project_code"`
		ProjectName  *string `json:"project_name"`
		RequestedBy  string  `json:"requested_by"`
		Remarks      *string `json:"remarks"`
		HasRemaining bool    `json:"has_remaining"`
	}
	items := make([]item, 0)
	for rows.Next() {
		var it item
		if err := rows.Scan(&it.ID, &it.MemoNo, &it.MemoDate, &it.JobCode, &it.ProjectCode, &it.ProjectName,
			&it.RequestedBy, &it.Remarks, &it.HasRemaining); err != nil {
			return err
		}
		items = append(items, it)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	return c.JSON(fiber.Map{"success": true, "data": items, "total": total, "page": page, "limit": limit})
}

// ListLines  GET /reports/memo/reduce/memos/:id/lines
// Every line of the approved memo with its balance (quantity - qty already taken into a live PR).
func (h *MemoReportHandler) ListLines(c *fiber.Ctx) error {
	memoID, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid memo id")
	}
	ctx := context.Background()
	var exists bool
	if err := h.db.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM memo WHERE id=$1 AND status='APPROVED')`, memoID).Scan(&exists); err != nil {
		return err
	}
	if !exists {
		return fiber.NewError(fiber.StatusNotFound, "memo not found")
	}

	rows, err := h.db.Query(ctx, `
		SELECT ml.id, ml.line_no, ml.description, ml.unit, ml.quantity,
		       `+sqlMemoLineUsedQty+` AS qty_used, `+sqlMemoLineBalance+` AS qty_balance
		FROM memo_line ml
		WHERE ml.memo_id = $1
		ORDER BY ml.line_no`, memoID)
	if err != nil {
		return err
	}
	defer rows.Close()

	type line struct {
		LineID      int64   `json:"line_id"`
		LineNo      int     `json:"line_no"`
		Description string  `json:"description"`
		Unit        string  `json:"unit"`
		Quantity    float64 `json:"quantity"`
		QtyUsed     float64 `json:"qty_used"`
		QtyBalance  float64 `json:"qty_balance"`
	}
	lines := make([]line, 0)
	for rows.Next() {
		var l line
		if err := rows.Scan(&l.LineID, &l.LineNo, &l.Description, &l.Unit, &l.Quantity, &l.QtyUsed, &l.QtyBalance); err != nil {
			return err
		}
		lines = append(lines, l)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	return c.JSON(fiber.Map{"success": true, "data": lines})
}

type memoReduceItem struct {
	LineID       int64   `json:"line_id"`
	QtyDecrement float64 `json:"qty_decrement"`
}

type memoReduceRequest struct {
	Reason string           `json:"reason"`
	Items  []memoReduceItem `json:"items"`
}

// Reduce  POST /reports/memo/reduce/memos/:id/reduce
// Lowers memo_line.quantity of the chosen lines and records each change in memo_line_reduction (with the mandatory
// reason). A line can only lose its balance (quantity not yet taken into a live PR); reducing to exactly 0 is allowed.
func (h *MemoReportHandler) Reduce(c *fiber.Ctx) error {
	claims := middleware.GetClaims(c)
	if claims == nil {
		return fiber.NewError(fiber.StatusUnauthorized, "unauthorized")
	}
	memoID, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid memo id")
	}
	var req memoReduceRequest
	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid body")
	}
	req.Reason = strings.TrimSpace(req.Reason)
	if req.Reason == "" {
		return fiber.NewError(fiber.StatusBadRequest, "กรุณาระบุหมายเหตุ")
	}
	if utf8.RuneCountInString(req.Reason) > memoReduceReasonMax {
		return fiber.NewError(fiber.StatusBadRequest, fmt.Sprintf("หมายเหตุยาวเกิน %d ตัวอักษร", memoReduceReasonMax))
	}
	if len(req.Items) == 0 {
		return fiber.NewError(fiber.StatusBadRequest, "กรุณาเลือกรายการที่ต้องการลดยอด")
	}
	seen := map[int64]bool{}
	for _, it := range req.Items {
		if it.LineID <= 0 || seen[it.LineID] {
			return fiber.NewError(fiber.StatusBadRequest, "invalid or duplicate line_id")
		}
		seen[it.LineID] = true
		if !(it.QtyDecrement > 0) || math.IsInf(it.QtyDecrement, 0) {
			return fiber.NewError(fiber.StatusBadRequest, "จำนวนที่ลดต้องมากกว่า 0")
		}
	}

	ctx := context.Background()
	tx, err := h.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var memoNo string
	if err := tx.QueryRow(ctx,
		`SELECT memo_no FROM memo WHERE id=$1 AND status='APPROVED' FOR UPDATE`, memoID).Scan(&memoNo); err != nil {
		return fiber.NewError(fiber.StatusNotFound, "ไม่พบ Memo หรือสถานะไม่อนุญาตให้ลดยอด")
	}

	for _, it := range req.Items {
		// Lock the memo line; claimMemoLines locks the same row FOR UPDATE, so a PR can't take it mid-reduction.
		var lineNo int
		var qty, used float64
		if err := tx.QueryRow(ctx, `
			SELECT ml.line_no, ml.quantity::float8 FROM memo_line ml WHERE ml.id=$1 AND ml.memo_id=$2 FOR UPDATE`,
			it.LineID, memoID).Scan(&lineNo, &qty); err != nil {
			return fiber.NewError(fiber.StatusBadRequest, fmt.Sprintf("line %d does not belong to memo %s", it.LineID, memoNo))
		}
		if err := tx.QueryRow(ctx, `SELECT `+sqlMemoLineUsedQty+`::float8 FROM memo_line ml WHERE ml.id=$1`, it.LineID).Scan(&used); err != nil {
			return err
		}
		balance := math.Max(qty-used, 0)
		if balance <= 1e-9 {
			return fiber.NewError(fiber.StatusBadRequest, fmt.Sprintf(
				"รายการที่ %d: ไม่สามารถลดยอดได้ เนื่องจากถูกนำไปเปิด PR ครบแล้ว", lineNo))
		}
		if it.QtyDecrement-balance > 1e-9 {
			return fiber.NewError(fiber.StatusBadRequest, fmt.Sprintf(
				"รายการที่ %d: ไม่สามารถลดยอดได้ ลดได้ไม่เกินยอดคงเหลือ %s", lineNo, fmtQty(balance)))
		}
		after := qty - it.QtyDecrement
		if after < 1e-9 {
			after = 0
		}
		if _, err := tx.Exec(ctx, `UPDATE memo_line SET quantity=$1 WHERE id=$2`, after, it.LineID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO memo_line_reduction (memo_id, memo_line_id, qty_before, qty_decrement, qty_after, reason, reduced_by)
			VALUES ($1,$2,$3,$4,$5,$6,$7)`,
			memoID, it.LineID, qty, it.QtyDecrement, after, req.Reason, claims.UserID); err != nil {
			return err
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return err
	}
	return c.JSON(fiber.Map{"success": true, "message": "บันทึกการลดยอดเรียบร้อย"})
}

// fmtQty prints a quantity without trailing zeros (up to 4 decimals).
func fmtQty(v float64) string {
	return strconv.FormatFloat(math.Round(v*10000)/10000, 'f', -1, 64)
}
