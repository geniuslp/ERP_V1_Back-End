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

	"erp-api/internal/middleware"
	"erp-api/internal/models"

	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type PRHandler struct {
	db *pgxpool.Pool
}

func NewPRHandler(db *pgxpool.Pool) *PRHandler {
	return &PRHandler{db: db}
}

// validateMatCodesExist checks that every mat_code in matCodes has a matching row in
// material_code, returning a clear 400 error naming the first missing one instead of letting
// the INSERT fail on the mat_code FK constraint with a raw Postgres error.
func validateMatCodesExist(ctx context.Context, db *pgxpool.Pool, matCodes []string) error {
	seen := make(map[string]bool)
	var codes []string
	for _, m := range matCodes {
		if m == "" || seen[m] {
			continue
		}
		seen[m] = true
		codes = append(codes, m)
	}
	if len(codes) == 0 {
		return nil
	}

	rows, err := db.Query(ctx, `SELECT mat_code FROM material_code WHERE mat_code = ANY($1)`, codes)
	if err != nil {
		return err
	}
	defer rows.Close()

	found := make(map[string]bool)
	for rows.Next() {
		var m string
		if err := rows.Scan(&m); err != nil {
			return err
		}
		found[m] = true
	}
	if err := rows.Err(); err != nil {
		return err
	}

	for _, m := range codes {
		if !found[m] {
			return fiber.NewError(fiber.StatusBadRequest, fmt.Sprintf("Material Code '%s' นี้ไม่มีในระบบ ไม่สามารถบันทึกได้", m))
		}
	}
	return nil
}

// ListPR godoc
// NOTE: this handler is currently unreachable — RegisterPRApprovalRoutes (routes/pr.go)
// registers PRApprovalHandler.List on the same GET /pr path, after this one, and wins.
// Left as-is / not fixed here since it's out of scope for this task; see pr_approval.go
// for the endpoint that actually backs GET /pr today.
// @Summary      List purchase requests
// @Tags         Purchase Request
// @Security     BearerAuth
// @Produce      json
// @Param        status    query  string  false  "status filter"
// @Param        priority  query  string  false  "priority filter"
// @Param        page      query  int     false  "page"  default(1)
// @Param        page_size query  int     false  "page_size"  default(20)
// @Success      200  {object}  models.PaginatedResponse
// @Router       /pr [get]
func (h *PRHandler) List(c *fiber.Ctx) error {
	page := max(c.QueryInt("page", 1), 1)
	size := min(c.QueryInt("page_size", 20), 100)
	offset := (page - 1) * size

	// v_pr_full (migrations/010_pr_memo_view.sql) is NOT applied on this live DB — it also
	// joins on pr.location_code, a column that no longer exists on purchase_request (the
	// table only has location_text now), so even re-running that migration as-is would fail.
	// Queries directly against purchase_request + joins instead, per CLAUDE.md's standing
	// "no VIEW in the DB — join directly" rule. location_type is dropped (it only existed
	// via the location-master join this view depended on, and nothing in the frontend reads
	// it — grepped clean). memo_id/memo_no added here (was previously only on GET /pr/:id
	// equivalents; PR list never carried it before this fix).
	var total int64
	err := h.db.QueryRow(context.Background(), `SELECT COUNT(*) FROM purchase_request`).Scan(&total)
	if err != nil {
		log.Printf("❌ count error: %v", err)
		return c.Status(500).JSON(fiber.Map{"success": false, "message": err.Error()})
	}

	rows, err := h.db.Query(context.Background(), `
		SELECT pr.id, pr.pr_no, pr.pr_date, pr.required_date, pr.status, pr.priority,
		       u.full_name, pr.location_text, w.warehouse_name,
		       (SELECT COUNT(*) FROM purchase_request_line prl WHERE prl.pr_id = pr.id),
		       pr.remarks, pr.created_at, pr.memo_id, m.memo_no,
		       (SELECT psl.changed_at FROM pr_status_log psl
		        WHERE psl.pr_id = pr.id AND psl.to_status = 'COMPLETED'
		        ORDER BY psl.changed_at DESC LIMIT 1) AS approved_at
		FROM purchase_request pr
		LEFT JOIN users u ON u.id = pr.requested_by
		LEFT JOIN warehouse w ON w.warehouse_code = pr.warehouse_code
		LEFT JOIN memo m ON m.id = pr.memo_id
		ORDER BY pr.created_at DESC LIMIT $1 OFFSET $2`, size, offset)
	if err != nil {
		log.Printf("❌ query error: %v", err)
		return c.Status(500).JSON(fiber.Map{"success": false, "message": err.Error()})
	}
	defer rows.Close()

	type PRRow struct {
		PRID          int64      `json:"pr_id"`
		PRNo          string     `json:"pr_no"`
		PRDate        time.Time  `json:"pr_date"`
		RequiredDate  *time.Time `json:"required_date,omitempty"`
		Status        string     `json:"status"`
		Priority      string     `json:"priority"`
		RequestedBy   *string    `json:"requested_by,omitempty"`
		LocationName  *string    `json:"location_name,omitempty"`
		WarehouseName *string    `json:"warehouse_name,omitempty"`
		LineCount     int        `json:"line_count"`
		Remarks       *string    `json:"remarks,omitempty"`
		CreatedAt     time.Time  `json:"created_at"`
		MemoID        *int64     `json:"memo_id,omitempty"`
		MemoNo        *string    `json:"memo_no,omitempty"`
		ApprovedAt    *time.Time `json:"approved_at,omitempty"`
	}

	var items []PRRow
	for rows.Next() {
		var r PRRow
		if err := rows.Scan(
			&r.PRID, &r.PRNo, &r.PRDate, &r.RequiredDate, &r.Status, &r.Priority,
			&r.RequestedBy, &r.LocationName, &r.WarehouseName,
			&r.LineCount, &r.Remarks, &r.CreatedAt, &r.MemoID, &r.MemoNo, &r.ApprovedAt,
		); err != nil {
			log.Printf("❌ scan error: %v", err)
			return c.Status(500).JSON(fiber.Map{"success": false, "message": err.Error()})
		}
		items = append(items, r)
	}

	if items == nil {
		items = []PRRow{}
	}

	totalPages := int(total)/size + 1
	return c.JSON(fiber.Map{
		"success": true,
		"data": models.PaginatedResponse{
			Data:       items,
			Total:      total,
			Page:       page,
			PageSize:   size,
			TotalPages: totalPages,
		},
	})
}

// CreatePR godoc
// @Summary      Create purchase request
// @Description  job_code is required — one of the 12 fixed job type codes (MP, ME, MS, MF, MG, MH, FS, FP, FB, DE, RE, G).
// @Description  lines[].deduct_stock (optional, default true): whether Submit should reserve this line against stock_item.qty. false skips deduction entirely — the whole qty routes to qty_to_order for PO.
// @Description  Head cost codes (cost_subgroup.is_head) are rejected with 400 "Cost Code นี้เป็น Head ไม่สามารถเลือกใช้ได้ …" when the value is NEW or CHANGED vs what the document already stores.
// @Tags         Purchase Request
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Param        body  body      models.CreatePRRequest  true  "PR data"
// @Success      201   {object}  fiber.Map
// @Failure      400   {object}  fiber.Map
// @Description  pr_no is generated server-side at save time (pr_number_counter, inside the create transaction); any pr_no in the body is ignored. Response data: {"id": <int>, "pr_no": "PRYYYYMM-NNNN"}.
// @Router       /pr [post]
func (h *PRHandler) Create(c *fiber.Ctx) error {
	var req models.CreatePRRequest
	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid request body")
	}
	if req.LocationText == "" {
		return fiber.NewError(fiber.StatusBadRequest, "location_text is required")
	}
	if len(req.Lines) == 0 {
		return fiber.NewError(fiber.StatusBadRequest, "at least one line required")
	}
	matCodes := make([]string, len(req.Lines))
	for i, line := range req.Lines {
		matCodes[i] = line.MatCode
	}
	if err := validateMatCodesExist(context.Background(), h.db, matCodes); err != nil {
		return err
	}

	for _, line := range req.Lines {
		if line.CostSubgroupID == nil {
			continue
		}
		var exists bool
		if err := h.db.QueryRow(context.Background(),
			`SELECT EXISTS(SELECT 1 FROM cost_subgroup WHERE id = $1)`, *line.CostSubgroupID,
		).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			return fiber.NewError(fiber.StatusBadRequest, fmt.Sprintf("cost_subgroup_id %d not found for mat_code %s", *line.CostSubgroupID, line.MatCode))
		}
	}

	if req.Status == "" {
		req.Status = "DRAFT"
	}
	if req.Status != "DRAFT" && !isPRSubmitStatus(req.Status) {
		return fiber.NewError(fiber.StatusBadRequest, "status must be DRAFT or PENDING_APPROVAL")
	}

	{
		ids := make([]*int64, len(req.Lines))
		for i, l := range req.Lines {
			ids[i] = l.CostSubgroupID
		}
		if err := requireNonHeadCostCodes(context.Background(), h.db, ids, nil); err != nil {
			return err
		}
	}

	if req.OrderType == "" {
		req.OrderType = "stock"
	}
	if err := validateOrderType(req.OrderType); err != nil {
		return err
	}
	if IsAssetOrOfficeType(req.OrderType) {
		for i, line := range req.Lines {
			if err := requireOHCostSubgroup(context.Background(), h.db, line.CostSubgroupID, fmt.Sprintf("lines[%d]", i)); err != nil {
				return err
			}
		}
	}

	// order_type='stock' no longer accepts warehouse_code directly from the client — it's
	// derived server-side from the selected project's project.warehouse_code (populated only
	// for the 4 internal warehouse-projects, 2026-WH-001..004). Any warehouse_code the client
	// sent is overridden below.
	if req.OrderType == "stock" {
		if req.ProjectCode == nil || strings.TrimSpace(*req.ProjectCode) == "" {
			return fiber.NewError(fiber.StatusBadRequest, "project_code is required when order_type is 'stock'")
		}
		var stockWarehouseCode *string
		if err := h.db.QueryRow(context.Background(),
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
	}

	if req.PRType == "" {
		req.PRType = "PO_WO"
	}
	if req.PRType != "PO_WO" && req.PRType != "PO_ONLY" && req.PRType != "WO_ONLY" {
		return fiber.NewError(fiber.StatusBadRequest, "pr_type must be 'PO_WO', 'PO_ONLY', or 'WO_ONLY'")
	}

	// A PR created from a memo inherits the memo's job when the client sent none.
	if req.MemoID != nil && strings.TrimSpace(req.JobCode) == "" {
		mj, err := memoJobCode(context.Background(), h.db, *req.MemoID)
		if err != nil {
			return err
		}
		req.JobCode = mj
	}

	if IsAssetOrOfficeType(req.OrderType) {
		// Asset/office types: project/warehouse optional, job_code defaults to the General/OH
		// job and need not be one of the project's job_codes[].
		if strings.TrimSpace(req.JobCode) == "" {
			req.JobCode = DefaultAssetJobCode
		}
		if err := ValidateAssetJobCode(req.JobCode); err != nil {
			return err
		}
	} else {
		if strings.TrimSpace(req.JobCode) == "" {
			return fiber.NewError(fiber.StatusBadRequest, "job_code is required")
		}
		if err := validateJobCodeForProject(context.Background(), h.db, req.JobCode, req.ProjectCode); err != nil {
			return err
		}
	}

	if req.MemoID != nil {
		// A memo may feed many PRs now; exclusivity is per memo_line (see claimMemoLines).
		// Snapshot the memo's delivery_location into location_text at selection time —
		// only when the memo actually has one set, otherwise keep the client-supplied value.
		var memoDeliveryLocation *string
		if err := h.db.QueryRow(context.Background(),
			`SELECT delivery_location FROM public.memo WHERE id = $1`, *req.MemoID,
		).Scan(&memoDeliveryLocation); err != nil {
			return fiber.NewError(fiber.StatusBadRequest, "memo not found")
		}
		if memoDeliveryLocation != nil && strings.TrimSpace(*memoDeliveryLocation) != "" {
			req.LocationText = *memoDeliveryLocation
		}
	}

	// pr_no is generated inside createPRTx (pr_number_counter), so no
	// retry-on-collision loop is needed here anymore — the sequence guarantees uniqueness.
	if isPRSubmitStatus(req.Status) && req.OrderType == "cost" && req.ProjectCode == nil {
		return fiber.NewError(fiber.StatusBadRequest, "ต้องระบุโครงการก่อนส่งใบขอซื้อประเภทซื้อเข้าโครงการ")
	}
	if isPRSubmitStatus(req.Status) {
		ids := make([]*int64, len(req.Lines))
		for i, l := range req.Lines {
			ids[i] = l.CostSubgroupID
		}
		if err := validateLinesHaveCostCode(ids); err != nil {
			return err
		}
	}
	var actorID int64
	if claims := middleware.GetClaims(c); claims != nil {
		actorID = claims.UserID
	} else {
		actorID = req.CreatedBy
	}
	prID, prNo, err := h.createPRTx(context.Background(), req, actorID)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "purchase_request_pr_no_key" {
			return fiber.NewError(fiber.StatusConflict, "เลขที่เอกสาร PR ซ้ำ กรุณาลองบันทึกอีกครั้ง")
		}
		return err
	}

	return c.Status(fiber.StatusCreated).JSON(fiber.Map{
		"success": true,
		"data":    fiber.Map{"id": prID, "pr_no": prNo},
	})
}

// createPRTx runs the PR header+lines+attachments insert inside its own transaction. The pr_no is
// allocated here from pr_number_counter immediately before the header INSERT (so the counter row
// lock is held as briefly as possible and rolls back with the transaction); any client-sent pr_no
// is ignored. Returns the pgconn duplicate-key error unwrapped.
func (h *PRHandler) createPRTx(ctx context.Context, req models.CreatePRRequest, actorID int64) (int64, string, error) {
	tx, err := h.db.Begin(ctx)
	if err != nil {
		return 0, "", err
	}
	defer tx.Rollback(ctx)

	now := bangkokNow()
	seq, err := nextMonthlyNumber(ctx, tx, "pr_number_counter", now)
	if err != nil {
		return 0, "", err
	}
	prNo := formatPRNo(now, seq)

	// 0. A Memo PD link must point at an APPROVED Memo PD (same project when the PR has one)
	if req.MemoPDID != nil {
		var mpStatus, mpProject string
		if err := tx.QueryRow(ctx, `SELECT status, project_code FROM memo_pd WHERE id = $1`, *req.MemoPDID).Scan(&mpStatus, &mpProject); err != nil {
			return 0, "", fiber.NewError(fiber.StatusBadRequest, "ไม่พบ Memo PD ที่อ้างอิง")
		}
		if mpStatus != "APPROVED" {
			return 0, "", fiber.NewError(fiber.StatusBadRequest, "Memo PD ที่อ้างอิงยังไม่ได้รับการอนุมัติ")
		}
		if req.ProjectCode != nil && *req.ProjectCode != "" && *req.ProjectCode != mpProject {
			return 0, "", fiber.NewError(fiber.StatusBadRequest, "Memo PD ที่อ้างอิงอยู่คนละโครงการกับ PR")
		}
		// one rejected item holds the whole document until the production manager removes it
		var rejected bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM memo_pd_item WHERE memo_pd_id = $1 AND rejected_at IS NOT NULL)`, *req.MemoPDID).Scan(&rejected); err != nil {
			return 0, "", err
		}
		if rejected {
			return 0, "", fiber.NewError(fiber.StatusBadRequest, "Memo PD นี้มีรายการที่ถูก Reject รอผู้จัดการฝ่ายผลิตพิจารณา จึงยังเปิด PR ไม่ได้")
		}
	}

	// 1. Insert PR header
	var prID int64
	err = tx.QueryRow(ctx, `
		INSERT INTO purchase_request
		    (pr_no, pr_date, requested_by, location_text, warehouse_code, required_date,
		     project_code, dept_code, status, order_type, pr_type, job_code, remarks, memo_id, memo_pd_id, created_at, updated_at, created_by, updated_by)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$16,now(),now(),$15,$15)
		RETURNING id`,
		prNo, req.PRDate, req.RequestedBy, req.LocationText, req.WarehouseCode,
		req.RequiredDate, req.ProjectCode, req.DeptCode, "DRAFT", req.OrderType, req.PRType, req.JobCode, req.Remarks, req.MemoID, req.CreatedBy, req.MemoPDID,
	).Scan(&prID)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return 0, "", pgErr
		}
		return 0, "", fiber.NewError(fiber.StatusInternalServerError, "failed to create PR: "+err.Error())
	}

	// 1b. Lines that take a memo_line: validate + lock in this same tx (409 if another active PR has it).
	memoLineIDs := make([]*int64, len(req.Lines))
	for i, l := range req.Lines {
		memoLineIDs[i] = l.MemoLineID
	}
	if err := claimMemoLines(ctx, tx, req.MemoID, prID, memoLineIDs); err != nil {
		return 0, "", err
	}

	// 2. Insert lines
	for _, line := range req.Lines {
		deductStock := true
		if line.DeductStock != nil {
			deductStock = *line.DeductStock
		}
		if IsAssetOrOfficeType(req.OrderType) {
			deductStock = false // never reserve/deduct warehouse stock for asset/office types
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO purchase_request_line (pr_id, line_no, mat_code, qty_requested, status, cost_subgroup_id, deduct_stock, remarks, memo_line_id, memo_pd_item_id)
			VALUES ($1,$2,$3,$4,'OPEN',$5,$6,$7,$8,$9)`,
			prID, line.LineNo, line.MatCode, line.QtyRequested, line.CostSubgroupID, deductStock, line.Remarks, line.MemoLineID, line.MemoPDItemID,
		); err != nil {
			return 0, "", fiber.NewError(fiber.StatusInternalServerError, "failed to insert line: "+err.Error())
		}
	}

	// 3. Insert attachments (if any) — file_path came from a prior /upload/pr call; verify the
	// file is actually on disk before creating a row that references it (see fileurl.go).
	for _, att := range req.Attachments {
		if err := checkAttachmentOnDisk(att.FilePath, att.FileName); err != nil {
			return 0, "", err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO pr_attachment (pr_id, file_name, file_path, file_size, file_type, uploaded_by, uploaded_at)
			VALUES ($1,$2,$3,$4,$5,$6,now())`,
			prID, att.FileName, att.FilePath, att.FileSize, att.FileType, req.CreatedBy,
		); err != nil {
			return 0, "", fiber.NewError(fiber.StatusInternalServerError, "failed to insert attachment: "+err.Error())
		}
	}

	// 4. Client asked to submit: same as POST /pr/{id}/submit (send for approval), same tx.
	if isPRSubmitStatus(req.Status) {
		if err := validateNoMixedDeductStock(ctx, tx, prID); err != nil {
			return 0, "", err
		}
		if err := h.requestApprovalTx(ctx, tx, prID, prNo, req.ApproverID, "DRAFT", actorID, "created and sent for approval"); err != nil {
			return 0, "", err
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return 0, "", err
	}
	return prID, prNo, nil
}

// SubmitPR godoc
// @Summary      Submit PR for approval (DRAFT/REJECTED -> PENDING_APPROVAL)
// @Description  Body {"approver_id": n} is required: the approver is picked from GET /master/eligible-approvers?doc_type=PR (400 otherwise). The PR becomes PENDING_APPROVAL and an approval_request is opened; stock is NOT reserved yet — that happens when the approver approves (PUT /approval/PR/{id}/approve -> COMPLETED, see PostApprove). Every line must have a cost_subgroup_id, otherwise 400 "กรุณาระบุ Cost Code ให้ครบทุกรายการก่อนส่ง (บรรทัดที่ N, ...)". DRAFT saves are not affected. The same rule applies to POST /pr and PUT /pr/{id} when status is a submit status.
// @Tags         Purchase Request
// @Security     BearerAuth
// @Produce      json
// @Param        id    path  int     true  "PR ID"
// @Param        body  body  object  true  "{approver_id}"
// @Success      200  {object}  fiber.Map
// @Failure      400  {object}  fiber.Map  "missing cost code on one or more lines, no/ineligible approver, or other validation error"
// @Failure      409  {object}  fiber.Map  "active PO linked to this PR"
// @Router       /pr/{id}/submit [post]
func (h *PRHandler) Submit(c *fiber.Ctx) error {
	claims := middleware.GetClaims(c)
	id, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid PR id")
	}
	ctx := context.Background()

	var currentStatus string
	var prNo string
	var orderType string
	var projectCode *string
	if err := h.db.QueryRow(ctx,
		`SELECT status, pr_no, order_type, project_code FROM purchase_request WHERE id=$1 AND deleted_at IS NULL`, id,
	).Scan(&currentStatus, &prNo, &orderType, &projectCode); err != nil {
		return fiber.NewError(fiber.StatusNotFound, "PR not found")
	}
	if currentStatus != "DRAFT" && currentStatus != "REJECTED" {
		return fiber.NewError(fiber.StatusBadRequest, fmt.Sprintf("cannot submit PR in status: %s", currentStatus))
	}
	var body struct {
		ApproverID *int64 `json:"approver_id"`
	}
	_ = c.BodyParser(&body)
	if orderType == "cost" && projectCode == nil {
		return fiber.NewError(fiber.StatusBadRequest, "ต้องระบุโครงการก่อนส่งใบขอซื้อประเภทซื้อเข้าโครงการ")
	}

	{
		rows, err := h.db.Query(ctx, `SELECT cost_subgroup_id FROM purchase_request_line WHERE pr_id=$1 ORDER BY line_no`, id)
		if err != nil {
			return err
		}
		var ids []*int64
		for rows.Next() {
			var cs *int64
			if err := rows.Scan(&cs); err != nil {
				rows.Close()
				return err
			}
			ids = append(ids, cs)
		}
		rows.Close()
		if err := validateLinesHaveCostCode(ids); err != nil {
			return err
		}
	}

	tx, err := h.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	if err := lockPRLines(ctx, tx, id); err != nil {
		return err
	}
	if err := requireNoActivePOLink(ctx, tx, id); err != nil {
		return err
	}
	if err := validateNoMixedDeductStock(ctx, tx, id); err != nil {
		return err
	}
	if err := h.requestApprovalTx(ctx, tx, id, prNo, body.ApproverID, currentStatus, claims.UserID, "submitted for approval"); err != nil {
		return err
	}

	if err := tx.Commit(ctx); err != nil {
		return err
	}
	return c.JSON(fiber.Map{"success": true, "message": "PR sent for approval"})
}

// pgQuerier is satisfied by both *pgxpool.Pool and pgx.Tx.
type pgQuerier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

// prEditableStatuses: a PR may be edited from any of these statuses as long as no active PO is
// linked to it (see requireNoActivePOLink). CANCELLED stays non-editable.
var prEditableStatuses = map[string]bool{
	"DRAFT": true, "PENDING_APPROVAL": true, "REJECTED": true,
	"COMPLETED": true, "STOCK_CHECK": true, "PARTIALLY_FILLED": true, "FULFILLED": true,
}

// isPRSubmitStatus: what a client sends as `status` to mean "send for approval". COMPLETED is kept for callers
// written before PR approval existed; it no longer completes the PR directly.
func isPRSubmitStatus(s string) bool { return s == "PENDING_APPROVAL" || s == "COMPLETED" }

func isPREditableStatus(status string) bool { return prEditableStatuses[status] }

// sqlActivePOPredicate is THE definition of an "active" PO for the PR<->PO link: not CANCELLED and
// not soft-deleted. Shared by requireNoActivePOLink and the activepo CTE behind has_active_po_link
// in GET /pr (pr_approval.go) so the two can never drift apart. Requires alias po.
const sqlActivePOPredicate = `po.status != 'CANCELLED' AND po.deleted_at IS NULL`

// sqlActivePOLinks yields one row per (PR, active PO) pair: every PO with at least one
// purchase_order_line referencing a line of the PR. Single source for the helpers below and for
// the activepo CTE in GET /pr (pr_approval.go), so has_active_po_link / linked_pos / the 409 guard
// all agree. purchase_order's PK column is id (exposed as po_id).
const sqlActivePOLinks = `
	SELECT DISTINCT prl.pr_id, po.id AS po_id, po.po_no, po.status
	FROM purchase_request_line prl
	JOIN purchase_order_line pol ON pol.pr_line_id = prl.id
	JOIN purchase_order po ON po.id = pol.po_id
	WHERE ` + sqlActivePOPredicate

// LinkedPO is one active PO linked to a PR (list/detail field linked_pos).
type LinkedPO struct {
	POID   int64  `json:"po_id"`
	PONo   string `json:"po_no"`
	Status string `json:"status"`
}

// fetchLinkedPOs returns the PR's active linked POs ordered by po_no; never nil.
func fetchLinkedPOs(ctx context.Context, q pgQuerier, prID int64) ([]LinkedPO, error) {
	rows, err := q.Query(ctx, `SELECT po_id, po_no, status FROM (`+sqlActivePOLinks+`) x WHERE x.pr_id = $1 ORDER BY po_no`, prID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []LinkedPO{}
	for rows.Next() {
		var l LinkedPO
		if err := rows.Scan(&l.POID, &l.PONo, &l.Status); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

// requireNoActivePOLink returns 409 (plain Thai message naming up to 5 POs, no SQL wording) when
// any line of the PR is referenced by an active PO. Call it before any write.
func requireNoActivePOLink(ctx context.Context, q pgQuerier, prID int64) error {
	pos, err := fetchLinkedPOs(ctx, q, prID)
	if err != nil {
		return err
	}
	if len(pos) == 0 {
		return nil
	}
	const maxNamed = 5
	names := make([]string, 0, maxNamed)
	for i, po := range pos {
		if i == maxNamed {
			break
		}
		names = append(names, po.PONo)
	}
	msg := "ไม่สามารถแก้ไขได้ เนื่องจากมี PO ผูกอยู่: " + strings.Join(names, ", ")
	if len(pos) > maxNamed {
		msg += fmt.Sprintf(" และอีก %d ใบ", len(pos)-maxNamed)
	}
	return fiber.NewError(fiber.StatusConflict, msg)
}

// fetchLinkedWOs returns the numbers of the live work orders that took this PR (a WO takes the whole PR by
// work_order.pr_id; CANCELLED / REJECTED ones do not count — same rule as sqlPRNotUsedByWO).
func fetchLinkedWOs(ctx context.Context, q pgQuerier, prID int64) ([]string, error) {
	rows, err := q.Query(ctx, `
		SELECT w.wo_no FROM work_order w
		WHERE w.pr_id = $1 AND w.status NOT IN ('CANCELLED','REJECTED')
		ORDER BY w.wo_no`, prID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var no string
		if err := rows.Scan(&no); err != nil {
			return nil, err
		}
		out = append(out, no)
	}
	return out, rows.Err()
}

// requireNoActiveWOLink returns 409 (plain Thai message, no SQL wording) when a live work order took this PR.
// Called before a PR is edited, reopened or deleted — NOT before submit-for-approval, so a PR that was already
// pulled back to DRAFT while its WO exists can still be sent for approval again.
func requireNoActiveWOLink(ctx context.Context, q pgQuerier, prID int64) error {
	wos, err := fetchLinkedWOs(ctx, q, prID)
	if err != nil {
		return err
	}
	if len(wos) == 0 {
		return nil
	}
	return fiber.NewError(fiber.StatusConflict, "ไม่สามารถแก้ไขได้ เนื่องจากมี WO ผูกอยู่ กรุณายกเลิก WO ก่อน: "+strings.Join(wos, ", "))
}

// lockPRLines serialises with PO creation (which locks the same PR lines FOR UPDATE), so the
// active-PO-link check that follows cannot miss a PO committed concurrently.
func lockPRLines(ctx context.Context, tx pgx.Tx, prID int64) error {
	rows, err := tx.Query(ctx, `SELECT id FROM purchase_request_line WHERE pr_id=$1 FOR UPDATE`, prID)
	if err != nil {
		return err
	}
	rows.Close()
	return rows.Err()
}

// reopenPRTx moves a non-DRAFT PR back to DRAFT inside the caller's tx: reverses stock/project
// credit (reversePRStockTx keeps its 409 when the project already consumed the material), resets
// the reservation split, writes pr_status_log + erp_audit_log. Shared by Reopen and Update.
func reopenPRTx(ctx context.Context, tx pgx.Tx, prID int64, prNo, fromStatus string, userID int64, remarks string) error {
	if err := reversePRStockTx(ctx, tx, prID, userID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx,
		`UPDATE purchase_request_line SET qty_reserved = 0, qty_to_order = qty_requested WHERE pr_id = $1`, prID,
	); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE purchase_request SET status='DRAFT', updated_at=NOW() WHERE id=$1`, prID); err != nil {
		return err
	}
	// taking the PR back (reopen / edit) withdraws a request that is still waiting for the approver
	if _, err := tx.Exec(ctx,
		`UPDATE approval_request SET status='CANCELLED', updated_at=NOW() WHERE doc_type='PR' AND doc_id=$1 AND status='PENDING'`, prID,
	); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO pr_status_log (pr_id, from_status, to_status, changed_by, remarks)
		VALUES ($1,$2,'DRAFT',$3,$4)`, prID, fromStatus, userID, remarks,
	); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `
		INSERT INTO erp_audit_log (table_name, record_id, action, changed_by, new_data)
		VALUES ('purchase_request',$1,'UPDATE',$2,$3)`,
		prID, userID, fmt.Sprintf(`{"pr_no":"%s","status":"DRAFT","action":"reopen"}`, prNo),
	)
	return err
}

// validateNoMixedDeductStock: Reopen's reversal query finds prior deductions by ref_doc_id +
// mat_code only (no pr_line_id column on stock_transaction), so it can't distinguish two lines
// with the same mat_code but different deduct_stock settings. Reject that combination up front.
func validateNoMixedDeductStock(ctx context.Context, q pgQuerier, prID int64) error {
	deductByMatCode := make(map[string]bool)
	mixed := make(map[string]bool)
	rows, err := q.Query(ctx, `SELECT mat_code, deduct_stock FROM purchase_request_line WHERE pr_id=$1`, prID)
	if err != nil {
		return err
	}
	for rows.Next() {
		var matCode string
		var deductStock bool
		if err := rows.Scan(&matCode, &deductStock); err != nil {
			rows.Close()
			return err
		}
		if prev, seen := deductByMatCode[matCode]; seen {
			if prev != deductStock {
				mixed[matCode] = true
			}
		} else {
			deductByMatCode[matCode] = deductStock
		}
	}
	rows.Close()
	if len(mixed) > 0 {
		matCodes := make([]string, 0, len(mixed))
		for mc := range mixed {
			matCodes = append(matCodes, mc)
		}
		return fiber.NewError(fiber.StatusBadRequest, fmt.Sprintf(
			"mixed deduct_stock settings aren't supported for duplicate mat_code within one PR (mat_code: %s) — "+
				"Reopen's stock reversal is keyed by mat_code, not by line, so it cannot tell which line's deduction to reverse",
			strings.Join(matCodes, ", ")))
	}
	return nil
}

// requestApprovalTx is the shared "send the PR for approval" step used by Submit, Create and Update (when the client
// asks to submit): validates the chosen approver, flips the status to PENDING_APPROVAL, opens the approval_request and
// writes pr_status_log + erp_audit_log — all inside the caller's tx. No stock is touched here; the reservation
// (deductStockOnSubmit) runs when the approver approves, in PostApprove.
func (h *PRHandler) requestApprovalTx(ctx context.Context, tx pgx.Tx, prID int64, prNo string, approverID *int64, fromStatus string, userID int64, remarks string) error {
	if err := requireApprovalReady(ctx, tx, "PR", approverID); err != nil {
		return err
	}
	ok, err := isEligibleApproverPick(ctx, tx, "PR", *approverID)
	if err != nil {
		return err
	}
	if !ok {
		return fiber.NewError(fiber.StatusBadRequest, "ผู้อนุมัติที่เลือกไม่มีสิทธิ์อนุมัติใบขอซื้อ กรุณาเลือกใหม่")
	}
	if _, err := tx.Exec(ctx,
		`UPDATE purchase_request SET status='PENDING_APPROVAL', approver_id=$2, updated_at=NOW() WHERE id=$1`, prID, *approverID,
	); err != nil {
		return err
	}
	// a re-submission replaces any request left over from an earlier round
	if _, err := tx.Exec(ctx,
		`UPDATE approval_request SET status='CANCELLED', updated_at=NOW() WHERE doc_type='PR' AND doc_id=$1 AND status='PENDING'`, prID,
	); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO approval_request (doc_type, doc_id, doc_no, step_no, requested_by, assigned_to, status)
		VALUES ('PR',$1,$2,1,$3,$4,'PENDING')`, prID, prNo, userID, *approverID,
	); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, "ไม่สามารถสร้างคำขออนุมัติได้ กรุณาลองใหม่อีกครั้ง")
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO pr_status_log (pr_id, from_status, to_status, changed_by, remarks)
		VALUES ($1,$2,'PENDING_APPROVAL',$3,$4)`, prID, fromStatus, userID, remarks,
	); err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO erp_audit_log (table_name, record_id, action, changed_by, new_data)
		VALUES ('purchase_request',$1,'UPDATE',$2,$3)`,
		prID, userID, fmt.Sprintf(`{"pr_no":"%s","status":"PENDING_APPROVAL","approver_id":%d}`, prNo, *approverID),
	)
	return err
}

// PostApprove runs inside the generic approve transaction (PUT /approval/PR/{id}/approve), right after the status
// became COMPLETED: it does what Submit used to do at completion — the stock auto-split/reservation. A failure
// rolls the approval back, so a PR is never COMPLETED without its reservation.
func (h *PRHandler) PostApprove(ctx context.Context, tx pgx.Tx, prID, userID int64) error {
	var prNo, orderType string
	var projectCode *string
	if err := tx.QueryRow(ctx,
		`SELECT pr_no, order_type, project_code FROM purchase_request WHERE id=$1 FOR UPDATE`, prID,
	).Scan(&prNo, &orderType, &projectCode); err != nil {
		return err
	}
	if err := lockPRLines(ctx, tx, prID); err != nil {
		return err
	}
	if err := validateNoMixedDeductStock(ctx, tx, prID); err != nil {
		return err
	}
	if err := h.deductStockOnSubmit(ctx, tx, prID, orderType, projectCode, userID); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `
		INSERT INTO erp_audit_log (table_name, record_id, action, changed_by, new_data)
		VALUES ('purchase_request',$1,'UPDATE',$2,$3)`,
		prID, userID, fmt.Sprintf(`{"pr_no":"%s","status":"COMPLETED","action":"approved"}`, prNo),
	)
	return err
}

// deductStockOnSubmit implements the "auto-split from available stock" rule for PR
// submission: for every line, whatever is currently on hand in stock_item is reserved
// immediately (first-come-first-served, no blocking), and the remainder is routed to
// qty_to_order for later procurement via PO. qty_reserved and qty_to_order are persisted
// on purchase_request_line so downstream PO-line creation knows how much is still
// orderable. For order_type='cost' PRs, the reserved qty is also credited to the project's
// ic_project_cost_item via creditProjectCostItem (upsert + lock, ref_type='PR' transaction
// row with pr_id/pr_line_id; unit cost from pickPRUnitCost) — it no longer touches
// project_stock. A reserved cost line without a cost_subgroup_id is rejected with a 400
// naming the material. All writes happen inside the caller's tx so a failure anywhere
// rolls back PR completion too.
// Lines with deduct_stock=false skip stock_item/stock_transaction entirely — qty_reserved
// is forced to 0 and qty_to_order to qty_requested, routing the whole line to PO.
func (h *PRHandler) deductStockOnSubmit(ctx context.Context, tx pgx.Tx, prID int64, orderType string, projectCode *string, userID int64) error {
	rows, err := tx.Query(ctx, `
		SELECT id, mat_code, qty_requested, deduct_stock, cost_subgroup_id
		FROM purchase_request_line
		WHERE pr_id = $1`, prID)
	if err != nil {
		return err
	}
	type line struct {
		ID             int64
		MatCode        string
		QtyRequested   float64
		DeductStock    bool
		CostSubgroupID *int64
	}
	var lines []line
	for rows.Next() {
		var l line
		if err := rows.Scan(&l.ID, &l.MatCode, &l.QtyRequested, &l.DeductStock, &l.CostSubgroupID); err != nil {
			rows.Close()
			return err
		}
		lines = append(lines, l)
	}
	rows.Close()

	// stock is taken from the PR project's own warehouse (customer projects: the default warehouse)
	prProject := ""
	if projectCode != nil {
		prProject = *projectCode
	}
	stockWH, err := projectStockWarehouse(ctx, tx, prProject)
	if err != nil {
		return err
	}

	for _, l := range lines {
		if !l.DeductStock {
			if _, err := tx.Exec(ctx, `
				UPDATE purchase_request_line
				SET qty_reserved = 0, qty_to_order = qty_requested
				WHERE id = $1`,
				l.ID,
			); err != nil {
				return err
			}
			continue
		}

		var itemID int64
		var available float64
		var unit *string
		err := tx.QueryRow(ctx,
			`SELECT id, qty, unit FROM stock_item WHERE mat_code = $1 AND warehouse_code = $2 FOR UPDATE`, l.MatCode, stockWH,
		).Scan(&itemID, &available, &unit)
		hasStockItem := err == nil
		if !hasStockItem {
			available = 0
		}

		qtyReserved := l.QtyRequested
		if qtyReserved > available {
			qtyReserved = available
		}
		if qtyReserved < 0 {
			qtyReserved = 0
		}
		qtyToOrder := l.QtyRequested - qtyReserved

		if _, err := tx.Exec(ctx, `
			UPDATE purchase_request_line
			SET qty_reserved = $1, qty_to_order = $2
			WHERE id = $3`,
			qtyReserved, qtyToOrder, l.ID,
		); err != nil {
			return err
		}

		if qtyReserved <= 0 {
			continue
		}

		if orderType == "cost" && projectCode != nil && l.CostSubgroupID == nil {
			return fiber.NewError(fiber.StatusBadRequest, fmt.Sprintf("วัสดุ %s ยังไม่ได้ระบุรหัสต้นทุน (cost code) กรุณาระบุก่อนยืนยัน PR", l.MatCode))
		}

		if _, err := tx.Exec(ctx,
			`UPDATE stock_item SET qty = qty - $1, updated_at = NOW() WHERE id = $2`,
			qtyReserved, itemID,
		); err != nil {
			return err
		}

		txnNo, err := generateTxnNo(ctx, tx)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO stock_transaction
			    (txn_no, txn_type, item_id, qty, ref_doc_type, ref_doc_id, remarks, txn_date, created_by)
			VALUES ($1,$2,$3,$4,'PR',$5,'ตัด stock อัตโนมัติจากการ submit PR',CURRENT_DATE,$6)`,
			// 'OUT', not TxnTypeIssue ("ISSUE") — stock_txn_type_check only allows
			// IN/OUT/TRANSFER/ADJUST_PLUS/ADJUST_MINUS/BORROW_OUT/BORROW_RETURN; the
			// TxnType* constants in stock_constants.go don't match the live constraint.
			// See CLAUDE.md "Session learnings (2026-08-16) #4" and the fix on 2026-08-27.
			txnNo, "OUT", itemID, qtyReserved, prID, userID,
		); err != nil {
			return err
		}

		if orderType == "cost" && projectCode != nil {
			unitCost, err := pickPRUnitCost(ctx, tx, itemID, l.MatCode)
			if err != nil {
				return err
			}
			if err := creditProjectCostItem(ctx, tx, *projectCode, l.MatCode, *l.CostSubgroupID, prID, l.ID, qtyReserved, unitCost, userID); err != nil {
				return err
			}
		}
	}

	return nil
}

// pickPRUnitCost: the unit cost recorded when PR-fulfilled stock is credited to a project —
// stock_item.unit_cost if > 0, else the latest non-cancelled PO line price for the mat_code
// (same "real price" rule as the materials picker's last_price), else 0.
func pickPRUnitCost(ctx context.Context, tx pgx.Tx, itemID int64, matCode string) (float64, error) {
	var unitCost float64
	if err := tx.QueryRow(ctx, `SELECT unit_cost FROM stock_item WHERE id = $1`, itemID).Scan(&unitCost); err != nil {
		return 0, err
	}
	if unitCost > 0 {
		return unitCost, nil
	}
	err := tx.QueryRow(ctx, `
		SELECT pol.unit_price
		FROM purchase_order_line pol
		JOIN purchase_order po ON po.id = pol.po_id AND po.deleted_at IS NULL
		WHERE pol.mat_code = $1 AND pol.status != 'CANCELLED' AND po.status != 'CANCELLED' AND pol.unit_price > 0
		ORDER BY po.po_date DESC, pol.id DESC
		LIMIT 1`, matCode).Scan(&unitCost)
	if err == pgx.ErrNoRows {
		return 0, nil
	}
	return unitCost, err
}

// creditProjectCostItem credits stock taken from the warehouse for a cost PR line to the
// project's ic_project_cost_item (same upsert/lock pattern as ic_project_movement's
// warehouse->project TRANSFER) and records a ref_type='PR' transaction row. last_unit_cost is
// never overwritten with 0.
func creditProjectCostItem(ctx context.Context, tx pgx.Tx, projectCode, matCode string, costSubgroupID, prID, prLineID int64, qty, unitCost float64, userID int64) error {
	if _, err := tx.Exec(ctx, `
		INSERT INTO ic_project_cost_item (project_code, mat_code, cost_subgroup_id, item_name, unit, qty_on_hand, last_unit_cost)
		SELECT $1, mc.mat_code, $3,
		       COALESCE(NULLIF(TRIM(COALESCE(mn.mat_name, '') || ' ' || COALESCE(sp.spec_description, '')), ''), mc.mat_code),
		       u.unit_name, 0, 0
		FROM material_code mc
		LEFT JOIN mat_name mn  ON mc.mat_name_id = mn.id
		LEFT JOIN spec_size sp ON mc.spec_id = sp.id
		LEFT JOIN unit u       ON mc.unit_id = u.id
		WHERE mc.mat_code = $2
		ON CONFLICT (project_code, mat_code, cost_subgroup_id) DO NOTHING`,
		projectCode, matCode, costSubgroupID,
	); err != nil {
		return err
	}
	var itemID int64
	var before float64
	if err := tx.QueryRow(ctx, `
		SELECT id, qty_on_hand FROM ic_project_cost_item
		WHERE project_code = $1 AND mat_code = $2 AND cost_subgroup_id = $3 FOR UPDATE`,
		projectCode, matCode, costSubgroupID,
	).Scan(&itemID, &before); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, fmt.Sprintf("วัสดุ %s ไม่พบในข้อมูลวัสดุ ไม่สามารถบันทึกเข้าโครงการได้", matCode))
	}
	after := before + qty
	if _, err := tx.Exec(ctx, `
		UPDATE ic_project_cost_item
		SET qty_on_hand = $1, last_unit_cost = CASE WHEN $2::numeric > 0 THEN $2::numeric ELSE last_unit_cost END, updated_at = NOW()
		WHERE id = $3`, after, unitCost, itemID); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `
		INSERT INTO ic_project_cost_item_transaction
		    (project_cost_item_id, qty, qty_before, qty_after, unit_cost, remarks, ref_type, pr_id, pr_line_id, created_by)
		VALUES ($1, $2, $3, $4, $5, 'PR fulfilled from stock', 'PR', $6, $7, $8)`,
		itemID, qty, before, after, unitCost, prID, prLineID, userID)
	return err
}

// reversePRStockTx undoes what deductStockOnSubmit did for a PR, inside the caller's tx:
//  1. cost PRs: per pr_line_id, net the ref_type='PR' rows of ic_project_cost_item_transaction;
//     if net > 0 the project must still hold that much (else 409), then subtract it and write a
//     negative PR row. Net 0 (already reversed) writes nothing, so calling it twice is a no-op.
//  2. restore stock_item.qty from the unreversed stock_transaction OUT rows, add offsetting IN rows
//     and stamp reversed_at on the OUT rows.
//
// Nothing is ever deleted; a failure returns an error and the caller's tx rolls everything back.
func reversePRStockTx(ctx context.Context, tx pgx.Tx, prID, userID int64) error {
	costRows, err := tx.Query(ctx, `
		SELECT t.pr_line_id, t.project_cost_item_id, ici.mat_code, SUM(t.qty),
		       (ARRAY_AGG(t.unit_cost ORDER BY t.id DESC))[1]
		FROM ic_project_cost_item_transaction t
		JOIN ic_project_cost_item ici ON ici.id = t.project_cost_item_id
		WHERE t.ref_type = 'PR' AND t.pr_id = $1
		GROUP BY t.pr_line_id, t.project_cost_item_id, ici.mat_code
		HAVING SUM(t.qty) > 0
		ORDER BY t.pr_line_id`, prID)
	if err != nil {
		return err
	}
	type costRev struct {
		PRLineID, ItemID int64
		MatCode          string
		Net, UnitCost    float64
	}
	var costRevs []costRev
	for costRows.Next() {
		var r costRev
		if err := costRows.Scan(&r.PRLineID, &r.ItemID, &r.MatCode, &r.Net, &r.UnitCost); err != nil {
			costRows.Close()
			return err
		}
		costRevs = append(costRevs, r)
	}
	costRows.Close()
	for _, r := range costRevs {
		var before float64
		if err := tx.QueryRow(ctx, `SELECT qty_on_hand FROM ic_project_cost_item WHERE id = $1 FOR UPDATE`, r.ItemID).Scan(&before); err != nil {
			return err
		}
		if before < r.Net {
			return fiber.NewError(fiber.StatusConflict, fmt.Sprintf(
				"ไม่สามารถแก้ไขได้ เนื่องจากโครงการใช้/ย้ายวัสดุ %s ไปแล้ว (คงเหลือ %.4f จากที่ต้องคืน %.4f) กรุณาติดต่อผู้ดูแลระบบ",
				r.MatCode, before, r.Net))
		}
		after := before - r.Net
		if _, err := tx.Exec(ctx, `UPDATE ic_project_cost_item SET qty_on_hand = $1, updated_at = NOW() WHERE id = $2`, after, r.ItemID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO ic_project_cost_item_transaction
			    (project_cost_item_id, qty, qty_before, qty_after, unit_cost, remarks, ref_type, pr_id, pr_line_id, created_by)
			VALUES ($1, $2, $3, $4, $5, 'reverse PR stock fulfilment (reopen)', 'PR', $6, $7, $8)`,
			r.ItemID, -r.Net, before, after, r.UnitCost, prID, r.PRLineID, userID); err != nil {
			return err
		}
	}

	issueRows, err := tx.Query(ctx, `
		SELECT st.id, st.item_id, st.qty
		FROM stock_transaction st
		WHERE st.ref_doc_type = 'PR' AND st.ref_doc_id = $1 AND st.txn_type = 'OUT' AND st.reversed_at IS NULL
		FOR UPDATE OF st`, prID)
	if err != nil {
		return err
	}
	type issuedQty struct {
		TxnID, ItemID int64
		Qty           float64
	}
	var issued []issuedQty
	for issueRows.Next() {
		var q issuedQty
		if err := issueRows.Scan(&q.TxnID, &q.ItemID, &q.Qty); err != nil {
			issueRows.Close()
			return err
		}
		issued = append(issued, q)
	}
	issueRows.Close()
	for _, q := range issued {
		if _, err := tx.Exec(ctx, `UPDATE stock_item SET qty = qty + $1, updated_at = NOW() WHERE id = $2`, q.Qty, q.ItemID); err != nil {
			return err
		}
		txnNo, err := generateTxnNo(ctx, tx)
		if err != nil {
			return err
		}
		// 'IN' (constraint-legal), mirrors the submit-side 'OUT'.
		if _, err := tx.Exec(ctx, `
			INSERT INTO stock_transaction
			    (txn_no, txn_type, item_id, qty, ref_doc_type, ref_doc_id, remarks, txn_date, created_by)
			VALUES ($1,'IN',$2,$3,'PR',$4,'คืน stock จากการ reopen PR',CURRENT_DATE,$5)`,
			txnNo, q.ItemID, q.Qty, prID, userID); err != nil {
			return err
		}
		// Mark the OUT row consumed so a later Reopen doesn't re-reverse it.
		if _, err := tx.Exec(ctx, `UPDATE stock_transaction SET reversed_at = NOW() WHERE id = $1`, q.TxnID); err != nil {
			return err
		}
	}
	return nil
}

// Reopen godoc
// @Summary      Reopen a non-DRAFT PR back to DRAFT for editing
// @Description  Allowed from COMPLETED, STOCK_CHECK, PARTIALLY_FILLED, FULFILLED. Blocks with 409 if any
// @Description  active PO (status != CANCELLED, incl. fully received) references this PR's lines via
// @Description  purchase_order_line.pr_line_id. The system does not auto-cancel anything. Reverses any stock
// @Description  deducted by deductStockOnSubmit (stock_transaction rows with ref_doc_type='PR',
// @Description  ref_doc_id=id, txn_type='OUT') by restoring stock_item.qty and recording an
// @Description  offsetting 'IN' transaction, then sets status back to DRAFT. For cost PRs it also
// @Description  reverses the project credit: per pr_line_id it nets the ref_type='PR' rows of
// @Description  ic_project_cost_item_transaction and, if the net is > 0, subtracts it from
// @Description  ic_project_cost_item.qty_on_hand (409 if the project no longer holds that much)
// @Description  and writes a negative 'PR' row. Idempotent: a net of 0 writes nothing. Nothing
// @Description  is deleted. project_stock is not involved.
// @Tags         Purchase Request
// @Security     BearerAuth
// @Produce      json
// @Param        id  path  int  true  "PR ID"
// @Success      200  {object}  fiber.Map
// @Failure      400  {object}  fiber.Map
// @Failure      404  {object}  fiber.Map
// @Failure      409  {object}  fiber.Map  "active PO linked to this PR, or stock already consumed"
// @Router       /pr/{id}/reopen [put]
func (h *PRHandler) Reopen(c *fiber.Ctx) error {
	claims := middleware.GetClaims(c)
	id, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid PR id")
	}
	var userID int64
	if claims != nil {
		userID = claims.UserID
	}
	ctx := context.Background()

	tx, err := h.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var currentStatus, prNo, orderType string
	var projectCode *string
	if err := tx.QueryRow(ctx,
		`SELECT status, pr_no, order_type, project_code FROM purchase_request WHERE id=$1 FOR UPDATE`, id,
	).Scan(&currentStatus, &prNo, &orderType, &projectCode); err != nil {
		return fiber.NewError(fiber.StatusNotFound, "PR not found")
	}
	if currentStatus == "DRAFT" || !isPREditableStatus(currentStatus) {
		return fiber.NewError(fiber.StatusBadRequest, fmt.Sprintf("cannot reopen PR in status: %s", currentStatus))
	}
	if err := lockPRLines(ctx, tx, id); err != nil {
		return err
	}
	if err := requireNoActivePOLink(ctx, tx, id); err != nil {
		return err
	}
	if err := requireNoActiveWOLink(ctx, tx, id); err != nil {
		return err
	}
	if err := reopenPRTx(ctx, tx, id, prNo, currentStatus, userID, "reopened for editing"); err != nil {
		return err
	}

	if err := tx.Commit(ctx); err != nil {
		return err
	}
	return c.JSON(fiber.Map{"success": true, "message": "PR reopened for editing"})
}

// Update godoc
// @Summary      Edit a PR's header and lines (any status except CANCELLED, never while a PO is linked)
// @Description  Allowed from DRAFT, COMPLETED, STOCK_CHECK, PARTIALLY_FILLED, FULFILLED; CANCELLED -> 400.
// @Description  Returns 409 (plain Thai message) if any line is referenced by an active PO (status != CANCELLED),
// @Description  before any write. A non-DRAFT PR is first brought back to DRAFT exactly like PUT /pr/{id}/reopen
// @Description  (stock/project-credit reversal, which itself returns 409 if the project already consumed the
// @Description  material), then lines are saved: a line sent with its id is updated IN PLACE (cost_subgroup_id, qty, ...
// @Description  persist on the existing row; mat_code of an existing line cannot change -> 400), a line without id is inserted,
// @Description  and existing lines missing from the payload are deleted (409 if the line ever credited a project's stock).
// @Description  The stock/project-credit reversal always uses the cost code stored before the edit; the re-submit reserves under the new one.
// @Description  status=COMPLETED in the body re-submits in the same tx. Cost code may be blank on DRAFT, required on COMPLETED.
// @Description  job_code: omit to keep the PR's current value; job_code must be one of the 12 fixed job type codes if sent.
// @Description  lines[].deduct_stock (optional, default true): whether Submit should reserve this line against stock_item.qty.
// @Description  Head cost codes (cost_subgroup.is_head) are rejected with 400 "Cost Code นี้เป็น Head ไม่สามารถเลือกใช้ได้ …" when the value is NEW or CHANGED vs what the document already stores.
// @Tags         Purchase Request
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Param        id    path  int                    true  "PR ID"
// @Param        body  body  models.UpdatePRRequest true  "Updated PR data"
// @Success      200   {object}  fiber.Map
// @Failure      400   {object}  fiber.Map
// @Failure      404   {object}  fiber.Map
// @Failure      409   {object}  fiber.Map  "active PO linked to this PR, or stock already consumed"
// @Router       /pr/{id} [put]
func (h *PRHandler) Update(c *fiber.Ctx) error {
	claims := middleware.GetClaims(c)
	if claims == nil {
		return fiber.NewError(fiber.StatusUnauthorized, "unauthorized")
	}

	prID, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid PR id")
	}

	var req models.UpdatePRRequest
	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid request body")
	}
	// requested_by and pr_date are both NOT NULL at the DB level (requested_by is also an FK to
	// users.id) but only carry a `validate:"required"` struct tag that's never actually enforced
	// — nothing calls a validator against req before this handler reaches the SQL UPDATE. Confirmed
	// via direct testing against the live DB: requested_by=0 raises a raw
	// "violates foreign key constraint \"purchase_request_requested_by_fkey\"" (SQLSTATE 23503),
	// and an empty pr_date raises "invalid input syntax for type date" (SQLSTATE 22007) — both
	// unhandled Postgres errors reaching the client. dept_code, by contrast, is nullable with no
	// FK enforced in the live DB (confirmed empty dept_code round-trips with zero error), so it is
	// NOT the cause of this class of bug — these two fields are.
	if req.RequestedBy <= 0 {
		return fiber.NewError(fiber.StatusBadRequest, "requested_by is required")
	}
	if strings.TrimSpace(req.PRDate) == "" {
		return fiber.NewError(fiber.StatusBadRequest, "pr_date is required")
	}
	if req.Status == "" {
		req.Status = "DRAFT"
	}
	if req.Status != "DRAFT" && !isPRSubmitStatus(req.Status) {
		return fiber.NewError(fiber.StatusBadRequest, "status must be DRAFT or PENDING_APPROVAL")
	}
	if len(req.Lines) == 0 {
		return fiber.NewError(fiber.StatusBadRequest, "at least one line required")
	}
	for i, l := range req.Lines {
		if l.MatCode == "" {
			return fiber.NewError(fiber.StatusBadRequest, fmt.Sprintf("lines[%d]: mat_code is required", i))
		}
		// A line that already exists may sit at 0 (fully reduced from the PR-reduce report); new lines need > 0.
		if l.QtyRequested < 0 || (l.QtyRequested == 0 && l.ID == nil) {
			return fiber.NewError(fiber.StatusBadRequest, fmt.Sprintf("lines[%d]: qty_requested must be > 0", i))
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
	for _, l := range req.Lines {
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
			return fiber.NewError(fiber.StatusBadRequest, fmt.Sprintf("cost_subgroup_id %d not found for mat_code %s", *l.CostSubgroupID, l.MatCode))
		}
	}

	ctx := context.Background()

	if req.ProjectCode != nil && strings.TrimSpace(*req.ProjectCode) != "" {
		var exists bool
		if err := h.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM project WHERE project_code=$1)`, *req.ProjectCode).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			return fiber.NewError(fiber.StatusBadRequest, "invalid project_code")
		}
	}

	var currentStatus, prNo, currentOrderType, currentPRType, currentJobCode string
	var currentMemoID *int64
	if err := h.db.QueryRow(ctx, `SELECT status, pr_no, order_type, pr_type, job_code, memo_id FROM purchase_request WHERE id=$1 AND deleted_at IS NULL`, prID).Scan(&currentStatus, &prNo, &currentOrderType, &currentPRType, &currentJobCode, &currentMemoID); err != nil {
		return fiber.NewError(fiber.StatusNotFound, "PR not found")
	}
	if !isPREditableStatus(currentStatus) {
		return fiber.NewError(fiber.StatusBadRequest, fmt.Sprintf("cannot edit PR in status: %s", currentStatus))
	}

	// Fast-fail before any write; re-checked under row locks inside the tx below. Must not contain
	// SQLSTATE/violates/foreign key wording (frontend generic-error sanitizer).
	if err := requireNoActivePOLink(ctx, h.db, prID); err != nil {
		return err
	}
	if err := requireNoActiveWOLink(ctx, h.db, prID); err != nil {
		return err
	}
	{
		stored, err := storedCostSubgroupIDs(ctx, h.db, "purchase_request_line", prID)
		if err != nil {
			return err
		}
		ids := make([]*int64, len(req.Lines))
		for i, l := range req.Lines {
			ids[i] = l.CostSubgroupID
		}
		if err := requireNonHeadCostCodes(ctx, h.db, ids, stored); err != nil {
			return err
		}
	}

	orderType := req.OrderType
	if orderType == "" {
		orderType = currentOrderType
	}
	if err := validateOrderType(orderType); err != nil {
		return err
	}
	if IsAssetOrOfficeType(orderType) {
		for i, l := range req.Lines {
			if err := requireOHCostSubgroup(ctx, h.db, l.CostSubgroupID, fmt.Sprintf("lines[%d]", i)); err != nil {
				return err
			}
		}
	}

	// Same server-side derivation as Create: for order_type='stock', warehouse_code comes
	// from the selected project's project.warehouse_code, never directly from the client.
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
	}

	prType := req.PRType
	if prType == "" {
		prType = currentPRType
	}
	if prType != "PO_WO" && prType != "PO_ONLY" && prType != "WO_ONLY" {
		return fiber.NewError(fiber.StatusBadRequest, "pr_type must be 'PO_WO', 'PO_ONLY', or 'WO_ONLY'")
	}

	jobCode := req.JobCode
	if jobCode == "" {
		jobCode = currentJobCode
	}
	if strings.TrimSpace(jobCode) == "" && currentMemoID != nil {
		mj, err := memoJobCode(ctx, h.db, *currentMemoID)
		if err != nil {
			return err
		}
		jobCode = mj
	}
	if IsAssetOrOfficeType(orderType) {
		if strings.TrimSpace(jobCode) == "" {
			jobCode = DefaultAssetJobCode
		}
		if err := ValidateAssetJobCode(jobCode); err != nil {
			return err
		}
	} else if err := validateJobCodeForProject(ctx, h.db, jobCode, req.ProjectCode); err != nil {
		return err
	}

	if isPRSubmitStatus(req.Status) && orderType == "cost" && (req.ProjectCode == nil || strings.TrimSpace(*req.ProjectCode) == "") {
		return fiber.NewError(fiber.StatusBadRequest, "ต้องระบุโครงการก่อนส่งใบขอซื้อประเภทซื้อเข้าโครงการ")
	}
	if isPRSubmitStatus(req.Status) {
		ids := make([]*int64, len(req.Lines))
		for i, l := range req.Lines {
			ids[i] = l.CostSubgroupID
		}
		if err := validateLinesHaveCostCode(ids); err != nil {
			return err
		}
	}

	tx, err := h.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	// Authoritative check under lock, then bring non-DRAFT PRs back to DRAFT exactly like Reopen
	// (stock/project credit reversal, reservation reset) before the lines are replaced.
	if err := lockPRLines(ctx, tx, prID); err != nil {
		return err
	}
	if err := requireNoActivePOLink(ctx, tx, prID); err != nil {
		return err
	}
	if err := requireNoActiveWOLink(ctx, tx, prID); err != nil {
		return err
	}
	if currentStatus != "DRAFT" {
		if err := reopenPRTx(ctx, tx, prID, prNo, currentStatus, claims.UserID, "reopened by edit"); err != nil {
			return err
		}
	}

	// "AND status='DRAFT'" is enforced in the WHERE clause itself, not just via the pre-check
	// above — closes the race where another request moves the PR out of DRAFT between the
	// SELECT and this UPDATE. RowsAffected==0 means that happened (or the id vanished).
	tag, err := tx.Exec(ctx, `
		UPDATE purchase_request SET
		    pr_date=$1, requested_by=$2, location_text=$3, warehouse_code=$4,
		    required_date=$5, project_code=$6, dept_code=$7, order_type=$8, pr_type=$9, job_code=$10, remarks=$11, updated_at=NOW(), updated_by=$12
		WHERE id=$13 AND status='DRAFT'`,
		req.PRDate, req.RequestedBy, req.LocationText, req.WarehouseCode,
		req.RequiredDate, req.ProjectCode, req.DeptCode, orderType, prType, jobCode, req.Remarks, claims.UserID, prID,
	)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, "failed to update PR: "+err.Error())
	}
	if tag.RowsAffected() == 0 {
		return fiber.NewError(fiber.StatusConflict, "PR not found or not editable")
	}

	// Lines are updated IN PLACE when the payload carries their id (so purchase_request_line.id —
	// referenced by ic_project_cost_item_transaction.pr_line_id and purchase_order_line.pr_line_id —
	// stays stable, and cost_subgroup_id/qty/etc. are really written to the existing row). Lines
	// without an id are inserted; existing lines missing from the payload are removed. mat_code of an
	// existing line cannot change. Any reversal of stock / project credit already happened above
	// (reopenPRTx), against the cost code stored BEFORE this edit.
	existing := map[int64]string{}
	{
		rows, err := tx.Query(ctx, `SELECT id, mat_code FROM purchase_request_line WHERE pr_id=$1`, prID)
		if err != nil {
			return err
		}
		for rows.Next() {
			var lid int64
			var mc string
			if err := rows.Scan(&lid, &mc); err != nil {
				rows.Close()
				return err
			}
			existing[lid] = mc
		}
		rows.Close()
	}
	keep := map[int64]bool{}
	for i, l := range req.Lines {
		if l.ID == nil {
			continue
		}
		oldMat, ok := existing[*l.ID]
		if !ok {
			return fiber.NewError(fiber.StatusBadRequest, fmt.Sprintf("lines[%d]: ไม่พบรายการ id %d ใน PR นี้", i, *l.ID))
		}
		if keep[*l.ID] {
			return fiber.NewError(fiber.StatusBadRequest, fmt.Sprintf("lines[%d]: id %d ถูกส่งซ้ำ", i, *l.ID))
		}
		if oldMat != l.MatCode {
			return fiber.NewError(fiber.StatusBadRequest, fmt.Sprintf("lines[%d]: ไม่สามารถเปลี่ยนวัสดุของรายการเดิมได้ (%s) กรุณาลบรายการแล้วเพิ่มใหม่", i, oldMat))
		}
		keep[*l.ID] = true
	}
	var removed []int64
	for lid := range existing {
		if !keep[lid] {
			removed = append(removed, lid)
		}
	}
	if len(removed) > 0 {
		// No ACTIVE PO references these lines (requireNoActivePOLink above), but CANCELLED POs still
		// hold pr_line_id FKs; purchase_order_line.pr_line_id is nullable, the PO keeps its own data.
		if _, err := tx.Exec(ctx, `UPDATE purchase_order_line SET pr_line_id = NULL WHERE pr_line_id = ANY($1)`, removed); err != nil {
			return fiber.NewError(fiber.StatusInternalServerError, "failed to detach cancelled PO lines: "+err.Error())
		}
		// A line that ever credited a project (ic_project_cost_item_transaction ref_type='PR') must keep
		// existing: the table's CHECK requires pr_line_id for PR rows, so the history can't be detached.
		var histMat string
		err := tx.QueryRow(ctx, `
			SELECT prl.mat_code FROM purchase_request_line prl
			WHERE prl.id = ANY($1)
			  AND EXISTS (SELECT 1 FROM ic_project_cost_item_transaction t WHERE t.pr_line_id = prl.id)
			LIMIT 1`, removed).Scan(&histMat)
		if err == nil {
			return fiber.NewError(fiber.StatusConflict, fmt.Sprintf(
				"ไม่สามารถลบรายการวัสดุ %s ได้ เนื่องจากเคยตัดสต๊อกเข้าโครงการแล้ว กรุณาแก้ไขจำนวนหรือ Cost Code ของรายการเดิมแทน", histMat))
		}
		if err != pgx.ErrNoRows {
			return err
		}
	}
	// Park every line number out of the way so renumbering can never collide on (pr_id, line_no).
	if _, err := tx.Exec(ctx, `UPDATE purchase_request_line SET line_no = line_no + 100000 WHERE pr_id=$1`, prID); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, "failed to renumber lines: "+err.Error())
	}
	if len(removed) > 0 {
		if _, err := tx.Exec(ctx, `DELETE FROM purchase_request_line WHERE id = ANY($1)`, removed); err != nil {
			return fiber.NewError(fiber.StatusInternalServerError, "failed to remove lines: "+err.Error())
		}
	}

	// Lines that take a memo_line: validate + lock in this same tx (the PR's own lines never count as
	// a conflict). memo_id is not editable here, so the memo is the PR's stored one.
	memoLineIDs := make([]*int64, len(req.Lines))
	for i, l := range req.Lines {
		memoLineIDs[i] = l.MemoLineID
	}
	if err := claimMemoLines(ctx, tx, currentMemoID, prID, memoLineIDs); err != nil {
		return err
	}

	for i, line := range req.Lines {
		lineNo := line.LineNo
		if lineNo == 0 {
			lineNo = i + 1
		}
		// deduct_stock: an existing line (id set) whose payload omits the flag KEEPS its stored value —
		// it must never silently flip back to ON on edit. New lines default to ON. Asset/office types are
		// always forced OFF (never reserve/deduct warehouse stock).
		var deductStockPtr *bool
		if line.DeductStock != nil {
			v := *line.DeductStock
			deductStockPtr = &v
		}
		if IsAssetOrOfficeType(orderType) {
			off := false
			deductStockPtr = &off
		}
		deductStock := deductStockPtr == nil || *deductStockPtr // value used for INSERT (default ON)
		if line.ID != nil {
			if _, err := tx.Exec(ctx, `
				UPDATE purchase_request_line
				SET line_no=$1, qty_requested=$2, cost_subgroup_id=$3, deduct_stock=COALESCE($4::boolean, deduct_stock), remarks=$5, memo_line_id=$6,
				    memo_pd_item_id=COALESCE($9, memo_pd_item_id),
				    qty_reserved=0, qty_to_order=$2
				WHERE id=$7 AND pr_id=$8`,
				lineNo, line.QtyRequested, line.CostSubgroupID, deductStockPtr, line.Remarks, line.MemoLineID, *line.ID, prID, line.MemoPDItemID,
			); err != nil {
				return fiber.NewError(fiber.StatusInternalServerError, "line update error: "+err.Error())
			}
			continue
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO purchase_request_line (pr_id, line_no, mat_code, qty_requested, status, cost_subgroup_id, deduct_stock, remarks, memo_line_id, memo_pd_item_id)
			VALUES ($1,$2,$3,$4,'OPEN',$5,$6,$7,$8,$9)`,
			prID, lineNo, line.MatCode, line.QtyRequested, line.CostSubgroupID, deductStock, line.Remarks, line.MemoLineID, line.MemoPDItemID,
		); err != nil {
			if pgErr, ok := err.(*pgconn.PgError); ok && pgErr.Code == "23503" {
				return fiber.NewError(fiber.StatusBadRequest, fmt.Sprintf("lines[%d]: invalid mat_code", i))
			}
			return fiber.NewError(fiber.StatusInternalServerError, "line insert error: "+err.Error())
		}
	}

	// Attachments added during this edit: the payload also echoes the already-saved ones, so skip any
	// file_path this PR already has and insert only the new ones (same on-disk check as Create).
	for _, att := range req.Attachments {
		var already bool
		if err := tx.QueryRow(ctx,
			`SELECT EXISTS(SELECT 1 FROM pr_attachment WHERE pr_id=$1 AND file_path=$2)`, prID, att.FilePath,
		).Scan(&already); err != nil {
			return err
		}
		if already {
			continue
		}
		if err := checkAttachmentOnDisk(att.FilePath, att.FileName); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO pr_attachment (pr_id, file_name, file_path, file_size, file_type, uploaded_by, uploaded_at)
			VALUES ($1,$2,$3,$4,$5,$6,now())`,
			prID, att.FileName, att.FilePath, att.FileSize, att.FileType, claims.UserID,
		); err != nil {
			return fiber.NewError(fiber.StatusInternalServerError, "failed to insert attachment: "+err.Error())
		}
	}

	// Attachments the user removed during this edit: the payload is the full list the client now holds, so any saved
	// row whose file_path is not in it was deleted on screen and must go here too (otherwise it reappears on the next
	// load). Only when the client sent the `attachments` key at all (nil = old client, leave the files alone; an empty
	// list = every file removed). Rows only — the files stay on disk, like PO/WO deletes of linked copies.
	if req.Attachments != nil {
		keep := make([]string, 0, len(req.Attachments))
		for _, att := range req.Attachments {
			keep = append(keep, att.FilePath)
		}
		if _, err := tx.Exec(ctx,
			`DELETE FROM pr_attachment WHERE pr_id=$1 AND NOT (file_path = ANY($2::text[]))`, prID, keep,
		); err != nil {
			return fiber.NewError(fiber.StatusInternalServerError, "failed to remove attachments: "+err.Error())
		}
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO erp_audit_log (table_name, record_id, action, changed_by, new_data)
		VALUES ('purchase_request',$1,'UPDATE',$2,$3)`,
		prID, claims.UserID, fmt.Sprintf(`{"pr_no":"%s","action":"edit","status":"DRAFT"}`, prNo),
	); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, "audit log error: "+err.Error())
	}

	// Client asked to submit: same path as Submit/Create (send for approval), same tx — any failure
	// rolls back the whole edit (deferred Rollback) and surfaces as an error, never a 200 with a DRAFT PR.
	if isPRSubmitStatus(req.Status) {
		if err := validateNoMixedDeductStock(ctx, tx, prID); err != nil {
			return err
		}
		if err := h.requestApprovalTx(ctx, tx, prID, prNo, req.ApproverID, "DRAFT", claims.UserID, "sent for approval via edit"); err != nil {
			return err
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return err
	}

	return c.JSON(fiber.Map{
		"success": true,
		"data":    fiber.Map{"id": prID, "no": prNo},
	})
}

// Delete godoc
// @Summary      Soft-delete a PR
// @Description  Only allowed while status=DRAFT and no non-CANCELLED, non-deleted PO line references any of its lines. Sets deleted_at/deleted_by — never deletes rows, never changes status. A DRAFT PR has no stock reservation (that only happens in Submit's deductStockOnSubmit), so there is nothing to roll back here.
// @Tags         Purchase Request
// @Security     BearerAuth
// @Produce      json
// @Param        id  path  int  true  "PR ID"
// @Success      200  {object}  fiber.Map
// @Failure      404  {object}  fiber.Map
// @Failure      409  {object}  fiber.Map
// @Router       /pr/{id} [delete]
func (h *PRHandler) Delete(c *fiber.Ctx) error {
	claims := middleware.GetClaims(c)
	if claims == nil {
		return fiber.NewError(fiber.StatusUnauthorized, "unauthorized")
	}

	prID, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid PR id")
	}

	ctx := context.Background()
	tx, err := h.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var currentStatus string
	var alreadyDeleted bool
	if err := tx.QueryRow(ctx,
		`SELECT status, (deleted_at IS NOT NULL) FROM purchase_request WHERE id=$1 FOR UPDATE`, prID,
	).Scan(&currentStatus, &alreadyDeleted); err != nil {
		return fiber.NewError(fiber.StatusNotFound, "PR not found")
	}
	if alreadyDeleted {
		return fiber.NewError(fiber.StatusNotFound, "PR not found")
	}
	if currentStatus != "DRAFT" {
		return fiber.NewError(fiber.StatusConflict, fmt.Sprintf("ไม่สามารถลบ PR นี้ได้ เนื่องจากสถานะไม่ใช่ DRAFT (สถานะปัจจุบัน: %s)", currentStatus))
	}

	// Same blocking-PO check as Update — a DRAFT PR can still have PO lines referencing it
	// (a PO can be created against a COMPLETED PR and later have that PR reopened back to
	// DRAFT via Reopen). Never delete out from under a live PO link.
	blockRows, err := tx.Query(ctx, `
		SELECT DISTINCT po.po_no
		FROM purchase_order_line pol
		JOIN purchase_order po ON po.id = pol.po_id
		WHERE pol.pr_line_id IN (SELECT id FROM purchase_request_line WHERE pr_id = $1)
		  AND po.status != 'CANCELLED' AND po.deleted_at IS NULL`, prID)
	if err != nil {
		return err
	}
	var blockingPOs []string
	for blockRows.Next() {
		var poNo string
		if err := blockRows.Scan(&poNo); err != nil {
			blockRows.Close()
			return err
		}
		blockingPOs = append(blockingPOs, poNo)
	}
	blockRows.Close()
	if len(blockingPOs) > 0 {
		return fiber.NewError(fiber.StatusConflict,
			fmt.Sprintf("ไม่สามารถลบ PR นี้ได้ เนื่องจากมี PO ที่ยังไม่ยกเลิกผูกอยู่: %s", strings.Join(blockingPOs, ", ")))
	}

	if err := requireNoActiveWOLink(ctx, tx, prID); err != nil {
		return err
	}

	if _, err := tx.Exec(ctx,
		`UPDATE purchase_request SET deleted_at=NOW(), deleted_by=$1 WHERE id=$2`,
		claims.UserID, prID,
	); err != nil {
		return err
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO pr_status_log (pr_id, from_status, to_status, changed_by, remarks)
		VALUES ($1,$2,$2,$3,'soft deleted')`,
		prID, currentStatus, claims.UserID,
	); err != nil {
		return err
	}

	if err := tx.Commit(ctx); err != nil {
		return err
	}

	return c.JSON(fiber.Map{"success": true, "message": "PR deleted"})
}

// GetPRLogs godoc
// @Summary      Get PR status history
// @Tags         Purchase Request
// @Security     BearerAuth
// @Produce      json
// @Param        id  path  int  true  "PR ID"
// @Success      200  {array}  fiber.Map
// @Router       /pr/{id}/logs [get]
func (h *PRHandler) GetLogs(c *fiber.Ctx) error {
	id := c.Params("id")
	rows, err := h.db.Query(context.Background(), `
		SELECT l.id, l.from_status, l.to_status, u.full_name, l.changed_at, l.remarks
		FROM pr_status_log l JOIN users u ON u.id = l.changed_by
		WHERE l.pr_id=$1 ORDER BY l.changed_at`, id)
	if err != nil {
		return err
	}
	defer rows.Close()

	type LogRow struct {
		LogID      int64     `json:"log_id"`
		FromStatus *string   `json:"from_status"`
		ToStatus   string    `json:"to_status"`
		ChangedBy  string    `json:"changed_by"`
		ChangedAt  time.Time `json:"changed_at"`
		Remarks    *string   `json:"remarks"`
	}
	var logs []LogRow
	for rows.Next() {
		var l LogRow
		rows.Scan(&l.LogID, &l.FromStatus, &l.ToStatus, &l.ChangedBy, &l.ChangedAt, &l.Remarks)
		logs = append(logs, l)
	}
	return c.JSON(fiber.Map{"success": true, "data": logs})
}

// LinesWithPOStatus godoc
// @Summary      Get PR lines enriched with PO claim status
// @Description  Returns purchase_request_line rows for the PR with the quantity already claimed by purchase orders, which PO numbers claimed each line, and qty_remaining = qty_requested - qty_ordered. Pass exclude_po_id when editing an existing PO so its own claim is left out of referenced_pos. Each line includes spec_name (nullable) — the material spec, same field name/join as GET /pr/{id}.
// @Tags         Purchase Request
// @Security     BearerAuth
// @Produce      json
// @Param        id             path   int  true   "PR ID"
// @Param        exclude_po_id  query  int  false  "Exclude this PO's lines from referenced_pos (edit-PO flow)"
// @Success      200  {object}  fiber.Map
// @Failure      400  {object}  fiber.Map
// @Router       /pr/{id}/lines-with-po-status [get]
func (h *PRHandler) LinesWithPOStatus(c *fiber.Ctx) error {
	prID, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid PR id")
	}

	var excludePOID *int64
	if v := c.Query("exclude_po_id"); v != "" {
		id, err := strconv.ParseInt(v, 10, 64)
		if err != nil {
			return fiber.NewError(fiber.StatusBadRequest, "invalid exclude_po_id")
		}
		excludePOID = &id
	}

	ctx := context.Background()

	var prNo, prStatus string
	if err := h.db.QueryRow(ctx, `SELECT pr_no, status FROM purchase_request WHERE id=$1`, prID).Scan(&prNo, &prStatus); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, fmt.Sprintf("PR %d not found", prID))
	}
	if prStatus == "CANCELLED" {
		return fiber.NewError(fiber.StatusBadRequest, "PR is CANCELLED, cannot view line/PO status")
	}

	rows, err := h.db.Query(ctx, `
    SELECT
        base.id, base.line_no, base.mat_code, base.mat_name, base.unit_name, base.spec_name, base.brand_name,
        base.qty_requested, base.qty_reserved, base.qty_ordered, base.qty_remaining,
        base.status, base.referenced_pos,
        ph.last_price,
        ph.last_price_date,
        COALESCE(ph.price_history, '[]'::json) AS price_history,
        base.cost_subgroup_id, base.cost_code, base.cost_subgroup_name,
        base.job_code, base.job_name
    FROM (
        SELECT
            prl.id, prl.line_no, prl.mat_code, mn.mat_name, u.unit_name,
            ss.spec_description AS spec_name, br.brand_name AS brand_name,
            prl.qty_requested, prl.qty_reserved,
            -- Both qty_ordered and qty_remaining are derived from the live referenced_pos
            -- sum below, not the cached prl.qty_ordered column, so neither can disagree
            -- with referenced_pos or with any other endpoint (e.g. the PO-creation PR list
            -- filter) that reads the same live data.
            COALESCE(SUM(pol.qty_ordered) FILTER (WHERE pol.id IS NOT NULL), 0) AS qty_ordered,
            (prl.qty_requested - COALESCE(SUM(pol.qty_ordered) FILTER (WHERE pol.id IS NOT NULL), 0)) AS qty_remaining,
            prl.status,
            COALESCE(
                JSON_AGG(
                    JSON_BUILD_OBJECT('po_id', po.id, 'po_no', po.po_no, 'qty', pol.qty_ordered)
                ) FILTER (WHERE pol.id IS NOT NULL),
                '[]'
            ) AS referenced_pos,
            prl.cost_subgroup_id,
            ` + costCodeSQL("csub","cj","cg","csg") + ` AS cost_code,
            csg.subgroup_name AS cost_subgroup_name,
            cj.job_code AS job_code,
            cj.job_name AS job_name
        FROM purchase_request_line prl
        JOIN material_code mc ON mc.mat_code = prl.mat_code
        JOIN mat_name mn       ON mn.id = mc.mat_name_id
        JOIN unit u            ON u.id = mc.unit_id
        LEFT JOIN spec_size ss ON ss.id = mc.spec_id
        LEFT JOIN brand br     ON br.id = mc.brand_id
        LEFT JOIN purchase_order_line pol
               ON pol.pr_line_id = prl.id
              AND pol.status != 'CANCELLED'
              AND ($2::bigint IS NULL OR pol.po_id != $2)
        LEFT JOIN purchase_order po ON po.id = pol.po_id AND po.deleted_at IS NULL
        LEFT JOIN cost_subgroup csg  ON csg.id = prl.cost_subgroup_id
        LEFT JOIN cost_group    cg   ON cg.id = csg.group_id
        LEFT JOIN cost_job      cj   ON cj.id = cg.job_id
        LEFT JOIN cost_subject  csub ON csub.id = cj.subject_id
        WHERE prl.pr_id = $1
        GROUP BY prl.id, prl.line_no, prl.mat_code, mn.mat_name, u.unit_name, ss.spec_description, br.brand_name,
                 prl.qty_requested, prl.qty_reserved, prl.qty_ordered, prl.status,
                 prl.cost_subgroup_id, csub.subject_code, cj.job_code, cj.job_name, cg.group_code,
                 csg.subgroup_code, csg.subgroup_name
    ) base
    LEFT JOIN LATERAL (
        SELECT
		
            (ARRAY_AGG(hist.unit_price ORDER BY hist.po_date DESC, hist.po_id DESC))[1] AS last_price,
            (ARRAY_AGG(hist.po_date    ORDER BY hist.po_date DESC, hist.po_id DESC))[1] AS last_price_date,
            JSON_AGG(
                JSON_BUILD_OBJECT(
                    'price',         hist.unit_price,
                    'date',          hist.po_date,
                    'qty',           hist.qty_ordered,
                    'supplier_name', hist.supplier_name,
                    'po_no',         hist.po_no,
                    'po_id',         hist.po_id
                ) ORDER BY hist.po_date DESC, hist.po_id DESC
            ) AS price_history
        FROM (
            SELECT
                pol.unit_price,
                po.po_date,
                pol.qty_ordered,
                s.supplier_name,
                po.po_no,
                po.id AS po_id
            FROM purchase_order_line pol
            JOIN purchase_order po ON po.id = pol.po_id AND po.deleted_at IS NULL
            LEFT JOIN supplier s   ON s.id = po.supplier_id
            WHERE pol.mat_code = base.mat_code
              AND pol.status != 'CANCELLED'
              AND po.status   IN ('APPROVED','SENT','PARTIALLY_RECEIVED','RECEIVED')
              AND pol.unit_price > 0
            ORDER BY po.po_date DESC, po.id DESC
            LIMIT 10
        ) hist
    ) ph ON TRUE
    ORDER BY base.line_no`, prID, excludePOID)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, "query error: "+err.Error())
	}
	defer rows.Close()

	lines := make([]models.PRLineWithPOStatus, 0)
	for rows.Next() {
		var l models.PRLineWithPOStatus
		var refJSON []byte
		var lastPrice *float64
		var lastPriceDate *time.Time
		var priceHistJSON []byte
		if err := rows.Scan(&l.PRLineID, &l.LineNo, &l.MatCode, &l.MatName, &l.Unit, &l.SpecName, &l.BrandName,
			&l.QtyRequested, &l.QtyReserved, &l.QtyOrdered, &l.QtyRemaining, &l.LineStatus, &refJSON,
			&lastPrice, &lastPriceDate, &priceHistJSON,
			&l.CostSubgroupID, &l.CostCode, &l.CostSubgroupName,
			&l.JobCode, &l.JobName); err != nil {
			return fiber.NewError(fiber.StatusInternalServerError, "scan error: "+err.Error())
		}
		l.ReferencedPOs = []models.ReferencedPO{}
		if err := json.Unmarshal(refJSON, &l.ReferencedPOs); err != nil {
			return fiber.NewError(fiber.StatusInternalServerError, "decode error: "+err.Error())
		}
		l.LastPrice = lastPrice
		if lastPriceDate != nil {
			s := lastPriceDate.Format("2006-01-02")
			l.LastPriceDate = &s
		}
		l.PriceHistory = []models.PriceHistoryItem{}
		_ = json.Unmarshal(priceHistJSON, &l.PriceHistory)
		lines = append(lines, l)
	}

	return c.JSON(fiber.Map{
		"success": true,
		"data": models.PRLinesWithPOStatusResponse{
			PRNo:     prNo,
			PRStatus: prStatus,
			Lines:    lines,
		},
	})
}

func (h *PRHandler) changeStatus(c *fiber.Ctx, id, from, to, remarks string, userID int64, prNo string) error {
	tx, _ := h.db.Begin(context.Background())
	defer tx.Rollback(context.Background())

	tx.Exec(context.Background(), `UPDATE purchase_request SET status=$1, updated_at=NOW() WHERE id=$2`, to, id)
	tx.Exec(context.Background(), `
		INSERT INTO pr_status_log (pr_id, from_status, to_status, changed_by, remarks)
		VALUES ($1,$2,$3,$4,$5)`, id, from, to, userID, remarks)

	// Create approval_log entry
	tx.Exec(context.Background(), `
		INSERT INTO erp_audit_log (table_name, record_id, action, changed_by, new_data)
		VALUES ('purchase_request',$1,'UPDATE',$2,$3)`,
		id, userID, fmt.Sprintf(`{"pr_no":"%s","status":"%s"}`, prNo, to))

	tx.Commit(context.Background())
	return c.JSON(fiber.Map{"success": true, "message": fmt.Sprintf("PR status changed to %s", to)})
}
