package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"erp-api/internal/middleware"
	"erp-api/internal/models"

	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type POHandler struct {
	db *pgxpool.Pool
}

func NewPOHandler(db *pgxpool.Pool) *POHandler {
	return &POHandler{db: db}
}

// poLineDescriptionMaxRunes is the max length (in characters) of a PO line description (purchase_order_line.remarks is TEXT).
const poLineDescriptionMaxRunes = 3000

// normalizeDescription trims a PO line description, maps "" to nil, and enforces a max length.
func normalizeDescription(d *string) (*string, error) {
	if d == nil {
		return nil, nil
	}
	s := strings.TrimSpace(*d)
	if s == "" {
		return nil, nil
	}
	// Count characters (runes), not bytes: Thai is 3 bytes per character in UTF-8.
	if utf8.RuneCountInString(s) > poLineDescriptionMaxRunes {
		return nil, fiber.NewError(fiber.StatusBadRequest, fmt.Sprintf("description must be at most %d characters", poLineDescriptionMaxRunes))
	}
	return &s, nil
}

// poLinePRRef is the minimal shape needed to reconcile purchase_request_line.qty_ordered
// against a set of purchase_order_line rows (existing or proposed).
type poLinePRRef struct {
	PRLineID *int64
	Qty      float64
}

// reconcilePRLineQty accumulates purchase_request_line.qty_ordered by the net delta between
// oldLines (what was on the PO before this save, empty for a brand-new PO) and newLines (what
// the PO line set is being saved as now), grouped by pr_line_id. A pr_line_id present on both
// sides only moves by the difference — e.g. 50 -> 60 on the same line only consumes 10 more of
// the PR line's remaining qty, it doesn't re-consume all 60.
//
// Touched PR lines are locked with SELECT ... FOR UPDATE first so two concurrent PO saves
// against the same PR line can't both pass the remaining check and jointly over-order it. Any
// net increase is rejected with 400 if it would push qty_ordered past qty_requested; net
// decreases (or a PO line's pr_line_id being removed/reduced) are always allowed. Must be
// called inside the same transaction as the purchase_order_line insert/delete it reconciles.
//
// The cap is qty_requested - qty_reserved (qty to buy after stock reservation), i.e. the same
// remaining expression as sqlPRLineRemainingExpr — NOT qty_to_order, which is 0 on legacy PRs.
// The picker, this validation and the PR status recompute all agree on "fully ordered".
//
// The bound check compares this call's NEW TOTAL for a pr_line_id (newSum) against the max it
// could hold (qty_requested minus every OTHER PO's claim, i.e. current qty_ordered net of this
// call's own OLD contribution) — not the raw delta against a raw remaining. Comparing delta
// against (qty_requested - qty_ordered) directly double-counts this call's own prior contribution
// as already "spent," which falsely blocks (or, in an earlier broken attempt at this fix, falsely
// allows) growing a PO line that already holds part of a PR line shared with other POs.
func reconcilePRLineQty(ctx context.Context, tx pgx.Tx, oldLines, newLines []poLinePRRef) error {
	deltas := map[int64]float64{}
	oldSum := map[int64]float64{}
	newSum := map[int64]float64{}
	for _, l := range oldLines {
		if l.PRLineID != nil {
			deltas[*l.PRLineID] -= l.Qty
			oldSum[*l.PRLineID] += l.Qty
		}
	}
	for _, l := range newLines {
		if l.PRLineID != nil {
			deltas[*l.PRLineID] += l.Qty
			newSum[*l.PRLineID] += l.Qty
		}
	}
	if len(deltas) == 0 {
		return nil
	}

	prLineIDs := make([]int64, 0, len(deltas))
	for id := range deltas {
		prLineIDs = append(prLineIDs, id)
	}

	rows, err := tx.Query(ctx, `
		SELECT id, qty_requested - COALESCE(qty_reserved, 0), qty_ordered FROM purchase_request_line
		WHERE id = ANY($1)
		FOR UPDATE`, prLineIDs)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, "lock error: "+err.Error())
	}
	current := map[int64][2]float64{}
	for rows.Next() {
		var id int64
		var qtyReq, qtyOrd float64
		if err := rows.Scan(&id, &qtyReq, &qtyOrd); err != nil {
			rows.Close()
			return err
		}
		current[id] = [2]float64{qtyReq, qtyOrd}
	}
	rows.Close()

	for _, id := range prLineIDs {
		vals, ok := current[id]
		if !ok {
			return fiber.NewError(fiber.StatusBadRequest, fmt.Sprintf("pr_line_id %d not found", id))
		}
		delta := deltas[id]
		if delta > 0 {
			othersClaim := vals[1] - oldSum[id]
			maxAllowedForMe := vals[0] - othersClaim
			newTotalForMe := newSum[id]
			if newTotalForMe-maxAllowedForMe > 1e-9 {
				return fiber.NewError(fiber.StatusBadRequest, fmt.Sprintf(
					"pr_line_id %d: qty exceeds remaining (requesting %.4f more, only %.4f remaining)",
					id, delta, maxAllowedForMe-oldSum[id]))
			}
		}
	}

	for id, delta := range deltas {
		if delta == 0 {
			continue
		}
		if _, err := tx.Exec(ctx,
			`UPDATE purchase_request_line SET qty_ordered = qty_ordered + $1 WHERE id = $2`,
			delta, id,
		); err != nil {
			return fiber.NewError(fiber.StatusInternalServerError, "pr line update error: "+err.Error())
		}
	}
	return nil
}

// poListRow is one row of GET /po and GET /po/export (identical fields).
type poListRow struct {
	IsFlagged      bool       `json:"is_flagged"` // red "important" flag, see SetFlag
	POID           int64      `json:"po_id"`
	PONo           string     `json:"po_no"`
	PODate         time.Time  `json:"po_date"`
	SupplierID     *int64     `json:"supplier_id,omitempty"`
	SupplierName   *string    `json:"supplier_name,omitempty"`
	Status         string     `json:"status"`
	StatusReceive  string     `json:"status_receive"`
	OrderType      string     `json:"order_type"`
	JobCode        string     `json:"job_code"`
	Currency       string     `json:"currency"`
	TotalAmount    float64    `json:"total_amount"`
	VATAmount      float64    `json:"vat_amount"`
	NetAmount      float64    `json:"net_amount"`
	ExpectedDate   *string    `json:"expected_date,omitempty"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      time.Time  `json:"updated_at"`
	ProjectCode    *string    `json:"project_code,omitempty"`
	ProjectName    *string    `json:"project_name,omitempty"`
	DeptCode       *string    `json:"dept_code,omitempty"`
	DeptName       *string    `json:"dept_name,omitempty"`
	CreatedByName  string     `json:"created_by_name"`
	UpdatedByName  string     `json:"updated_by_name"`
	// LastEditedAt / LastEditedByName: the last REAL edit of the content (PUT /po/:id, PUT /po/:id/edit-approved).
	// Approve / reject / cancel / goods receipt do not count; nil = never edited (or edited before this was tracked).
	LastEditedAt     *time.Time `json:"last_edited_at,omitempty"`
	LastEditedByName *string    `json:"last_edited_by_name,omitempty"`
	ApprovedAt     *time.Time `json:"approved_at,omitempty"`
	ApprovedByName *string    `json:"approved_by_name,omitempty"`
	// ApproverName: the document's assigned approver (purchase_order.approver_id); when that is NULL (legacy rows),
	// the user who actually approved it.
	ApproverName *string `json:"approver_name,omitempty"`
	JobNames       []string   `json:"job_names,omitempty"`
	// RevisionRound is how many times this PO has been edited-and-resent for re-approval
	// (COUNT of po_edit_log rows). 0 = original, never edited. po_no itself never changes;
	// the frontend composes a display suffix like "#R2" from this when > 0.
	RevisionRound int `json:"revision_round"`
	// PRNos: distinct pr_no(s) this PO originated from. Resolved from BOTH the header-level
	// link (purchase_order.pr_id) and the line-level link (purchase_order_line.pr_line_id ->
	// purchase_request_line.pr_id) — neither relation alone is guaranteed complete, and nothing
	// in the schema stops a PO's lines from referencing different PRs. Omitted when empty.
	PRNos []string `json:"pr_nos,omitempty"`
	// PRIDs: purchase_request ids aligned index-for-index with PRNos (same sources, same order).
	PRIDs []int64 `json:"pr_ids,omitempty"`
	// Credit: credit days parsed from supplier.payment_terms (int), else the raw payment_terms
	// text, else null.
	Credit      any     `json:"credit"`
	DepositPaid bool    `json:"deposit_paid"`
	Remarks     *string `json:"remarks"`
	// DiscountAmount lets clients show "pre-VAT after discount" = total_amount - discount_amount
	// (stored total_amount is the pre-discount sum of line bases).
	DiscountAmount float64 `json:"discount_amount"`
	// PreVATAmount: the value before VAT / WHT after every discount (line 1 / 2 / 3 and Special Discount).
	PreVATAmount float64 `json:"pre_vat_amount"`
	// PaidAmount / PaymentStatus: net payment_log total for this PO and UNPAID | PARTIAL | PAID vs net_amount.
	PaidAmount    float64   `json:"paid_amount"`
	PaymentStatus string    `json:"payment_status"`
	PRRefs        []poPRRef `json:"pr_refs"`
}

// poListSelectSQL is the shared SELECT ... FROM ... JOINs for GET /po and GET /po/export.
// Every nullable FK is a LEFT JOIN. Callers append WHERE / ORDER BY / LIMIT.
var poListSelectSQL = `
		SELECT po.id, po.po_no, po.po_date, po.supplier_id, s.supplier_name,
		       po.status, po.status_receive, po.order_type, po.job_code, po.currency, po.total_amount, po.vat_amount, po.net_amount,
		       po.expected_date::text, po.created_at, po.updated_at, po.project_code, pj.project_name,
		       COALESCE(cu.full_name, '') AS created_by_name,
		       COALESCE(uu.full_name, '') AS updated_by_name,
		       ev.ev_at AS approved_at,
		       au.full_name AS approved_by_name,
		       COALESCE(apr.full_name, au.full_name) AS approver_name,
		       (SELECT COUNT(*) FROM po_edit_log pel WHERE pel.po_id = po.id) AS revision_round,
		       ` + poPRNosSQL + ` AS pr_nos,
		       ` + poPRIDsSQL + ` AS pr_ids,
		       s.payment_terms, COALESCE(po.deposit_paid, false), po.remarks, COALESCE(po.discount_amount, 0),
		       ` + poPaidAmountSQL + ` AS paid_amount, ` + poPaymentStatusSQL + ` AS payment_status,
		       ` + poPRRefsSQL + ` AS pr_refs,
		       po.last_edited_at, leu.full_name AS last_edited_by_name,
		       po.dept_code, dpt.dept_name, po.is_flagged,
		       ROUND(COALESCE(po.total_amount, 0) - COALESCE(po.discount_amount, 0) - COALESCE(po.step_discount_amount, 0)
		             - CASE WHEN po.special_discount_avg THEN 0 ELSE COALESCE(po.special_discount_amount, 0) END, 2)::float8 AS pre_vat_amount
		FROM purchase_order po
		LEFT JOIN supplier s ON s.id = po.supplier_id
		LEFT JOIN project pj ON pj.project_code = po.project_code
		LEFT JOIN users cu ON cu.id = po.created_by
		LEFT JOIN users uu ON uu.id = po.updated_by
		LEFT JOIN users leu ON leu.id = po.last_edited_by
		LEFT JOIN users apr ON apr.id = po.approver_id
		LEFT JOIN departments dpt ON dpt.dept_code = po.dept_code
		` + approvedEventLateralSQL("PO", "po", "po_status_log", "po_id") + `
		LEFT JOIN users au ON au.id = ev.ev_by
		` + poPaidJoinSQL + `
		`

// buildPOListFilters builds the WHERE clause shared by GET /po and GET /po/export: my, status
// (comma-separated), supplier (name), project (code or name), order_type, date_from/date_to (po.po_date), dept_code and search.
func buildPOListFilters(c *fiber.Ctx) (string, []any, error) {
	conditions := []string{"po.deleted_at IS NULL"}
	var args []any
	if c.QueryBool("flagged", false) {
		conditions = append(conditions, "po.is_flagged")
	}
	if c.QueryBool("my", false) {
		claims := middleware.GetClaims(c)
		if claims == nil {
			return "", nil, fiber.NewError(fiber.StatusUnauthorized, "unauthorized")
		}
		args = append(args, claims.UserID)
		conditions = append(conditions, fmt.Sprintf("po.created_by = $%d", len(args)))
	}
	if c.QueryBool("my_approvals", false) {
		// Approval-page scope for the JWT user (approval_scope.go) — never from client input.
		claims := middleware.GetClaims(c)
		if claims == nil {
			return "", nil, fiber.NewError(fiber.StatusUnauthorized, "unauthorized")
		}
		var cond string
		cond, args = approvalListCond(claims, "PO", "po", args)
		if cond != "" {
			conditions = append(conditions, cond)
		}
	}
	if !c.QueryBool("my_approvals", false) { // Project-department users (not Board / admin): only projects they are responsible for or involved in
		if claims := middleware.GetClaims(c); claims != nil {
			args = append(args, claims.UserID)
			up := fmt.Sprintf("$%d", len(args))
			conditions = append(conditions, projectRelatedScopeSQL(up, "po.project_code"))
		}
	}
	if v := strings.TrimSpace(c.Query("status")); v != "" {
		var statuses []string
		for _, s := range strings.Split(v, ",") {
			if s = strings.TrimSpace(s); s != "" {
				statuses = append(statuses, s)
			}
		}
		if len(statuses) == 1 {
			args = append(args, statuses[0])
			conditions = append(conditions, fmt.Sprintf("po.status = $%d", len(args)))
		} else if len(statuses) > 1 {
			args = append(args, statuses)
			conditions = append(conditions, fmt.Sprintf("po.status = ANY($%d)", len(args)))
		}
	}
	// supplier: part of the supplier (ร้านค้า) name, case-insensitive. EXISTS so it works in both the COUNT and the SELECT.
	if v := strings.TrimSpace(c.Query("supplier")); v != "" {
		args = append(args, "%"+v+"%")
		conditions = append(conditions, fmt.Sprintf("EXISTS (SELECT 1 FROM supplier sp WHERE sp.id = po.supplier_id AND sp.supplier_name ILIKE $%d)", len(args)))
	}
	// project: part of the project code or name, case-insensitive.
	if v := strings.TrimSpace(c.Query("project")); v != "" {
		args = append(args, "%"+v+"%")
		conditions = append(conditions, fmt.Sprintf("EXISTS (SELECT 1 FROM project sj WHERE sj.project_code = po.project_code AND (sj.project_code || ' ' || COALESCE(sj.project_name, '')) ILIKE $%d)", len(args)))
	}
	if v := strings.TrimSpace(c.Query("order_type")); v != "" {
		if err := validateOrderType(v); err != nil {
			return "", nil, err
		}
		args = append(args, v)
		conditions = append(conditions, fmt.Sprintf("po.order_type = $%d", len(args)))
	}
	if v := strings.TrimSpace(c.Query("date_from")); v != "" {
		args = append(args, v)
		conditions = append(conditions, fmt.Sprintf("po.po_date >= $%d::date", len(args)))
	}
	if v := strings.TrimSpace(c.Query("date_to")); v != "" {
		args = append(args, v)
		conditions = append(conditions, fmt.Sprintf("po.po_date <= $%d::date", len(args)))
	}
	if v := strings.ToUpper(strings.TrimSpace(c.Query("payment_status"))); v != "" {
		if v != "UNPAID" && v != "PARTIAL" && v != "PAID" {
			return "", nil, fiber.NewError(fiber.StatusBadRequest, "payment_status ต้องเป็น UNPAID, PARTIAL หรือ PAID")
		}
		// v is one of three fixed literals (validated above), so it is safe to inline — no $n needed.
		conditions = append(conditions, poPaymentStatusSQL+" = '"+v+"'")
	}
	conditions, args = poSummaryNewFilters(c, conditions, args)
	return "WHERE " + strings.Join(conditions, " AND "), args, nil
}

func scanPOListRows(rows pgx.Rows) ([]poListRow, error) {
	items := []poListRow{}
	for rows.Next() {
		var r poListRow
		var terms *string
		if err := rows.Scan(&r.POID, &r.PONo, &r.PODate, &r.SupplierID, &r.SupplierName,
			&r.Status, &r.StatusReceive, &r.OrderType, &r.JobCode, &r.Currency, &r.TotalAmount, &r.VATAmount, &r.NetAmount,
			&r.ExpectedDate, &r.CreatedAt, &r.UpdatedAt, &r.ProjectCode, &r.ProjectName,
			&r.CreatedByName, &r.UpdatedByName, &r.ApprovedAt, &r.ApprovedByName, &r.ApproverName,
			&r.RevisionRound, &r.PRNos, &r.PRIDs, &terms, &r.DepositPaid, &r.Remarks, &r.DiscountAmount,
			&r.PaidAmount, &r.PaymentStatus, &r.PRRefs, &r.LastEditedAt, &r.LastEditedByName,
				&r.DeptCode, &r.DeptName, &r.IsFlagged, &r.PreVATAmount); err != nil {
			return nil, err
		}
		r.Credit = poCredit(terms)
		if r.PRRefs == nil {
			r.PRRefs = []poPRRef{}
		}
		items = append(items, r)
	}
	return items, rows.Err()
}

// ListPO godoc
// @Summary      List purchase orders
// @Description  status accepts one or more comma-separated values (e.g. status=PENDING_APPROVAL,PENDING_REAPPROVAL) — matched via IN, not exact equality, so multiple statuses can be requested together (needed by the PO Approval page). page_size and limit are aliases for the same page-size parameter — page_size wins if both are sent.
// @Description  date_from/date_to filter po.po_date; dept_code filters by the requester's department (falls back to the linked PR's dept_code when requested_by is NULL); search matches po_no or any linked pr_no (ILIKE).
// @Description  Each row also carries paid_amount, payment_status (UNPAID|PARTIAL|PAID) and pr_refs ([{pr_id, pr_no}]).
// @Description  Each row also carries credit (credit days parsed from supplier.payment_terms, else the raw text), deposit_paid and remarks.
// @Tags         Purchase Order
// @Security     BearerAuth
// @Produce      json
// @Param        status    query  string  false  "status filter — comma-separated for multiple, e.g. PENDING_APPROVAL,PENDING_REAPPROVAL"
// @Param        supplier  query  string  false  "part of the supplier (ร้านค้า) name, case-insensitive"
// @Param        project   query  string  false  "part of the project code or name, case-insensitive"
// @Param        my        query  bool    false  "when true, only POs created by the current user"
// @Param        order_type query string  false  "filter: stock | cost | asset_machine | asset_office_equipment | asset_tools"
// @Param        date_from query  string  false  "po_date >= (YYYY-MM-DD)"
// @Param        date_to   query  string  false  "po_date <= (YYYY-MM-DD)"
// @Param        dept_code query  string  false  "requester's department (fallback: linked PR dept_code)"
// @Param        payment_status query string false "UNPAID | PARTIAL | PAID (computed from payment_log vs net_amount)"
// @Param        search    query  string  false  "matches po_no or any linked pr_no (ILIKE)"
// @Param        page      query  int     false  "page"  default(1)
// @Param        page_size query  int     false  "page_size (alias: limit)"  default(20)
// @Param        limit     query  int     false  "alias for page_size — used if page_size is not sent"
// @Success      200  {object}  models.PaginatedResponse
// @Router       /po [get]
func (h *POHandler) List(c *fiber.Ctx) error {
	page := max(c.QueryInt("page", 1), 1)
	// page_size and limit are aliases for the same thing — the frontend has historically sent
	// `limit` (matching the now-removed POApprovalHandler.List's contract) while this handler
	// only ever read `page_size`, so `limit` was silently ignored and always fell back to the
	// default 20. page_size wins if a caller sends both.
	rawSize := c.QueryInt("page_size", 0)
	if rawSize == 0 {
		rawSize = c.QueryInt("limit", 20)
	}
	size := min(rawSize, 100)
	offset := (page - 1) * size

	where, args, err := buildPOListFilters(c)
	if err != nil {
		return err
	}

	// COUNT and SELECT are separate templates: the SELECT appends limit/offset as extra $ params.
	var total int64
	h.db.QueryRow(context.Background(), `SELECT COUNT(*) FROM purchase_order po `+poPaidJoinSQL+where, args...).Scan(&total)

	args = append(args, size, offset)
	rows, err := h.db.Query(context.Background(), poListSelectSQL+where+`
		ORDER BY po.created_at DESC LIMIT $`+strconv.Itoa(len(args)-1)+` OFFSET $`+strconv.Itoa(len(args)), args...)
	if err != nil {
		return err
	}
	defer rows.Close()

	items, err := scanPOListRows(rows)
	if err != nil {
		return err
	}

	totalPages := int(total)/size + 1
	return c.JSON(fiber.Map{
		"success":  true,
		"data":     models.PaginatedResponse{Data: items, Total: total, Page: page, PageSize: size, TotalPages: totalPages},
		"can_flag": canFlagMemo(c, h.db), // red flag column: same people as the Memo flag
	})
}

// SetFlag godoc
// @Summary      Set or clear the red flag of a PO (history page)
// @Tags         Purchase Order
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Param        id    path  int   true  "PO ID"
// @Param        body  body  object{is_flagged=bool}  true  "is_flagged"
// @Router       /po/{id}/flag [patch]
func (h *POHandler) SetFlag(c *fiber.Ctx) error {
	id, err := c.ParamsInt("id")
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid id")
	}
	if !canFlagMemo(c, h.db) {
		return fiber.NewError(fiber.StatusForbidden, "เฉพาะ Supply Chain และผู้ดูแลระบบเท่านั้นที่ติดธงแดงได้")
	}
	var req struct {
		IsFlagged bool `json:"is_flagged"`
	}
	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid request body")
	}
	tag, err := h.db.Exec(context.Background(),
		`UPDATE public.purchase_order SET is_flagged = $1 WHERE id = $2 AND deleted_at IS NULL`, req.IsFlagged, id)
	if err != nil {
		log.Printf("po flag id=%d: %v", id, err)
		return fiber.NewError(fiber.StatusInternalServerError, "บันทึกธงไม่สำเร็จ กรุณาลองใหม่อีกครั้ง")
	}
	if tag.RowsAffected() == 0 {
		return fiber.NewError(fiber.StatusNotFound, "po not found")
	}
	return c.JSON(fiber.Map{"success": true, "data": fiber.Map{"id": id, "is_flagged": req.IsFlagged}})
}

// poHeaderReceivingSQL derives a PO's receiving status from its non-cancelled lines (outer alias po):
// COMPLETE when every line is fully received, PARTIAL when anything was received, else NOT_RECEIVED;
// NULL when there are no non-cancelled lines. Same rule as Finance's receiving_status
// (poReceivingStatusSelect), only with the labels COMPLETE/PARTIAL instead of FULLY_RECEIVED/PARTIALLY_RECEIVED.
const poHeaderReceivingSQL = `SELECT CASE
		WHEN COUNT(*) = 0 THEN NULL
		WHEN BOOL_AND(COALESCE(rl.qty_received, 0) >= rl.qty_ordered) THEN 'COMPLETE'
		WHEN BOOL_OR(COALESCE(rl.qty_received, 0) > 0) THEN 'PARTIAL'
		ELSE 'NOT_RECEIVED' END
	FROM purchase_order_line rl WHERE rl.po_id = po.id AND rl.status <> 'CANCELLED'`

// ListLineItems godoc
// @Summary      List approved POs with their line items (grouped by PO)
// @Description  Cross-PO report — every PO with status=APPROVED (approval status only; status_receive is
// @Description  not considered), one object per PO with a nested "lines" array. mat_code filter is applied
// @Description  at the line level: only lines matching the filter appear in "lines", and a PO is dropped
// @Description  from the result entirely if none of its lines match. Pagination (page/page_size)
// @Description  paginates POs, not lines.
// @Description  Each line also carries cost_subgroup_id, cost_code, cost_name, head_subgroup_id,
// @Description  head_cost_code, head_cost_name (the Head of the line's cost group; the line's own
// @Description  subgroup when it is itself the Head; null when the group has no Head), qty_received
// @Description  (purchase_order_line.qty_received, already net of IC returns), qty_outstanding
// @Description  (>= 0, 0 for a cancelled line) and line_receiving_status (NOT_RECEIVED | PARTIAL |
// @Description  COMPLETE; null for a cancelled line). Each PO carries receiving_status derived from its
// @Description  non-cancelled lines (null when none).
// @Tags         Purchase Order
// @Security     BearerAuth
// @Produce      json
// @Param        date_from    query  string  false  "po_date >= (YYYY-MM-DD)"
// @Param        date_to      query  string  false  "po_date <= (YYYY-MM-DD)"
// @Param        po_no        query  string  false  "po_no ILIKE filter"
// @Param        mat_code     query  string  false  "mat_code ILIKE filter — only matching lines are kept, POs with no match are excluded"
// @Param        requested_by query  int     false  "requested_by user id filter"
// @Param        project_code query  string  false  "po.project_code filter"
// @Param        receiving_status query string false "header receiving status: NOT_RECEIVED | PARTIAL | COMPLETE (derived from non-cancelled lines, same rule as Finance)"
// @Param        cost_subgroup_id query int    false  "PO matches when at least one line has exactly this cost_subgroup_id"
// @Param        head_subgroup_id query int    false  "id of a Head subgroup; PO matches when at least one line's cost subgroup is in that Head's group"
// @Param        dept_code    query  string  false  "department of the requester (fallback: linked PR dept_code when requested_by is NULL)"
// @Param        search       query  string  false  "matches po_no or any linked pr_no (ILIKE)"
// @Param        page         query  int     false  "page (paginates POs)"  default(1)
// @Param        page_size    query  int     false  "page_size (POs per page)"  default(20)
// @Success      200  {object}  models.PaginatedResponse
// @Router       /po/line-items [get]
func (h *POHandler) ListLineItems(c *fiber.Ctx) error {
	page := max(c.QueryInt("page", 1), 1)
	size := min(c.QueryInt("page_size", 20), 100)
	offset := (page - 1) * size

	// "PO is complete" = status = 'APPROVED' (approval flow only). status_receive tracks
	// receiving separately and is NOT part of this filter — confirmed 2026-08-10.
	var conditions []string
	var args []any
	conditions = append(conditions, "po.status = 'APPROVED'")

	// mat_code is a line-level filter: a PO qualifies only if it has at least one
	// line matching it, and only those matching lines are returned.
	// lineFilterSQL holds the raw "col op ?" fragments (placeholder-free); lineFilterArgs
	// holds their values in the same order, reused verbatim for both the header EXISTS
	// clause and the later per-line query.
	var lineFilterSQL []string
	var lineFilterArgs []any

	if v := strings.TrimSpace(c.Query("date_from")); v != "" {
		args = append(args, v)
		conditions = append(conditions, fmt.Sprintf("po.po_date >= $%d", len(args)))
	}
	if v := strings.TrimSpace(c.Query("date_to")); v != "" {
		args = append(args, v)
		conditions = append(conditions, fmt.Sprintf("po.po_date <= $%d", len(args)))
	}
	if v := strings.TrimSpace(c.Query("po_no")); v != "" {
		args = append(args, "%"+v+"%")
		conditions = append(conditions, fmt.Sprintf("po.po_no ILIKE $%d", len(args)))
	}
	if v := strings.TrimSpace(c.Query("mat_code")); v != "" {
		lineFilterArgs = append(lineFilterArgs, "%"+v+"%")
		lineFilterSQL = append(lineFilterSQL, "pol.mat_code ILIKE")
	}
	if v := c.QueryInt("requested_by", 0); v > 0 {
		args = append(args, v)
		conditions = append(conditions, fmt.Sprintf("po.requested_by = $%d", len(args)))
	}
	if v := strings.TrimSpace(c.Query("project_code")); v != "" {
		args = append(args, v)
		conditions = append(conditions, fmt.Sprintf("po.project_code = $%d", len(args)))
	}
	// dept_code (requester's department, PR fallback) and search (po_no or linked pr_no) — shared with /po/export.
	conditions, args = poSummaryNewFilters(c, conditions, args)

	// receiving_status is a header-level filter on the status derived from all non-cancelled lines.
	if v := strings.ToUpper(strings.TrimSpace(c.Query("receiving_status"))); v != "" {
		if v != "NOT_RECEIVED" && v != "PARTIAL" && v != "COMPLETE" {
			return fiber.NewError(fiber.StatusBadRequest, "receiving_status ต้องเป็น NOT_RECEIVED, PARTIAL หรือ COMPLETE")
		}
		args = append(args, v)
		conditions = append(conditions, fmt.Sprintf("(%s) = $%d", poHeaderReceivingSQL, len(args)))
	}
	// cost filters: a PO matches when at least one of its lines matches (all lines are still returned).
	if v := c.QueryInt("cost_subgroup_id", 0); v > 0 {
		args = append(args, v)
		conditions = append(conditions, fmt.Sprintf(`EXISTS (SELECT 1 FROM purchase_order_line pc1
			WHERE pc1.po_id = po.id AND pc1.cost_subgroup_id = $%d)`, len(args)))
	}
	if v := c.QueryInt("head_subgroup_id", 0); v > 0 {
		args = append(args, v)
		conditions = append(conditions, fmt.Sprintf(`EXISTS (SELECT 1 FROM purchase_order_line pc2
			JOIN cost_subgroup cs2 ON cs2.id = pc2.cost_subgroup_id
			WHERE pc2.po_id = po.id
			  AND cs2.group_id = (SELECT hd.group_id FROM cost_subgroup hd WHERE hd.id = $%d AND hd.is_head))`, len(args)))
	}

	if len(lineFilterSQL) > 0 {
		existsConds := make([]string, len(lineFilterSQL))
		for i, col := range lineFilterSQL {
			args = append(args, lineFilterArgs[i])
			existsConds[i] = fmt.Sprintf("%s $%d", col, len(args))
		}
		conditions = append(conditions, fmt.Sprintf(
			`EXISTS (
				SELECT 1 FROM purchase_order_line pol
				WHERE pol.po_id = po.id AND %s
			)`, strings.Join(existsConds, " AND ")))
	}

	where := "WHERE " + strings.Join(conditions, " AND ")

	var total int64
	countSQL := `SELECT COUNT(*) FROM purchase_order po ` + where
	if err := h.db.QueryRow(context.Background(), countSQL, args...).Scan(&total); err != nil {
		return err
	}

	poArgs := append(append([]any{}, args...), size, offset)
	poRows, err := h.db.Query(context.Background(), `
		SELECT po.id, po.po_no, po.po_date, po.supplier_id, s.supplier_name, s.contact_phone,
		       COALESCE(u.full_name, ''), po.project_code, po.status,
		       po.total_amount, po.discount_amount, po.vat_amount, po.net_amount, po.currency,
		       (`+poHeaderReceivingSQL+`) AS receiving_status,
		       `+poPRNosSQL+` AS pr_nos, `+poPRIDsSQL+` AS pr_ids, s.payment_terms, pj.project_name,
		       COALESCE(po.deposit_paid, false), po.remarks, po.status_receive
		FROM purchase_order po
		LEFT JOIN users    u ON u.id = po.requested_by
		LEFT JOIN supplier s ON s.id = po.supplier_id
		LEFT JOIN project  pj ON pj.project_code = po.project_code
		`+where+`
		ORDER BY po.po_date DESC, po.po_no DESC
		LIMIT $`+strconv.Itoa(len(poArgs)-1)+` OFFSET $`+strconv.Itoa(len(poArgs)), poArgs...)
	if err != nil {
		return err
	}
	defer poRows.Close()

	type LineItemRow struct {
		MatCode    string  `json:"mat_code"`
		MatName    *string `json:"mat_name,omitempty"`
		QtyOrdered float64 `json:"qty_ordered"`
		UnitPrice  float64 `json:"unit_price"`
		Amount     float64 `json:"amount"`

		CostSubgroupID      *int64  `json:"cost_subgroup_id"`
		CostCode            *string `json:"cost_code"`
		CostName            *string `json:"cost_name"`
		HeadSubgroupID      *int64  `json:"head_subgroup_id"`
		HeadCostCode        *string `json:"head_cost_code"`
		HeadCostName        *string `json:"head_cost_name"`
		QtyReceived         float64 `json:"qty_received"`
		QtyOutstanding      float64 `json:"qty_outstanding"`
		LineReceivingStatus *string `json:"line_receiving_status"`
	}

	type POGroup struct {
		POID            int64     `json:"po_id"`
		PONo            string    `json:"po_no"`
		PODate          time.Time `json:"po_date"`
		SupplierID      *int64    `json:"supplier_id,omitempty"`
		SupplierName    *string   `json:"supplier_name,omitempty"`
		ContactPhone    *string   `json:"contact_phone,omitempty"`
		RequestedBy     string    `json:"requested_by"`
		ProjectCode     *string   `json:"project_code,omitempty"`
		Status          string    `json:"status"`
		TotalAmount     float64   `json:"total_amount"`
		DiscountAmount  float64   `json:"discount_amount"`
		VATAmount       float64   `json:"vat_amount"`
		NetAmount       float64   `json:"net_amount"`
		Currency        string    `json:"currency"`
		ReceivingStatus *string   `json:"receiving_status"`
		// id mirrors po_id; the rest back the one-row-per-PO list page.
		ID            int64         `json:"id"`
		PRNos         []string      `json:"pr_nos"`
		PRIDs         []int64       `json:"pr_ids"`
		Credit        any           `json:"credit"`
		ProjectName   *string       `json:"project_name"`
		DepositPaid   bool          `json:"deposit_paid"`
		Remarks       *string       `json:"remarks"`
		StatusReceive string        `json:"status_receive"`
		Lines         []LineItemRow `json:"lines"`
	}

	var groups []POGroup
	poIDs := make([]int64, 0, size)
	groupByID := make(map[int64]*POGroup, size)
	for poRows.Next() {
		var g POGroup
		var terms *string
		if err := poRows.Scan(&g.POID, &g.PONo, &g.PODate, &g.SupplierID, &g.SupplierName, &g.ContactPhone,
			&g.RequestedBy, &g.ProjectCode, &g.Status,
			&g.TotalAmount, &g.DiscountAmount, &g.VATAmount, &g.NetAmount, &g.Currency, &g.ReceivingStatus,
			&g.PRNos, &g.PRIDs, &terms, &g.ProjectName, &g.DepositPaid, &g.Remarks, &g.StatusReceive); err != nil {
			return err
		}
		g.ID = g.POID
		if g.PRNos == nil {
			g.PRNos = []string{}
		}
		if g.PRIDs == nil {
			g.PRIDs = []int64{}
		}
		g.Credit = poCredit(terms)
		g.Lines = []LineItemRow{}
		groups = append(groups, g)
		poIDs = append(poIDs, g.POID)
	}
	for i := range groups {
		groupByID[groups[i].POID] = &groups[i]
	}

	if len(poIDs) > 0 {
		lineQueryArgs := []any{poIDs}
		lineQueryConds := []string{"pol.po_id = ANY($1)"}
		for i, col := range lineFilterSQL {
			lineQueryArgs = append(lineQueryArgs, lineFilterArgs[i])
			lineQueryConds = append(lineQueryConds, fmt.Sprintf("%s $%d", col, len(lineQueryArgs)))
		}
		lineQueryWhere := strings.Join(lineQueryConds, " AND ")
		lineRows, err := h.db.Query(context.Background(), `
			SELECT pol.po_id, pol.mat_code, mn.mat_name, pol.qty_ordered, pol.unit_price, pol.amount,
			       pol.cost_subgroup_id,
			       ` + costCodeSQL("csb","cj","cg","cs") + ` AS cost_code,
			       cs.subgroup_name AS cost_name,
			       hd.id AS head_subgroup_id,
			       ` + costCodeSQL("csb","cj","cg","hd") + ` AS head_cost_code,
			       hd.subgroup_name AS head_cost_name,
			       COALESCE(pol.qty_received, 0) AS qty_received,
			       CASE WHEN pol.status = 'CANCELLED' THEN 0
			            ELSE GREATEST(pol.qty_ordered - COALESCE(pol.qty_received, 0), 0) END AS qty_outstanding,
			       CASE WHEN pol.status = 'CANCELLED' THEN NULL
			            WHEN COALESCE(pol.qty_received, 0) >= pol.qty_ordered THEN 'COMPLETE'
			            WHEN COALESCE(pol.qty_received, 0) > 0 THEN 'PARTIAL'
			            ELSE 'NOT_RECEIVED' END AS line_receiving_status
			FROM purchase_order_line pol
			LEFT JOIN material_code mc ON mc.mat_code = pol.mat_code
			LEFT JOIN mat_name      mn ON mn.id = mc.mat_name_id
			LEFT JOIN cost_subgroup cs  ON cs.id = pol.cost_subgroup_id
			LEFT JOIN cost_group    cg  ON cg.id = cs.group_id
			LEFT JOIN cost_job      cj  ON cj.id = cg.job_id
			LEFT JOIN cost_subject  csb ON csb.id = cj.subject_id
			LEFT JOIN LATERAL (
			    SELECT h.id, h.subgroup_code, h.subgroup_name FROM cost_subgroup h
			    WHERE h.group_id = cs.group_id AND h.is_head ORDER BY h.id LIMIT 1
			) hd ON true
			WHERE `+lineQueryWhere+`
			ORDER BY pol.po_id, pol.line_no`, lineQueryArgs...)
		if err != nil {
			return err
		}
		defer lineRows.Close()

		for lineRows.Next() {
			var poID int64
			var l LineItemRow
			if err := lineRows.Scan(&poID, &l.MatCode, &l.MatName, &l.QtyOrdered, &l.UnitPrice, &l.Amount,
				&l.CostSubgroupID, &l.CostCode, &l.CostName, &l.HeadSubgroupID, &l.HeadCostCode, &l.HeadCostName,
				&l.QtyReceived, &l.QtyOutstanding, &l.LineReceivingStatus); err != nil {
				return err
			}
			if g, ok := groupByID[poID]; ok {
				g.Lines = append(g.Lines, l)
			}
		}
	}

	// EXISTS above already guarantees each returned PO has >=1 matching line, but filter
	// defensively in case of any edge-case divergence between the two queries.
	filtered := groups[:0]
	for _, g := range groups {
		if len(g.Lines) > 0 {
			filtered = append(filtered, g)
		}
	}
	groups = filtered

	totalPages := int(total)/size + 1
	return c.JSON(fiber.Map{
		"success": true,
		"data":    models.PaginatedResponse{Data: groups, Total: total, Page: page, PageSize: size, TotalPages: totalPages},
	})
}

// costBudgetRow is one cost_code line for the Cost Budget page's Level-2 breakdown.
type costBudgetRow struct {
	CostCode         string  `json:"cost_code"`
	CostSubgroupName *string `json:"cost_subgroup_name"`
	Description      *string `json:"description"`
	Budget           float64 `json:"budget"`
	PuCost           float64 `json:"pu_cost"`
	PuBal            float64 `json:"pu_bal"`
	AcCost           float64 `json:"ac_cost"`
	AcBal            float64 `json:"ac_bal"`
}

type costBudgetTotals struct {
	Budget float64 `json:"budget"`
	PuCost float64 `json:"pu_cost"`
	PuBal  float64 `json:"pu_bal"`
	AcCost float64 `json:"ac_cost"`
	AcBal  float64 `json:"ac_bal"`
}

// CostBudget godoc
// @Summary      Cost Budget page — Level 2 cost-code breakdown for a project
// @Description  One row per cost_code with at least one purchase_order_line under an APPROVED PO
// @Description  in the given project. pu_cost sums purchase_order_line.amount grouped by
// @Description  cost_subgroup_id. ac_cost allocates each PO's payment_log.amount_paid across its
// @Description  lines by each line's share of the PO's net_amount (line.amount / po.net_amount),
// @Description  then sums those allocated amounts per cost_subgroup_id. budget is hardcoded to 0 —
// @Description  no budget-setting system exists yet — so pu_bal/ac_bal are always <= 0 for now.
// @Description  cost_code and cost_subgroup_name follow the same join chain as po.go's Get handler
// @Description  and project_overview.go (cost_subgroup -> cost_group -> cost_job -> cost_subject).
// @Description  Lines with no cost_subgroup_id assigned are excluded — there's no cost_code to
// @Description  group them under.
// @Tags         Purchase Order
// @Security     BearerAuth
// @Produce      json
// @Param        project_code  query  string  true  "Project code"
// @Success      200  {object}  fiber.Map
// @Failure      400  {object}  fiber.Map
// @Router       /po/cost-budget [get]
func (h *POHandler) CostBudget(c *fiber.Ctx) error {
	projectCode := c.Query("project_code")
	if strings.TrimSpace(projectCode) == "" {
		return fiber.NewError(fiber.StatusBadRequest, "project_code is required")
	}
	if err := requireProjectAccess(c, h.db, projectCode); err != nil {
		return err
	}

	ctx := context.Background()
	rows, err := h.db.Query(ctx, `
		WITH line_alloc AS (
			SELECT pol.id AS line_id, pol.cost_subgroup_id, pol.mat_code, pol.amount,
			       CASE WHEN po.net_amount > 0
			            THEN pol.amount / po.net_amount * COALESCE(pay.total_paid, 0)
			            ELSE 0
			       END AS ac_cost_line
			FROM purchase_order_line pol
			JOIN purchase_order po ON po.id = pol.po_id
			LEFT JOIN (
				SELECT doc_id, SUM(amount_paid) AS total_paid
				FROM payment_log
				WHERE doc_type = 'PO'
				GROUP BY doc_id
			) pay ON pay.doc_id = po.id
			WHERE po.project_code = $1
			  AND po.status = 'APPROVED'
			  AND pol.cost_subgroup_id IS NOT NULL
		)
		SELECT
			` + costCodeSQL("csub","cj","cg","csg") + ` AS cost_code,
			csg.subgroup_name AS cost_subgroup_name,
			STRING_AGG(DISTINCT TRIM(COALESCE(mn.mat_name, '') || ' ' || COALESCE(ss.spec_description, '')), ', ') AS description,
			SUM(la.amount) AS pu_cost,
			SUM(la.ac_cost_line) AS ac_cost
		FROM line_alloc la
		LEFT JOIN cost_subgroup csg  ON csg.id = la.cost_subgroup_id
		LEFT JOIN cost_group    cg   ON cg.id = csg.group_id
		LEFT JOIN cost_job      cj   ON cj.id = cg.job_id
		LEFT JOIN cost_subject  csub ON csub.id = cj.subject_id
		LEFT JOIN material_code mc  ON mc.mat_code = la.mat_code
		LEFT JOIN mat_name      mn  ON mn.id = mc.mat_name_id
		LEFT JOIN spec_size     ss  ON ss.id = mc.spec_id
		GROUP BY la.cost_subgroup_id, csub.subject_code, cj.job_code, cg.group_code, csg.subgroup_code, csg.subgroup_name
		ORDER BY cost_code`, projectCode)
	if err != nil {
		return err
	}
	defer rows.Close()

	result := []costBudgetRow{}
	var totals costBudgetTotals
	for rows.Next() {
		var r costBudgetRow
		if err := rows.Scan(&r.CostCode, &r.CostSubgroupName, &r.Description, &r.PuCost, &r.AcCost); err != nil {
			return err
		}
		r.Budget = 0
		r.PuBal = r.Budget - r.PuCost
		r.AcBal = r.Budget - r.AcCost
		totals.PuCost += r.PuCost
		totals.AcCost += r.AcCost
		result = append(result, r)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	totals.Budget = 0
	totals.PuBal = totals.Budget - totals.PuCost
	totals.AcBal = totals.Budget - totals.AcCost

	return c.JSON(fiber.Map{
		"success": true,
		"data": fiber.Map{
			"rows":   result,
			"totals": totals,
		},
	})
}

// GetPO godoc
// @Summary      Get purchase order by ID
// @Description  Each line includes cost_subgroup_id (nullable) — the Cost Code selected for that line, mirroring purchase_request_line.cost_subgroup_id. Header includes receiver_name/receiver_phone (both nullable).
// @Description  Each line also carries (all nullable, additive): unit_name, spec_name (same value as spec), cost_code_full (same as cost_code: subject+job+group+subgroup codes), cost_code_main (subject+job+group), cost_code_sub (subgroup_code only), alongside the existing cost_subgroup_name, mat_name, qty_ordered, qty_received, unit_price, amount, line_net and remarks. CANCELLED lines are still returned (unchanged behavior).
// @Tags         Purchase Order
// @Security     BearerAuth
// @Produce      json
// @Param        id  path  int  true  "PO ID"
// @Success      200  {object}  models.PurchaseOrder
// @Failure      404  {object}  fiber.Map
// @Router       /po/{id} [get]
func (h *POHandler) Get(c *fiber.Ctx) error {
	id := c.Params("id")
	if poID, perr := strconv.ParseInt(id, 10, 64); perr == nil {
		if err := requireApprovalDetailAccess(c, h.db, "PO", poID); err != nil {
			return err
		}
	}
	row := h.db.QueryRow(context.Background(), `
		SELECT po.id, po.po_no, po.po_date, po.supplier_id, po.pr_id, po.rfq_id, po.ref,
		       po.location_text, po.warehouse_code, po.project_code,
		       po.requested_by, u.full_name, po.approver_id,
		       po.currency, po.total_amount, po.vat_amount, po.net_amount,
		       po.expected_date::text,
		       po.use_discount, po.discount_type, po.discount_amount,
		       po.use_vat, po.use_wht, po.wht_amount,
		       po.status, po.status_receive, po.order_type, po.job_code, po.payment_terms, po.remarks,
		       po.receiver_name, po.receiver_phone, po.is_advance_payment, po.advance_payment_note,
		       po.created_by, po.created_at, po.updated_at,
		       COALESCE(s.supplier_name, ''),
		       s.office_phone, s.sales_person,
		       s.contact_email, s.contact_phone,
		       pr.pr_no, w.address, pj.project_name, po.dept_code, dpt.dept_name,
		       (SELECT COUNT(*) FROM po_edit_log pel WHERE pel.po_id = po.id),
		       po.special_discount_type, po.special_discount_value::float8, po.special_discount_avg, po.special_discount_amount::float8, po.step_discount_amount::float8,
		       po.vat_amount_manual::float8,
		       `+poApprovalSignatureSelect+`
		FROM purchase_order po
		LEFT JOIN users u ON u.id = po.requested_by
		LEFT JOIN supplier s ON s.id = po.supplier_id
		LEFT JOIN purchase_request pr ON pr.id = po.pr_id
		LEFT JOIN warehouse w ON w.warehouse_code = po.warehouse_code
		LEFT JOIN project pj ON pj.project_code = po.project_code
		LEFT JOIN departments dpt ON dpt.dept_code = po.dept_code
		`+poApprovalSignatureJoins+`
		WHERE po.id = $1 AND po.deleted_at IS NULL`, id)

	var po models.PurchaseOrder
	var requestedByName *string
	var approvedAt *time.Time
	var approvedByID *int64
	var approvedByName, approvedBySigPath, approvedBySigMime *string
	var fallbackApproverName, fallbackApproverSigPath, fallbackApproverSigMime *string
	if err := row.Scan(&po.POID, &po.PONo, &po.PODate, &po.SupplierID, &po.PRID,
		&po.RFQID, &po.Ref, &po.LocationText, &po.WarehouseCode, &po.ProjectCode,
		&po.RequestedBy, &requestedByName, &po.ApproverID,
		&po.Currency, &po.TotalAmount, &po.VATAmount, &po.NetAmount,
		&po.ExpectedDate,
		&po.UseDiscount, &po.DiscountType, &po.DiscountAmount,
		&po.UseVAT, &po.UseWHT, &po.WHTAmount,
		&po.Status, &po.StatusReceive, &po.OrderType, &po.JobCode, &po.PaymentTerms, &po.Remarks,
		&po.ReceiverName, &po.ReceiverPhone, &po.IsAdvancePayment, &po.AdvancePaymentNote,
		&po.CreatedBy, &po.CreatedAt, &po.UpdatedAt,
		&po.SupplierName,
		&po.OfficePhone, &po.SalesPerson,
		&po.ContactEmail, &po.ContactPhone,
		&po.PRNo, &po.WarehouseAddress, &po.ProjectName, &po.DeptCode, &po.DeptName,
		&po.RevisionRound,
		&po.SpecialDiscountType, &po.SpecialDiscountValue, &po.SpecialDiscountAvg, &po.SpecialDiscountAmount, &po.StepDiscountAmount,
		&po.VATAmountManual,
		&approvedAt, &approvedByID, &approvedByName, &approvedBySigPath, &approvedBySigMime,
		&fallbackApproverName, &fallbackApproverSigPath, &fallbackApproverSigMime); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return fiber.NewError(fiber.StatusNotFound, "PO not found")
		}
		log.Printf("get PO %s: %v", id, err)
		return fiber.NewError(fiber.StatusInternalServerError, "ไม่สามารถโหลดใบสั่งซื้อได้")
	}
	if requestedByName != nil {
		po.RequestedByName = *requestedByName
	}
	if err := h.db.QueryRow(context.Background(),
		`SELECT ROUND(COALESCE(SUM(amount_paid), 0), 2) FROM payment_log WHERE doc_type = 'PO' AND doc_id = $1`,
		po.POID).Scan(&po.PaidAmount); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, "ไม่สามารถโหลดยอดการจ่ายเงินของใบสั่งซื้อได้")
	}
	po.PaymentStatus = paymentStatusFor(po.PaidAmount, po.NetAmount)
	po.CanEditApproved = po.Status == "APPROVED" && time.Since(po.CreatedAt) < 365*24*time.Hour

	po.ApprovalSignature = resolvePOApprovalSignature(po.Status, po.ApproverID,
		approvedAt, approvedByID, approvedByName, approvedBySigPath, approvedBySigMime,
		fallbackApproverName, fallbackApproverSigPath, fallbackApproverSigMime)

	rows, _ := h.db.Query(context.Background(), `
		SELECT pol.id, pol.po_id, pol.line_no, pol.mat_code, pol.pr_line_id, pol.qty_ordered, pol.qty_received,
		       pol.unit_price, pol.disc_type, pol.discount, pol.line_discount, pol.line_vat, pol.line_wht,
		       pol.line_net, pol.wht_rate, pol.amount, pol.description, pol.remarks, pol.status,
		       pol.cost_subgroup_id,
		       ` + costCodeSQL("csub","cj","cg","csg") + ` AS cost_code,
		       csg.subgroup_name AS cost_subgroup_name,
		       mn.mat_name, ss.spec_description, b.brand_name,
		       COALESCE(si.qty, 0), prl.qty_reserved,
		       un.unit_name,
		       ` + costCodeSQL("csub","cj","cg","csg") + ` AS cost_code_full,
		       ` + costCodeMainSQL("csub","cj","cg") + ` AS cost_code_main,
		       csg.subgroup_code AS cost_code_sub,
		       COALESCE(pol.special_disc_alloc, 0)::float8, COALESCE(pol.discount2, 0)::float8, COALESCE(pol.step_disc_amt, 0)::float8, COALESCE(pol.discount3, 0)::float8
		FROM purchase_order_line pol
		LEFT JOIN material_code mc ON mc.mat_code = pol.mat_code
		LEFT JOIN unit          un ON un.id = mc.unit_id
		LEFT JOIN mat_name      mn ON mn.id = mc.mat_name_id
		LEFT JOIN spec_size     ss ON ss.id = mc.spec_id
		LEFT JOIN brand         b  ON b.id  = mc.brand_id
		LEFT JOIN stock_item    si  ON si.mat_code = pol.mat_code AND si.warehouse_code = `+poStockWarehouseSQL("pol.po_id")+`
		LEFT JOIN purchase_request_line prl ON prl.id = pol.pr_line_id
		LEFT JOIN cost_subgroup csg  ON csg.id = pol.cost_subgroup_id
		LEFT JOIN cost_group    cg   ON cg.id = csg.group_id
		LEFT JOIN cost_job      cj   ON cj.id = cg.job_id
		LEFT JOIN cost_subject  csub ON csub.id = cj.subject_id
		WHERE pol.po_id=$1 ORDER BY pol.line_no`, id)
	if rows != nil {
		defer rows.Close()
		for rows.Next() {
			var l models.POLine
			rows.Scan(&l.LineID, &l.POID, &l.LineNo, &l.MatCode, &l.PRLineID,
				&l.QtyOrdered, &l.QtyReceived, &l.UnitPrice, &l.DiscType, &l.Discount, &l.LineDiscount,
				&l.LineVAT, &l.LineWHT, &l.LineNet, &l.WhtRate, &l.Amount, &l.Description, &l.Remarks, &l.Status,
				&l.CostSubgroupID, &l.CostCode, &l.CostSubgroupName,
				&l.MatName, &l.SpecDescription, &l.BrandName, &l.CurrentStock, &l.PRLineQtyReserved,
				&l.UnitName, &l.CostCodeFull, &l.CostCodeMain, &l.CostCodeSub, &l.SpecialDiscAlloc, &l.Discount2, &l.StepDiscAmt, &l.Discount3)
			l.SpecName = l.SpecDescription
			po.Lines = append(po.Lines, l)
		}
	}

	poAttRows, err := h.db.Query(context.Background(), `
		SELECT id, po_id, file_name, file_path, file_size, file_type, uploaded_by, uploaded_at
		FROM po_attachment WHERE po_id=$1 AND source_pr_attachment_id IS NULL
		ORDER BY uploaded_at`, id)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, "failed to fetch po attachments: "+err.Error())
	}
	poAtts := []models.POAttachment{}
	for poAttRows.Next() {
		var a models.POAttachment
		if err := poAttRows.Scan(&a.ID, &a.POID, &a.FileName, &a.FilePath, &a.FileSize, &a.FileType, &a.UploadedBy, &a.UploadedAt); err != nil {
			poAttRows.Close()
			return fiber.NewError(fiber.StatusInternalServerError, "failed to scan po attachments: "+err.Error())
		}
		a.FilePath = toAbsoluteFileURL(a.FilePath)
		poAtts = append(poAtts, a)
	}
	poAttRows.Close()
	po.Attachments.PO = poAtts

	if po.PRID != nil {
		prAttRows, err := h.db.Query(context.Background(), `
			SELECT id, pr_id, file_name, file_path, file_size, file_type, uploaded_by, uploaded_at
			FROM pr_attachment WHERE pr_id=$1 ORDER BY uploaded_at`, *po.PRID)
		if err != nil {
			return fiber.NewError(fiber.StatusInternalServerError, "failed to fetch pr attachments: "+err.Error())
		}
		prAtts := []models.PRAttachment{}
		for prAttRows.Next() {
			var a models.PRAttachment
			if err := prAttRows.Scan(&a.ID, &a.PRID, &a.FileName, &a.FilePath, &a.FileSize, &a.FileType, &a.UploadedBy, &a.UploadedAt); err != nil {
				prAttRows.Close()
				return fiber.NewError(fiber.StatusInternalServerError, "failed to scan pr attachments: "+err.Error())
			}
			a.FilePath = toAbsoluteFileURL(a.FilePath)
			prAtts = append(prAtts, a)
		}
		prAttRows.Close()
		po.Attachments.PR = &prAtts

		var memoID *int64
		if err := h.db.QueryRow(context.Background(), `SELECT memo_id FROM purchase_request WHERE id=$1`, *po.PRID).Scan(&memoID); err != nil && err != pgx.ErrNoRows {
			return fiber.NewError(fiber.StatusInternalServerError, "failed to fetch pr memo_id: "+err.Error())
		}

		if memoID != nil {
			memoAttRows, err := h.db.Query(context.Background(), `
				SELECT id, memo_id, file_path, file_name, file_size, file_type, uploaded_by, uploaded_at
				FROM memo_attachment WHERE memo_id=$1 ORDER BY uploaded_at`, *memoID)
			if err != nil {
				return fiber.NewError(fiber.StatusInternalServerError, "failed to fetch memo attachments: "+err.Error())
			}
			memoAtts := []models.MemoAttachment{}
			for memoAttRows.Next() {
				var a models.MemoAttachment
				if err := memoAttRows.Scan(&a.ID, &a.MemoID, &a.FilePath, &a.FileName, &a.FileSize, &a.FileType, &a.UploadedBy, &a.UploadedAt); err != nil {
					memoAttRows.Close()
					return fiber.NewError(fiber.StatusInternalServerError, "failed to scan memo attachments: "+err.Error())
				}
				a.FilePath = toAbsoluteFileURL(a.FilePath)
				memoAtts = append(memoAtts, a)
			}
			memoAttRows.Close()
			po.Attachments.Memo = &memoAtts
		}
	}

	return c.JSON(fiber.Map{"success": true, "data": po})
}

// resolvePOAutoFields determines project_code, requested_by and warehouse_code for a PO
// being created or updated. When prID is set, all three are always taken server-side from
// the referenced PR (which must be COMPLETED, and every pr_line_id in lines must belong to
// it) — client-supplied values are ignored on that path. When prID is nil (no-PR flow) and
// orderType is 'stock', project_code is required and warehouse_code is derived server-side
// from that project's project.warehouse_code (populated only for the 4 internal
// warehouse-projects, 2026-WH-001..004) — any client-supplied warehouse_code is ignored.
// Otherwise (prID nil, orderType 'cost'), the client-supplied values are used as-is after
// validating project_code/warehouse_code against their tables.
func (h *POHandler) resolvePOAutoFields(
	ctx context.Context, prID *int64, orderType string, reqProjectCode *string, reqRequestedBy *int64,
	reqWarehouseCode *string, lines []models.CreatePOLine,
) (projectCode *string, requestedBy *int64, warehouseCode *string, prJobCode *string, prLineCostSubgroup map[int64]*int64, effectiveOrderType string, err error) {
	if prID != nil {
		var prStatus, prOrderType string
		if err := h.db.QueryRow(ctx, `SELECT status, project_code, requested_by, warehouse_code, job_code, order_type FROM purchase_request WHERE id=$1`, *prID).Scan(&prStatus, &projectCode, &requestedBy, &warehouseCode, &prJobCode, &prOrderType); err != nil {
			return nil, nil, nil, nil, nil, "", fiber.NewError(fiber.StatusBadRequest, "PR not found")
		}
		if prStatus != "COMPLETED" {
			return nil, nil, nil, nil, nil, "", fiber.NewError(fiber.StatusBadRequest, "PR must be COMPLETED before creating a PO")
		}

		rows, err := h.db.Query(ctx, `SELECT id, cost_subgroup_id FROM purchase_request_line WHERE pr_id=$1`, *prID)
		if err != nil {
			return nil, nil, nil, nil, nil, "", err
		}
		prLineCostSubgroup = map[int64]*int64{}
		for rows.Next() {
			var lineID int64
			var costSubgroupID *int64
			rows.Scan(&lineID, &costSubgroupID)
			prLineCostSubgroup[lineID] = costSubgroupID
		}
		rows.Close()
		for i, l := range lines {
			if l.PRLineID != nil {
				if _, ok := prLineCostSubgroup[*l.PRLineID]; !ok {
					return nil, nil, nil, nil, nil, "", fiber.NewError(fiber.StatusBadRequest, fmt.Sprintf("lines[%d]: pr_line_id does not belong to pr_id %d", i, *prID))
				}
			}
		}
		return projectCode, requestedBy, warehouseCode, prJobCode, prLineCostSubgroup, prOrderType, nil
	}

	if orderType == "stock" {
		// warehouse_code is derived, not chosen — never trust reqWarehouseCode here.
		if reqProjectCode == nil || strings.TrimSpace(*reqProjectCode) == "" {
			return nil, nil, nil, nil, nil, "", fiber.NewError(fiber.StatusBadRequest, "project_code is required when order_type is 'stock'")
		}
		var stockWarehouseCode *string
		if err := h.db.QueryRow(ctx,
			`SELECT warehouse_code FROM project WHERE project_code=$1`, *reqProjectCode,
		).Scan(&stockWarehouseCode); err != nil {
			if err == pgx.ErrNoRows {
				return nil, nil, nil, nil, nil, "", fiber.NewError(fiber.StatusBadRequest, "โครงการนี้ไม่ใช่โครงการคลังสินค้า กรุณาเลือกโครงการคลังที่ถูกต้อง")
			}
			return nil, nil, nil, nil, nil, "", err
		}
		if stockWarehouseCode == nil || strings.TrimSpace(*stockWarehouseCode) == "" {
			return nil, nil, nil, nil, nil, "", fiber.NewError(fiber.StatusBadRequest, "โครงการนี้ไม่ใช่โครงการคลังสินค้า กรุณาเลือกโครงการคลังที่ถูกต้อง")
		}
		requestedBy = reqRequestedBy
		return reqProjectCode, requestedBy, stockWarehouseCode, nil, nil, orderType, nil
	}

	// A cost PO may be opened without a PR, but it must name the project: IC receives it into that project.
	if orderType == "cost" && (reqProjectCode == nil || strings.TrimSpace(*reqProjectCode) == "") {
		return nil, nil, nil, nil, nil, "", fiber.NewError(fiber.StatusBadRequest, "กรุณาเลือกโครงการ (จำเป็นสำหรับประเภทการสั่งซื้อโครงการ)")
	}

	if reqProjectCode != nil && strings.TrimSpace(*reqProjectCode) != "" {
		var exists bool
		if err := h.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM project WHERE project_code=$1)`, *reqProjectCode).Scan(&exists); err != nil {
			return nil, nil, nil, nil, nil, "", err
		}
		if !exists {
			return nil, nil, nil, nil, nil, "", fiber.NewError(fiber.StatusBadRequest, "invalid project_code")
		}
		projectCode = reqProjectCode
	}
	if reqWarehouseCode != nil && strings.TrimSpace(*reqWarehouseCode) != "" {
		var exists bool
		if err := h.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM warehouse WHERE warehouse_code=$1)`, *reqWarehouseCode).Scan(&exists); err != nil {
			return nil, nil, nil, nil, nil, "", err
		}
		if !exists {
			return nil, nil, nil, nil, nil, "", fiber.NewError(fiber.StatusBadRequest, "invalid warehouse_code")
		}
		warehouseCode = reqWarehouseCode
	}
	requestedBy = reqRequestedBy
	return projectCode, requestedBy, warehouseCode, nil, nil, orderType, nil
}

// resolvePODeptCode decides purchase_order.dept_code. With a PR linked, the PR's department wins
// (client value ignored, same as project_code); a PR without a department, or no PR at all, falls back
// to the client-supplied code, which must exist in departments. Empty -> NULL (department is optional).
func (h *POHandler) resolvePODeptCode(ctx context.Context, prID *int64, reqDept *string) (*string, error) {
	if prID != nil {
		var prDept *string
		if err := h.db.QueryRow(ctx, `SELECT dept_code FROM purchase_request WHERE id=$1`, *prID).Scan(&prDept); err != nil {
			return nil, fiber.NewError(fiber.StatusBadRequest, "PR not found")
		}
		if prDept != nil && strings.TrimSpace(*prDept) != "" {
			v := strings.TrimSpace(*prDept)
			return &v, nil
		}
	}
	if reqDept == nil || strings.TrimSpace(*reqDept) == "" {
		return nil, nil
	}
	v := strings.TrimSpace(*reqDept)
	var exists bool
	if err := h.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM departments WHERE dept_code=$1)`, v).Scan(&exists); err != nil {
		return nil, err
	}
	if !exists {
		return nil, fiber.NewError(fiber.StatusBadRequest, "invalid dept_code")
	}
	return &v, nil
}

// resolveLineCostSubgroupID applies the same precedence pattern as PurchaseOrder.JobCode's
// PR auto-fill: an explicit cost_subgroup_id on the line always wins; otherwise, if the line
// is split from a PR line (pr_line_id set) and prLineCostSubgroup has an entry for it, that
// PR line's cost_subgroup_id is used; otherwise nil (independent line, no auto-fill source).
// Takes the raw fields rather than a whole line struct so it's reusable across CreatePOLine
// (Create/Update/AddLines) and EditApprovedPOLine (EditApprovedPO), which are separate types.
func resolveLineCostSubgroupID(explicitCostSubgroupID, prLineID *int64, prLineCostSubgroup map[int64]*int64) *int64 {
	if explicitCostSubgroupID != nil {
		return explicitCostSubgroupID
	}
	if prLineID != nil {
		if v, ok := prLineCostSubgroup[*prLineID]; ok {
			return v
		}
	}
	return nil
}

// CreatePO godoc
// @Summary      Create purchase order
// @Description  Creates a PO as DRAFT or PENDING_APPROVAL. If pr_id is set, the referenced PR must be COMPLETED and any pr_line_id must belong to it. Line totals and the PO total are always computed server-side. Submitting with status=PENDING_APPROVAL opens a step-1 approval_request. job_code is required overall — if omitted and pr_id is set, it's auto-filled from the source PR's job_code (an explicit job_code in the body always wins). lines[].cost_subgroup_id: an explicit value always wins; if omitted and lines[].pr_line_id is set, it's auto-filled from that PR line's cost_subgroup_id. receiver_name/receiver_phone are optional free text, unvalidated.
// @Description  Submit gate: when the resulting status is PENDING_APPROVAL, every line must have a cost_subgroup_id (after PR-line auto-fill) or the call fails with 400 "กรุณาระบุ Cost Code ให้ครบทุกรายการก่อนส่ง (บรรทัดที่ N, ...)". DRAFT saves are not affected.
// @Description  Head cost codes (cost_subgroup.is_head) are rejected with 400 "Cost Code นี้เป็น Head ไม่สามารถเลือกใช้ได้ …" when the value is NEW or CHANGED vs what the document already stores.
// @Tags         Purchase Order
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Param        body  body      models.CreatePORequest  true  "PO data"
// @Success      201   {object}  fiber.Map
// @Failure      400   {object}  fiber.Map
// @Description  po_no is generated server-side at save time (po_number_counter, inside the create transaction); any po_no in the body is ignored. Response data includes po_id and po_no (PO-YYYYMM-NNNN).
// @Router       /po [post]
func (h *POHandler) Create(c *fiber.Ctx) error {
	claims := middleware.GetClaims(c)
	if claims == nil {
		return fiber.NewError(fiber.StatusUnauthorized, "unauthorized")
	}

	var req models.CreatePORequest
	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid request body")
	}

	if req.SupplierID == 0 {
		return fiber.NewError(fiber.StatusBadRequest, "supplier_id is required")
	}
	if req.LocationText == "" {
		return fiber.NewError(fiber.StatusBadRequest, "location_text is required")
	}
	if len(req.Lines) == 0 {
		return fiber.NewError(fiber.StatusBadRequest, "at least one line required")
	}
	for i, l := range req.Lines {
		if l.MatCode == "" {
			return fiber.NewError(fiber.StatusBadRequest, fmt.Sprintf("lines[%d]: mat_code is required", i))
		}
		if l.QtyOrdered <= 0 {
			return fiber.NewError(fiber.StatusBadRequest, fmt.Sprintf("lines[%d]: qty_ordered must be > 0", i))
		}
		if l.UnitPrice <= 0 {
			return fiber.NewError(fiber.StatusBadRequest, fmt.Sprintf("lines[%d]: unit_price must be > 0", i))
		}
	}
	{
		matCodes := make([]string, len(req.Lines))
		for i, l := range req.Lines {
			matCodes[i] = l.MatCode
		}
		if err := validateMatCodesExist(context.Background(), h.db, matCodes); err != nil {
			return err
		}
	}
	for i, l := range req.Lines {
		if l.CostSubgroupID == nil {
			continue
		}
		var exists bool
		if err := h.db.QueryRow(context.Background(),
			`SELECT EXISTS(SELECT 1 FROM cost_subgroup WHERE id = $1)`, *l.CostSubgroupID,
		).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			return fiber.NewError(fiber.StatusBadRequest, fmt.Sprintf("lines[%d]: cost_subgroup_id %d not found", i, *l.CostSubgroupID))
		}
	}
	if req.ApproverID == nil {
		return fiber.NewError(fiber.StatusBadRequest, "approver_id is required")
	}
	status := req.Status
	if status == "" {
		status = "DRAFT"
	}
	if status != "DRAFT" && status != "PENDING_APPROVAL" {
		return fiber.NewError(fiber.StatusBadRequest, "status must be DRAFT or PENDING_APPROVAL")
	}
	if status == "PENDING_APPROVAL" {
		if err := requireApprovalReady(context.Background(), h.db, "PO", req.ApproverID); err != nil {
			return err
		}
	}
	if req.Currency == "" {
		req.Currency = "THB"
	}

	// Captured before the "" -> "stock" default below, so the mismatch check right after
	// resolvePOAutoFields can tell "client explicitly said stock" apart from "client said
	// nothing" — only the former should be rejected when it conflicts with a linked PR.
	explicitReqOrderType := req.OrderType

	if req.OrderType == "" {
		req.OrderType = "stock"
	}
	if err := validateOrderType(req.OrderType); err != nil {
		return err
	}
	ctx := context.Background()

	// Note: a PR may be linked to more than one active PO — split ordering lets a single
	// PR line be divided across multiple POs/suppliers. reconcilePRLineQty (below, inside
	// the transaction) is what actually prevents over-ordering, at the pr_line_id level.

	var approverExists bool
	if err := h.db.QueryRow(ctx,
		`SELECT EXISTS(SELECT 1 FROM users WHERE id=$1)`, *req.ApproverID,
	).Scan(&approverExists); err != nil {
		return err
	}
	if !approverExists {
		return fiber.NewError(fiber.StatusBadRequest, "approver not found")
	}

	projectCode, requestedBy, warehouseCode, prJobCode, prLineCostSubgroup, effectiveOrderType, err := h.resolvePOAutoFields(ctx, req.PRID, req.OrderType, req.ProjectCode, req.RequestedBy, req.WarehouseCode, req.Lines)
	if err != nil {
		return err
	}
	if err := requirePRsNotUsedByWO(ctx, h.db, 0, req.PRID, poLinePRLineIDs(req.Lines)); err != nil {
		return err
	}
	if req.DeptCode, err = h.resolvePODeptCode(ctx, req.PRID, req.DeptCode); err != nil {
		return err
	}
	{
		ids := make([]*int64, len(req.Lines))
		for i, l := range req.Lines {
			ids[i] = resolveLineCostSubgroupID(l.CostSubgroupID, l.PRLineID, prLineCostSubgroup)
		}
		if err := requireNonHeadCostCodes(ctx, h.db, ids, nil); err != nil {
			return err
		}
	}
	// Submit gate: DRAFT saves stay permissive; PENDING_APPROVAL needs a cost code on every
	// line (after PR-line auto-fill), checked before any write.
	if status == "PENDING_APPROVAL" {
		ids := make([]*int64, len(req.Lines))
		for i, l := range req.Lines {
			ids[i] = resolveLineCostSubgroupID(l.CostSubgroupID, l.PRLineID, prLineCostSubgroup)
		}
		if err := validateLinesHaveCostCode(ids); err != nil {
			return err
		}
	}
	// resolvePOAutoFields already makes order_type authoritative from the linked PR when
	// pr_id is set (same precedence as project_code/warehouse_code/job_code below) — but a
	// client that explicitly chose a conflicting order_type should be told, not silently
	// overridden, since that's exactly the class of bug that let PO-202609-0003 end up
	// order_type='stock' while its linked PR was 'cost' (the write below used to ignore
	// effectiveOrderType and store the raw/defaulted req.OrderType instead).
	if req.PRID != nil && explicitReqOrderType != "" && explicitReqOrderType != effectiveOrderType {
		return fiber.NewError(fiber.StatusBadRequest, fmt.Sprintf("order_type (%s) ไม่ตรงกับ PR ต้นทาง (%s)", explicitReqOrderType, effectiveOrderType))
	}
	req.OrderType = effectiveOrderType
	// warehouse_code is required only when the effective order type is 'stock' —
	// GoodsReceiptHandler.Receive hard-requires it to resolve stock_inventory's location for
	// warehouse-bound purchases, so a stock PO created without one is a receiving dead-end
	// discovered only later. 'cost' (direct project purchases) never touch warehouse stock, so
	// no warehouse_code is expected there — a cost-type linked PR legitimately has none.
	if effectiveOrderType == "stock" && (warehouseCode == nil || strings.TrimSpace(*warehouseCode) == "") {
		if req.PRID != nil {
			return fiber.NewError(fiber.StatusBadRequest, "warehouse_code is required — the linked PR has no warehouse_code set; set warehouse_code on the PR, or provide it directly on this PO")
		}
		return fiber.NewError(fiber.StatusBadRequest, "warehouse_code is required")
	}

	// job_code: explicit request value wins; otherwise fall back to the source PR's job_code.
	// Never silently overwrite a user-supplied value with the PR's.
	jobCode := req.JobCode
	if jobCode == nil || strings.TrimSpace(*jobCode) == "" {
		jobCode = prJobCode
	}
	if (jobCode == nil || strings.TrimSpace(*jobCode) == "") && IsAssetOrOfficeType(effectiveOrderType) {
		def := DefaultAssetJobCode
		jobCode = &def
	}
	if jobCode == nil || strings.TrimSpace(*jobCode) == "" {
		return fiber.NewError(fiber.StatusBadRequest, "job_code is required (provide it explicitly or link a pr_id with a job_code set)")
	}
	// When linked to a PR, prJobCode was already validated against that PR's project at PR
	// create/edit time, so this is mostly a no-op guard there; it matters for the client-
	// override path with no pr_id, where an explicit job_code + project_code combination has
	// never been checked against project.job_codes[] before.
	// Asset/office types: only the fixed 12-value list applies, not project.job_codes[].
	if IsAssetOrOfficeType(effectiveOrderType) {
		if err := ValidateAssetJobCode(*jobCode); err != nil {
			return err
		}
	} else if err := validateJobCodeForProject(ctx, h.db, *jobCode, projectCode); err != nil {
		return err
	}

	// po_no is generated inside createPOTx (po_number_counter, monthly reset, same transaction as
	// the INSERT); any client-sent po_no is ignored.
	poID, poNo, approvalID, totalAmount, vatAmount, netAmount, err := h.createPOTx(ctx, claims.UserID, req, status, warehouseCode, projectCode, jobCode, requestedBy, prLineCostSubgroup)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" && strings.Contains(pgErr.ConstraintName, "po_no") {
			return fiber.NewError(fiber.StatusConflict, "เลขที่เอกสาร PO ซ้ำ กรุณาลองบันทึกอีกครั้ง")
		}
		return err
	}

	data := fiber.Map{
		"po_id": poID, "po_no": poNo, "status": status,
		"total_amount": totalAmount, "vat_amount": vatAmount, "net_amount": netAmount,
	}
	if approvalID != nil {
		data["approval_request_id"] = *approvalID
	}
	return c.Status(fiber.StatusCreated).JSON(fiber.Map{"success": true, "data": data})
}

// createPOTx runs one attempt of the PO header+lines+status-log+approval-request+attachments
// insert inside its own transaction, generating a fresh po_no on each call. Returns the pgconn
// duplicate-key error unwrapped so the caller can decide whether to retry.
func (h *POHandler) createPOTx(ctx context.Context, userID int64, req models.CreatePORequest, status string, warehouseCode, projectCode, jobCode *string, requestedBy *int64, prLineCostSubgroup map[int64]*int64) (poID int64, poNo string, approvalID *int64, totalAmount, vatAmount, netAmount float64, err error) {
	tx, err := h.db.Begin(ctx)
	if err != nil {
		return 0, "", nil, 0, 0, 0, err
	}
	defer tx.Rollback(ctx)

	// po_no is generated HERE, inside the same transaction as the purchase_order INSERT, and any
	// client-sent req.PONo is ignored. The counter row is locked until commit, so there is no gap
	// between "get number" and "use number", and a rolled-back create doesn't consume a number.
	// The exists-check (max 20 attempts) is a safety net against the counter lagging behind po_no
	// values inserted outside this flow.
	now := bangkokNow()
	for attempt := 0; attempt < 20; attempt++ {
		seq, err := nextMonthlyNumber(ctx, tx, "po_number_counter", now)
		if err != nil {
			return 0, "", nil, 0, 0, 0, err
		}
		poNo = formatPONo(now, seq)
		var taken bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM purchase_order WHERE po_no = $1)`, poNo).Scan(&taken); err != nil {
			return 0, "", nil, 0, 0, 0, err
		}
		if !taken {
			break
		}
		poNo = ""
	}
	if poNo == "" {
		return 0, "", nil, 0, 0, 0, fiber.NewError(fiber.StatusInternalServerError, "could not allocate a free po_no")
	}

	useDiscount := req.UseDiscount != nil && *req.UseDiscount
	useVAT := req.UseVAT != nil && *req.UseVAT
	useWHT := req.UseWHT != nil && *req.UseWHT
	discountType := "pct"
	if req.DiscountType != nil && *req.DiscountType != "" {
		discountType = *req.DiscountType
	}

	// Totals and per-line discount/VAT/WHT are always computed server-side, never
	// trusted from the request — only the use_discount/discount_type/use_vat/use_wht
	// flags and per-line discount/wht_rate inputs come from the client.
	calcIn := make([]poCalcLine, len(req.Lines))
	for i, l := range req.Lines {
		calcIn[i] = poCalcLine{Qty: l.QtyOrdered, UnitPrice: l.UnitPrice, Discount: l.Discount, Discount2: l.Discount2, Discount3: l.Discount3, DiscType: l.DiscType, WhtRate: l.WhtRate}
	}
	special := specialDiscFromReq(req.SpecialDiscountType, req.SpecialDiscountValue, req.SpecialDiscountAvg)
	calcs, tot, err := calcPOLines(calcIn, useDiscount, useVAT, useWHT, special)
	if err != nil {
		return 0, "", nil, 0, 0, 0, err
	}
	vatManual, err := applyManualVAT(&tot, useVAT, req.VATAmountManual)
	if err != nil {
		return 0, "", nil, 0, 0, 0, err
	}
	totalAmount, vatAmount, netAmount = tot.total, tot.vat, tot.net
	discountAmount, whtAmount := tot.discount, tot.wht

	err = tx.QueryRow(ctx, `
		INSERT INTO purchase_order
		  (po_no, po_date, supplier_id, pr_id, rfq_id, location_text, warehouse_code, project_code, requested_by, approver_id, ref, currency,
		   total_amount, vat_amount, net_amount, expected_date,
		   use_discount, discount_type, discount_amount, use_vat, use_wht, wht_amount,
		   status, order_type, job_code, payment_terms, remarks, receiver_name, receiver_phone, created_by, dept_code,
		   special_discount_type, special_discount_value, special_discount_avg, special_discount_amount, step_discount_amount, vat_amount_manual,
		   is_advance_payment, advance_payment_note)
		VALUES ($1,CURRENT_DATE,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21,$22,$23,$24,$25,$26,$27,$28,$29,$30,
		        $31,$32,$33,$34,$35,$36,COALESCE($37::boolean,false),CASE WHEN $37::boolean THEN $38::text END)
		RETURNING id`,
		poNo, req.SupplierID, req.PRID, req.RFQID, req.LocationText, warehouseCode, projectCode, requestedBy, req.ApproverID, req.Ref, req.Currency,
		totalAmount, vatAmount, netAmount, req.ExpectedDate,
		useDiscount, discountType, discountAmount, useVAT, useWHT, whtAmount,
		status, req.OrderType, *jobCode, req.PaymentTerms, req.Remarks, req.ReceiverName, req.ReceiverPhone, userID, req.DeptCode,
		special.Type, special.Value, special.Avg, tot.special, tot.step, vatManual,
		req.IsAdvancePayment, req.AdvancePaymentNote,
	).Scan(&poID)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) {
			if pgErr.Code == "23505" {
				return 0, "", nil, 0, 0, 0, pgErr
			}
			if pgErr.Code == "23503" {
				detail := "invalid supplier_id, pr_id, rfq_id, warehouse_code or project_code"
				if pgErr.ConstraintName != "" {
					detail += " (constraint: " + pgErr.ConstraintName + ")"
				}
				return 0, "", nil, 0, 0, 0, fiber.NewError(fiber.StatusBadRequest, detail)
			}
		}
		return 0, "", nil, 0, 0, 0, fiber.NewError(fiber.StatusInternalServerError, "failed to create PO: "+err.Error())
	}

	for i, line := range req.Lines {
		desc, err := normalizeDescription(line.Description)
		if err != nil {
			return 0, "", nil, 0, 0, 0, err
		}
		lc := calcs[i]
		costSubgroupID := resolveLineCostSubgroupID(line.CostSubgroupID, line.PRLineID, prLineCostSubgroup)
		if IsAssetOrOfficeType(req.OrderType) {
			if err := requireOHCostSubgroup(ctx, tx, costSubgroupID, fmt.Sprintf("lines[%d]", i)); err != nil {
				return 0, "", nil, 0, 0, 0, err
			}
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO purchase_order_line
			  (po_id, line_no, mat_code, pr_line_id, qty_ordered, unit_price, disc_type,
			   discount, line_discount, line_vat, line_wht, line_net, wht_rate,
			   description, remarks, status, cost_subgroup_id, special_disc_alloc, discount2, step_disc_amt, discount3)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,'OPEN',$16,$17,$18,$19,$20)`,
			poID, i+1, line.MatCode, line.PRLineID, line.QtyOrdered, line.UnitPrice, lc.discType,
			line.Discount, lc.discAmt, lc.vatAmt, lc.whtAmt, lc.net, line.WhtRate,
			desc, line.Remarks, costSubgroupID, lc.specialAlloc, line.Discount2, lc.stepAmt, line.Discount3,
		); err != nil {
			if pgErr, ok := err.(*pgconn.PgError); ok && pgErr.Code == "23503" {
				return 0, "", nil, 0, 0, 0, fiber.NewError(fiber.StatusBadRequest, fmt.Sprintf("lines[%d]: invalid mat_code or pr_line_id", i))
			}
			return 0, "", nil, 0, 0, 0, fiber.NewError(fiber.StatusInternalServerError, "line insert error: "+err.Error())
		}
	}

	{
		newRefs := make([]poLinePRRef, 0, len(req.Lines))
		for _, l := range req.Lines {
			if l.PRLineID != nil {
				newRefs = append(newRefs, poLinePRRef{PRLineID: l.PRLineID, Qty: l.QtyOrdered})
			}
		}
		if err := reconcilePRLineQty(ctx, tx, nil, newRefs); err != nil {
			return 0, "", nil, 0, 0, 0, err
		}
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO po_status_log (po_id, from_status, to_status, changed_by, remarks)
		VALUES ($1,NULL,$2,$3,'PO created')`, poID, status, userID,
	); err != nil {
		return 0, "", nil, 0, 0, 0, fiber.NewError(fiber.StatusInternalServerError, "status log error: "+err.Error())
	}

	// Submitting straight to PENDING_APPROVAL opens the step-1 approval request.
	if status == "PENDING_APPROVAL" {
		var id int64
		if err := tx.QueryRow(ctx, `
			INSERT INTO approval_request (doc_type, doc_id, doc_no, step_no, requested_by, assigned_to, status, amount)
			VALUES ('PO',$1,$2,1,$3,$4,'PENDING',$5)
			RETURNING id`, poID, poNo, userID, req.ApproverID, totalAmount,
		).Scan(&id); err != nil {
			log.Printf("po create approval_request po=%d: %v", poID, err)
			return 0, "", nil, 0, 0, 0, fiber.NewError(fiber.StatusInternalServerError, "ไม่สามารถสร้างคำขออนุมัติได้ กรุณาลองใหม่อีกครั้ง")
		}
		approvalID = &id
	}

	// Copy PR attachments onto the new PO — same physical file on disk, a second
	// reference row so PO detail can show them without touching pr_attachment.
	if req.PRID != nil {
		if _, err := tx.Exec(ctx, `
			INSERT INTO po_attachment (po_id, file_name, file_path, file_size, file_type, uploaded_by, uploaded_at, source_pr_attachment_id)
			SELECT $1, file_name, file_path, file_size, file_type, uploaded_by, uploaded_at, id
			FROM pr_attachment WHERE pr_id = $2`, poID, *req.PRID,
		); err != nil {
			return 0, "", nil, 0, 0, 0, fiber.NewError(fiber.StatusInternalServerError, "failed to copy PR attachments: "+err.Error())
		}
	}

	auditData, _ := json.Marshal(fiber.Map{
		"po_no": poNo, "status": status, "supplier_id": req.SupplierID,
		"pr_id": req.PRID, "total_amount": totalAmount,
	})
	if _, err := tx.Exec(ctx, `
		INSERT INTO erp_audit_log (table_name, record_id, action, changed_by, new_data)
		VALUES ('purchase_order',$1,'INSERT',$2,$3)`, poID, userID, auditData,
	); err != nil {
		return 0, "", nil, 0, 0, 0, fiber.NewError(fiber.StatusInternalServerError, "audit log error: "+err.Error())
	}

	if err := requirePendingWithinLimit(ctx, tx, "PO", poID); err != nil {
		return 0, "", nil, 0, 0, 0, err
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, "", nil, 0, 0, 0, err
	}

	return poID, poNo, approvalID, totalAmount, vatAmount, netAmount, nil
}

// sqlPRLineRemainingExpr is THE definition of a PR line's remaining orderable qty:
// qty_requested - qty_reserved - qty_ordered. qty_to_order is deliberately NOT used — it is not
// populated on legacy PRs (0 even though nothing was reserved). Used by the picker, the drawer,
// GET /pr has_remaining and (as qty_requested - qty_reserved) by reconcilePRLineQty. Shared by the line picker
// (GetPRLinesForPO, alias prl) and the PR picker (GET /pr?available_for_po=true and
// GET /po/available-prs, via sqlPRHasOrderableLine) so the two can never disagree.
const sqlPRLineRemainingExpr = `(prl.qty_requested - COALESCE(prl.qty_reserved, 0) - COALESCE(prl.qty_ordered, 0))`

// sqlPRLineRemaining is the boolean form of sqlPRLineRemainingExpr (alias prl).
const sqlPRLineRemaining = sqlPRLineRemainingExpr + ` > 0`

// sqlPRHasOrderableLine is a boolean expression over a purchase_request aliased `pr`.
const sqlPRHasOrderableLine = `EXISTS (
	SELECT 1 FROM purchase_request_line prl
	WHERE prl.pr_id = pr.id AND ` + sqlPRLineRemaining + `
)`

// sqlPRPickerStatuses: statuses a PR may be in and still be offered to the PO-create pickers.
const sqlPRPickerStatuses = `pr.status IN ('COMPLETED','PARTIALLY_FILLED')`

// sqlPRNotUsedByWO excludes a PR that a live work order was opened from (work_order.pr_id). A CANCELLED / REJECTED WO
// frees the PR again — the same rule sqlWOEligiblePR applies from the WO side, so a PR is offered to either a PO or
// a WO, never both. Boolean expression over a purchase_request aliased `pr`.
const sqlPRNotUsedByWO = `NOT EXISTS (
	SELECT 1 FROM work_order w
	WHERE w.pr_id = pr.id AND w.status NOT IN ('CANCELLED','REJECTED')
)`

// requirePRsNotUsedByWO is the write-side guard of sqlPRNotUsedByWO: 400 when a PR this PO is about to take (by header
// pr_id or by a line's pr_line_id) was opened as a live work order. PRs this PO already takes are skipped, so a PO
// made before this rule stays editable. poID is 0 on create.
func requirePRsNotUsedByWO(ctx context.Context, q pgQuerier, poID int64, prID *int64, prLineIDs []int64) error {
	rows, err := q.Query(ctx, `
		SELECT pr.pr_no, w.wo_no
		FROM purchase_request pr
		JOIN work_order w ON w.pr_id = pr.id AND w.status NOT IN ('CANCELLED','REJECTED')
		WHERE (pr.id = $2 OR pr.id IN (SELECT pr_id FROM purchase_request_line WHERE id = ANY($3)))
		  AND NOT EXISTS (SELECT 1 FROM purchase_order o WHERE o.id = $1 AND o.pr_id = pr.id)
		  AND NOT EXISTS (SELECT 1 FROM purchase_order_line l JOIN purchase_request_line rl ON rl.id = l.pr_line_id
		                  WHERE l.po_id = $1 AND rl.pr_id = pr.id)
		LIMIT 1`, poID, prID, prLineIDs)
	if err != nil {
		return err
	}
	defer rows.Close()
	if rows.Next() {
		var prNo, woNo string
		if err := rows.Scan(&prNo, &woNo); err != nil {
			return err
		}
		return fiber.NewError(fiber.StatusBadRequest, fmt.Sprintf("%s ถูกนำไปเปิดหนังสือสั่งจ้าง %s แล้ว จึงเปิดใบสั่งซื้อไม่ได้", prNo, woNo))
	}
	return rows.Err()
}

// poLinePRLineIDs lists the pr_line_id of the payload lines that have one.
func poLinePRLineIDs(lines []models.CreatePOLine) []int64 {
	ids := []int64{}
	for _, l := range lines {
		if l.PRLineID != nil {
			ids = append(ids, *l.PRLineID)
		}
	}
	return ids
}

// GetAvailablePRs godoc
// @Summary      List PRs eligible to be linked to a new PO
// @Description  Each row also carries project_code and project_name (LEFT JOIN project; null when the PR has no project) and memo_id/memo_no (project Memo) or memo_pd_id/memo_pd_no (Memo PD, Production) — null when the PR has none. Returns COMPLETED and PARTIALLY_FILLED PRs that still have at least one line with remaining (qty_requested - qty_reserved - qty_ordered) > 0 — same rule as GET /po/pr-lines/{pr_id}. A PR can appear here even if it already has an active PO — split ordering lets the same PR line be divided across multiple POs/suppliers as long as some quantity is left; see GET /po/pr-lines/{pr_id} for the per-line remaining breakdown.
// @Tags         Purchase Order
// @Security     BearerAuth
// @Produce      json
// @Success      200  {object}  fiber.Map
// @Router       /po/available-prs [get]
func (h *POHandler) GetAvailablePRs(c *fiber.Ctx) error {
	// Only PRs the caller may open: same project / warehouse scope as the PR list (own PRs stay).
	scope, args := "", []any{}
	if uid := searchUserID(c); uid != 0 {
		scope, args = ` AND `+projectScopeCore("$1", "pr.project_code", "pr.requested_by = $1", false, false), []any{uid}
	}
	rows, err := h.db.Query(context.Background(), `
		SELECT
		    pr.id,
		    pr.pr_no,
		    pr.status,
		    pr.requested_by,
		    u.full_name AS requested_by_name,
		    pr.created_at,
		    NULLIF(pr.project_code, '') AS project_code,
		    NULLIF(p.project_name, '') AS project_name,
		    pr.memo_id, m.memo_no, pr.memo_pd_id, mp.memo_pd_no
		FROM purchase_request pr
		LEFT JOIN users u ON u.id = pr.requested_by
		LEFT JOIN project p ON p.project_code = pr.project_code
		LEFT JOIN memo m ON m.id = pr.memo_id
		LEFT JOIN memo_pd mp ON mp.id = pr.memo_pd_id
		WHERE `+sqlPRPickerStatuses+` AND pr.deleted_at IS NULL
		  AND `+sqlPRHasOrderableLine+`
		  AND `+sqlPRNotUsedByWO+scope+`
		ORDER BY pr.created_at DESC`, args...)
	if err != nil {
		return err
	}
	defer rows.Close()

	type AvailablePR struct {
		PRID            int64     `json:"pr_id"`
		PRNo            string    `json:"pr_no"`
		Status          string    `json:"status"`
		RequestedBy     *int64    `json:"requested_by,omitempty"`
		RequestedByName *string   `json:"requested_by_name,omitempty"`
		CreatedAt       time.Time `json:"created_at"`
		ProjectCode     *string   `json:"project_code"` // null for PRs without a project (e.g. OH order types)
		ProjectName     *string   `json:"project_name"`
		MemoID          *int64    `json:"memo_id"`    // PR opened from a project Memo
		MemoNo          *string   `json:"memo_no"`
		MemoPDID        *int64    `json:"memo_pd_id"` // PR opened from a Memo PD (Production)
		MemoPDNo        *string   `json:"memo_pd_no"`
	}

	items := []AvailablePR{}
	for rows.Next() {
		var r AvailablePR
		if err := rows.Scan(&r.PRID, &r.PRNo, &r.Status, &r.RequestedBy, &r.RequestedByName, &r.CreatedAt, &r.ProjectCode, &r.ProjectName,
			&r.MemoID, &r.MemoNo, &r.MemoPDID, &r.MemoPDNo); err != nil {
			return err
		}
		items = append(items, r)
	}

	return c.JSON(fiber.Map{"success": true, "data": items})
}

// GetPRLinesForPO godoc
// @Summary      List a PR's lines that can still be ordered
// @Description  Feeds the "pull lines from PR" picker on the PO-create page. Returns only lines with remaining = qty_requested - qty_reserved - qty_ordered > 0; fully ordered lines are NOT returned. qty_ordered is the accumulated qty across all non-cancelled POs (cancelling/deleting a PO gives its qty back, so the line reappears). Does not read qty_to_order — POST /po validation (reconcilePRLineQty) and the PR status recompute use the same remaining expression. Returns 400 if the PR is CANCELLED and 404 if it does not exist.
// @Tags         Purchase Order
// @Security     BearerAuth
// @Produce      json
// @Param        pr_id  path  int  true  "PR ID"
// @Success      200    {object}  fiber.Map
// @Failure      400    {object}  fiber.Map
// @Failure      404    {object}  fiber.Map
// @Router       /po/pr-lines/{pr_id} [get]
func (h *POHandler) GetPRLinesForPO(c *fiber.Ctx) error {
	prID, err := strconv.ParseInt(c.Params("pr_id"), 10, 64)
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid pr_id")
	}

	ctx := context.Background()
	var prStatus string
	if err := h.db.QueryRow(ctx,
		`SELECT status FROM purchase_request WHERE id = $1 AND deleted_at IS NULL`, prID,
	).Scan(&prStatus); err != nil {
		return fiber.NewError(fiber.StatusNotFound, "PR not found")
	}
	if prStatus == "CANCELLED" {
		return fiber.NewError(fiber.StatusBadRequest, "PR is CANCELLED, cannot pull lines from it")
	}

	rows, err := h.db.Query(ctx, `
		SELECT prl.id, prl.pr_id, prl.line_no, prl.mat_code, mn.mat_name,
		       prl.qty_requested, prl.qty_reserved, prl.qty_to_order, prl.qty_ordered,
		       `+sqlPRLineRemainingExpr+` AS remaining, prl.status, prl.remarks
		FROM purchase_request_line prl
		LEFT JOIN material_code mc ON mc.mat_code = prl.mat_code
		LEFT JOIN mat_name mn ON mn.id = mc.mat_name_id
		WHERE prl.pr_id = $1
		  AND `+sqlPRLineRemaining+`
		ORDER BY prl.line_no`, prID)
	if err != nil {
		return err
	}
	defer rows.Close()

	type PRLineAvailable struct {
		ID           int64   `json:"id"`
		PRID         int64   `json:"pr_id"`
		LineNo       int     `json:"line_no"`
		MatCode      string  `json:"mat_code"`
		MatName      *string `json:"mat_name,omitempty"`
		QtyRequested float64 `json:"qty_requested"`
		QtyReserved  float64 `json:"qty_reserved"`
		QtyToOrder   float64 `json:"qty_to_order"`
		QtyOrdered   float64 `json:"qty_ordered"`
		Remaining    float64 `json:"remaining"`
		Status       string  `json:"status"`
		Remarks      *string `json:"remarks,omitempty"`
	}

	items := []PRLineAvailable{}
	for rows.Next() {
		var r PRLineAvailable
		if err := rows.Scan(&r.ID, &r.PRID, &r.LineNo, &r.MatCode, &r.MatName,
			&r.QtyRequested, &r.QtyReserved, &r.QtyToOrder, &r.QtyOrdered, &r.Remaining, &r.Status, &r.Remarks); err != nil {
			return err
		}
		items = append(items, r)
	}

	return c.JSON(fiber.Map{"success": true, "data": items})
}

// UpdatePO godoc
// @Summary      Update a DRAFT purchase order
// @Description  Replaces header fields and all lines of a PO that is still in DRAFT status. Not usable once the PO has left DRAFT (use PUT /po/{id}/edit-approved for APPROVED POs; other statuses cannot be edited). Line totals and the PO total are always recomputed server-side. Same pr_id/project_code/requested_by/warehouse_code auto-fill rules as POST /po. job_code: omit to keep the PO's current value; an explicit value (or the linked PR's job_code, if pr_id is (re)sent) always overrides it. lines[].cost_subgroup_id: same precedence as POST /po — an explicit value always wins over the auto-fill from lines[].pr_line_id. receiver_name/receiver_phone are optional free text, unvalidated.
// @Description  Submit gate: when the resulting status is PENDING_APPROVAL, every line must have a cost_subgroup_id (after PR-line auto-fill) or the call fails with 400 "กรุณาระบุ Cost Code ให้ครบทุกรายการก่อนส่ง (บรรทัดที่ N, ...)". DRAFT saves are not affected.
// @Description  Head cost codes (cost_subgroup.is_head) are rejected with 400 "Cost Code นี้เป็น Head ไม่สามารถเลือกใช้ได้ …" when the value is NEW or CHANGED vs what the document already stores.
// @Tags         Purchase Order
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Param        id    path  int                     true  "PO ID"
// @Param        body  body  models.CreatePORequest  true  "PO data"
// @Success      200   {object}  fiber.Map
// @Failure      400   {object}  fiber.Map
// @Failure      404   {object}  fiber.Map
// @Router       /po/{id} [put]
func (h *POHandler) Update(c *fiber.Ctx) error {
	claims := middleware.GetClaims(c)
	if claims == nil {
		return fiber.NewError(fiber.StatusUnauthorized, "unauthorized")
	}

	poID, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid PO id")
	}

	var req models.CreatePORequest
	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid request body")
	}

	if req.SupplierID == 0 {
		return fiber.NewError(fiber.StatusBadRequest, "supplier_id is required")
	}
	if req.LocationText == "" {
		return fiber.NewError(fiber.StatusBadRequest, "location_text is required")
	}
	if len(req.Lines) == 0 {
		return fiber.NewError(fiber.StatusBadRequest, "at least one line required")
	}
	for i, l := range req.Lines {
		if l.MatCode == "" {
			return fiber.NewError(fiber.StatusBadRequest, fmt.Sprintf("lines[%d]: mat_code is required", i))
		}
		if l.QtyOrdered <= 0 {
			return fiber.NewError(fiber.StatusBadRequest, fmt.Sprintf("lines[%d]: qty_ordered must be > 0", i))
		}
		if l.UnitPrice <= 0 {
			return fiber.NewError(fiber.StatusBadRequest, fmt.Sprintf("lines[%d]: unit_price must be > 0", i))
		}
	}
	{
		matCodes := make([]string, len(req.Lines))
		for i, l := range req.Lines {
			matCodes[i] = l.MatCode
		}
		if err := validateMatCodesExist(context.Background(), h.db, matCodes); err != nil {
			return err
		}
	}
	for i, l := range req.Lines {
		if l.CostSubgroupID == nil {
			continue
		}
		var exists bool
		if err := h.db.QueryRow(context.Background(),
			`SELECT EXISTS(SELECT 1 FROM cost_subgroup WHERE id = $1)`, *l.CostSubgroupID,
		).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			return fiber.NewError(fiber.StatusBadRequest, fmt.Sprintf("lines[%d]: cost_subgroup_id %d not found", i, *l.CostSubgroupID))
		}
	}
	if req.ApproverID == nil {
		return fiber.NewError(fiber.StatusBadRequest, "approver_id is required")
	}
	if req.Currency == "" {
		req.Currency = "THB"
	}

	ctx := context.Background()

	var approverExists bool
	if err := h.db.QueryRow(ctx,
		`SELECT EXISTS(SELECT 1 FROM users WHERE id=$1)`, *req.ApproverID,
	).Scan(&approverExists); err != nil {
		return err
	}
	if !approverExists {
		return fiber.NewError(fiber.StatusBadRequest, "approver not found")
	}

	var currentStatus, currentOrderType, currentJobCode string
	if err := h.db.QueryRow(ctx, `SELECT status, order_type, job_code FROM purchase_order WHERE id=$1`, poID).Scan(&currentStatus, &currentOrderType, &currentJobCode); err != nil {
		return fiber.NewError(fiber.StatusNotFound, "PO not found")
	}
	if currentStatus != "DRAFT" && currentStatus != "PENDING_APPROVAL" && currentStatus != "REJECTED" {
		detail := fmt.Sprintf("PO must be DRAFT, PENDING_APPROVAL or REJECTED to use this endpoint (current status: %s)", currentStatus)
		if currentStatus == "APPROVED" {
			detail += " — use PUT /po/{id}/edit-approved instead"
		}
		return fiber.NewError(fiber.StatusBadRequest, detail)
	}
	// a PO that was approved before (it has edit-approved history) stays on the #R path even after a rejection:
	// it must never fall back to DRAFT, where it could be deleted
	if currentStatus == "REJECTED" {
		var wasApproved bool
		if err := h.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM po_edit_log WHERE po_id=$1)`, poID).Scan(&wasApproved); err != nil {
			return err
		}
		if wasApproved {
			return fiber.NewError(fiber.StatusBadRequest, "ใบสั่งซื้อนี้เคยอนุมัติแล้ว ให้แก้ไขผ่านการแก้ไขหลังอนุมัติ (ต้องระบุเหตุผล)")
		}
	}

	// Default to the PO's current status, not a hardcoded "DRAFT" — otherwise editing a
	// PENDING_APPROVAL PO without the client explicitly re-sending status would silently
	// downgrade it back to DRAFT. Editing while PENDING_APPROVAL is meant to leave status
	// untouched (see status-log/approval_request guards below, which key off newStatus ==
	// currentStatus to avoid re-logging/re-opening an approval that's already in flight).
	newStatus := req.Status
	if newStatus == "" {
		newStatus = currentStatus
		if currentStatus == "REJECTED" {
			newStatus = "DRAFT" // saving a rejected PO without submitting turns it back into a draft
		}
	}
	if newStatus != "DRAFT" && newStatus != "PENDING_APPROVAL" {
		return fiber.NewError(fiber.StatusBadRequest, "status must be DRAFT or PENDING_APPROVAL")
	}
	if newStatus == "PENDING_APPROVAL" && currentStatus != "PENDING_APPROVAL" {
		if err := requireApprovalReady(ctx, h.db, "PO", req.ApproverID); err != nil {
			return err
		}
	}

	// Captured before the "" -> currentOrderType fallback below, so the mismatch check right
	// after resolvePOAutoFields can tell "client explicitly said X" apart from "client left
	// order_type out of this update" — only the former should be rejected on conflict.
	explicitReqOrderType := req.OrderType

	orderType := req.OrderType
	if orderType == "" {
		orderType = currentOrderType
	}
	if err := validateOrderType(orderType); err != nil {
		return err
	}
	projectCode, requestedBy, warehouseCode, prJobCode, prLineCostSubgroup, effectiveOrderType, err := h.resolvePOAutoFields(ctx, req.PRID, orderType, req.ProjectCode, req.RequestedBy, req.WarehouseCode, req.Lines)
	if err != nil {
		return err
	}
	if err := requirePRsNotUsedByWO(ctx, h.db, poID, req.PRID, poLinePRLineIDs(req.Lines)); err != nil {
		return err
	}
	deptCode, err := h.resolvePODeptCode(ctx, req.PRID, req.DeptCode)
	if err != nil {
		return err
	}
	{
		stored, err := storedCostSubgroupIDs(ctx, h.db, "purchase_order_line", poID)
		if err != nil {
			return err
		}
		ids := make([]*int64, len(req.Lines))
		for i, l := range req.Lines {
			ids[i] = resolveLineCostSubgroupID(l.CostSubgroupID, l.PRLineID, prLineCostSubgroup)
		}
		if err := requireNonHeadCostCodes(ctx, h.db, ids, stored); err != nil {
			return err
		}
	}
	// Submit gate (same as Create): PENDING_APPROVAL needs a cost code on every line.
	if newStatus == "PENDING_APPROVAL" {
		ids := make([]*int64, len(req.Lines))
		for i, l := range req.Lines {
			ids[i] = resolveLineCostSubgroupID(l.CostSubgroupID, l.PRLineID, prLineCostSubgroup)
		}
		if err := validateLinesHaveCostCode(ids); err != nil {
			return err
		}
	}
	// Same authoritative-from-PR precedence and explicit-conflict rejection as Create — see
	// the comment there. This was previously discarded (`_`) and the UPDATE below wrote the
	// pre-resolution `orderType` instead of the PR-derived value, the same class of bug that
	// let PO-202609-0003 drift from its linked PR's order_type.
	if req.PRID != nil && explicitReqOrderType != "" && explicitReqOrderType != effectiveOrderType {
		return fiber.NewError(fiber.StatusBadRequest, fmt.Sprintf("order_type (%s) ไม่ตรงกับ PR ต้นทาง (%s)", explicitReqOrderType, effectiveOrderType))
	}
	orderType = effectiveOrderType

	// job_code: explicit request value wins; otherwise the source PR's job_code (if
	// pr_id was (re)sent); otherwise the PO's current value — Update never requires
	// re-sending job_code just to leave it unchanged.
	jobCode := req.JobCode
	if jobCode == nil || strings.TrimSpace(*jobCode) == "" {
		jobCode = prJobCode
	}
	if jobCode == nil || strings.TrimSpace(*jobCode) == "" {
		jobCode = &currentJobCode
	}
	if jobCode == nil || strings.TrimSpace(*jobCode) == "" {
		return fiber.NewError(fiber.StatusBadRequest, "job_code is required")
	}
	// Same project-aware guard as Create — mostly a no-op when inherited from a PR (already
	// validated there), matters for the explicit job_code + project_code override path.
	// Asset/office types: only the fixed 12-value list applies, not project.job_codes[].
	if IsAssetOrOfficeType(orderType) {
		if err := ValidateAssetJobCode(*jobCode); err != nil {
			return err
		}
	} else if err := validateJobCodeForProject(ctx, h.db, *jobCode, projectCode); err != nil {
		return err
	}

	tx, err := h.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	// Totals and per-line discount/VAT/WHT are always computed server-side, never
	// trusted from the request — only the use_discount/discount_type/use_vat/use_wht
	// flags and per-line discount/wht_rate inputs come from the client. Mirrors
	// Create's calculation exactly; Update previously hardcoded a flat 7% VAT here
	// and dropped discount/wht_rate from the line re-insert below entirely, which
	// silently reset a DRAFT's tax/discount panel settings back to defaults on
	// every save-after-the-first.
	useDiscount := req.UseDiscount != nil && *req.UseDiscount
	useVAT := req.UseVAT != nil && *req.UseVAT
	useWHT := req.UseWHT != nil && *req.UseWHT
	discountType := "pct"
	if req.DiscountType != nil && *req.DiscountType != "" {
		discountType = *req.DiscountType
	}

	calcIn := make([]poCalcLine, len(req.Lines))
	for i, l := range req.Lines {
		calcIn[i] = poCalcLine{Qty: l.QtyOrdered, UnitPrice: l.UnitPrice, Discount: l.Discount, Discount2: l.Discount2, Discount3: l.Discount3, DiscType: l.DiscType, WhtRate: l.WhtRate}
	}
	special := specialDiscFromReq(req.SpecialDiscountType, req.SpecialDiscountValue, req.SpecialDiscountAvg)
	calcs, tot, calcErr := calcPOLines(calcIn, useDiscount, useVAT, useWHT, special)
	if calcErr != nil {
		return calcErr
	}
	vatManual, calcErr := applyManualVAT(&tot, useVAT, req.VATAmountManual)
	if calcErr != nil {
		return calcErr
	}
	totalAmount, discountAmount, whtAmount := tot.total, tot.discount, tot.wht
	vatAmount, netAmount := tot.vat, tot.net

	if _, err := tx.Exec(ctx, `
		UPDATE purchase_order SET
		    supplier_id=$1, pr_id=$2, rfq_id=$3, location_text=$4, warehouse_code=COALESCE($5, warehouse_code), project_code=$6, requested_by=$7, approver_id=$8, ref=$9,
		    currency=$10, expected_date=$11, payment_terms=$12, remarks=$13,
		    total_amount=$14, vat_amount=$15, net_amount=$16, status=$17,
		    use_discount=$18, discount_type=$19, discount_amount=$20, use_vat=$21, use_wht=$22, wht_amount=$23,
		    order_type=$24, job_code=$25, receiver_name=$26, receiver_phone=$27,
		    dept_code=$30,
		    special_discount_type=$31, special_discount_value=$32, special_discount_avg=$33, special_discount_amount=$34, step_discount_amount=$35,
		    vat_amount_manual=$36,
		    is_advance_payment=COALESCE($37::boolean, is_advance_payment),
		    advance_payment_note=CASE WHEN $37::boolean IS NULL THEN advance_payment_note WHEN $37::boolean THEN $38::text END,
		    updated_at=NOW(), updated_by=$28, last_edited_at=NOW(), last_edited_by=$28
		WHERE id=$29`,
		req.SupplierID, req.PRID, req.RFQID, req.LocationText, warehouseCode, projectCode, requestedBy, req.ApproverID, req.Ref,
		req.Currency, req.ExpectedDate, req.PaymentTerms, req.Remarks,
		totalAmount, vatAmount, netAmount, newStatus,
		useDiscount, discountType, discountAmount, useVAT, useWHT, whtAmount,
		orderType, *jobCode, req.ReceiverName, req.ReceiverPhone,
		claims.UserID, poID, deptCode,
		special.Type, special.Value, special.Avg, tot.special, tot.step, vatManual,
		req.IsAdvancePayment, req.AdvancePaymentNote,
	); err != nil {
		if pgErr, ok := err.(*pgconn.PgError); ok && pgErr.Code == "23503" {
			detail := "invalid supplier_id, pr_id, rfq_id, warehouse_code or project_code"
			if pgErr.ConstraintName != "" {
				detail += " (constraint: " + pgErr.ConstraintName + ")"
			}
			return fiber.NewError(fiber.StatusBadRequest, detail)
		}
		return fiber.NewError(fiber.StatusInternalServerError, "failed to update PO: "+err.Error())
	}

	oldRefs := []poLinePRRef{}
	{
		oldRows, err := tx.Query(ctx, `SELECT pr_line_id, qty_ordered FROM purchase_order_line WHERE po_id=$1`, poID)
		if err != nil {
			return err
		}
		for oldRows.Next() {
			var prLineID *int64
			var qty float64
			if err := oldRows.Scan(&prLineID, &qty); err != nil {
				oldRows.Close()
				return err
			}
			if prLineID != nil {
				oldRefs = append(oldRefs, poLinePRRef{PRLineID: prLineID, Qty: qty})
			}
		}
		oldRows.Close()
	}

	if _, err := tx.Exec(ctx, `DELETE FROM purchase_order_line WHERE po_id=$1`, poID); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, "failed to clear old lines: "+err.Error())
	}

	for i, line := range req.Lines {
		desc, err := normalizeDescription(line.Description)
		if err != nil {
			return err
		}
		lc := calcs[i]
		costSubgroupID := resolveLineCostSubgroupID(line.CostSubgroupID, line.PRLineID, prLineCostSubgroup)
		if IsAssetOrOfficeType(orderType) {
			if err := requireOHCostSubgroup(ctx, tx, costSubgroupID, fmt.Sprintf("lines[%d]", i)); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO purchase_order_line
			  (po_id, line_no, mat_code, pr_line_id, qty_ordered, unit_price, disc_type,
			   discount, line_discount, line_vat, line_wht, line_net, wht_rate,
			   description, remarks, status, cost_subgroup_id, special_disc_alloc, discount2, step_disc_amt, discount3)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,'OPEN',$16,$17,$18,$19,$20)`,
			poID, i+1, line.MatCode, line.PRLineID, line.QtyOrdered, line.UnitPrice, lc.discType,
			line.Discount, lc.discAmt, lc.vatAmt, lc.whtAmt, lc.net, line.WhtRate,
			desc, line.Remarks, costSubgroupID, lc.specialAlloc, line.Discount2, lc.stepAmt, line.Discount3,
		); err != nil {
			if pgErr, ok := err.(*pgconn.PgError); ok && pgErr.Code == "23503" {
				return fiber.NewError(fiber.StatusBadRequest, fmt.Sprintf("lines[%d]: invalid mat_code or pr_line_id", i))
			}
			return fiber.NewError(fiber.StatusInternalServerError, "line insert error: "+err.Error())
		}
	}

	{
		newRefs := make([]poLinePRRef, 0, len(req.Lines))
		for _, l := range req.Lines {
			if l.PRLineID != nil {
				newRefs = append(newRefs, poLinePRRef{PRLineID: l.PRLineID, Qty: l.QtyOrdered})
			}
		}
		if err := reconcilePRLineQty(ctx, tx, oldRefs, newRefs); err != nil {
			return err
		}
	}

	if newStatus != currentStatus {
		if _, err := tx.Exec(ctx, `
			INSERT INTO po_status_log (po_id, from_status, to_status, changed_by, remarks)
			VALUES ($1,$2,$3,$4,'PO updated')`, poID, currentStatus, newStatus, claims.UserID,
		); err != nil {
			return fiber.NewError(fiber.StatusInternalServerError, "status log error: "+err.Error())
		}
	}

	// Submitting to PENDING_APPROVAL opens the step-1 approval request, same as POST /po — but
	// only on the transition INTO PENDING_APPROVAL. Editing a PO that's already
	// PENDING_APPROVAL (newStatus == currentStatus) must not open a second approval_request
	// alongside the one already PENDING from the original submit.
	var approvalID *int64
	if newStatus == "PENDING_APPROVAL" && currentStatus != "PENDING_APPROVAL" {
		var poNo string
		if err := tx.QueryRow(ctx, `SELECT po_no FROM purchase_order WHERE id=$1`, poID).Scan(&poNo); err != nil {
			return err
		}
		// a PO rejected before this fix can still hold its old PENDING request; never leave two open
		if _, err := tx.Exec(ctx,
			`UPDATE approval_request SET status='CANCELLED', updated_at=NOW() WHERE doc_type='PO' AND doc_id=$1 AND status='PENDING'`, poID,
		); err != nil {
			return fiber.NewError(fiber.StatusInternalServerError, "ไม่สามารถสร้างคำขออนุมัติได้ กรุณาลองใหม่อีกครั้ง")
		}
		var id int64
		if err := tx.QueryRow(ctx, `
			INSERT INTO approval_request (doc_type, doc_id, doc_no, step_no, requested_by, assigned_to, status, amount)
			VALUES ('PO',$1,$2,1,$3,$4,'PENDING',$5)
			RETURNING id`, poID, poNo, claims.UserID, req.ApproverID, totalAmount,
		).Scan(&id); err != nil {
			log.Printf("po update approval_request po=%d: %v", poID, err)
			return fiber.NewError(fiber.StatusInternalServerError, "ไม่สามารถสร้างคำขออนุมัติได้ กรุณาลองใหม่อีกครั้ง")
		}
		approvalID = &id
	}

	// Editing a PO that is already PENDING_APPROVAL keeps its open approval_request, but the approver may have been
	// changed in the form: purchase_order.approver_id was just updated above, so the request the approver's inbox
	// reads (assigned_to) must follow, otherwise the old approver keeps the document and the new one never sees it.
	if newStatus == "PENDING_APPROVAL" && currentStatus == "PENDING_APPROVAL" && req.ApproverID != nil {
		if _, err := tx.Exec(ctx, `
			UPDATE approval_request SET assigned_to=$1, updated_at=NOW()
			WHERE doc_type='PO' AND doc_id=$2 AND status='PENDING' AND assigned_to IS DISTINCT FROM $1`,
			*req.ApproverID, poID,
		); err != nil {
			return fiber.NewError(fiber.StatusInternalServerError, "failed to reassign approver: "+err.Error())
		}
	}

	auditData, _ := json.Marshal(fiber.Map{
		"supplier_id": req.SupplierID,
		"pr_id":       req.PRID, "total_amount": totalAmount, "status": newStatus,
	})
	if _, err := tx.Exec(ctx, `
		INSERT INTO erp_audit_log (table_name, record_id, action, changed_by, new_data)
		VALUES ('purchase_order',$1,'UPDATE',$2,$3)`, poID, claims.UserID, auditData,
	); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, "audit log error: "+err.Error())
	}

	if err := requirePendingWithinLimit(ctx, tx, "PO", int64(poID)); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}

	data := fiber.Map{
		"po_id": poID, "status": newStatus,
		"total_amount": totalAmount, "vat_amount": vatAmount, "net_amount": netAmount,
	}
	if approvalID != nil {
		data["approval_request_id"] = *approvalID
	}
	return c.JSON(fiber.Map{"success": true, "data": data})
}

// ApprovePO godoc
// SUPERSEDED: see also POApprovalHandler.Approve (po_approval.go) — there were previously
// two independent PO approve implementations on the same /po/{id}/approve path (POST here,
// PUT there). Both are now superseded by PUT /approval/PO/{id}/approve (generic_approval.go).
// Left in place, still routed at POST /po/{id}/approve, only for rollback safety.
// @Summary      Approve or reject PO (Manager/Director/MD)
// @Tags         Purchase Order
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Param        id    path  int                          true  "PO ID"
// @Param        body  body  models.ApprovalActionRequest true  "action"
// @Success      200  {object}  fiber.Map
// @Router       /po/{id}/approve [post]
func (h *POHandler) Approve(c *fiber.Ctx) error {
	claims := middleware.GetClaims(c)
	id := c.Params("id")

	var req models.ApprovalActionRequest
	c.BodyParser(&req)

	var currentStatus, poNo string
	h.db.QueryRow(context.Background(), `SELECT status, po_no FROM purchase_order WHERE id=$1`, id).Scan(&currentStatus, &poNo)
	if currentStatus != "PENDING_APPROVAL" && currentStatus != "PENDING_REAPPROVAL" {
		return fiber.NewError(fiber.StatusBadRequest, "PO is not pending approval")
	}
	if poID, perr := strconv.ParseInt(id, 10, 64); perr == nil {
		ok, err := approverMayAct(context.Background(), h.db, claims, "PO", poID)
		if err != nil {
			return err
		}
		if !ok {
			return fiber.NewError(fiber.StatusForbidden, msgNotAssignedApprover)
		}
	}

	newStatus := "APPROVED"
	if req.Action == "REJECT" {
		newStatus = "REJECTED"
	}
	if newStatus == "APPROVED" {
		if poID, perr := strconv.ParseInt(id, 10, 64); perr == nil {
			if err := requireWithinLimit(context.Background(), h.db, "PO", poID, &claims.UserID); err != nil {
				return err
			}
		}
	}

	tx, _ := h.db.Begin(context.Background())
	defer tx.Rollback(context.Background())

	tx.Exec(context.Background(), `UPDATE purchase_order SET status=$1, updated_at=NOW() WHERE id=$2`, newStatus, id)
	tx.Exec(context.Background(), `
		INSERT INTO po_status_log (po_id, from_status, to_status, changed_by, remarks)
		VALUES ($1,$2,$3,$4,$5)`, id, currentStatus, newStatus, claims.UserID, req.Action)

	// Create approval_log
	var approvalID int64
	h.db.QueryRow(context.Background(), `
		SELECT id FROM approval_request
		WHERE doc_type='PO' AND doc_id=$1 AND status='PENDING'
		ORDER BY created_at DESC LIMIT 1`, id).Scan(&approvalID)

	if approvalID > 0 {
		approvalStatus := "APPROVED"
		if req.Action == "REJECT" {
			approvalStatus = "REJECTED"
		}
		tx.Exec(context.Background(), `UPDATE approval_request SET status=$1 WHERE id=$2`, approvalStatus, approvalID)
		tx.Exec(context.Background(), `
			INSERT INTO approval_log (approval_id, doc_type, doc_id, doc_no, step_no, action, action_by, comments, old_status, new_status)
			VALUES ($1,'PO',$2,$3,1,$4,$5,$6,$7,$8)`,
			approvalID, id, poNo, req.Action, claims.UserID, req.Comments, currentStatus, newStatus)
	}

	tx.Commit(context.Background())
	return c.JSON(fiber.Map{"success": true, "message": fmt.Sprintf("PO %s", newStatus)})
}

// EditApprovedPO godoc
// @Summary      Edit an already-approved PO (requires reason, triggers re-approval)
// @Description  Allows editing a PO with status=APPROVED or PENDING_REAPPROVAL, provided the PO's created_at is less than 1 year old. Requires a mandatory non-empty reason, logged to po_edit_log. Replaces header fields and all lines, recomputes totals server-side, sets status to PENDING_REAPPROVAL, and reopens the PO's existing approval_request row (same approval_id / assigned_to — not a fresh approver lookup). Idempotent while already PENDING_REAPPROVAL: repeated saves before the approver acts just keep re-editing and re-pending the same approval_request, so the frontend can call this endpoint for every save in this flow, not just the first. lines[].cost_subgroup_id: an explicit value always wins; if omitted and lines[].pr_line_id is set, it's auto-filled from that PR line's cost_subgroup_id. receiver_name/receiver_phone are editable here too, same as payment_terms/remarks.
// @Description  Re-submits the PO (-> PENDING_REAPPROVAL), so every line must have a cost_subgroup_id after the edit (after PR-line auto-fill) or the call fails with 400 "กรุณาระบุ Cost Code ให้ครบทุกรายการก่อนส่ง (บรรทัดที่ N, ...)".
// @Description  Head cost codes (cost_subgroup.is_head) are rejected with 400 "Cost Code นี้เป็น Head ไม่สามารถเลือกใช้ได้ …" when the value is NEW or CHANGED vs what the document already stores.
// @Tags         Purchase Order
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Param        id    path  int                          true  "PO ID"
// @Param        body  body  models.EditApprovedPORequest true  "Updated PO data + reason"
// @Success      200   {object}  fiber.Map
// @Failure      400   {object}  fiber.Map
// @Failure      404   {object}  fiber.Map
// @Router       /po/{id}/edit-approved [put]
func (h *POHandler) EditApprovedPO(c *fiber.Ctx) error {
	claims := middleware.GetClaims(c)
	if claims == nil {
		return fiber.NewError(fiber.StatusUnauthorized, "unauthorized")
	}

	poID, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid PO id")
	}

	var req models.EditApprovedPORequest
	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid request body")
	}
	if strings.TrimSpace(req.Reason) == "" {
		return fiber.NewError(fiber.StatusBadRequest, "reason is required")
	}
	if req.SupplierID == 0 {
		return fiber.NewError(fiber.StatusBadRequest, "supplier_id is required")
	}
	if req.LocationText == "" {
		return fiber.NewError(fiber.StatusBadRequest, "location_text is required")
	}
	if len(req.Lines) == 0 {
		return fiber.NewError(fiber.StatusBadRequest, "at least one line required")
	}
	for i, l := range req.Lines {
		if l.MatCode == "" {
			return fiber.NewError(fiber.StatusBadRequest, fmt.Sprintf("lines[%d]: mat_code is required", i))
		}
		if l.QtyOrdered <= 0 {
			return fiber.NewError(fiber.StatusBadRequest, fmt.Sprintf("lines[%d]: qty_ordered must be > 0", i))
		}
		if l.UnitPrice <= 0 {
			return fiber.NewError(fiber.StatusBadRequest, fmt.Sprintf("lines[%d]: unit_price must be > 0", i))
		}
	}
	{
		matCodes := make([]string, len(req.Lines))
		for i, l := range req.Lines {
			matCodes[i] = l.MatCode
		}
		if err := validateMatCodesExist(context.Background(), h.db, matCodes); err != nil {
			return err
		}
	}
	for i, l := range req.Lines {
		if l.CostSubgroupID == nil {
			continue
		}
		var exists bool
		if err := h.db.QueryRow(context.Background(),
			`SELECT EXISTS(SELECT 1 FROM cost_subgroup WHERE id = $1)`, *l.CostSubgroupID,
		).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			return fiber.NewError(fiber.StatusBadRequest, fmt.Sprintf("lines[%d]: cost_subgroup_id %d not found", i, *l.CostSubgroupID))
		}
	}
	if req.Currency == "" {
		req.Currency = "THB"
	}

	ctx := context.Background()

	// Collect each referenced PR line's cost_subgroup_id for the auto-fill below (same
	// precedence as Create/Update/AddLines: an explicit lines[].cost_subgroup_id always
	// wins). This endpoint does not otherwise validate pr_line_id belongs to a specific PR
	// (pre-existing behavior, unrelated to this fix) — so this map is simply built from
	// whatever pr_line_ids are referenced, not scoped to a single pr_id.
	{
		ids := []int64{}
		for _, l := range req.Lines {
			if l.PRLineID != nil {
				ids = append(ids, *l.PRLineID)
			}
		}
		if err := requirePRsNotUsedByWO(context.Background(), h.db, poID, nil, ids); err != nil {
			return err
		}
	}
	prLineCostSubgroup := map[int64]*int64{}
	{
		prLineIDs := make([]int64, 0, len(req.Lines))
		for _, l := range req.Lines {
			if l.PRLineID != nil {
				prLineIDs = append(prLineIDs, *l.PRLineID)
			}
		}
		if len(prLineIDs) > 0 {
			rows, err := h.db.Query(context.Background(), `SELECT id, cost_subgroup_id FROM purchase_request_line WHERE id = ANY($1)`, prLineIDs)
			if err != nil {
				return err
			}
			for rows.Next() {
				var id int64
				var costSubgroupID *int64
				rows.Scan(&id, &costSubgroupID)
				prLineCostSubgroup[id] = costSubgroupID
			}
			rows.Close()
		}
	}

	{
		stored, err := storedCostSubgroupIDs(ctx, h.db, "purchase_order_line", poID)
		if err != nil {
			return err
		}
		ids := make([]*int64, len(req.Lines))
		for i, l := range req.Lines {
			ids[i] = resolveLineCostSubgroupID(l.CostSubgroupID, l.PRLineID, prLineCostSubgroup)
		}
		if err := requireNonHeadCostCodes(ctx, h.db, ids, stored); err != nil {
			return err
		}
	}
	// Edit-approved always re-submits (-> PENDING_REAPPROVAL): every line needs a cost code.
	{
		ids := make([]*int64, len(req.Lines))
		for i, l := range req.Lines {
			ids[i] = resolveLineCostSubgroupID(l.CostSubgroupID, l.PRLineID, prLineCostSubgroup)
		}
		if err := validateLinesHaveCostCode(ids); err != nil {
			return err
		}
	}

	// order_type is never editable via this endpoint (not on EditApprovedPORequest, not in
	// the UPDATE below) — it's fixed at PO-create time, so the existing row is the only
	// source of truth for it here.
	var currentStatus, currentStatusReceive, orderType string
	var createdAt time.Time
	if err := h.db.QueryRow(ctx, `SELECT status, status_receive, order_type, created_at FROM purchase_order WHERE id=$1`, poID).Scan(&currentStatus, &currentStatusReceive, &orderType, &createdAt); err != nil {
		return fiber.NewError(fiber.StatusNotFound, "PO not found")
	}

	// Same server-side derivation as Create/Update: for order_type='stock', warehouse_code
	// is derived from project.warehouse_code, never trusted directly from the client. Not
	// routed through resolvePOAutoFields — that function's other job is deciding between the
	// pr_id-linked vs no-PR paths, and pr_id isn't a field this endpoint reads or edits at
	// all (order_type/pr_id are both fixed post-creation here), so calling it would mean
	// passing an irrelevant prID and discarding return values (prJobCode/prLineCostSubgroup)
	// this flow already computes its own way above. Duplicating just the derivation itself
	// is the cleaner fit for this handler's existing structure.
	if orderType == "stock" {
		if req.ProjectCode == nil || strings.TrimSpace(*req.ProjectCode) == "" {
			return fiber.NewError(fiber.StatusBadRequest, "project_code is required when order_type is 'stock'")
		}
		var stockWarehouseCode *string
		if err := h.db.QueryRow(ctx,
			`SELECT warehouse_code FROM project WHERE project_code=$1`, *req.ProjectCode,
		).Scan(&stockWarehouseCode); err != nil {
			if err == pgx.ErrNoRows {
				return fiber.NewError(fiber.StatusBadRequest, "โครงการนี้ไม่ใช่โครงการคลังสินค้า กรุณาเลือกโครงการคลังที่ถูกต้อง")
			}
			return err
		}
		if stockWarehouseCode == nil || strings.TrimSpace(*stockWarehouseCode) == "" {
			return fiber.NewError(fiber.StatusBadRequest, "โครงการนี้ไม่ใช่โครงการคลังสินค้า กรุณาเลือกโครงการคลังที่ถูกต้อง")
		}
		req.WarehouseCode = stockWarehouseCode
	} else if req.ProjectCode != nil && strings.TrimSpace(*req.ProjectCode) != "" {
		var exists bool
		if err := h.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM project WHERE project_code=$1)`, *req.ProjectCode).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			return fiber.NewError(fiber.StatusBadRequest, "invalid project_code")
		}
	}

	// REJECTED is allowed only for a PO that had been approved before (rejected while waiting for re-approval)
	rejectedAfterApproval := false
	if currentStatus == "REJECTED" {
		if err := h.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM po_edit_log WHERE po_id=$1)`, poID).Scan(&rejectedAfterApproval); err != nil {
			return err
		}
	}
	if currentStatus != "APPROVED" && currentStatus != "PENDING_REAPPROVAL" && !rejectedAfterApproval {
		return fiber.NewError(fiber.StatusBadRequest, fmt.Sprintf("PO must be APPROVED or PENDING_REAPPROVAL to use this endpoint (current status: %s)", currentStatus))
	}
	if time.Since(createdAt) >= 365*24*time.Hour {
		return fiber.NewError(fiber.StatusBadRequest, "PO นี้สร้างมาเกิน 1 ปีแล้ว ไม่สามารถแก้ไขได้")
	}
	// Fully received — nothing left to procure, and every line is read-only (see the
	// per-line diff below), so reject the whole edit up front instead of letting the
	// request fail line-by-line partway through.
	if currentStatusReceive == "RECEIVED" {
		return fiber.NewError(fiber.StatusBadRequest, "PO นี้รับของครบแล้ว ไม่สามารถแก้ไขได้")
	}

	// Approver: omitted or unchanged keeps the original approver (and is not re-validated, so a PO is not blocked
	// because that person's role changed since); a different pick must be a real eligible approver.
	var newApproverID *int64
	if req.ApproverID != nil {
		var currentApprover *int64
		if err := h.db.QueryRow(ctx, `SELECT approver_id FROM purchase_order WHERE id=$1`, poID).Scan(&currentApprover); err != nil {
			return err
		}
		if currentApprover == nil || *currentApprover != *req.ApproverID {
			if err := requireApprovalReady(ctx, h.db, "PO", req.ApproverID); err != nil {
				return err
			}
			ok, err := isEligibleApproverPick(ctx, h.db, "PO", *req.ApproverID)
			if err != nil {
				return err
			}
			if !ok {
				return fiber.NewError(fiber.StatusBadRequest, "ผู้อนุมัติที่เลือกไม่มีสิทธิ์อนุมัติใบสั่งซื้อ กรุณาเลือกใหม่")
			}
			newApproverID = req.ApproverID
		}
	}

	tx, err := h.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	// Totals and per-line discount/VAT/WHT are always computed server-side, never trusted
	// from the request — mirrors Create/Update's calculation exactly. This previously
	// hardcoded a flat 7% VAT here and dropped discount/wht_rate/line_discount/line_vat/
	// line_wht/line_net from the line re-insert below entirely, which silently reset an
	// APPROVED PO's tax/discount panel settings back to defaults on every edit-approved save
	// — the exact bug already fixed once in Update (see its comment), recurring here because
	// this is a separate code path.
	useDiscount := req.UseDiscount != nil && *req.UseDiscount
	useVAT := req.UseVAT != nil && *req.UseVAT
	useWHT := req.UseWHT != nil && *req.UseWHT
	discountType := "pct"
	if req.DiscountType != nil && *req.DiscountType != "" {
		discountType = *req.DiscountType
	}

	calcIn := make([]poCalcLine, len(req.Lines))
	for i, l := range req.Lines {
		calcIn[i] = poCalcLine{Qty: l.QtyOrdered, UnitPrice: l.UnitPrice, Discount: l.Discount, Discount2: l.Discount2, Discount3: l.Discount3, DiscType: l.DiscType, WhtRate: l.WhtRate}
	}
	special := specialDiscFromReq(req.SpecialDiscountType, req.SpecialDiscountValue, req.SpecialDiscountAvg)
	calcs, tot, calcErr := calcPOLines(calcIn, useDiscount, useVAT, useWHT, special)
	if calcErr != nil {
		return calcErr
	}
	vatManual, calcErr := applyManualVAT(&tot, useVAT, req.VATAmountManual)
	if calcErr != nil {
		return calcErr
	}
	totalAmount, discountAmount, whtAmount := tot.total, tot.discount, tot.wht
	vatAmount, netAmount := tot.vat, tot.net

	if _, err := tx.Exec(ctx, `
		UPDATE purchase_order SET
		    supplier_id=$1, location_text=$2, project_code=COALESCE($3, project_code), requested_by=COALESCE($4, requested_by),
		    warehouse_code=COALESCE($5, warehouse_code), currency=$6, expected_date=$7,
		    payment_terms=$8, remarks=$9, receiver_name=$10, receiver_phone=$11, total_amount=$12, vat_amount=$13, net_amount=$14,
		    use_discount=$15, discount_type=$16, discount_amount=$17, use_vat=$18, use_wht=$19, wht_amount=$20,
		    approver_id=COALESCE($23, approver_id),
		    special_discount_type=$24, special_discount_value=$25, special_discount_avg=$26, special_discount_amount=$27, step_discount_amount=$28,
		    vat_amount_manual=$29,
		    is_advance_payment=COALESCE($30::boolean, is_advance_payment),
		    advance_payment_note=CASE WHEN $30::boolean IS NULL THEN advance_payment_note WHEN $30::boolean THEN $31::text END,
		    status='PENDING_REAPPROVAL', updated_at=NOW(), updated_by=$21, last_edited_at=NOW(), last_edited_by=$21
		WHERE id=$22`,
		req.SupplierID, req.LocationText, req.ProjectCode, req.RequestedBy, req.WarehouseCode, req.Currency, req.ExpectedDate,
		req.PaymentTerms, req.Remarks, req.ReceiverName, req.ReceiverPhone, totalAmount, vatAmount, netAmount,
		useDiscount, discountType, discountAmount, useVAT, useWHT, whtAmount,
		claims.UserID, poID, newApproverID,
		special.Type, special.Value, special.Avg, tot.special, tot.step, vatManual,
		req.IsAdvancePayment, req.AdvancePaymentNote,
	); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, "failed to update PO: "+err.Error())
	}

	// ── Per-line diff ────────────────────────────────────────────────────────
	// Replaces the old delete-all/reinsert-all pattern, which hard-crashed with a raw FK
	// violation (grn_line.po_line_id -> purchase_order_line.id, ON DELETE NO ACTION) the
	// instant ANY line on the PO had GRN history — not just the line actually being
	// changed. Existing lines are matched by EditApprovedPOLine.ID; FOR UPDATE locks them
	// against a concurrent GRN receipt changing qty_received mid-edit.
	type existingLine struct {
		ID          int64
		MatCode     string
		PRLineID    *int64
		QtyOrdered  float64
		QtyReceived float64
		UnitPrice   float64
		DiscType    string
		Discount    float64
		WhtRate     *float64
		Description *string
		Remarks     *string
	}
	existingByID := map[int64]existingLine{}
	{
		existingRows, err := tx.Query(ctx, `
			SELECT id, mat_code, pr_line_id, qty_ordered, qty_received, unit_price,
			       disc_type, discount, wht_rate, description, remarks
			FROM purchase_order_line WHERE po_id=$1 FOR UPDATE`, poID)
		if err != nil {
			return err
		}
		for existingRows.Next() {
			var el existingLine
			if err := existingRows.Scan(&el.ID, &el.MatCode, &el.PRLineID, &el.QtyOrdered, &el.QtyReceived,
				&el.UnitPrice, &el.DiscType, &el.Discount, &el.WhtRate, &el.Description, &el.Remarks); err != nil {
				existingRows.Close()
				return err
			}
			existingByID[el.ID] = el
		}
		existingRows.Close()
	}

	oldRefs := make([]poLinePRRef, 0, len(existingByID))
	for _, el := range existingByID {
		if el.PRLineID != nil {
			oldRefs = append(oldRefs, poLinePRRef{PRLineID: el.PRLineID, Qty: el.QtyOrdered})
		}
	}

	strPtrEq := func(a, b *string) bool {
		if a == nil || b == nil {
			return a == b
		}
		return *a == *b
	}
	fltPtrEq := func(a, b *float64) bool {
		if a == nil || b == nil {
			return a == b
		}
		return *a == *b
	}
	i64PtrEq := func(a, b *int64) bool {
		if a == nil || b == nil {
			return a == b
		}
		return *a == *b
	}

	// ── Validation pass — no writes yet ─────────────────────────────────────
	// Every legality check runs before any DB mutation, so an illegal request (e.g.
	// deleting a received line) is rejected cleanly with 400 instead of partway through
	// a sequence of writes that would otherwise need to be reasoned about as partial state
	// within the transaction (still rolled back on error, but the error itself would be a
	// raw DB constraint violation instead of a clear business message).
	type lineDesc struct {
		isNew  bool
		existO existingLine // zero value when isNew
		desc   *string
	}
	matchedIDs := map[int64]bool{}
	decisions := make([]lineDesc, len(req.Lines))

	for i, line := range req.Lines {
		desc, err := normalizeDescription(line.Description)
		if err != nil {
			return err
		}

		if line.ID == nil {
			decisions[i] = lineDesc{isNew: true, desc: desc}
			continue
		}

		el, ok := existingByID[*line.ID]
		if !ok {
			return fiber.NewError(fiber.StatusBadRequest, fmt.Sprintf("lines[%d]: line id %d does not belong to this PO", i, *line.ID))
		}
		matchedIDs[*line.ID] = true

		if el.QtyReceived > 0 && el.QtyReceived >= el.QtyOrdered {
			// Fully received — read-only. Reject any change at all, not just qty.
			unchanged := line.MatCode == el.MatCode &&
				line.QtyOrdered == el.QtyOrdered &&
				line.UnitPrice == el.UnitPrice &&
				line.DiscType == el.DiscType &&
				line.Discount == el.Discount &&
				i64PtrEq(line.PRLineID, el.PRLineID) &&
				fltPtrEq(line.WhtRate, el.WhtRate) &&
				strPtrEq(desc, el.Description) &&
				strPtrEq(line.Remarks, el.Remarks)
			if !unchanged {
				return fiber.NewError(fiber.StatusBadRequest, fmt.Sprintf(
					"lines[%d]: line id %d is fully received (qty_received=%.4f) and cannot be edited", i, el.ID, el.QtyReceived))
			}
			decisions[i] = lineDesc{existO: el, desc: desc}
			continue
		}

		if el.QtyReceived > 0 && line.QtyOrdered < el.QtyReceived {
			return fiber.NewError(fiber.StatusBadRequest, fmt.Sprintf(
				"lines[%d]: qty_ordered (%.4f) cannot be less than qty_received (%.4f) for line id %d — already partially received",
				i, line.QtyOrdered, el.QtyReceived, el.ID))
		}

		decisions[i] = lineDesc{existO: el, desc: desc}
	}

	// Any existing line the payload didn't reference is a deletion attempt — validate
	// before writing anything.
	for id, el := range existingByID {
		if matchedIDs[id] {
			continue
		}
		if el.QtyReceived > 0 {
			return fiber.NewError(fiber.StatusBadRequest, fmt.Sprintf(
				"line id %d has already been received (qty_received=%.4f) and cannot be deleted — cancel it instead", id, el.QtyReceived))
		}
	}

	// ── Write pass ───────────────────────────────────────────────────────────
	// Offset every existing line's line_no out of the 1..N range first, so reassigning
	// final line numbers below (by payload order) can never transiently collide with an
	// existing row's current line_no under the (po_id, line_no) unique constraint —
	// e.g. line B taking line_no=1 while line A (currently line_no=1, untouched this
	// request) hasn't been renumbered yet.
	if len(existingByID) > 0 {
		if _, err := tx.Exec(ctx, `UPDATE purchase_order_line SET line_no = line_no + 100000 WHERE po_id=$1`, poID); err != nil {
			return fiber.NewError(fiber.StatusInternalServerError, "failed to renumber lines: "+err.Error())
		}
	}

	newRefs := make([]poLinePRRef, 0, len(req.Lines))

	for i, line := range req.Lines {
		lineNo := i + 1
		lc := calcs[i]
		d := decisions[i]

		costSubgroupID := resolveLineCostSubgroupID(line.CostSubgroupID, line.PRLineID, prLineCostSubgroup)
		if IsAssetOrOfficeType(orderType) {
			if err := requireOHCostSubgroup(ctx, tx, costSubgroupID, fmt.Sprintf("lines[%d]", i)); err != nil {
				return err
			}
		}

		if d.isNew {
			if _, err := tx.Exec(ctx, `
				INSERT INTO purchase_order_line
				  (po_id, line_no, mat_code, pr_line_id, qty_ordered, unit_price, disc_type,
				   discount, line_discount, line_vat, line_wht, line_net, wht_rate,
				   description, remarks, status, cost_subgroup_id, special_disc_alloc, discount2, step_disc_amt, discount3)
				VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,'OPEN',$16,$17,$18,$19,$20)`,
				poID, lineNo, line.MatCode, line.PRLineID, line.QtyOrdered, line.UnitPrice, lc.discType,
				line.Discount, lc.discAmt, lc.vatAmt, lc.whtAmt, lc.net, line.WhtRate,
				d.desc, line.Remarks, costSubgroupID, lc.specialAlloc, line.Discount2, lc.stepAmt, line.Discount3,
			); err != nil {
				if pgErr, ok := err.(*pgconn.PgError); ok && pgErr.Code == "23503" {
					return fiber.NewError(fiber.StatusBadRequest, fmt.Sprintf("lines[%d]: invalid mat_code or pr_line_id", i))
				}
				return fiber.NewError(fiber.StatusInternalServerError, "line insert error: "+err.Error())
			}
			if line.PRLineID != nil {
				newRefs = append(newRefs, poLinePRRef{PRLineID: line.PRLineID, Qty: line.QtyOrdered})
			}
			continue
		}

		el := d.existO
		lineStatus := "OPEN"
		if el.QtyReceived > 0 {
			if el.QtyReceived >= line.QtyOrdered {
				lineStatus = "RECEIVED"
			} else {
				lineStatus = "PARTIAL"
			}
		}

		if _, err := tx.Exec(ctx, `
			UPDATE purchase_order_line SET
			    line_no=$1, mat_code=$2, pr_line_id=$3, qty_ordered=$4, unit_price=$5, disc_type=$6,
			    discount=$7, line_discount=$8, line_vat=$9, line_wht=$10, line_net=$11, wht_rate=$12,
			    description=$13, remarks=$14, status=$15, cost_subgroup_id=$16, special_disc_alloc=$18, discount2=$19, step_disc_amt=$20, discount3=$21
			WHERE id=$17`,
			lineNo, line.MatCode, line.PRLineID, line.QtyOrdered, line.UnitPrice, lc.discType,
			line.Discount, lc.discAmt, lc.vatAmt, lc.whtAmt, lc.net, line.WhtRate,
			d.desc, line.Remarks, lineStatus, costSubgroupID, el.ID, lc.specialAlloc, line.Discount2, lc.stepAmt, line.Discount3,
		); err != nil {
			if pgErr, ok := err.(*pgconn.PgError); ok && pgErr.Code == "23503" {
				return fiber.NewError(fiber.StatusBadRequest, fmt.Sprintf("lines[%d]: invalid mat_code or pr_line_id", i))
			}
			return fiber.NewError(fiber.StatusInternalServerError, "line update error: "+err.Error())
		}
		newRefs = append(newRefs, poLinePRRef{PRLineID: line.PRLineID, Qty: line.QtyOrdered})
	}

	for id, el := range existingByID {
		if matchedIDs[id] {
			continue
		}
		// Already confirmed qty_received=0 above.
		_ = el
		if _, err := tx.Exec(ctx, `DELETE FROM purchase_order_line WHERE id=$1`, id); err != nil {
			return fiber.NewError(fiber.StatusInternalServerError, "failed to delete line: "+err.Error())
		}
	}

	if err := reconcilePRLineQty(ctx, tx, oldRefs, newRefs); err != nil {
		return err
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO po_edit_log (po_id, edited_by, reason, edited_at)
		VALUES ($1,$2,$3,NOW())`, poID, claims.UserID, req.Reason,
	); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, "edit log error: "+err.Error())
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO po_status_log (po_id, from_status, to_status, changed_by, remarks)
		VALUES ($1,$2,'PENDING_REAPPROVAL',$3,$4)`, poID, currentStatus, claims.UserID, req.Reason,
	); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, "status log error: "+err.Error())
	}

	// Reopen the PO's existing approval_request row for re-approval (same approval_id). assigned_to stays the
	// original approver unless the editor picked a different one ($2), in which case it moves with
	// purchase_order.approver_id.
	tag, err := tx.Exec(ctx, `
		UPDATE approval_request
		SET status='PENDING', assigned_to=COALESCE($2, assigned_to)
		WHERE id = (
		    SELECT id FROM approval_request
		    WHERE doc_type='PO' AND doc_id=$1
		    ORDER BY created_at DESC LIMIT 1
		)`, poID, newApproverID)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, "approval_request update error: "+err.Error())
	}
	if tag.RowsAffected() == 0 {
		return fiber.NewError(fiber.StatusInternalServerError, "no existing approval_request found for this PO — cannot reopen approval without a guessed approver")
	}

	if err := requirePendingWithinLimit(ctx, tx, "PO", int64(poID)); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}

	return c.JSON(fiber.Map{
		"success": true,
		"message": "PO updated and sent back for re-approval",
		"data": fiber.Map{
			"po_id": poID, "status": "PENDING_REAPPROVAL",
			"total_amount": totalAmount, "vat_amount": vatAmount, "net_amount": netAmount,
		},
	})
}

// SendPO godoc
// @Summary      Send PO to supplier
// @Description  Marks the PO as sent to the supplier. Only touches status_receive (NOT_SENT -> SENT); the approval status field is left untouched.
// @Tags         Purchase Order
// @Security     BearerAuth
// @Produce      json
// @Param        id  path  int  true  "PO ID"
// @Success      200  {object}  fiber.Map
// @Router       /po/{id}/send [post]
func (h *POHandler) Send(c *fiber.Ctx) error {
	claims := middleware.GetClaims(c)
	id := c.Params("id")

	var currentStatus, currentStatusReceive, sendOrderType string
	if err := h.db.QueryRow(context.Background(),
		`SELECT status, status_receive, order_type FROM purchase_order WHERE id=$1`, id,
	).Scan(&currentStatus, &currentStatusReceive, &sendOrderType); err != nil {
		return fiber.NewError(fiber.StatusNotFound, "PO not found")
	}
	if IsAssetOrOfficeType(sendOrderType) {
		// status_receive tracks goods receiving, which these types don't have — stays NOT_SENT.
		return fiber.NewError(fiber.StatusBadRequest, "PO ประเภทนี้ไม่มีขั้นตอนรับของ จึงไม่ใช้สถานะส่ง/รับ (status_receive คงเป็น NOT_SENT)")
	}
	if currentStatus != "APPROVED" {
		return fiber.NewError(fiber.StatusBadRequest, "PO must be approved before sending")
	}
	if currentStatusReceive != "NOT_SENT" {
		return fiber.NewError(fiber.StatusBadRequest, "PO has already been sent (status_receive: "+currentStatusReceive+")")
	}

	if _, err := h.db.Exec(context.Background(),
		`UPDATE purchase_order SET status_receive='SENT', updated_at=NOW() WHERE id=$1`, id,
	); err != nil {
		return err
	}
	h.db.Exec(context.Background(), `
		INSERT INTO po_status_log (po_id, from_status, to_status, changed_by, remarks)
		VALUES ($1,'NOT_SENT','SENT',$2,'Sent to supplier')`, id, claims.UserID)

	return c.JSON(fiber.Map{"success": true, "message": "PO sent to supplier"})
}

// AddLines godoc
// @Summary      Add lines to an existing purchase order
// @Description  Inserts purchase_order_line rows. For lines that reference a pr_line_id, increments purchase_request_line.qty_ordered and re-evaluates the parent PR status to PARTIALLY_FILLED or FULFILLED. Runs in one transaction with SELECT ... FOR UPDATE on the touched PR lines to prevent concurrent double-booking. lines[].cost_subgroup_id: an explicit value always wins; if omitted and lines[].pr_line_id is set, it's auto-filled from that PR line's cost_subgroup_id.
// @Description  Head cost codes (cost_subgroup.is_head) are rejected with 400 "Cost Code นี้เป็น Head ไม่สามารถเลือกใช้ได้ …" when the value is NEW or CHANGED vs what the document already stores.
// @Tags         Purchase Order
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Param        id    path  int                       true  "PO ID"
// @Param        body  body  models.AddPOLinesRequest  true  "Lines to add"
// @Success      200   {object}  fiber.Map
// @Failure      400   {object}  fiber.Map
// @Router       /po/{id}/lines [post]
func (h *POHandler) AddLines(c *fiber.Ctx) error {
	claims := middleware.GetClaims(c)
	if claims == nil {
		return fiber.NewError(fiber.StatusUnauthorized, "unauthorized")
	}

	poID, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid PO id")
	}

	var req models.AddPOLinesRequest
	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid request body")
	}
	if len(req.Lines) == 0 {
		return fiber.NewError(fiber.StatusBadRequest, "at least one line required")
	}
	for i, l := range req.Lines {
		if l.MatCode == "" {
			return fiber.NewError(fiber.StatusBadRequest, fmt.Sprintf("lines[%d]: mat_code is required", i))
		}
		if l.QtyOrdered <= 0 {
			return fiber.NewError(fiber.StatusBadRequest, fmt.Sprintf("lines[%d]: qty_ordered must be > 0", i))
		}
		if l.UnitPrice < 0 {
			return fiber.NewError(fiber.StatusBadRequest, fmt.Sprintf("lines[%d]: unit_price must be >= 0", i))
		}
	}
	{
		matCodes := make([]string, len(req.Lines))
		for i, l := range req.Lines {
			matCodes[i] = l.MatCode
		}
		if err := validateMatCodesExist(context.Background(), h.db, matCodes); err != nil {
			return err
		}
	}
	for i, l := range req.Lines {
		if l.CostSubgroupID == nil {
			continue
		}
		var exists bool
		if err := h.db.QueryRow(context.Background(),
			`SELECT EXISTS(SELECT 1 FROM cost_subgroup WHERE id = $1)`, *l.CostSubgroupID,
		).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			return fiber.NewError(fiber.StatusBadRequest, fmt.Sprintf("lines[%d]: cost_subgroup_id %d not found", i, *l.CostSubgroupID))
		}
	}

	ctx := context.Background()
	tx, err := h.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var poPRID *int64
	var poOrderType string
	if err := tx.QueryRow(ctx, `SELECT pr_id, order_type FROM purchase_order WHERE id=$1`, poID).Scan(&poPRID, &poOrderType); err != nil {
		return fiber.NewError(fiber.StatusNotFound, "PO not found")
	}

	// Validate every pr_line_id actually belongs to this PO's PR before locking/reconciling,
	// and collect each referenced PR line's cost_subgroup_id for the auto-fill below (same
	// precedence as Create/Update: an explicit lines[].cost_subgroup_id always wins).
	newRefs := make([]poLinePRRef, 0, len(req.Lines))
	for i, l := range req.Lines {
		if l.PRLineID == nil {
			continue
		}
		if poPRID == nil {
			return fiber.NewError(fiber.StatusBadRequest, fmt.Sprintf("lines[%d]: PO is not linked to a PR, pr_line_id not allowed", i))
		}
		newRefs = append(newRefs, poLinePRRef{PRLineID: l.PRLineID, Qty: l.QtyOrdered})
	}
	{
		ids := []int64{}
		for _, r := range newRefs {
			ids = append(ids, *r.PRLineID)
		}
		if err := requirePRsNotUsedByWO(ctx, tx, poID, nil, ids); err != nil {
			return err
		}
	}
	prLineCostSubgroup := map[int64]*int64{}
	if len(newRefs) > 0 {
		prLineIDs := make([]int64, 0, len(newRefs))
		for _, r := range newRefs {
			prLineIDs = append(prLineIDs, *r.PRLineID)
		}
		belongRows, err := tx.Query(ctx, `SELECT id, cost_subgroup_id FROM purchase_request_line WHERE id = ANY($1) AND pr_id = $2`, prLineIDs, *poPRID)
		if err != nil {
			return err
		}
		for belongRows.Next() {
			var id int64
			var costSubgroupID *int64
			belongRows.Scan(&id, &costSubgroupID)
			prLineCostSubgroup[id] = costSubgroupID
		}
		belongRows.Close()
		for _, id := range prLineIDs {
			if _, ok := prLineCostSubgroup[id]; !ok {
				return fiber.NewError(fiber.StatusBadRequest, fmt.Sprintf("pr_line_id %d does not belong to this PO's PR", id))
			}
		}
	}

	var startLineNo int
	if err := tx.QueryRow(ctx, `SELECT COALESCE(MAX(line_no),0) FROM purchase_order_line WHERE po_id=$1`, poID).Scan(&startLineNo); err != nil {
		return err
	}

	{
		stored, err := storedCostSubgroupIDs(ctx, tx, "purchase_order_line", poID)
		if err != nil {
			return err
		}
		ids := make([]*int64, len(req.Lines))
		for i, l := range req.Lines {
			ids[i] = resolveLineCostSubgroupID(l.CostSubgroupID, l.PRLineID, prLineCostSubgroup)
		}
		if err := requireNonHeadCostCodes(ctx, tx, ids, stored); err != nil {
			return err
		}
	}
	insertedIDs := make([]int64, 0, len(req.Lines))
	for i, l := range req.Lines {
		desc, err := normalizeDescription(l.Description)
		if err != nil {
			return err
		}
		discType := l.DiscType
		if discType == "" {
			discType = "pct"
		}
		costSubgroupID := resolveLineCostSubgroupID(l.CostSubgroupID, l.PRLineID, prLineCostSubgroup)
		if IsAssetOrOfficeType(poOrderType) {
			if err := requireOHCostSubgroup(ctx, tx, costSubgroupID, fmt.Sprintf("lines[%d]", i)); err != nil {
				return err
			}
		}
		var lineID int64
		if err := tx.QueryRow(ctx, `
			INSERT INTO purchase_order_line (po_id, line_no, mat_code, pr_line_id, qty_ordered, unit_price, disc_type, description, remarks, status, cost_subgroup_id)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,'OPEN',$10)
			RETURNING id`,
			poID, startLineNo+i+1, l.MatCode, l.PRLineID, l.QtyOrdered, l.UnitPrice, discType, desc, l.Remarks, costSubgroupID,
		).Scan(&lineID); err != nil {
			if pgErr, ok := err.(*pgconn.PgError); ok && pgErr.Code == "23503" {
				return fiber.NewError(fiber.StatusBadRequest, fmt.Sprintf("lines[%d]: invalid mat_code or pr_line_id", i))
			}
			return fiber.NewError(fiber.StatusInternalServerError, "line insert error: "+err.Error())
		}
		insertedIDs = append(insertedIDs, lineID)
	}

	if err := reconcilePRLineQty(ctx, tx, nil, newRefs); err != nil {
		return err
	}

	var newPRStatus string
	if poPRID != nil {
		var currentPRStatus string
		if err := tx.QueryRow(ctx, `SELECT status FROM purchase_request WHERE id=$1`, *poPRID).Scan(&currentPRStatus); err != nil {
			return err
		}

		lineRows, err := tx.Query(ctx, `SELECT qty_requested - COALESCE(qty_reserved, 0), qty_ordered FROM purchase_request_line WHERE pr_id=$1`, *poPRID)
		if err != nil {
			return err
		}
		allFulfilled, someOrdered := true, false
		for lineRows.Next() {
			var qtyToOrder, qtyOrd float64
			lineRows.Scan(&qtyToOrder, &qtyOrd)
			if qtyOrd < qtyToOrder {
				allFulfilled = false
			}
			if qtyOrd > 0 {
				someOrdered = true
			}
		}
		lineRows.Close()

		newPRStatus = currentPRStatus
		if allFulfilled {
			newPRStatus = "FULFILLED"
		} else if someOrdered {
			newPRStatus = "PARTIALLY_FILLED"
		}

		if newPRStatus != currentPRStatus {
			if _, err := tx.Exec(ctx, `UPDATE purchase_request SET status=$1, updated_at=NOW() WHERE id=$2`, newPRStatus, *poPRID); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `
				INSERT INTO pr_status_log (pr_id, from_status, to_status, changed_by, remarks)
				VALUES ($1,$2,$3,$4,'PO lines saved')`, *poPRID, currentPRStatus, newPRStatus, claims.UserID,
			); err != nil {
				return err
			}
		}
	}

	// Totals are always derived from lines, never trusted from the client.
	if _, err := tx.Exec(ctx, `
		UPDATE purchase_order po SET
		    total_amount = sub.total,
		    vat_amount   = sub.total * 0.07,
		    net_amount   = sub.total * 1.07,
		    updated_at   = NOW()
		FROM (SELECT COALESCE(SUM(amount),0) AS total FROM purchase_order_line WHERE po_id=$1) sub
		WHERE po.id=$1`, poID,
	); err != nil {
		return err
	}

	if err := requirePendingWithinLimit(ctx, tx, "PO", int64(poID)); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}

	data := fiber.Map{"po_id": poID, "line_ids": insertedIDs}
	if poPRID != nil {
		data["pr_id"] = *poPRID
		data["pr_status"] = newPRStatus
	}
	return c.JSON(fiber.Map{"success": true, "data": data})
}

// UpdateLine godoc
// @Summary      Update a PO line description
// @Description  Updates the free-text description on an existing purchase_order_line. Empty string clears it (stored as NULL). Max 3000 chars.
// @Tags         Purchase Order
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Param        id       path  int                          true  "PO ID"
// @Param        line_id  path  int                          true  "PO line ID"
// @Param        body     body  models.UpdatePOLineRequest   true  "Fields to update"
// @Success      200  {object}  fiber.Map
// @Failure      400  {object}  fiber.Map
// @Failure      404  {object}  fiber.Map
// @Router       /po/{id}/lines/{line_id} [put]
func (h *POHandler) UpdateLine(c *fiber.Ctx) error {
	poID, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid PO id")
	}
	lineID, err := strconv.ParseInt(c.Params("line_id"), 10, 64)
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid line id")
	}

	var req models.UpdatePOLineRequest
	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid request body")
	}
	if req.DiscType != nil && *req.DiscType != "pct" && *req.DiscType != "amt" {
		return fiber.NewError(fiber.StatusBadRequest, "disc_type must be 'pct' or 'amt'")
	}
	desc, err := normalizeDescription(req.Description)
	if err != nil {
		return err
	}

	var tag pgconn.CommandTag
	if req.DiscType != nil {
		tag, err = h.db.Exec(context.Background(), `
			UPDATE purchase_order_line SET description=$1, disc_type=$2 WHERE id=$3 AND po_id=$4`,
			desc, *req.DiscType, lineID, poID)
	} else {
		tag, err = h.db.Exec(context.Background(), `
			UPDATE purchase_order_line SET description=$1 WHERE id=$2 AND po_id=$3`,
			desc, lineID, poID)
	}
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, "update error: "+err.Error())
	}
	if tag.RowsAffected() == 0 {
		return fiber.NewError(fiber.StatusNotFound, "PO line not found")
	}
	respData := fiber.Map{"line_id": lineID, "description": desc}
	if req.DiscType != nil {
		respData["disc_type"] = *req.DiscType
	}
	return c.JSON(fiber.Map{"success": true, "data": respData})
}

// GetPOLogs godoc
// @Summary      Get PO status history
// @Tags         Purchase Order
// @Security     BearerAuth
// @Produce      json
// @Param        id  path  int  true  "PO ID"
// @Success      200  {array}  fiber.Map
// @Router       /po/{id}/logs [get]
func (h *POHandler) GetLogs(c *fiber.Ctx) error {
	id := c.Params("id")
	rows, err := h.db.Query(context.Background(), `
		SELECT l.id, l.from_status, l.to_status, u.full_name, l.changed_at, l.remarks
		FROM po_status_log l JOIN users u ON u.id = l.changed_by
		WHERE l.po_id=$1 ORDER BY l.changed_at`, id)
	if err != nil {
		return err
	}
	defer rows.Close()

	type LogRow struct {
		LogID     int64     `json:"log_id"`
		From      *string   `json:"from_status"`
		To        string    `json:"to_status"`
		ChangedBy string    `json:"changed_by"`
		ChangedAt time.Time `json:"changed_at"`
		Remarks   *string   `json:"remarks"`
	}
	var logs []LogRow
	for rows.Next() {
		var l LogRow
		rows.Scan(&l.LogID, &l.From, &l.To, &l.ChangedBy, &l.ChangedAt, &l.Remarks)
		logs = append(logs, l)
	}
	return c.JSON(fiber.Map{"success": true, "data": logs})
}

// Delete godoc
// @Summary      Soft-delete a PO
// @Description  Only allowed while status=DRAFT and nothing has been received against it (status_receive=NOT_SENT and no grn/ic_po_receive_document rows). Sets deleted_at/deleted_by inside a transaction; rolls back qty_ordered on every PR line this PO's lines referenced and recomputes the parent PR's status (reuses the exact same accounting Cancel uses), and logs both the PO and (if it changed) PR status change. Never deletes rows.
// @Tags         Purchase Order
// @Security     BearerAuth
// @Produce      json
// @Param        id  path  int  true  "PO ID"
// @Success      200  {object}  fiber.Map
// @Failure      404  {object}  fiber.Map
// @Failure      409  {object}  fiber.Map
// @Router       /po/{id} [delete]
func (h *POHandler) Delete(c *fiber.Ctx) error {
	claims := middleware.GetClaims(c)
	if claims == nil {
		return fiber.NewError(fiber.StatusUnauthorized, "unauthorized")
	}

	poID, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid PO id")
	}

	ctx := context.Background()
	tx, err := h.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var status, statusReceive string
	var poPRID *int64
	var alreadyDeleted bool
	if err := tx.QueryRow(ctx,
		`SELECT status, status_receive, pr_id, (deleted_at IS NOT NULL) FROM purchase_order WHERE id=$1 FOR UPDATE`, poID,
	).Scan(&status, &statusReceive, &poPRID, &alreadyDeleted); err != nil {
		return fiber.NewError(fiber.StatusNotFound, "PO not found")
	}
	if alreadyDeleted {
		return fiber.NewError(fiber.StatusNotFound, "PO not found")
	}
	if status != "DRAFT" {
		return fiber.NewError(fiber.StatusConflict, fmt.Sprintf("ไม่สามารถลบ PO นี้ได้ เนื่องจากสถานะไม่ใช่ DRAFT (สถานะปัจจุบัน: %s)", status))
	}
	if statusReceive != "NOT_SENT" {
		return fiber.NewError(fiber.StatusConflict, fmt.Sprintf("ไม่สามารถลบ PO นี้ได้ เนื่องจากมีการรับของแล้ว (status_receive: %s)", statusReceive))
	}

	// "Nothing has been received" — confirmed defensively (a DRAFT PO's status_receive should
	// already be NOT_SENT, but goods receipt happens through two separate, independently-decided
	// flows against the same purchase_order.id: the legacy grn/grn_line path (grn_approval.go)
	// and the newer ic_po_receive_document/stock_item path (ic.go) — check both directly rather
	// than trusting status_receive alone.
	var hasReceipt bool
	if err := tx.QueryRow(ctx, `
		SELECT EXISTS(SELECT 1 FROM grn WHERE po_id = $1)
		    OR EXISTS(SELECT 1 FROM ic_po_receive_document WHERE po_id = $1)`, poID,
	).Scan(&hasReceipt); err != nil {
		return err
	}
	if hasReceipt {
		return fiber.NewError(fiber.StatusConflict, "ไม่สามารถลบ PO นี้ได้ เนื่องจากมีเอกสารรับของอ้างอิงอยู่")
	}

	// revertPOLineClaims must run before soft-deleting — the PO's lines stay OPEN (never
	// touched here, same "don't change status/lines" rule Delete follows for PR), so this reads
	// their current, live claims and reverts them exactly like Cancel does.
	if err := revertPOLineClaims(ctx, tx, poID, poPRID, claims.UserID, "PO deleted"); err != nil {
		return err
	}

	if _, err := tx.Exec(ctx,
		`UPDATE purchase_order SET deleted_at=NOW(), deleted_by=$1 WHERE id=$2`,
		claims.UserID, poID,
	); err != nil {
		return err
	}

	if _, err := tx.Exec(ctx,
		`INSERT INTO po_status_log (po_id, from_status, to_status, changed_by, remarks)
		 VALUES ($1,$2,$2,$3,'soft deleted')`,
		poID, status, claims.UserID,
	); err != nil {
		return err
	}

	if err := tx.Commit(ctx); err != nil {
		return err
	}

	return c.JSON(fiber.Map{"success": true, "message": "PO deleted"})
}

// poPrintSupplier is the nested supplier block of the print-data response.
type poPrintSupplier struct {
	Name          string  `json:"name"`
	Address1      *string `json:"address1"`
	TermOfPayment *string `json:"termOfPayment"`
	Contact       *string `json:"contact"`
	SalesPerson   *string `json:"salesPerson"`
	ContactPhone  *string `json:"contactPhone"`
}

// poPrintItem is one line of the print-data response.
type poPrintItem struct {
	No string `json:"no"`
	// Code used to be pol.mat_code despite the printed column being labeled
	// "COST CODE" — a pre-existing mismatch. Now resolved to the line's
	// actual Cost Code (subject+job+group+subgroup, same convention as
	// pr_approval.go's PRLineItem.CostCode), falling back to mat_code when
	// the line has no cost_subgroup_id set.
	Code string `json:"code"`
	Desc string `json:"desc"`
	// SubDesc — the line's own remark (purchase_order_line.description), printed under the item name.
	SubDesc string `json:"subDesc"`
	// Spec — material_code's resolved spec_size.spec_description (same join
	// GetDetail already uses), empty string when the material has no spec set.
	Spec         string  `json:"spec"`
	Brand        string  `json:"brand"` // material brand; blank / "--" is hidden by the frontend
	Qty          float64 `json:"qty"`
	Unit         string  `json:"unit"`
	PricePerUnit float64 `json:"pricePerUnit"`
	// Disc/DiscType — pol.discount and pol.disc_type. The field used to be
	// literally called/keyed "discPct" and always assumed percent, even for
	// amt-type discounts, and disc_type was never selected at all — the
	// frontend's POItem/normalizeItem always read `disc`/`discType` (matching
	// what the live PO create form sends), so those always defaulted to
	// 0/'pct' against this endpoint's real data, silently zeroing every
	// per-line discount on the printed Total. Renamed/added to match.
	Disc     float64 `json:"disc"`
	DiscType string  `json:"discType"`
	// Disc2 / Disc3: ส่วนลดที่ 2 / 3 (%), printed after Disc as "5% + 3% + 2%".
	Disc2 float64 `json:"disc2"`
	Disc3 float64 `json:"disc3"`
	VatPct   float64 `json:"vatPct"`
	WhtPct   float64 `json:"whtPct"`
}

// poPrintData is the full response shape consumed by the PurchaseOrderPrint component.
type poPrintData struct {
	PONo string `json:"poNo"`
	// RevisionRound is how many times this PO has been edited-and-resent for re-approval
	// (COUNT of po_edit_log rows). 0 = original. poNo itself never changes; the print
	// component composes a suffix like "#R2" from this when > 0 — required correct here
	// since this is the literal printed/legal PO document.
	RevisionRound int    `json:"revisionRound"`
	PODate        string `json:"poDate"`
	PRNo          string `json:"prNo"`
	DeliveryDate  string `json:"deliveryDate"`
	// Project is the raw project_code — kept for any existing consumer, but
	// the print view now shows ProjectName instead (see PurchaseOrderPrint.tsx).
	Project string `json:"project"`
	// ProjectName resolved via LEFT JOIN project pj ON pj.project_code =
	// po.project_code — empty string when the PO has no project_code or it
	// doesn't match any project row.
	ProjectName string `json:"projectName"`
	// DeptCode / DeptName: purchase_order.dept_code and its departments.dept_name — empty strings when the PO has no department.
	DeptCode      string  `json:"deptCode"`
	DeptName      string  `json:"deptName"`
	DeliveryPlace string  `json:"deliveryPlace"`
	Job           string  `json:"job"`
	QuotationNo   string  `json:"quotationNo"`
	Tel           *string `json:"tel"`
	// ReceiverName/ReceiverPhone — purchase_order.receiver_name/receiver_phone,
	// both nullable free text (same fields GetDetail already exposes).
	ReceiverName  *string         `json:"receiverName"`
	ReceiverPhone *string         `json:"receiverPhone"`
	Supplier      poPrintSupplier `json:"supplier"`
	Items         []poPrintItem   `json:"items"`
	ExtraDiscAmt  float64         `json:"extraDiscAmt"`
	// SpecialDiscAmt: the PO's whole Special Discount (end-of-bill, migration 066). When it is averaged into the
	// lines it is taken back out of ExtraDiscAmt (discount_amount) so the print never counts it twice.
	// ส่วนลดที่ 2 / 3 are not in it: the print takes them off each line's Total from Disc2 / Disc3.
	SpecialDiscAmt float64 `json:"specialDiscAmt"`
	ShippingAmt   float64         `json:"shippingAmt"`
	VatAmt        float64         `json:"vatAmt"`
	WhtAmt        float64         `json:"whtAmt"`
	TotalAmt      float64         `json:"totalAmt"`
	NetAmt        float64         `json:"netAmt"`
	Remark        *string         `json:"remark"`
	UseDiscount   bool            `json:"useDiscount"`
	UseVat        bool            `json:"useVat"`
	UseWht        bool            `json:"useWht"`
	// ApprovalSignature: only populated when the PO's status is APPROVED — see
	// resolvePOApprovalSignature. Shared shape/resolution logic with POHandler.Get.
	ApprovalSignature *models.UserSignatureInfo `json:"approval_signature"`
	// CreatedByUsername: username of the PO creator (purchase_order.created_by), printed in the first signature box.
	CreatedByUsername string `json:"created_by_username"`
}

// PrintData godoc
// @Summary      Get print-ready data for a purchase order
// @Description  Aggregates purchase_order, purchase_order_line, supplier, project, location and purchase_request into the shape consumed by the PurchaseOrderPrint frontend component. "job" (po.job_code) and "quotationNo" (po.ref) are real columns. contractDelivery was removed — it never had a backing column, and the frontend's "Contract Delivery" label now displays receiver_name/receiver_phone instead.
// @Tags         Purchase Order
// @Security     BearerAuth
// @Produce      json
// @Param        id  path  int  true  "PO ID"
// @Success      200  {object}  fiber.Map
// @Failure      404  {object}  fiber.Map
// @Router       /po/{id}/print-data [get]
func (h *POHandler) PrintData(c *fiber.Ctx) error {
	id := c.Params("id")
	ctx := context.Background()

	var (
		poNo                        string
		revisionRound               int
		poDate                      time.Time
		expectedDate                *time.Time
		projectCode                 *string
		projectName                 *string
		locationText                *string
		receiverName                *string
		receiverPhone               *string
		jobCode                     *string
		poRef                       *string
		poPaymentTerms              *string
		remarks                     *string
		discountAmount              *float64
		specialAmount               float64
		specialAvg                  bool
		specialOnly                 float64
		vatAmount, whtAmount        float64
		totalAmount, netAmount      float64
		useDiscount, useVat, useWht *bool
		prNo                        *string
		supplierName                *string
		supplierAddress             *string
		supplierPaymentTerms        *string
		supplierContactName         *string
		supplierContactPhone        *string
		supplierSalesPerson         *string
		supplierSalesPersonPhone    *string
		status                      string
		approverID                  *int64
		approvedAt                  *time.Time
		approvedByID                *int64
		approvedByName              *string
		approvedBySigPath           *string
		approvedBySigMime           *string
		fallbackApproverName        *string
		fallbackApproverSigPath     *string
		fallbackApproverSigMime     *string
		createdByName               *string
		deptCode, deptName          *string
	)

	err := h.db.QueryRow(ctx, `
		SELECT po.po_no, po.po_date, po.expected_date, po.project_code, pj.project_name, po.location_text,
		       po.receiver_name, po.receiver_phone, po.job_code, po.ref,
		       po.payment_terms, po.remarks, po.discount_amount, po.use_discount, po.use_vat, po.use_wht,
		       po.vat_amount, po.wht_amount, po.total_amount, po.net_amount,
		       COALESCE(po.special_discount_amount, 0)::float8, COALESCE(po.special_discount_avg, false), COALESCE(po.special_discount_amount, 0)::float8,
		       pr.pr_no,
		       s.supplier_name, s.address, s.payment_terms, s.contact_name, s.contact_phone, s.sales_person, s.sales_person_phone,
		       (SELECT COUNT(*) FROM po_edit_log pel WHERE pel.po_id = po.id),
		       po.status, po.approver_id,
		       `+poApprovalSignatureSelect+`,
		       cu.username, po.dept_code, dpt.dept_name
		FROM purchase_order po
		LEFT JOIN supplier s ON s.id = po.supplier_id
		LEFT JOIN purchase_request pr ON pr.id = po.pr_id
		LEFT JOIN project pj ON pj.project_code = po.project_code
		LEFT JOIN users cu ON cu.id = po.created_by
		LEFT JOIN departments dpt ON dpt.dept_code = po.dept_code
		`+poApprovalSignatureJoins+`
		WHERE po.id = $1 AND po.deleted_at IS NULL`, id,
	).Scan(&poNo, &poDate, &expectedDate, &projectCode, &projectName, &locationText,
		&receiverName, &receiverPhone, &jobCode, &poRef,
		&poPaymentTerms, &remarks, &discountAmount, &useDiscount, &useVat, &useWht,
		&vatAmount, &whtAmount, &totalAmount, &netAmount, &specialAmount, &specialAvg, &specialOnly,
		&prNo,
		&supplierName, &supplierAddress, &supplierPaymentTerms, &supplierContactName, &supplierContactPhone, &supplierSalesPerson, &supplierSalesPersonPhone,
		&revisionRound,
		&status, &approverID,
		&approvedAt, &approvedByID, &approvedByName, &approvedBySigPath, &approvedBySigMime,
		&fallbackApproverName, &fallbackApproverSigPath, &fallbackApproverSigMime,
		&createdByName, &deptCode, &deptName,
	)
	if err != nil {
		return fiber.NewError(fiber.StatusNotFound, "PO not found")
	}

	approvalSignature := resolvePOApprovalSignature(status, approverID,
		approvedAt, approvedByID, approvedByName, approvedBySigPath, approvedBySigMime,
		fallbackApproverName, fallbackApproverSigPath, fallbackApproverSigMime)

	rows, err := h.db.Query(ctx, `
		SELECT pol.line_no, pol.mat_code, pol.description, pol.qty_ordered, pol.unit_price,
		       pol.discount, pol.disc_type, COALESCE(pol.discount2, 0)::float8, COALESCE(pol.discount3, 0)::float8, pol.wht_rate, mn.mat_name, u.unit_name,
		       ` + costCodeSQL("csub","cj","cg","csg") + ` AS cost_code,
		       ss.spec_description, b.brand_name
		FROM purchase_order_line pol
		LEFT JOIN material_code mc ON mc.mat_code = pol.mat_code
		LEFT JOIN mat_name mn ON mn.id = mc.mat_name_id
		LEFT JOIN unit u ON u.id = mc.unit_id
		LEFT JOIN spec_size ss ON ss.id = mc.spec_id
		LEFT JOIN brand b ON b.id = mc.brand_id
		LEFT JOIN cost_subgroup csg  ON csg.id = pol.cost_subgroup_id
		LEFT JOIN cost_group    cg   ON cg.id = csg.group_id
		LEFT JOIN cost_job      cj   ON cj.id = cg.job_id
		LEFT JOIN cost_subject  csub ON csub.id = cj.subject_id
		WHERE pol.po_id = $1
		ORDER BY pol.line_no`, id)
	if err != nil {
		return err
	}
	defer rows.Close()

	items := []poPrintItem{}
	for rows.Next() {
		var (
			lineNo      int
			matCode     string
			description *string
			qty         float64
			unitPrice   float64
			discount    *float64
			discType    string
			disc2       float64
			disc3       float64
			whtRate     *float64
			matName     *string
			unitName    *string
			costCode    *string
			specDesc    *string
			brandName   *string
		)
		if err := rows.Scan(&lineNo, &matCode, &description, &qty, &unitPrice, &discount, &discType, &disc2, &disc3, &whtRate, &matName, &unitName, &costCode, &specDesc, &brandName); err != nil {
			return err
		}

		// Item name first (material master), the line's remark underneath. A line with no material name
		// (e.g. created from a memo without a mat_code) has only the remark text, so it stays the name.
		desc, subDesc := "", ""
		remarkText := ""
		if description != nil {
			remarkText = strings.TrimSpace(*description)
		}
		if matName != nil && strings.TrimSpace(*matName) != "" {
			desc, subDesc = *matName, remarkText
		} else {
			desc = remarkText
		}
		unit := ""
		if unitName != nil {
			unit = *unitName
		}
		// Prefer the resolved Cost Code; fall back to "-" for lines with
		// no cost_subgroup_id set (the join chain leaves costCode nil there).
		code := "-"
		if costCode != nil && *costCode != "" {
			code = *costCode
		}

		items = append(items, poPrintItem{
			No:           strconv.Itoa(lineNo),
			Code:         code,
			Desc:         desc,
			SubDesc:      subDesc,
			Spec:         derefString(specDesc),
			Brand:        derefString(brandName),
			Qty:          qty,
			Unit:         unit,
			PricePerUnit: unitPrice,
			Disc:         derefFloat(discount),
			DiscType:     discType,
			Disc2:        disc2,
			Disc3:        disc3,
			VatPct:       0, // no per-line VAT rate column exists; PO-level VAT is a flat 7% (see handler notes)
			WhtPct:       derefFloat(whtRate),
		})
	}

	data := poPrintData{
		PONo:          poNo,
		RevisionRound: revisionRound,
		PODate:        poDate.Format("02/01/2006"),
		PRNo:          derefString(prNo),
		DeliveryDate:  formatPrintDate(expectedDate),
		Project:       derefString(projectCode),
		ProjectName:   derefString(projectName),
		DeptCode:      derefString(deptCode),
		DeptName:      derefString(deptName),
		DeliveryPlace: derefString(locationText),
		ReceiverName:  receiverName,
		ReceiverPhone: receiverPhone,
		// Job used to be a literal "***" placeholder — po.job_code has existed
		// since this session's earlier PR/PO "ประเภท Job" work; this handler
		// just never got updated.
		Job: derefString(jobCode),
		// QuotationNo used to be a literal "***" placeholder too — po.ref is
		// the actual quotation/reference number column and always existed;
		// this handler simply never selected it.
		QuotationNo: derefString(poRef),
		Tel:         supplierContactPhone,
		Supplier: poPrintSupplier{
			Name:          derefString(supplierName),
			Address1:      supplierAddress,
			TermOfPayment: firstNonNil(poPaymentTerms, supplierPaymentTerms),
			Contact:       supplierContactName,
			SalesPerson:   supplierSalesPerson,
			// ContactPhone is fed from sales_person_phone, not contact_phone — the
			// "เบอร์ติดต่อ" field on the Supplier edit form is paired with "พนักงานขาย"
			// in the same UI section and writes to sales_person_phone, confirmed live
			// (a supplier had sales_person/sales_person_phone set while contact_phone
			// stayed NULL). contact_phone is still selected above for the top-level
			// "tel" field, just no longer duplicated here.
			ContactPhone: supplierSalesPersonPhone,
		},
		Items:             items,
		ExtraDiscAmt:      derefFloat(discountAmount) - avgSpecial(specialOnly, specialAvg),
		SpecialDiscAmt:    specialAmount,
		ShippingAmt:       0,
		VatAmt:            vatAmount,
		WhtAmt:            whtAmount,
		TotalAmt:          totalAmount,
		NetAmt:            netAmount,
		Remark:            remarks,
		UseDiscount:       derefBool(useDiscount),
		UseVat:            derefBool(useVat),
		UseWht:            derefBool(useWht),
		ApprovalSignature: approvalSignature,
		CreatedByUsername: derefString(createdByName),
	}

	return c.JSON(fiber.Map{"success": true, "data": data})
}

// GetReceivablePOs godoc
// @Summary      List POs that are eligible for goods receiving (GRN)
// @Description  Returns approved POs that have not been fully received yet: status=APPROVED, status_receive IN (NOT_SENT, SENT, PARTIALLY_RECEIVED), and at least one line still OPEN or PARTIAL.
// @Tags         Purchase Order
// @Security     BearerAuth
// @Produce      json
// @Param        search    query  string  false  "search by po_no"
// @Param        page      query  int  false  "page"  default(1)
// @Param        page_size query  int  false  "page_size"  default(20)
// @Success      200  {object}  models.PaginatedResponse
// @Router       /po/receivable [get]
func (h *POHandler) GetReceivablePOs(c *fiber.Ctx) error {
	search := c.Query("search")
	page := max(c.QueryInt("page", 1), 1)
	size := min(c.QueryInt("page_size", 20), 100)
	offset := (page - 1) * size

	ctx := context.Background()
	filter := `
		FROM purchase_order po
		LEFT JOIN supplier s ON s.id = po.supplier_id
		LEFT JOIN project pj ON pj.project_code = po.project_code
		WHERE po.status = 'APPROVED'
		  AND po.order_type IN ('stock', 'cost')
		  AND po.status_receive IN ('NOT_SENT', 'SENT', 'PARTIALLY_RECEIVED')
		  AND EXISTS (
		      SELECT 1 FROM purchase_order_line pol
		      WHERE pol.po_id = po.id AND pol.status IN ('OPEN', 'PARTIAL')
		  )`
	args := []interface{}{}
	idx := 1
	if search != "" {
		filter += fmt.Sprintf(" AND po.po_no ILIKE $%d", idx)
		args = append(args, "%"+search+"%")
		idx++
	}

	var total int64
	if err := h.db.QueryRow(ctx, `SELECT COUNT(*) `+filter, args...).Scan(&total); err != nil {
		return err
	}

	args = append(args, size, offset)
	rows, err := h.db.Query(ctx, fmt.Sprintf(`
		SELECT po.id, po.po_no, po.po_date, po.supplier_id, po.status, po.status_receive,
		       (SELECT COUNT(*) FROM po_edit_log pel WHERE pel.po_id = po.id) AS revision_round,
		       s.supplier_name, po.project_code, pj.project_name, COALESCE(po.net_amount, 0)
		%s
		ORDER BY po.po_date DESC, po.po_no
		LIMIT $%d OFFSET $%d`, filter, idx, idx+1), args...)
	if err != nil {
		return err
	}
	defer rows.Close()

	type receivablePO struct {
		POID          int64     `json:"po_id"`
		PONo          string    `json:"po_no"`
		PODate        time.Time `json:"po_date"`
		SupplierID    *int64    `json:"supplier_id,omitempty"`
		Status        string    `json:"status"`
		StatusReceive string    `json:"status_receive"`
		// RevisionRound: see PurchaseOrder.RevisionRound. po_no never changes.
		RevisionRound int     `json:"revision_round"`
		SupplierName  *string `json:"supplier_name,omitempty"`
		ProjectCode   *string `json:"project_code,omitempty"`
		ProjectName   *string `json:"project_name,omitempty"`
		NetAmount     float64 `json:"net_amount"`
	}

	items := []receivablePO{}
	for rows.Next() {
		var r receivablePO
		if err := rows.Scan(&r.POID, &r.PONo, &r.PODate, &r.SupplierID, &r.Status, &r.StatusReceive, &r.RevisionRound,
			&r.SupplierName, &r.ProjectCode, &r.ProjectName, &r.NetAmount); err != nil {
			return err
		}
		items = append(items, r)
	}

	totalPages := int(total)/size + 1
	return c.JSON(fiber.Map{
		"success": true,
		"data":    models.PaginatedResponse{Data: items, Total: total, Page: page, PageSize: size, TotalPages: totalPages},
	})
}

// GetReceivableLines godoc
// @Summary      List the not-yet-fully-received lines of a PO
// @Description  Returns purchase_order_line rows with status IN (OPEN, PARTIAL) for the given PO, including qty_remaining = qty_ordered - qty_received, so the GRN form can prevent over-receiving.
// @Tags         Purchase Order
// @Security     BearerAuth
// @Produce      json
// @Param        id  path  int  true  "PO ID"
// @Success      200  {object}  fiber.Map
// @Failure      404  {object}  fiber.Map
// @Router       /po/{id}/receivable-lines [get]
func (h *POHandler) GetReceivableLines(c *fiber.Ctx) error {
	poID, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid PO id")
	}
	ctx := context.Background()

	var exists bool
	if err := h.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM purchase_order WHERE id=$1)`, poID).Scan(&exists); err != nil {
		return err
	}
	if !exists {
		return fiber.NewError(fiber.StatusNotFound, "PO not found")
	}

	rows, err := h.db.Query(ctx, `
		SELECT pol.id, pol.po_id, pol.line_no, pol.mat_code, pol.qty_ordered, pol.qty_received,
		       (pol.qty_ordered - pol.qty_received) AS qty_remaining, pol.unit_price, pol.status,
		       mn.mat_name
		FROM purchase_order_line pol
		LEFT JOIN material_code mc ON mc.mat_code = pol.mat_code
		LEFT JOIN mat_name mn ON mn.id = mc.mat_name_id
		WHERE pol.po_id = $1 AND pol.status IN ('OPEN', 'PARTIAL')
		ORDER BY pol.line_no`, poID)
	if err != nil {
		return err
	}
	defer rows.Close()

	type receivableLine struct {
		LineID       int64   `json:"line_id"`
		POID         int64   `json:"po_id"`
		LineNo       int     `json:"line_no"`
		MatCode      string  `json:"mat_code"`
		MatName      *string `json:"mat_name,omitempty"`
		QtyOrdered   float64 `json:"qty_ordered"`
		QtyReceived  float64 `json:"qty_received"`
		QtyRemaining float64 `json:"qty_remaining"`
		UnitPrice    float64 `json:"unit_price"`
		Status       string  `json:"status"`
	}

	items := []receivableLine{}
	for rows.Next() {
		var l receivableLine
		if err := rows.Scan(&l.LineID, &l.POID, &l.LineNo, &l.MatCode, &l.QtyOrdered, &l.QtyReceived,
			&l.QtyRemaining, &l.UnitPrice, &l.Status, &l.MatName); err != nil {
			return err
		}
		items = append(items, l)
	}

	return c.JSON(fiber.Map{"success": true, "data": items})
}

func formatPrintDate(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.Format("02/01/2006")
}

func derefString(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func derefFloat(f *float64) float64 {
	if f == nil {
		return 0
	}
	return *f
}

func derefBool(b *bool) bool {
	if b == nil {
		return false
	}
	return *b
}

func firstNonNil(vals ...*string) *string {
	for _, v := range vals {
		if v != nil && strings.TrimSpace(*v) != "" {
			return v
		}
	}
	return nil
}

// poApprovalSignatureJoins is the shared SQL fragment resolving "who actually approved this PO"
// — appended after a query's other JOINs, referencing the `po` alias. Selects (in order):
// al.action_at, al.action_by, au.full_name, au.username, NULL, fb.full_name, fb.username, NULL — 8 columns, matching
// resolvePOApprovalSignature's parameters 1:1. Shared by POHandler.Get and POHandler.PrintData
// so the two never drift apart.
const poApprovalSignatureJoins = `
		LEFT JOIN LATERAL (
		    SELECT x.action_at, x.action_by FROM (
		        SELECT action_at, action_by FROM approval_log
		        WHERE doc_type = 'PO' AND doc_id = po.id AND action = 'APPROVE'
		        UNION ALL
		        SELECT changed_at, changed_by FROM po_status_log
		        WHERE po_id = po.id AND to_status = 'APPROVED'
		    ) x ORDER BY x.action_at DESC LIMIT 1
		) al ON true
		LEFT JOIN users au ON au.id = al.action_by
		LEFT JOIN users fb ON fb.id = po.approver_id`

// The two NULL columns are where the signature mime types used to be (signature images are no longer
// printed — approval is shown by user ID); kept so every caller's Scan stays 8 columns.
const poApprovalSignatureSelect = `al.action_at, al.action_by, au.full_name, au.username, NULL::text,
		       fb.full_name, fb.username, NULL::text`

// resolvePOApprovalSignature builds the approval_signature response value from the raw columns
// poApprovalSignatureSelect/poApprovalSignatureJoins produce. Returns nil whenever status isn't
// APPROVED or no approver can be identified. Since 2026-11-26 the prints show the approver's
// username instead of a signature image, so no signature file is read and signature_data_url is empty.
// "Approver" = whoever performed the latest APPROVE in approval_log; falls back to
// po.approver_id (the assigned approver, not necessarily who clicked approve) only when no
// approval_log row exists at all (old records predating approval_log usage).
func resolvePOApprovalSignature(
	status string, approverID *int64,
	approvedAt *time.Time, approvedByID *int64, approvedByName, approvedByUsername, _ *string,
	fallbackName, fallbackUsername, _ *string,
) *models.UserSignatureInfo {
	if status != "APPROVED" {
		return nil
	}

	var userID int64
	var fullName, username string
	if approvedByID != nil {
		userID = *approvedByID
		fullName = derefStr(approvedByName)
		username = derefStr(approvedByUsername)
	} else if approverID != nil {
		userID = *approverID
		fullName = derefStr(fallbackName)
		username = derefStr(fallbackUsername)
	}
	if userID == 0 {
		return nil
	}
	return &models.UserSignatureInfo{
		UserID:     userID,
		FullName:   fullName,
		Username:   username,
		ApprovedAt: approvedAt,
	}
}
