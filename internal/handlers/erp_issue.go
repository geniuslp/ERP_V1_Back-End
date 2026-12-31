package handlers

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"mime/multipart"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"erp-api/internal/middleware"

	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ใบแจ้งปัญหาการใช้งาน ERP (see migrations/068_erp_issue.sql).
//
// Who sees what:
//   - MENU_ERP_ISSUE read        : list/detail of your own tickets, plus tickets assigned to you as approver.
//   - MENU_ERP_ISSUE write       : create a ticket.
//   - MENU_ERP_ISSUE_ADMIN read  : admin page (Administration) — every ticket (070_erp_issue_admin_menu.sql).
//   - MENU_ERP_ISSUE_ADMIN update: status changes + reply + files; also the users notified of new tickets.
// Reporter (from the JWT), report date (server time) and menu are fixed at creation and never editable.
// NEW_MODULE tickets start as PENDING_APPROVAL with an approver from the ERP_ISSUE eligible pool; the generic
// PUT /approval/ERP_ISSUE/:id/approve|reject moves them to PENDING / REJECTED (ERP_ISSUE is in approvalScopeDocs,
// so only the chosen approver may act).

const (
	erpIssueMenu          = "MENU_ERP_ISSUE"
	erpIssueAdminMenu     = "MENU_ERP_ISSUE_ADMIN"
	erpIssueMaxFiles      = 10
	erpIssueMaxFileBytes  = 10 * 1024 * 1024
	erpIssueTypeNewModule = "NEW_MODULE"
)

var erpIssueTypes = map[string]bool{"BUG": true, "USAGE": true, "IMPROVE": true, erpIssueTypeNewModule: true}

// statuses an admin may set (PENDING_APPROVAL / REJECTED belong to the approval flow only)
var erpIssueAdminStatuses = map[string]bool{
	"PENDING": true, "IN_PROGRESS": true, "PREVIEW": true, "RESOLVED": true, "CLOSED": true, // PREVIEW = test on UAT (071)
}

var erpIssueAttachmentTypes = map[string]string{
	".pdf":  "application/pdf",
	".jpg":  "image/jpeg",
	".jpeg": "image/jpeg",
	".png":  "image/png",
	".gif":  "image/gif",
	".webp": "image/webp",
	".doc":  "application/msword",
	".docx": "application/vnd.openxmlformats-officedocument.wordprocessingml.document",
	".xls":  "application/vnd.ms-excel",
	".xlsx": "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
	".txt":  "text/plain",
	".mp4":  "video/mp4",
}

type ERPIssueHandler struct {
	db *pgxpool.Pool
}

func NewERPIssueHandler(db *pgxpool.Pool) *ERPIssueHandler {
	return &ERPIssueHandler{db: db}
}

type erpIssueAttachment struct {
	ID         int64     `json:"id"`
	LogID      *int64    `json:"log_id"` // nil = reporter's file; set = admin's file for that status update
	FileName   string    `json:"file_name"`
	FilePath   string    `json:"file_path"`
	FileSize   *int64    `json:"file_size"`
	FileType   *string   `json:"file_type"`
	UploadedAt time.Time `json:"uploaded_at"`
}

type erpIssueLog struct {
	ID            int64     `json:"id"`
	FromStatus    *string   `json:"from_status"`
	ToStatus      string    `json:"to_status"`
	ChangedByName *string   `json:"changed_by_name"`
	ChangedAt     time.Time `json:"changed_at"`
	Remarks       *string   `json:"remarks"`
}

type erpIssue struct {
	ID             int64                `json:"id"`
	IssueNo        string               `json:"issue_no"`
	IssueType      string               `json:"issue_type"`
	MenuCode       *string              `json:"menu_code"`
	MenuName       *string              `json:"menu_name"`
	MenuParentName *string              `json:"menu_parent_name"`
	ModuleName     *string              `json:"module_name"`
	Title          string               `json:"title"`
	Detail         string               `json:"detail"`
	Status         string               `json:"status"`
	ReportedBy     int64                `json:"reported_by"`
	ReportedByName *string              `json:"reported_by_name"`
	ReportedDept   *string              `json:"reported_dept"`
	ReportedAt     time.Time            `json:"reported_at"`
	ApproverID     *int64               `json:"approver_id"`
	ApproverName   *string              `json:"approver_name"`
	AdminRemark    *string              `json:"admin_remark"`
	HandledByName  *string              `json:"handled_by_name"`
	HandledAt      *time.Time           `json:"handled_at"`
	AttachmentCnt  int                  `json:"attachment_count"`
	Attachments    []erpIssueAttachment `json:"attachments,omitempty"`
	Logs           []erpIssueLog        `json:"logs,omitempty"`
}

const erpIssueSelect = `
	SELECT i.id, i.issue_no, i.issue_type, i.menu_code, m.menu_name, pm.menu_name, i.module_name, i.title, i.detail,
	       i.status, i.reported_by, ru.full_name, COALESCE(d.dept_name, ru.dept_code), i.reported_at,
	       i.approver_id, au.full_name, i.admin_remark, hu.full_name, i.handled_at,
	       (SELECT COUNT(*) FROM erp_issue_attachment a WHERE a.issue_id = i.id)
	FROM erp_issue i
	LEFT JOIN menus m  ON m.menu_code = i.menu_code
	LEFT JOIN menus pm ON pm.id = m.parent_id
	LEFT JOIN users ru ON ru.id = i.reported_by
	LEFT JOIN departments d ON d.dept_code = ru.dept_code
	LEFT JOIN users au ON au.id = i.approver_id
	LEFT JOIN users hu ON hu.id = i.handled_by`

func scanERPIssue(row pgx.Row, it *erpIssue) error {
	return row.Scan(&it.ID, &it.IssueNo, &it.IssueType, &it.MenuCode, &it.MenuName, &it.MenuParentName, &it.ModuleName,
		&it.Title, &it.Detail, &it.Status, &it.ReportedBy, &it.ReportedByName, &it.ReportedDept, &it.ReportedAt,
		&it.ApproverID, &it.ApproverName, &it.AdminRemark, &it.HandledByName, &it.HandledAt, &it.AttachmentCnt)
}

// isAdmin: may open the admin page and see every ticket.
func (h *ERPIssueHandler) isAdmin(ctx context.Context, userID int64) bool {
	return middleware.UserCanMenu(ctx, h.db, userID, erpIssueAdminMenu, "read")
}

// canManage: may change status / reply / attach files (the route itself is guarded the same way).
func (h *ERPIssueHandler) canManage(ctx context.Context, userID int64) bool {
	return middleware.UserCanMenu(ctx, h.db, userID, erpIssueAdminMenu, "update")
}

// Me godoc
// @Summary      ERP issue: what the current user may do (is_admin = may see all, can_manage = may change status)
// @Tags         ERP Issue
// @Security     BearerAuth
// @Router       /erp-issues/me [get]
func (h *ERPIssueHandler) Me(c *fiber.Ctx) error {
	claims := middleware.GetClaims(c)
	ctx := c.Context()
	return c.JSON(fiber.Map{"success": true, "data": fiber.Map{
		"is_admin": h.isAdmin(ctx, claims.UserID), "can_manage": h.canManage(ctx, claims.UserID),
	}})
}

// List godoc
// @Summary      List ERP issue tickets
// @Description  scope=mine (default for non-admins: own + assigned as approver), all (admin only), approval (assigned to me, PENDING_APPROVAL). Filters: status, issue_type, search (no / title / detail / reporter), date_from, date_to (YYYY-MM-DD).
// @Tags         ERP Issue
// @Security     BearerAuth
// @Router       /erp-issues [get]
func (h *ERPIssueHandler) List(c *fiber.Ctx) error {
	claims := middleware.GetClaims(c)
	ctx := context.Background()
	admin := h.isAdmin(ctx, claims.UserID)

	// scope=all is the admin page (MENU_ERP_ISSUE_ADMIN read); the other scopes are the reporter page (MENU_ERP_ISSUE read)
	scope := c.Query("scope")
	if scope == "all" {
		if !admin {
			return fiber.NewError(fiber.StatusForbidden, "คุณไม่มีสิทธิ์ดำเนินการนี้")
		}
	} else if !middleware.UserCanMenu(ctx, h.db, claims.UserID, erpIssueMenu, "read") {
		return fiber.NewError(fiber.StatusForbidden, "คุณไม่มีสิทธิ์ดำเนินการนี้")
	}

	args := []any{claims.UserID}
	where := []string{"$1::bigint > 0"} // keeps $1 typed when the admin "all" scope does not use it
	switch scope {
	case "approval":
		where = append(where, "i.approver_id = $1 AND i.status = 'PENDING_APPROVAL'")
	case "all":
	default:
		where = append(where, "(i.reported_by = $1 OR i.approver_id = $1)")
	}
	add := func(cond string, v any) {
		args = append(args, v)
		where = append(where, fmt.Sprintf(cond, len(args)))
	}
	if s := strings.TrimSpace(c.Query("status")); s != "" {
		add("i.status = $%d", s)
	}
	if s := strings.TrimSpace(c.Query("issue_type")); s != "" {
		add("i.issue_type = $%d", s)
	}
	if s := strings.TrimSpace(c.Query("search")); s != "" {
		add(`(i.issue_no ILIKE $%[1]d OR i.title ILIKE $%[1]d OR i.detail ILIKE $%[1]d OR ru.full_name ILIKE $%[1]d
			OR COALESCE(i.module_name,'') ILIKE $%[1]d OR COALESCE(m.menu_name,'') ILIKE $%[1]d)`, "%"+s+"%")
	}
	if s := c.Query("date_from"); s != "" {
		add("i.reported_at >= $%d::date", s)
	}
	if s := c.Query("date_to"); s != "" {
		add("i.reported_at < $%d::date + 1", s)
	}

	rows, err := h.db.Query(ctx, erpIssueSelect+` WHERE `+strings.Join(where, " AND ")+` ORDER BY i.reported_at DESC, i.id DESC LIMIT 1000`, args...)
	if err != nil {
		log.Printf("erp-issue list: %v", err)
		return fiber.NewError(fiber.StatusInternalServerError, "ไม่สามารถโหลดรายการใบแจ้งปัญหาได้")
	}
	defer rows.Close()
	items := []erpIssue{}
	for rows.Next() {
		var it erpIssue
		if err := scanERPIssue(rows, &it); err != nil {
			log.Printf("erp-issue list scan: %v", err)
			return fiber.NewError(fiber.StatusInternalServerError, "ไม่สามารถโหลดรายการใบแจ้งปัญหาได้")
		}
		items = append(items, it)
	}
	if err := rows.Err(); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, "ไม่สามารถโหลดรายการใบแจ้งปัญหาได้")
	}
	return c.JSON(fiber.Map{"success": true, "data": items, "is_admin": admin})
}

// load returns the ticket when the user may see it (reporter, approver or admin).
func (h *ERPIssueHandler) load(ctx context.Context, id, userID int64) (*erpIssue, error) {
	var it erpIssue
	if err := scanERPIssue(h.db.QueryRow(ctx, erpIssueSelect+` WHERE i.id = $1`, id), &it); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, fiber.NewError(fiber.StatusNotFound, "ไม่พบใบแจ้งปัญหา")
		}
		log.Printf("erp-issue get: %v", err)
		return nil, fiber.NewError(fiber.StatusInternalServerError, "ไม่สามารถโหลดใบแจ้งปัญหาได้")
	}
	mine := it.ReportedBy == userID || (it.ApproverID != nil && *it.ApproverID == userID)
	if !mine && !h.isAdmin(ctx, userID) {
		return nil, fiber.NewError(fiber.StatusForbidden, "คุณไม่มีสิทธิ์ดูใบแจ้งปัญหานี้")
	}
	return &it, nil
}

// Get godoc
// @Summary      ERP issue detail (attachments + status log)
// @Tags         ERP Issue
// @Security     BearerAuth
// @Router       /erp-issues/{id} [get]
func (h *ERPIssueHandler) Get(c *fiber.Ctx) error {
	id, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "รหัสเอกสารไม่ถูกต้อง")
	}
	claims := middleware.GetClaims(c)
	ctx := context.Background()
	it, err := h.load(ctx, id, claims.UserID)
	if err != nil {
		return err
	}

	it.Attachments = []erpIssueAttachment{}
	rows, err := h.db.Query(ctx, `
		SELECT id, log_id, file_name, file_path, file_size, file_type, uploaded_at
		FROM erp_issue_attachment WHERE issue_id = $1 ORDER BY id`, id)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, "ไม่สามารถโหลดไฟล์แนบได้")
	}
	for rows.Next() {
		var a erpIssueAttachment
		if err := rows.Scan(&a.ID, &a.LogID, &a.FileName, &a.FilePath, &a.FileSize, &a.FileType, &a.UploadedAt); err != nil {
			rows.Close()
			return fiber.NewError(fiber.StatusInternalServerError, "ไม่สามารถโหลดไฟล์แนบได้")
		}
		a.FilePath = toAbsoluteFileURL(a.FilePath)
		it.Attachments = append(it.Attachments, a)
	}
	rows.Close()

	it.Logs = []erpIssueLog{}
	rows, err = h.db.Query(ctx, `
		SELECT l.id, l.from_status, l.to_status, u.full_name, l.changed_at, l.remarks
		FROM erp_issue_status_log l LEFT JOIN users u ON u.id = l.changed_by
		WHERE l.issue_id = $1 ORDER BY l.changed_at, l.id`, id)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, "ไม่สามารถโหลดประวัติสถานะได้")
	}
	for rows.Next() {
		var l erpIssueLog
		if err := rows.Scan(&l.ID, &l.FromStatus, &l.ToStatus, &l.ChangedByName, &l.ChangedAt, &l.Remarks); err != nil {
			rows.Close()
			return fiber.NewError(fiber.StatusInternalServerError, "ไม่สามารถโหลดประวัติสถานะได้")
		}
		it.Logs = append(it.Logs, l)
	}
	rows.Close()

	return c.JSON(fiber.Map{"success": true, "data": it,
		"is_admin": h.isAdmin(ctx, claims.UserID), "can_manage": h.canManage(ctx, claims.UserID)})
}

func formatIssueNo(now time.Time, seq int64) string {
	return fmt.Sprintf("ISS%s-%04d", now.Format("200601"), seq)
}

type erpIssueFile struct {
	header   *multipart.FileHeader
	name     string
	ext      string
	mimeType string
}

// erpIssueFormFiles validates the multipart "files" field (type, size, name, count) before anything is written.
// A request that is not multipart simply has no files.
func erpIssueFormFiles(c *fiber.Ctx) ([]erpIssueFile, error) {
	return erpIssueFormFilesField(c, "files")
}

// erpIssueFormFilesField is erpIssueFormFiles for another multipart field (same type / size / count rules).
func erpIssueFormFilesField(c *fiber.Ctx, field string) ([]erpIssueFile, error) {
	var files []erpIssueFile
	form, err := c.MultipartForm()
	if err != nil || form == nil {
		return nil, nil
	}
	for _, fh := range form.File[field] {
		name := strings.TrimSpace(filepath.Base(strings.ReplaceAll(fh.Filename, "\\", "/")))
		ext := strings.ToLower(filepath.Ext(name))
		mt, ok := erpIssueAttachmentTypes[ext]
		switch {
		case !ok:
			return nil, fiber.NewError(fiber.StatusBadRequest, "ชนิดไฟล์ไม่รองรับ: "+name)
		case fh.Size > erpIssueMaxFileBytes:
			return nil, fiber.NewError(fiber.StatusBadRequest, "ไฟล์ต้องมีขนาดไม่เกิน 10 MB: "+name)
		case name == "" || !utf8.ValidString(name) || utf8.RuneCountInString(name) > 255:
			return nil, fiber.NewError(fiber.StatusBadRequest, "ชื่อไฟล์ไม่ถูกต้อง กรุณาเปลี่ยนชื่อไฟล์")
		}
		files = append(files, erpIssueFile{header: fh, name: name, ext: ext, mimeType: mt})
	}
	if len(files) > erpIssueMaxFiles {
		return nil, fiber.NewError(fiber.StatusBadRequest, fmt.Sprintf("แนบไฟล์ได้ไม่เกิน %d ไฟล์", erpIssueMaxFiles))
	}
	return files, nil
}

func erpIssueRemoveFiles(paths []string) {
	for _, p := range paths {
		os.Remove(p)
	}
}

// erpIssueSaveFiles writes files under uploads/erp-issue/{issueID}/ and inserts their rows on tx (logID nil = the
// reporter's files). On error every file it wrote is removed again; on success the caller removes them if its
// commit fails.
func erpIssueSaveFiles(ctx context.Context, c *fiber.Ctx, tx pgx.Tx, issueID int64, logID *int64, userID int64, files []erpIssueFile) ([]string, error) {
	if len(files) == 0 {
		return nil, nil
	}
	dir := uploadDiskDir("erp-issue", strconv.FormatInt(issueID, 10))
	if err := os.MkdirAll(dir, 0755); err != nil {
		return nil, fiber.NewError(fiber.StatusInternalServerError, "ไม่สามารถบันทึกไฟล์ได้")
	}
	var saved []string
	for _, f := range files {
		rnd := make([]byte, 6)
		if _, err := rand.Read(rnd); err != nil {
			erpIssueRemoveFiles(saved)
			return nil, fiber.NewError(fiber.StatusInternalServerError, "ไม่สามารถบันทึกไฟล์ได้")
		}
		p := filepath.Join(dir, fmt.Sprintf("%d_%s%s", time.Now().UnixMilli(), hex.EncodeToString(rnd), f.ext))
		if err := c.SaveFile(f.header, p); err != nil {
			erpIssueRemoveFiles(saved)
			return nil, fiber.NewError(fiber.StatusInternalServerError, "ไม่สามารถบันทึกไฟล์ได้")
		}
		saved = append(saved, p)
		if _, err := tx.Exec(ctx, `
			INSERT INTO erp_issue_attachment (issue_id, log_id, file_name, file_path, file_size, file_type, uploaded_by)
			VALUES ($1,$2,$3,$4,$5,$6,$7)`, issueID, logID, f.name, uploadURLPath(p), f.header.Size, f.mimeType, userID); err != nil {
			erpIssueRemoveFiles(saved)
			return nil, fiber.NewError(fiber.StatusInternalServerError, "ไม่สามารถบันทึกไฟล์แนบได้")
		}
	}
	return saved, nil
}

// Create godoc
// @Summary      Create an ERP issue ticket
// @Description  multipart/form-data: issue_type (BUG|USAGE|IMPROVE|NEW_MODULE), title, detail, menu_code (required unless NEW_MODULE), module_name + approver_id (NEW_MODULE only), files (0..10, ≤10 MB each). Reporter = the caller, report date = now. NEW_MODULE -> PENDING_APPROVAL (approval request to approver_id); otherwise PENDING (admins notified by trigger).
// @Tags         ERP Issue
// @Security     BearerAuth
// @Accept       mpfd
// @Router       /erp-issues [post]
func (h *ERPIssueHandler) Create(c *fiber.Ctx) error {
	claims := middleware.GetClaims(c)
	ctx := context.Background()

	issueType := strings.TrimSpace(c.FormValue("issue_type"))
	title := strings.TrimSpace(c.FormValue("title"))
	detail := strings.TrimSpace(c.FormValue("detail"))
	menuCode := strings.TrimSpace(c.FormValue("menu_code"))
	moduleName := strings.TrimSpace(c.FormValue("module_name"))

	if !utf8.ValidString(title) || !utf8.ValidString(detail) || !utf8.ValidString(moduleName) {
		return fiber.NewError(fiber.StatusBadRequest, "ข้อความมีอักขระที่ไม่รองรับ")
	}
	if !erpIssueTypes[issueType] {
		return fiber.NewError(fiber.StatusBadRequest, "กรุณาเลือกประเภทการแจ้ง")
	}
	if title == "" || utf8.RuneCountInString(title) > 200 {
		return fiber.NewError(fiber.StatusBadRequest, "กรุณาระบุหัวข้อ (ไม่เกิน 200 ตัวอักษร)")
	}
	if detail == "" {
		return fiber.NewError(fiber.StatusBadRequest, "กรุณาระบุรายละเอียด")
	}

	newModule := issueType == erpIssueTypeNewModule
	var approverID *int64
	var menuArg, moduleArg *string
	if menuCode != "" {
		var ok bool
		if err := h.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM menus WHERE menu_code=$1 AND is_active)`, menuCode).Scan(&ok); err != nil || !ok {
			return fiber.NewError(fiber.StatusBadRequest, "เมนูที่เลือกไม่ถูกต้อง")
		}
		menuArg = &menuCode
	}
	if newModule {
		if moduleName == "" || utf8.RuneCountInString(moduleName) > 200 {
			return fiber.NewError(fiber.StatusBadRequest, "กรุณาระบุชื่อ Module ที่ต้องการ (ไม่เกิน 200 ตัวอักษร)")
		}
		moduleArg = &moduleName
		aid, err := strconv.ParseInt(strings.TrimSpace(c.FormValue("approver_id")), 10, 64)
		if err != nil || aid <= 0 {
			return fiber.NewError(fiber.StatusBadRequest, "กรุณาเลือกผู้อนุมัติ")
		}
		ok, err := isEligibleApproverPick(ctx, h.db, "ERP_ISSUE", aid)
		if err != nil {
			return fiber.NewError(fiber.StatusInternalServerError, "ไม่สามารถตรวจสอบผู้อนุมัติได้")
		}
		if !ok {
			return fiber.NewError(fiber.StatusBadRequest, "ผู้อนุมัติที่เลือกไม่มีสิทธิ์อนุมัติเอกสารประเภทนี้")
		}
		approverID = &aid
	} else if menuArg == nil {
		return fiber.NewError(fiber.StatusBadRequest, "กรุณาเลือกเมนูที่พบปัญหา")
	}

	// files: validated before anything is written
	files, err := erpIssueFormFiles(c)
	if err != nil {
		return err
	}

	status := "PENDING"
	if newModule {
		status = "PENDING_APPROVAL"
	}

	tx, err := h.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	now := bangkokNow()
	seq, err := nextMonthlyNumber(ctx, tx, "erp_issue_number_counter", now)
	if err != nil {
		log.Printf("erp-issue number: %v", err)
		return fiber.NewError(fiber.StatusInternalServerError, "ไม่สามารถออกเลขที่เอกสารได้")
	}
	issueNo := formatIssueNo(now, seq)

	var id int64
	if err := tx.QueryRow(ctx, `
		INSERT INTO erp_issue (issue_no, issue_type, menu_code, module_name, title, detail, status, reported_by, approver_id)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9) RETURNING id`,
		issueNo, issueType, menuArg, moduleArg, title, detail, status, claims.UserID, approverID,
	).Scan(&id); err != nil {
		log.Printf("erp-issue insert: %v", err)
		return fiber.NewError(fiber.StatusInternalServerError, "ไม่สามารถบันทึกใบแจ้งปัญหาได้")
	}
	if _, err := tx.Exec(ctx, `INSERT INTO erp_issue_status_log (issue_id, from_status, to_status, changed_by) VALUES ($1,NULL,$2,$3)`,
		id, status, claims.UserID); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, "ไม่สามารถบันทึกประวัติสถานะได้")
	}
	if newModule {
		if _, err := tx.Exec(ctx, `
			INSERT INTO approval_request (doc_type, doc_id, doc_no, step_no, requested_by, assigned_to, status)
			VALUES ('ERP_ISSUE',$1,$2,1,$3,$4,'PENDING')`, id, issueNo, claims.UserID, *approverID); err != nil {
			log.Printf("erp-issue approval_request: %v", err)
			return fiber.NewError(fiber.StatusInternalServerError, "ไม่สามารถสร้างคำขออนุมัติได้")
		}
	}

	// files on disk, removed again if anything below fails
	saved, err := erpIssueSaveFiles(ctx, c, tx, id, nil, claims.UserID, files)
	if err != nil {
		return err
	}

	if err := tx.Commit(ctx); err != nil {
		erpIssueRemoveFiles(saved)
		return fiber.NewError(fiber.StatusInternalServerError, "ไม่สามารถบันทึกใบแจ้งปัญหาได้")
	}
	return c.Status(fiber.StatusCreated).JSON(fiber.Map{"success": true, "data": fiber.Map{
		"id": id, "issue_no": issueNo, "status": status,
	}})
}

// UpdateStatus godoc
// @Summary      Admin: change an ERP issue's status / reply
// @Description  JSON or multipart: status (PENDING|IN_PROGRESS|PREVIEW|RESOLVED|CLOSED), admin_remark, files (0..10, ≤10 MB each, linked to this status-log entry and shown to the reporter). Not allowed while PENDING_APPROVAL or after REJECTED. Reporter, date, menu and detail are never changed.
// @Tags         ERP Issue
// @Security     BearerAuth
// @Router       /erp-issues/{id}/status [put]
func (h *ERPIssueHandler) UpdateStatus(c *fiber.Ctx) error {
	id, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "รหัสเอกสารไม่ถูกต้อง")
	}
	// JSON, or multipart when the admin attaches files (e.g. screenshots of the fix)
	var body struct {
		Status      string  `json:"status" form:"status"`
		AdminRemark *string `json:"admin_remark" form:"admin_remark"`
	}
	if err := c.BodyParser(&body); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "ข้อมูลไม่ถูกต้อง")
	}
	if !erpIssueAdminStatuses[body.Status] {
		return fiber.NewError(fiber.StatusBadRequest, "สถานะไม่ถูกต้อง")
	}
	if body.AdminRemark != nil {
		s := strings.TrimSpace(*body.AdminRemark)
		if !utf8.ValidString(s) {
			return fiber.NewError(fiber.StatusBadRequest, "ข้อความมีอักขระที่ไม่รองรับ")
		}
		body.AdminRemark = &s
	}
	files, err := erpIssueFormFiles(c)
	if err != nil {
		return err
	}
	claims := middleware.GetClaims(c)
	ctx := context.Background()

	tx, err := h.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var cur string
	if err := tx.QueryRow(ctx, `SELECT status FROM erp_issue WHERE id=$1 FOR UPDATE`, id).Scan(&cur); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return fiber.NewError(fiber.StatusNotFound, "ไม่พบใบแจ้งปัญหา")
		}
		return fiber.NewError(fiber.StatusInternalServerError, "ไม่สามารถบันทึกได้")
	}
	if !erpIssueAdminStatuses[cur] {
		return fiber.NewError(fiber.StatusConflict, "ใบแจ้งปัญหานี้ยังไม่ผ่านการอนุมัติ หรือถูกปฏิเสธแล้ว จึงเปลี่ยนสถานะไม่ได้")
	}
	if _, err := tx.Exec(ctx, `
		UPDATE erp_issue SET status=$2, admin_remark=COALESCE(NULLIF($3, ''), admin_remark), handled_by=$4, handled_at=now(), updated_at=now()
		WHERE id=$1`, id, body.Status, body.AdminRemark, claims.UserID); err != nil {
		log.Printf("erp-issue update status: %v", err)
		return fiber.NewError(fiber.StatusInternalServerError, "ไม่สามารถบันทึกได้")
	}
	var logID int64
	if err := tx.QueryRow(ctx, `INSERT INTO erp_issue_status_log (issue_id, from_status, to_status, changed_by, remarks) VALUES ($1,$2,$3,$4,$5) RETURNING id`,
		id, cur, body.Status, claims.UserID, body.AdminRemark).Scan(&logID); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, "ไม่สามารถบันทึกประวัติสถานะได้")
	}
	saved, err := erpIssueSaveFiles(ctx, c, tx, id, &logID, claims.UserID, files)
	if err != nil {
		return err
	}
	// let the reporter know (a status change, or a same-status update that carries files)
	if cur != body.Status || len(files) > 0 {
		if _, err := tx.Exec(ctx, `
			SELECT fn_push_notification(i.reported_by, 'ERP_ISSUE', 'ใบแจ้งปัญหาของคุณมีการอัปเดต',
			       'ใบแจ้งปัญหา ' || i.issue_no || ' เปลี่ยนสถานะเป็น ' || $2, 'ERP_ISSUE', i.id, i.issue_no, '/howto/issues/' || i.id)
			FROM erp_issue i WHERE i.id = $1`, id, erpIssueStatusLabel(body.Status)); err != nil {
			log.Printf("erp-issue notify reporter: %v", err)
			erpIssueRemoveFiles(saved)
			return fiber.NewError(fiber.StatusInternalServerError, "ไม่สามารถบันทึกได้")
		}
	}
	if err := tx.Commit(ctx); err != nil {
		erpIssueRemoveFiles(saved)
		return fiber.NewError(fiber.StatusInternalServerError, "ไม่สามารถบันทึกได้")
	}
	return c.JSON(fiber.Map{"success": true})
}

func erpIssueStatusLabel(s string) string {
	switch s {
	case "PENDING":
		return "รอดำเนินการ"
	case "IN_PROGRESS":
		return "กำลังดำเนินการ"
	case "PREVIEW":
		return "Preview (Test on UAT)"
	case "RESOLVED":
		return "แก้ไขแล้ว"
	case "CLOSED":
		return "ปิดงาน"
	}
	return s
}
