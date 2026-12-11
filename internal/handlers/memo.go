package handlers

import (
	"context"
	"errors"
	"fmt"
	"log"
	"slices"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"erp-api/internal/middleware"
	"erp-api/internal/models"
)

type MemoHandler struct{ db *pgxpool.Pool }

func NewMemoHandler(db *pgxpool.Pool) *MemoHandler {
	return &MemoHandler{db: db}
}

func (h *MemoHandler) getByID(ctx context.Context, id int64) (*models.Memo, error) {
	var m models.Memo
	var siteDeliveryDate *time.Time
	var requesterSigPath, requesterSigMime *string
	var approvedAt *time.Time
	var approvedByID *int64
	var approvedByName, approvedBySigPath, approvedBySigMime *string
	var fallbackApproverSigPath, fallbackApproverSigMime *string
	err := h.db.QueryRow(ctx, `
		SELECT m.id, m.memo_no, m.title, m.project_code, m.job_code,
		       m.requested_by, m.approver_id, m.department, m.delivery_location,
		       m.site_delivery_date, m.responsible_factory, m.note, m.status,
		       m.created_at, m.updated_at,
		       u.full_name   AS requested_by_name,
		       u.username    AS requested_by_username,
		       au.full_name  AS approver_name,
		       p.project_name,
		       u.username, NULL::text,
		       msl.changed_at, msl.changed_by, ab.full_name, ab.username, NULL::text,
		       au.username, NULL::text
		FROM public.memo m
		JOIN public.users    u  ON u.id  = m.requested_by
		LEFT JOIN public.users au ON au.id = m.approver_id
		LEFT JOIN public.project  p ON p.project_code  = m.project_code
		LEFT JOIN LATERAL (
		    SELECT changed_at, changed_by
		    FROM public.memo_status_log
		    WHERE memo_id = m.id AND to_status = 'APPROVED'
		    ORDER BY changed_at DESC LIMIT 1
		) msl ON true
		LEFT JOIN public.users ab ON ab.id = msl.changed_by
		WHERE m.id = $1`, id,
	).Scan(
		&m.ID, &m.MemoNo, &m.Title, &m.ProjectCode, &m.JobCode,
		&m.RequestedBy, &m.ApproverID, &m.Department, &m.DeliveryLocation,
		&siteDeliveryDate, &m.ResponsibleFactory, &m.Note, &m.Status,
		&m.CreatedAt, &m.UpdatedAt,
		&m.RequestedByName, &m.RequestedByUsername, &m.ApproverName, &m.ProjectName,
		&requesterSigPath, &requesterSigMime,
		&approvedAt, &approvedByID, &approvedByName, &approvedBySigPath, &approvedBySigMime,
		&fallbackApproverSigPath, &fallbackApproverSigMime,
	)
	if err != nil {
		return nil, err
	}
	if siteDeliveryDate != nil {
		s := siteDeliveryDate.Format("2006-01-02")
		m.SiteDeliveryDate = &s
	}

	// requester_signature: same DRAFT exclusion rule as PR. The *SigPath columns now carry the users'
	// usernames (approval is shown by user ID since 2026-11-26, no signature images).
	_ = requesterSigMime
	if m.Status != "DRAFT" {
		m.RequesterSignature = &models.UserSignatureInfo{
			UserID:   m.RequestedBy,
			FullName: m.RequestedByName,
			Username: derefStr(requesterSigPath),
		}
	}

	// approval_signature: only for an actually-APPROVED memo. "Approver" = whoever performed
	// the latest to_status='APPROVED' transition in memo_status_log (Memo approval never writes
	// approval_log); fall back to memo.approver_id only when no such log row exists.
	if m.Status == "APPROVED" {
		var userID int64
		var fullName, username string
		_, _ = approvedBySigMime, fallbackApproverSigMime
		if approvedByID != nil {
			userID = *approvedByID
			fullName = derefStr(approvedByName)
			username = derefStr(approvedBySigPath)
		} else if m.ApproverID != nil {
			userID = *m.ApproverID
			fullName = derefStr(m.ApproverName)
			username = derefStr(fallbackApproverSigPath)
		}
		if userID != 0 {
			m.ApprovalSignature = &models.UserSignatureInfo{
				UserID:     userID,
				FullName:   fullName,
				Username:   username,
				ApprovedAt: approvedAt,
			}
		}
	}

	rows, err := h.db.Query(ctx, `
		SELECT id, memo_id, line_no, description, unit,
		       quantity, remark
		FROM public.memo_line
		WHERE memo_id = $1
		ORDER BY line_no`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		var l models.MemoLine
		if err := rows.Scan(
			&l.ID, &l.MemoID, &l.LineNo, &l.Description, &l.Unit,
			&l.Quantity, &l.Remark,
		); err != nil {
			return nil, err
		}
		m.Lines = append(m.Lines, l)
	}

	attRows, err := h.db.Query(ctx, `
		SELECT id, memo_id, file_path, file_name, file_size, file_type, uploaded_by, uploaded_at
		FROM public.memo_attachment
		WHERE memo_id = $1
		ORDER BY uploaded_at`, id)
	if err != nil {
		return nil, err
	}
	defer attRows.Close()

	for attRows.Next() {
		var a models.MemoAttachment
		if err := attRows.Scan(
			&a.ID, &a.MemoID, &a.FilePath, &a.FileName, &a.FileSize,
			&a.FileType, &a.UploadedBy, &a.UploadedAt,
		); err != nil {
			return nil, err
		}
		a.FilePath = toAbsoluteFileURL(a.FilePath)
		m.Attachments = append(m.Attachments, a)
	}

	return &m, nil
}

// validateMemoJobCode applies the Memo job rule and returns the job_code to store (nil = NULL).
// project_code set and the project has job_codes -> job_code is required and must be one of them;
// project_code empty -> job_code must be empty too. Plain Thai messages only (no SQLSTATE text).
func validateMemoJobCode(ctx context.Context, db *pgxpool.Pool, projectCode, jobCode *string) (*string, error) {
	job := ""
	if jobCode != nil {
		job = strings.TrimSpace(*jobCode)
	}
	project := ""
	if projectCode != nil {
		project = strings.TrimSpace(*projectCode)
	}
	if project == "" {
		if job != "" {
			return nil, fiber.NewError(fiber.StatusBadRequest, "กรุณาเลือกโครงการก่อนจึงจะระบุงาน (Job) ได้")
		}
		return nil, nil
	}

	var allowed []string
	if err := db.QueryRow(ctx, `SELECT job_codes FROM public.project WHERE project_code=$1`, project).Scan(&allowed); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, fiber.NewError(fiber.StatusBadRequest, "ไม่พบโครงการที่เลือก")
		}
		log.Printf("memo job_code: load project %q job_codes: %v", project, err)
		return nil, fiber.NewError(fiber.StatusInternalServerError, "ไม่สามารถตรวจสอบงานของโครงการได้ กรุณาลองใหม่อีกครั้ง")
	}
	if len(allowed) == 0 {
		if job != "" {
			return nil, fiber.NewError(fiber.StatusBadRequest, "โครงการนี้ยังไม่มีงาน (Job) ให้เลือก")
		}
		return nil, nil
	}
	if job == "" {
		return nil, fiber.NewError(fiber.StatusBadRequest, "กรุณาเลือกงาน (Job) ของโครงการ")
	}
	if !slices.Contains(allowed, job) {
		return nil, fiber.NewError(fiber.StatusBadRequest, fmt.Sprintf("งาน %s ไม่ได้อยู่ในรายการงานของโครงการ %s", job, project))
	}
	return &job, nil
}

// List godoc
// @Summary      รายการ Memo ทั้งหมด
// @Tags         Memo
// @Security     BearerAuth
// @Produce      json
// @Param        search       query  string  false  "ค้นหา memo_no / project_code"
// @Param        project_code query  string  false  "กรอง project"
// @Param        date_from    query  string  false  "วันที่เริ่ม (YYYY-MM-DD)"
// @Param        date_to      query  string  false  "วันที่สิ้นสุด (YYYY-MM-DD)"
// @Param        my_approvals query  string  false  "true = approval-page scope for the JWT user: memos assigned to them (approver_id), legacy NULL-approver memos they can approve by role (approval_config), and memos they already approved/rejected"
// @Param        exclude_used_by_pr query string false "true = (PR memo panel) hide memos with no available line left; adds total_lines/taken_lines/remaining_lines. A line is taken by a live PR (not CANCELLED, not soft-deleted); a memo linked by a live PR that has no memo_line_id lines (legacy whole-memo link) counts as fully used"
// @Param        include_used query  string  false  "true = with exclude_used_by_pr, return fully-used memos too (still adds the line counts)"
// @Param        hide_reduced query  string  false  "true = (status page) leave out memos that were reduced (รายการลดยอด MEMO) until no line has any quantity left"
// @Param        page         query  int     false  "หน้า (default 1)"
// @Param        page_size    query  int     false  "จำนวนต่อหน้า (default 20)"
// @Success      200  {object}  models.PaginatedResponse
// @Router       /memo [get]
func (h *MemoHandler) List(c *fiber.Ctx) error {
	claims := middleware.GetClaims(c)
	if claims == nil {
		return fiber.NewError(fiber.StatusUnauthorized, "unauthorized")
	}

	var f models.MemoListFilter
	if err := c.QueryParser(&f); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid query params")
	}
	if f.Page < 1 {
		f.Page = 1
	}
	if f.PageSize < 1 || f.PageSize > 100 {
		f.PageSize = 20
	}
	offset := (f.Page - 1) * f.PageSize

	args := []any{}
	where := "WHERE 1=1"
	i := 1

	if f.Search != "" {
		where += fmt.Sprintf(" AND (m.memo_no ILIKE $%d OR m.project_code ILIKE $%d)", i, i)
		args = append(args, "%"+f.Search+"%")
		i++
	}
	if f.ProjectCode != "" {
		where += fmt.Sprintf(" AND m.project_code = $%d", i)
		args = append(args, f.ProjectCode)
		i++
	}
	if f.DateFrom != "" {
		where += fmt.Sprintf(" AND m.created_at >= $%d", i)
		args = append(args, f.DateFrom)
		i++
	}
	if f.DateTo != "" {
		where += fmt.Sprintf(" AND m.created_at < ($%d::date + interval '1 day')", i)
		args = append(args, f.DateTo)
		i++
	}
	if f.Status != "" {
		where += fmt.Sprintf(" AND m.status = $%d", i)
		args = append(args, f.Status)
		i++
	}
	// reduced to nothing: at least one reduction recorded and no line with quantity left
	if f.HideReduced == "true" {
		where += ` AND NOT (EXISTS (SELECT 1 FROM public.memo_line_reduction mr WHERE mr.memo_id = m.id)
		              AND NOT EXISTS (SELECT 1 FROM public.memo_line ml WHERE ml.memo_id = m.id AND ml.quantity > 0))`
	}
	// Line-level usage (PR memo panel). Only when asked for — every other caller keeps the exact
	// SQL and response it had before. A line is "taken" by a live PR (not CANCELLED, deleted_at IS
	// NULL). A live PR with memo_id and no memo_line_id lines is a legacy whole-memo link: that
	// memo counts as fully used (taken = total, remaining = 0).
	withCounts := f.ExcludeUsedByPR == "true" || f.IncludeUsed == "true"
	countJoins := ""
	if withCounts {
		countJoins = `
		LEFT JOIN LATERAL (
		    SELECT COUNT(*)::int AS total_lines,
		           -- a line reduced to 0 (รายการลดยอด MEMO) counts as used: nothing left to put on a PR
		           COUNT(*) FILTER (WHERE ml.quantity <= 0 OR EXISTS (
		               SELECT 1 FROM public.purchase_request_line prl
		               JOIN public.purchase_request pr ON pr.id = prl.pr_id
		               WHERE prl.memo_line_id = ml.id
		                 AND pr.status <> 'CANCELLED' AND pr.deleted_at IS NULL
		           ))::int AS taken_lines
		    FROM public.memo_line ml WHERE ml.memo_id = m.id
		) lc ON true
		LEFT JOIN LATERAL (
		    SELECT EXISTS (
		        SELECT 1 FROM public.purchase_request pr
		        WHERE pr.memo_id = m.id AND pr.status <> 'CANCELLED' AND pr.deleted_at IS NULL
		          AND NOT EXISTS (SELECT 1 FROM public.purchase_request_line prl
		                          WHERE prl.pr_id = pr.id AND prl.memo_line_id IS NOT NULL)
		    ) AS legacy_used
		) lg ON true
		`
		if f.ExcludeUsedByPR == "true" && f.IncludeUsed != "true" {
			where += ` AND NOT lg.legacy_used AND lc.total_lines - lc.taken_lines > 0`
		}
	}

	isAdmin := slices.Contains(claims.Roles, "ADMIN_CENTER")
	isMyApprovals := f.MyApprovals == "true"

	if isMyApprovals {
		// Approver's own queue: scoped by the JWT user, never client input (approval_scope.go): memos assigned
		// to this user, legacy NULL-approver memos they can approve by role, and — once decided — memos they
		// approved/rejected. Bypasses the owner-only filter below since this is an intentional cross-user query.
		var cond string
		cond, args = approvalListCond(claims, "MEMO", "m", args)
		if cond != "" {
			where += " AND " + cond
			i = len(args) + 1
		}
	} else if f.AllUsers != "true" && !isAdmin {
		where += fmt.Sprintf(" AND m.requested_by = $%d", i)
		args = append(args, claims.UserID)
		i++
	}
	if !isMyApprovals { // Project-department users (not Board/admin): only memos of the projects they are responsible for / involved in
		up := fmt.Sprintf("$%d", i)
		where += " AND " + projectRelatedScopeSQL(up, "m.project_code")
		args = append(args, claims.UserID)
		i++
	}

	ctx := context.Background()

	var total int64
	countSQL := `SELECT COUNT(*) FROM public.memo m ` + countJoins + where
	if err := h.db.QueryRow(ctx, countSQL, args...).Scan(&total); err != nil {
		return err
	}

	countSelect := ""
	if withCounts {
		countSelect = `,
		       lc.total_lines,
		       CASE WHEN lg.legacy_used THEN lc.total_lines ELSE lc.taken_lines END AS taken_lines,
		       CASE WHEN lg.legacy_used THEN 0 ELSE lc.total_lines - lc.taken_lines END AS remaining_lines`
	}

	dataSQL := `
		SELECT m.id, m.memo_no, m.title, m.project_code, m.job_code,
		       m.requested_by, m.approver_id, m.department, m.delivery_location,
		       m.site_delivery_date, m.responsible_factory, m.note, m.status,
		       m.created_at, m.updated_at,
		       u.full_name   AS requested_by_name,
		       u.username    AS requested_by_username,
		       au.full_name  AS approver_name,
		       au.username   AS approver_username,
		       eu.username   AS edited_by_username,
		       p.project_name,
		       m.is_flagged,
		       msl.changed_at AS approved_at` + countSelect + `
		FROM public.memo m
		JOIN public.users    u  ON u.id  = m.requested_by
		LEFT JOIN public.users au ON au.id = m.approver_id
		LEFT JOIN public.users eu ON eu.id = m.edited_by
		LEFT JOIN public.project  p ON p.project_code  = m.project_code
		LEFT JOIN LATERAL (
		    SELECT changed_at
		    FROM public.memo_status_log
		    WHERE memo_id = m.id AND to_status = 'APPROVED'
		    ORDER BY changed_at DESC LIMIT 1
		) msl ON true
		` + countJoins + where + `
		ORDER BY m.created_at DESC
		LIMIT $` + fmt.Sprintf("%d", i) + ` OFFSET $` + fmt.Sprintf("%d", i+1)

	args = append(args, f.PageSize, offset)

	rows, err := h.db.Query(ctx, dataSQL, args...)
	if err != nil {
		return err
	}
	defer rows.Close()

	items := []models.Memo{}
	for rows.Next() {
		var m models.Memo
		var siteDeliveryDate *time.Time
		dest := []any{
			&m.ID, &m.MemoNo, &m.Title, &m.ProjectCode, &m.JobCode,
			&m.RequestedBy, &m.ApproverID, &m.Department, &m.DeliveryLocation,
			&siteDeliveryDate, &m.ResponsibleFactory, &m.Note, &m.Status,
			&m.CreatedAt, &m.UpdatedAt,
			&m.RequestedByName, &m.RequestedByUsername, &m.ApproverName, &m.ApproverUsername, &m.EditedByUsername, &m.ProjectName,
			&m.IsFlagged, &m.ApprovedAt,
		}
		var totalLines, takenLines, remainingLines int
		if withCounts {
			dest = append(dest, &totalLines, &takenLines, &remainingLines)
		}
		if err := rows.Scan(dest...); err != nil {
			return err
		}
		if withCounts {
			m.TotalLines, m.TakenLines, m.RemainingLines = &totalLines, &takenLines, &remainingLines
		}
		if siteDeliveryDate != nil {
			s := siteDeliveryDate.Format("2006-01-02")
			m.SiteDeliveryDate = &s
		}
		items = append(items, m)
	}

	totalPages := int((total + int64(f.PageSize) - 1) / int64(f.PageSize))
	return c.JSON(fiber.Map{
		"success":  true,
		"can_flag": canFlagMemo(c, h.db), // red flag column is shown only to Supply Chain + ADMIN_CENTER
		"data": models.PaginatedResponse{
			Data: items, Total: total, Page: f.Page,
			PageSize: f.PageSize, TotalPages: totalPages,
		},
	})
}

// canFlagMemo: the red flag on Memo is for the Supply Chain department (own department or a role of it) and
// ADMIN_CENTER only. Unknown caller / lookup failure = no. The PO flag uses the same rule (POHandler.SetFlag).
func canFlagMemo(c *fiber.Ctx, db *pgxpool.Pool) bool {
	uid := searchUserID(c)
	if uid == 0 {
		return false
	}
	var ok bool
	if err := db.QueryRow(context.Background(), `SELECT EXISTS (
		SELECT 1 FROM users u WHERE u.id = $1 AND u.dept_code = 'SC'
		UNION ALL
		SELECT 1 FROM user_roles ur JOIN roles r ON r.id = ur.role_id
		 WHERE ur.user_id = $1 AND (r.dept_code = 'SC' OR r.role_code = 'ADMIN_CENTER'))`, uid).Scan(&ok); err != nil {
		log.Printf("memo flag access: %v", err)
		return false
	}
	return ok
}

// GetByID godoc
// @Summary      ดูรายละเอียด Memo
// @Tags         Memo
// @Security     BearerAuth
// @Produce      json
// @Param        id  path  int  true  "Memo ID"
// @Param        for_approval query bool false "true = approval page: 403 unless the memo is assigned to the caller (or legacy NULL-approver they can approve by role, or already decided by them)"
// @Success      200  {object}  models.Memo
// @Failure      403  {object}  fiber.Map
// @Router       /memo/{id} [get]
func (h *MemoHandler) GetByID(c *fiber.Ctx) error {
	id, err := c.ParamsInt("id")
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid id")
	}

	if err := requireApprovalDetailAccess(c, h.db, "MEMO", int64(id)); err != nil {
		return err
	}

	m, err := h.getByID(context.Background(), int64(id))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return fiber.NewError(fiber.StatusNotFound, "memo not found")
		}
		// Any other error (e.g. a scan/column mismatch, a real DB failure) is a bug, not a
		// missing row — surfacing it as a blanket 404 hides it entirely. Log it and return it
		// as a real 500 so it's visible instead of silently misreported.
		log.Printf("❌ memo getByID(%d) failed: %v", id, err)
		return err
	}

	return c.JSON(fiber.Map{"success": true, "data": m})
}

// Create godoc
// @Summary      สร้าง Memo ใหม่
// @Description  รองรับ delivery_location (สถานที่ส่งของ), site_delivery_date (กำหนดส่งของหน้างาน), responsible_factory (โรงงานที่รับผิดชอบ) เป็น field เสริมคู่กับ department
// @Tags         Memo
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Param        body  body  models.CreateMemoRequest  true  "ข้อมูล Memo"
// @Success      201   {object}  models.Memo
// @Description  memo_no is generated server-side at save time (memo_number_counter, inside the create transaction, MEMPJYYMM-NNNN); there is no reserve endpoint. Response data is the full memo including id and memo_no.
// @Router       /memo [post]
func (h *MemoHandler) Create(c *fiber.Ctx) error {
	var req models.CreateMemoRequest
	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid request body")
	}
	if len(req.Lines) == 0 {
		return fiber.NewError(fiber.StatusBadRequest, "at least 1 line is required")
	}
	for _, l := range req.Lines {
		if l.Description == "" || l.Unit == "" {
			return fiber.NewError(fiber.StatusBadRequest, "line description and unit are required")
		}
		if l.Quantity <= 0 {
			return fiber.NewError(fiber.StatusBadRequest, "quantity must be > 0")
		}
	}
	if req.RequestedBy == 0 {
		return fiber.NewError(fiber.StatusBadRequest, "requested_by is required")
	}
	if req.ApproverID == nil {
		return fiber.NewError(fiber.StatusBadRequest, "approver_id is required")
	}

	claims := middleware.GetClaims(c)
	ctx := context.Background()

	var requesterExists bool
	if err := h.db.QueryRow(ctx,
		`SELECT EXISTS(SELECT 1 FROM public.users WHERE id=$1)`, req.RequestedBy,
	).Scan(&requesterExists); err != nil {
		return err
	}
	if !requesterExists {
		return fiber.NewError(fiber.StatusBadRequest, "requester not found")
	}

	var approverExists bool
	if err := h.db.QueryRow(ctx,
		`SELECT EXISTS(SELECT 1 FROM public.users WHERE id=$1)`, *req.ApproverID,
	).Scan(&approverExists); err != nil {
		return err
	}
	if !approverExists {
		return fiber.NewError(fiber.StatusBadRequest, "approver not found")
	}

	jobCode, err := validateMemoJobCode(ctx, h.db, req.ProjectCode, req.JobCode)
	if err != nil {
		return err
	}
	// A Project-department user (not Board / admin) may only pick a project they are responsible for or involved in.
	if claims := middleware.GetClaims(c); claims != nil {
		if err := requireRelatedProjectAccess(ctx, h.db, claims.UserID, req.ProjectCode); err != nil {
			return err
		}
	}

	status := req.Status
	if status == "" {
		status = "DRAFT"
	}
	if status != "DRAFT" && status != "PENDING_APPROVAL" {
		return fiber.NewError(fiber.StatusBadRequest, "status must be DRAFT or PENDING_APPROVAL")
	}
	if status == "PENDING_APPROVAL" {
		if err := requireApprovalReady(ctx, h.db, "MEMO", req.ApproverID); err != nil {
			return err
		}
	}

	tx, err := h.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	// memo_no is generated here from memo_number_counter inside this transaction (monthly reset,
	// Asia/Bangkok), immediately before the header INSERT; there is no client-side reservation.
	now := bangkokNow()
	seq, err := nextMonthlyNumber(ctx, tx, "memo_number_counter", now)
	if err != nil {
		return err
	}
	memoNo := formatMemoNo(now, seq)

	var memoID int64
	err = tx.QueryRow(ctx, `
		INSERT INTO public.memo
		    (memo_no, project_code, job_code, requested_by, approver_id,
		     department, delivery_location, site_delivery_date, responsible_factory,
		     note, status, created_by, updated_by)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$12)
		RETURNING id`,
		memoNo, req.ProjectCode, jobCode, req.RequestedBy, req.ApproverID,
		req.Department, req.DeliveryLocation, req.SiteDeliveryDate, req.ResponsibleFactory,
		req.Note, status, claims.UserID,
	).Scan(&memoID)
	if err != nil {
		return err
	}

	for _, l := range req.Lines {
		_, err = tx.Exec(ctx, `
			INSERT INTO public.memo_line
			    (memo_id, line_no, description, unit, quantity, remark)
			VALUES ($1,$2,$3,$4,$5,$6)`,
			memoID, l.LineNo, l.Description, l.Unit, l.Quantity, l.Remark,
		)
		if err != nil {
			return err
		}
	}

	for _, att := range req.Attachments {
		if err := checkAttachmentOnDisk(att.FilePath, att.FileName); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO public.memo_attachment
			    (memo_id, file_path, file_name, file_size, file_type, uploaded_by)
			VALUES ($1,$2,$3,$4,$5,$6)`,
			memoID, att.FilePath, att.FileName, att.FileSize, att.FileType, claims.UserID,
		); err != nil {
			return err
		}
	}

	if status == "PENDING_APPROVAL" {
		if _, err := tx.Exec(ctx, `
			INSERT INTO public.approval_request
			    (doc_type, doc_id, doc_no, step_no, requested_by, assigned_to, status)
			VALUES ('MEMO',$1,$2,1,$3,$4,'PENDING')`,
			memoID, memoNo, claims.UserID, req.ApproverID,
		); err != nil {
			return err
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return err
	}

	m, err := h.getByID(ctx, memoID)
	if err != nil {
		return err
	}
	return c.Status(fiber.StatusCreated).JSON(fiber.Map{"success": true, "data": m})
}

// Update godoc
// @Summary      แก้ไข Memo
// @Description  รองรับ delivery_location (สถานที่ส่งของ), site_delivery_date (กำหนดส่งของหน้างาน), responsible_factory (โรงงานที่รับผิดชอบ) เป็น field เสริมคู่กับ department
// @Tags         Memo
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Param        id    path  int                       true  "Memo ID"
// @Param        body  body  models.UpdateMemoRequest  true  "ข้อมูล Memo"
// @Success      200   {object}  models.Memo
// @Router       /memo/{id} [put]
func (h *MemoHandler) Update(c *fiber.Ctx) error {
	id, err := c.ParamsInt("id")
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid id")
	}
	var req models.UpdateMemoRequest
	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid request body")
	}
	if len(req.Lines) == 0 {
		return fiber.NewError(fiber.StatusBadRequest, "at least 1 line is required")
	}
	if req.RequestedBy == 0 {
		return fiber.NewError(fiber.StatusBadRequest, "requested_by is required")
	}
	if req.ApproverID == nil {
		return fiber.NewError(fiber.StatusBadRequest, "approver_id is required")
	}

	claims := middleware.GetClaims(c)
	ctx := context.Background()

	var currentStatus string
	var oldApproverID *int64
	var ownerID int64
	var oldProject *string
	if err := h.db.QueryRow(ctx, `SELECT status, approver_id, requested_by, project_code FROM public.memo WHERE id=$1`, id).Scan(&currentStatus, &oldApproverID, &ownerID, &oldProject); err != nil {
		if err == pgx.ErrNoRows {
			return fiber.NewError(fiber.StatusNotFound, "memo not found")
		}
		return err
	}
	// Everyone can see every memo on the status page; only its owner, an admin, or — while the memo is
	// waiting for approval — the approver it is assigned to may change it.
	if claims != nil && claims.UserID != ownerID && !slices.Contains(claims.Roles, "ADMIN_CENTER") {
		isAssignedApprover := currentStatus == "PENDING_APPROVAL" && oldApproverID != nil && *oldApproverID == claims.UserID
		if !isAssignedApprover {
			return fiber.NewError(fiber.StatusForbidden, "only the memo owner or its assigned approver can edit this memo")
		}
	}
	if currentStatus == "APPROVED" || currentStatus == "CANCELLED" {
		return fiber.NewError(fiber.StatusBadRequest, "cannot edit memo in this status")
	}

	// Every save of an editable memo re-applies the job rule (an old memo with no job_code must get
	// one when its project has job_codes).
	jobCode, err := validateMemoJobCode(ctx, h.db, req.ProjectCode, req.JobCode)
	if err != nil {
		return err
	}
	// Picking a different project: a Project-department user (not Board / admin) may only choose one they are
	// responsible for or involved in. Re-saving the memo's existing project is never blocked.
	if claims != nil && derefStr(req.ProjectCode) != derefStr(oldProject) {
		if err := requireRelatedProjectAccess(ctx, h.db, claims.UserID, req.ProjectCode); err != nil {
			return err
		}
	}

	// Only a *changed* approver is validated against the eligible pool, so re-saving an
	// unchanged memo isn't blocked if the existing approver has since lost eligibility.
	approverChanged := oldApproverID == nil || *oldApproverID != *req.ApproverID
	if approverChanged {
		ok, err := isEligibleApproverPick(ctx, h.db, "MEMO", *req.ApproverID)
		if err != nil {
			return err
		}
		if !ok {
			return fiber.NewError(fiber.StatusBadRequest, "the selected approver is not eligible to approve memos")
		}
	}

	tx, err := h.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	result, err := tx.Exec(ctx, `
		UPDATE public.memo
		SET project_code=$1, job_code=$2, requested_by=$3, approver_id=$4,
		    department=$5, delivery_location=$6, site_delivery_date=$7, responsible_factory=$8,
		    note=$9, updated_by=$10, edited_by=$10, updated_at=NOW()
		WHERE id=$11`,
		req.ProjectCode, jobCode, req.RequestedBy, req.ApproverID,
		req.Department, req.DeliveryLocation, req.SiteDeliveryDate, req.ResponsibleFactory,
		req.Note, claims.UserID, id,
	)
	if err != nil {
		return err
	}
	if result.RowsAffected() == 0 {
		return fiber.NewError(fiber.StatusNotFound, "memo not found")
	}

	// Approver swapped while awaiting approval: the open approval_request also carries the
	// assignee (assigned_to, read by /approvals/pending), so move it, and leave a same-status
	// audit row. The only memo_status_log readers filter to_status='APPROVED', so it is inert there.
	if currentStatus == "PENDING_APPROVAL" && approverChanged {
		if _, err = tx.Exec(ctx, `
			UPDATE public.approval_request SET assigned_to=$1, updated_at=NOW()
			WHERE doc_type='MEMO' AND doc_id=$2 AND status='PENDING'`, *req.ApproverID, id); err != nil {
			return err
		}
		oldLabel := "none"
		if oldApproverID != nil {
			oldLabel = fmt.Sprintf("user %d", *oldApproverID)
		}
		if _, err = tx.Exec(ctx, `
			INSERT INTO public.memo_status_log (memo_id, from_status, to_status, changed_by, remarks)
			VALUES ($1,'PENDING_APPROVAL','PENDING_APPROVAL',$2,$3)`,
			id, claims.UserID, fmt.Sprintf("approver changed: %s -> user %d", oldLabel, *req.ApproverID)); err != nil {
			return err
		}
	}

	// Lines are synced in place (not deleted and re-inserted) so memo_line ids stay stable —
	// purchase_request_line.memo_line_id points at them. See syncMemoLines.
	if err = syncMemoLines(ctx, tx, int64(id), req.Lines); err != nil {
		return err
	}

	if _, err = tx.Exec(ctx, `DELETE FROM public.memo_attachment WHERE memo_id=$1`, id); err != nil {
		return err
	}
	for _, att := range req.Attachments {
		if err := checkAttachmentOnDisk(att.FilePath, att.FileName); err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, `
			INSERT INTO public.memo_attachment
			    (memo_id, file_path, file_name, file_size, file_type, uploaded_by)
			VALUES ($1,$2,$3,$4,$5,$6)`,
			id, att.FilePath, att.FileName, att.FileSize, att.FileType, claims.UserID,
		); err != nil {
			return err
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return err
	}

	m, err := h.getByID(ctx, int64(id))
	if err != nil {
		return err
	}
	return c.JSON(fiber.Map{"success": true, "data": m})
}

// Delete godoc
// @Summary      ลบ Memo
// @Tags         Memo
// @Security     BearerAuth
// @Produce      json
// @Param        id  path  int  true  "Memo ID"
// @Success      200  {object}  fiber.Map
// @Router       /memo/{id} [delete]
func (h *MemoHandler) Delete(c *fiber.Ctx) error {
	id, err := c.ParamsInt("id")
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid id")
	}
	ctx := context.Background()

	if claims := middleware.GetClaims(c); claims != nil && !slices.Contains(claims.Roles, "ADMIN_CENTER") {
		var ownerID int64
		if err := h.db.QueryRow(ctx, `SELECT requested_by FROM public.memo WHERE id=$1`, id).Scan(&ownerID); err != nil {
			return fiber.NewError(fiber.StatusNotFound, "memo not found")
		}
		if ownerID != claims.UserID {
			return fiber.NewError(fiber.StatusForbidden, "only the memo owner can delete this memo")
		}
	}

	var refCount int
	if err := h.db.QueryRow(ctx,
		`SELECT COUNT(*) FROM public.purchase_request WHERE memo_id=$1 AND deleted_at IS NULL`, id,
	).Scan(&refCount); err != nil {
		return err
	}
	if refCount > 0 {
		return fiber.NewError(fiber.StatusConflict, "cannot delete memo: referenced by purchase request")
	}

	// The guard above only counts live PRs; CANCELLED/soft-deleted ones may still point at this
	// memo's lines, which would block the cascade — release those references in the same tx.
	delTx, err := h.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer delTx.Rollback(ctx)
	if _, err := delTx.Exec(ctx, `
		UPDATE purchase_request_line SET memo_line_id = NULL
		WHERE memo_line_id IN (SELECT id FROM public.memo_line WHERE memo_id=$1)`, id); err != nil {
		return err
	}
	result, err := delTx.Exec(ctx, `DELETE FROM public.memo WHERE id=$1`, id)
	if err != nil {
		return err
	}
	if result.RowsAffected() == 0 {
		return fiber.NewError(fiber.StatusNotFound, "memo not found")
	}
	// Without this commit the deferred Rollback undid the delete and the API still answered "memo deleted".
	if err := delTx.Commit(ctx); err != nil {
		return err
	}

	return c.JSON(fiber.Map{"success": true, "message": "memo deleted"})
}

// Submit godoc
// @Summary      ส่ง Memo ขออนุมัติ (DRAFT → PENDING_APPROVAL)
// @Tags         Memo
// @Security     BearerAuth
// @Produce      json
// @Param        id  path  int  true  "Memo ID"
// @Success      200  {object}  fiber.Map
// @Router       /memo/{id}/submit [post]
func (h *MemoHandler) Submit(c *fiber.Ctx) error {
	id, err := c.ParamsInt("id")
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid id")
	}
	claims := middleware.GetClaims(c)
	ctx := context.Background()

	var currentStatus string
	var requestedBy int64
	var approverID *int64
	if err := h.db.QueryRow(ctx,
		`SELECT status, requested_by, approver_id FROM public.memo WHERE id=$1`, id,
	).Scan(&currentStatus, &requestedBy, &approverID); err != nil {
		return fiber.NewError(fiber.StatusNotFound, "memo not found")
	}
	if currentStatus != "DRAFT" && currentStatus != "REJECTED" {
		return fiber.NewError(fiber.StatusBadRequest,
			fmt.Sprintf("cannot submit memo with status '%s' — must be DRAFT or REJECTED", currentStatus))
	}
	if err := requireApprovalReady(ctx, h.db, "MEMO", approverID); err != nil {
		return err
	}

	tx, err := h.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	if _, err := tx.Exec(ctx, `
		UPDATE public.memo
		SET status='PENDING_APPROVAL', updated_at=NOW(), updated_by=$1
		WHERE id=$2`, claims.UserID, id,
	); err != nil {
		return err
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO public.memo_status_log (memo_id, from_status, to_status, changed_by, remarks)
		VALUES ($1,$2,'PENDING_APPROVAL',$3,'Submitted for approval')`,
		id, currentStatus, claims.UserID,
	); err != nil {
		return err
	}

	var memoNo string
	if err := tx.QueryRow(ctx, `SELECT memo_no FROM public.memo WHERE id=$1`, id).Scan(&memoNo); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO public.approval_request
		    (doc_type, doc_id, doc_no, step_no, requested_by, assigned_to, status)
		VALUES ('MEMO',$1,$2,1,$3,$4,'PENDING')`,
		id, memoNo, claims.UserID, *approverID,
	); err != nil {
		return err
	}

	if err := tx.Commit(ctx); err != nil {
		return err
	}

	return c.JSON(fiber.Map{
		"success": true,
		"message": "Memo submitted for approval",
	})
}

// Cancel godoc
// @Summary      Cancel a memo
// @Description  Cancels a memo. Allowed when status is DRAFT, REJECTED, or PENDING_APPROVAL.
// @Description  DRAFT/REJECTED can be cancelled by the owner (requested_by). PENDING_APPROVAL
// @Description  can be cancelled by an eligible approver (same eligibility check as Approve/Reject).
// @Tags         Memo
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Param        id    path  int     true  "Memo ID"
// @Param        body  body  models.CancelMemoRequest  false  "Optional cancel reason"
// @Success      200  {object}  fiber.Map
// @Failure      400  {object}  fiber.Map
// @Failure      403  {object}  fiber.Map
// @Failure      404  {object}  fiber.Map
// @Router       /memo/{id}/cancel [patch]
func (h *MemoHandler) Cancel(c *fiber.Ctx) error {
	id, err := c.ParamsInt("id")
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid id")
	}
	claims := middleware.GetClaims(c)
	if claims == nil {
		return fiber.NewError(fiber.StatusUnauthorized, "unauthorized")
	}

	var req models.CancelMemoRequest
	c.BodyParser(&req) // optional body, ignore parse errors on empty body

	ctx := context.Background()

	var currentStatus string
	var requestedBy int64
	if err := h.db.QueryRow(ctx,
		`SELECT status, requested_by FROM public.memo WHERE id=$1`, id,
	).Scan(&currentStatus, &requestedBy); err != nil {
		return fiber.NewError(fiber.StatusNotFound, "memo not found")
	}

	if currentStatus != "DRAFT" && currentStatus != "REJECTED" && currentStatus != "PENDING_APPROVAL" {
		return fiber.NewError(fiber.StatusBadRequest,
			fmt.Sprintf("cannot cancel memo with status '%s'", currentStatus))
	}

	// Permission check: owner can cancel DRAFT/REJECTED; an eligible approver can
	// cancel PENDING_APPROVAL. Mirrors isEligibleApprover's MEMO rule (approver_id
	// match or active MEMO extra-approver) used by ApprovalHandler.MyApprovalStatus
	// and GenericApprovalHandler.decide.
	isOwner := claims.UserID == requestedBy
	if currentStatus == "PENDING_APPROVAL" {
		if !isOwner {
			isAssigned, err := eligibleForApproval(ctx, h.db, claims, "MEMO", 1, int64(id))
			if err != nil {
				return err
			}
			if !isAssigned {
				return fiber.NewError(fiber.StatusForbidden, "you are not eligible to cancel this memo")
			}
		}
	} else {
		// DRAFT / REJECTED — owner only
		if !isOwner {
			return fiber.NewError(fiber.StatusForbidden, "only the memo owner can cancel this memo")
		}
	}

	tx, err := h.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	if _, err := tx.Exec(ctx, `
		UPDATE public.memo
		SET status='CANCELLED', updated_at=NOW(), updated_by=$1
		WHERE id=$2`, claims.UserID, id,
	); err != nil {
		return err
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO public.memo_status_log (memo_id, from_status, to_status, changed_by, remarks)
		VALUES ($1,$2,'CANCELLED',$3,$4)`,
		id, currentStatus, claims.UserID, req.Comments,
	); err != nil {
		return err
	}

	// If there was a pending approval_request for this memo, close it out too
	if currentStatus == "PENDING_APPROVAL" {
		if _, err := tx.Exec(ctx, `
			UPDATE public.approval_request
			SET status='CANCELLED'
			WHERE doc_type='MEMO' AND doc_id=$1 AND status='PENDING'`, id,
		); err != nil {
			return err
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return err
	}

	return c.JSON(fiber.Map{"success": true, "message": "Memo cancelled"})
}

// Approve godoc
// SUPERSEDED: use PUT /approval/MEMO/{id}/approve or /reject (generic_approval.go) instead.
// Note the eligibility rule differs: this handler required an exact match on memo.approver_id,
// while the generic path uses role-based approval_config + approval_delegation + assigned_to
// (matching approval_status.go's MyApprovalStatus, per this session's explicit instruction).
// Left in place, still routed at POST /memo/{id}/approve, only for rollback safety.
// @Summary      อนุมัติหรือปฏิเสธ Memo
// @Tags         Memo
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Param        id    path  int                          true  "Memo ID"
// @Param        body  body  models.ApprovalActionRequest true  "action: APPROVE or REJECT"
// @Success      200  {object}  fiber.Map
// @Router       /memo/{id}/approve [post]
func (h *MemoHandler) Approve(c *fiber.Ctx) error {
	id, err := c.ParamsInt("id")
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid id")
	}

	var req models.ApprovalActionRequest
	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid request body")
	}
	if req.Action != "APPROVE" && req.Action != "REJECT" {
		return fiber.NewError(fiber.StatusBadRequest, "action must be APPROVE or REJECT")
	}
	if req.Action == "REJECT" && (req.Comments == nil || strings.TrimSpace(*req.Comments) == "") {
		return fiber.NewError(fiber.StatusBadRequest, "comments are required when rejecting")
	}

	claims := middleware.GetClaims(c)
	ctx := context.Background()

	var currentStatus string
	var approverID *int64
	if err := h.db.QueryRow(ctx,
		`SELECT status, approver_id FROM public.memo WHERE id=$1`, id,
	).Scan(&currentStatus, &approverID); err != nil {
		return fiber.NewError(fiber.StatusNotFound, "memo not found")
	}
	if currentStatus != "PENDING_APPROVAL" {
		return fiber.NewError(fiber.StatusBadRequest,
			fmt.Sprintf("cannot approve memo with status '%s' — must be PENDING_APPROVAL", currentStatus))
	}
	// Eligible = the memo's assigned approver_id, or an active MEMO extra-approver
	// (approval_delegation) — matches isEligibleApprover's MEMO rule in approval_status.go.
	isAssigned, err := eligibleForApproval(ctx, h.db, claims, "MEMO", 1, int64(id))
	if err != nil {
		return err
	}
	if !isAssigned {
		return fiber.NewError(fiber.StatusForbidden, msgNotAssignedApprover)
	}

	newStatus := "APPROVED"
	if req.Action == "REJECT" {
		newStatus = "REJECTED"
	}

	tx, err := h.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	if _, err := tx.Exec(ctx, `
		UPDATE public.memo
		SET status=$1, updated_at=NOW(), updated_by=$2
		WHERE id=$3`, newStatus, claims.UserID, id,
	); err != nil {
		return err
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO public.memo_status_log (memo_id, from_status, to_status, changed_by, remarks)
		VALUES ($1,$2,$3,$4,$5)`,
		id, currentStatus, newStatus, claims.UserID, req.Comments,
	); err != nil {
		return err
	}

	if _, err := tx.Exec(ctx, `
		UPDATE public.approval_request
		SET status=$1, updated_at=NOW()
		WHERE doc_type='MEMO' AND doc_id=$2 AND status='PENDING'`,
		newStatus, id,
	); err != nil {
		return err
	}

	if err := tx.Commit(ctx); err != nil {
		return err
	}

	return c.JSON(fiber.Map{
		"success": true,
		"message": fmt.Sprintf("Memo %s", newStatus),
	})
}

// SetFlag godoc
// @Summary      ติด/เอาธงแดงออกจาก Memo (หน้าตรวจสอบสถานะ)
// @Tags         Memo
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Param        id    path  int   true  "Memo ID"
// @Param        body  body  object{is_flagged=bool}  true  "is_flagged"
// @Router       /memo/{id}/flag [patch]
func (h *MemoHandler) SetFlag(c *fiber.Ctx) error {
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
		`UPDATE public.memo SET is_flagged = $1 WHERE id = $2`, req.IsFlagged, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return fiber.NewError(fiber.StatusNotFound, "memo not found")
	}
	return c.JSON(fiber.Map{"success": true, "data": fiber.Map{"id": id, "is_flagged": req.IsFlagged}})
}
