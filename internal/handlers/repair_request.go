package handlers

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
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

// RepairRequestHandler serves เอกสารแจ้งซ่อม > 5.1 บันทึกการแจ้งซ่อม (migration 076).
// Flow: an approver picked -> DRAFT -> PENDING_APPROVAL -> APPROVED | REJECTED via the generic
// PUT /approval/REPAIR/:id/approve|reject (approver from the REPAIR eligible pool); no approver -> DRAFT -> SUBMITTED.
// The requester (ผู้แจ้งซ่อม) is the logged-in user; the old "repairer" column is no longer set from the form.
// A REJECTED request goes back to the requester (editable again, then re-sent).
// request_date is always today (server time, no back-dating). Only the requester edits, and only while DRAFT.
// Visibility = the usual project rule (projectScopeSQL): a Project-department user sees their projects' requests
// plus their own; everyone else sees all.
type RepairRequestHandler struct{ db *pgxpool.Pool }

func NewRepairRequestHandler(db *pgxpool.Pool) *RepairRequestHandler {
	return &RepairRequestHandler{db: db}
}

const (
	repairMaxItems   = 100
	repairMaxFiles   = 10
	repairPriorities = "VERY_URGENT|URGENT|NORMAL"
)

// 5.1 accepts JPG / PNG / PDF only (as on the paper form).
var repairFileTypes = map[string]bool{".jpg": true, ".jpeg": true, ".png": true, ".pdf": true}

func formatRepairNo(now time.Time, seq int64) string {
	return fmt.Sprintf("MN%s%04d", now.Format("200601"), seq) // MN + YYYYMM + NNNN, e.g. MN2026110001
}

type repairItem struct {
	ID          int64   `json:"id,omitempty"`
	LineNo      int     `json:"line_no"`
	MachineName string  `json:"machine_name"`
	MachineCode *string `json:"machine_code"`
	Qty         float64 `json:"qty"`
	Unit        *string `json:"unit"`
	Symptom     string  `json:"symptom"`
}

type repairAttachment struct {
	ID         int64     `json:"id"`
	FileName   string    `json:"file_name"`
	FilePath   string    `json:"file_path"`
	FileSize   *int64    `json:"file_size"`
	FileType   *string   `json:"file_type"`
	UploadedAt time.Time `json:"uploaded_at"`
}

type repairRequest struct {
	ID                    int64              `json:"id"`
	RequestNo             string             `json:"request_no"`
	RequestDate           string             `json:"request_date"`
	ProjectCode           string             `json:"project_code"`
	ProjectName           *string            `json:"project_name"`
	DeptCode              *string            `json:"dept_code"`
	DeptName              *string            `json:"dept_name"`
	BranchCode            *string            `json:"branch_code"`
	BranchName            *string            `json:"branch_name"`
	Repairer              string             `json:"repairer"`
	EquipmentCategoryID   *int16             `json:"equipment_category_id"`
	EquipmentCategoryName *string            `json:"equipment_category_name"`
	NeedDate              *string            `json:"need_date"`
	Priority              string             `json:"priority"`
	Status                string             `json:"status"`
	RequestedBy           int64              `json:"requested_by"`
	RequestedByName       *string            `json:"requested_by_name"`
	RequestedByUsername   *string            `json:"requested_by_username"` // signature box on the print
	SubmittedAt           *time.Time         `json:"submitted_at"`
	RequiresApproval      bool               `json:"requires_approval"`
	ApproverID            *int64             `json:"approver_id"`
	ApproverName          *string            `json:"approver_name"`
	ApproverUsername      *string            `json:"approver_username"`
	ApprovedAt            *string            `json:"approved_at"`   // last move to APPROVED
	RejectReason          *string            `json:"reject_reason"` // remarks of the last move to REJECTED
	CanApprove            bool               `json:"can_approve"`
	ItemCount             int                `json:"item_count"`
	FirstMachine          *string            `json:"first_machine,omitempty"`
	Items                 []repairItem       `json:"items,omitempty"`
	Attachments           []repairAttachment `json:"attachments,omitempty"`
	CanEdit               bool               `json:"can_edit"`
}

const repairSelectSQL = `
	SELECT r.id, r.request_no, r.request_date::text, r.project_code, p.project_name,
	       r.dept_code, d.dept_name, r.branch_code, w.warehouse_name, r.repairer,
	       r.equipment_category_id, ac.name, r.need_date::text, r.priority, r.status,
	       r.requested_by, COALESCE(NULLIF(u.full_name, ''), u.username), u.username, r.submitted_at,
	       (SELECT COUNT(*) FROM repair_request_item i WHERE i.request_id = r.id),
	       (SELECT i.machine_name FROM repair_request_item i WHERE i.request_id = r.id ORDER BY i.line_no LIMIT 1),
	       r.requires_approval, r.approver_id, COALESCE(NULLIF(au.full_name, ''), au.username), au.username,
	       (SELECT to_char(l.changed_at, 'YYYY-MM-DD"T"HH24:MI:SS') FROM repair_request_status_log l WHERE l.request_id = r.id AND l.to_status = 'APPROVED'
	         ORDER BY l.changed_at DESC, l.id DESC LIMIT 1),
	       (SELECT l.remarks FROM repair_request_status_log l WHERE l.request_id = r.id AND l.to_status = 'REJECTED'
	         ORDER BY l.changed_at DESC, l.id DESC LIMIT 1)
	FROM repair_request r
	LEFT JOIN project p ON p.project_code = r.project_code
	LEFT JOIN departments d ON d.dept_code = r.dept_code
	LEFT JOIN warehouse w ON w.warehouse_code = r.branch_code
	LEFT JOIN asset_category ac ON ac.id = r.equipment_category_id
	LEFT JOIN users u ON u.id = r.requested_by
	LEFT JOIN users au ON au.id = r.approver_id`

// repairScopeSQL: the usual project rule, plus the requester and the assigned approver always see the request.
func repairScopeSQL(userParam string) string {
	return projectScopeSQL(userParam, "r.project_code", "r.requested_by = "+userParam+" OR r.approver_id = "+userParam)
}

// flags sets what the caller may do: the requester edits a DRAFT or a REJECTED request; the assigned approver acts on
// a PENDING_APPROVAL one.
func (r *repairRequest) flags(userID int64) {
	r.CanEdit = r.RequestedBy == userID && (r.Status == "DRAFT" || r.Status == "REJECTED")
	r.CanApprove = r.Status == "PENDING_APPROVAL" && r.ApproverID != nil && *r.ApproverID == userID
}

func scanRepair(row pgx.Row, r *repairRequest) error {
	return row.Scan(&r.ID, &r.RequestNo, &r.RequestDate, &r.ProjectCode, &r.ProjectName,
		&r.DeptCode, &r.DeptName, &r.BranchCode, &r.BranchName, &r.Repairer,
		&r.EquipmentCategoryID, &r.EquipmentCategoryName, &r.NeedDate, &r.Priority, &r.Status,
		&r.RequestedBy, &r.RequestedByName, &r.RequestedByUsername, &r.SubmittedAt, &r.ItemCount, &r.FirstMachine,
		&r.RequiresApproval, &r.ApproverID, &r.ApproverName, &r.ApproverUsername, &r.ApprovedAt, &r.RejectReason)
}

// List  GET /repair-requests?search=&status=&priority=&page=&limit=  (search: request no, project, machine name/code)
func (h *RepairRequestHandler) List(c *fiber.Ctx) error {
	claims := middleware.GetClaims(c)
	if claims == nil {
		return fiber.NewError(fiber.StatusUnauthorized, "unauthorized")
	}
	page := max(c.QueryInt("page", 1), 1)
	limit := min(max(c.QueryInt("limit", 20), 1), 200)
	args := []any{claims.UserID}
	where := []string{repairScopeSQL("$1::bigint")}
	add := func(cond string, v any) {
		args = append(args, v)
		where = append(where, strings.ReplaceAll(cond, "?", "$"+strconv.Itoa(len(args))))
	}
	if v := strings.TrimSpace(c.Query("status")); v != "" {
		add("r.status = ?", v)
	}
	if v := strings.TrimSpace(c.Query("priority")); v != "" {
		add("r.priority = ?", v)
	}
	if c.QueryBool("mine", false) {
		where = append(where, "r.requested_by = $1::bigint")
	}
	if c.QueryBool("my_approvals", false) { // requests assigned to me as approver
		where = append(where, "r.approver_id = $1::bigint AND r.requires_approval")
	}
	if v := strings.TrimSpace(c.Query("search")); v != "" {
		add(`(r.request_no ILIKE '%' || ? || '%' OR r.project_code ILIKE '%' || ? || '%'
		      OR EXISTS (SELECT 1 FROM repair_request_item i WHERE i.request_id = r.id
		                 AND (i.machine_name ILIKE '%' || ? || '%' OR i.machine_code ILIKE '%' || ? || '%')))`, v)
	}
	whereSQL := " WHERE " + strings.Join(where, " AND ")
	ctx := context.Background()
	var total int64
	if err := h.db.QueryRow(ctx, `SELECT COUNT(*) FROM repair_request r`+whereSQL, args...).Scan(&total); err != nil {
		return err
	}
	listArgs := append(append([]any{}, args...), limit, (page-1)*limit)
	rows, err := h.db.Query(ctx, repairSelectSQL+whereSQL+`
		ORDER BY r.created_at DESC, r.id DESC
		LIMIT $`+strconv.Itoa(len(args)+1)+` OFFSET $`+strconv.Itoa(len(args)+2), listArgs...)
	if err != nil {
		return err
	}
	defer rows.Close()
	out := []repairRequest{}
	for rows.Next() {
		var r repairRequest
		if err := scanRepair(rows, &r); err != nil {
			return err
		}
		r.flags(claims.UserID)
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	return c.JSON(fiber.Map{"success": true, "data": out, "total": total, "page": page, "limit": limit})
}

// load returns the request if the caller may see it (nil, nil when it doesn't exist or is out of scope).
func (h *RepairRequestHandler) load(ctx context.Context, id, userID int64) (*repairRequest, error) {
	var r repairRequest
	err := scanRepair(h.db.QueryRow(ctx, repairSelectSQL+`
		WHERE r.id = $1 AND `+repairScopeSQL("$2::bigint"), id, userID), &r)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	r.Items = []repairItem{}
	rows, err := h.db.Query(ctx, `
		SELECT id, line_no, machine_name, machine_code, qty::float8, unit, symptom
		FROM repair_request_item WHERE request_id = $1 ORDER BY line_no`, id)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var it repairItem
		if err := rows.Scan(&it.ID, &it.LineNo, &it.MachineName, &it.MachineCode, &it.Qty, &it.Unit, &it.Symptom); err != nil {
			rows.Close()
			return nil, err
		}
		r.Items = append(r.Items, it)
	}
	rows.Close()
	r.Attachments = []repairAttachment{}
	rows, err = h.db.Query(ctx, `
		SELECT id, file_name, file_path, file_size, file_type, uploaded_at
		FROM repair_request_attachment WHERE request_id = $1 ORDER BY id`, id)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var a repairAttachment
		if err := rows.Scan(&a.ID, &a.FileName, &a.FilePath, &a.FileSize, &a.FileType, &a.UploadedAt); err != nil {
			rows.Close()
			return nil, err
		}
		a.FilePath = toAbsoluteFileURL(a.FilePath)
		r.Attachments = append(r.Attachments, a)
	}
	rows.Close()
	r.flags(userID)
	return &r, nil
}

// Get  GET /repair-requests/:id
func (h *RepairRequestHandler) Get(c *fiber.Ctx) error {
	claims := middleware.GetClaims(c)
	if claims == nil {
		return fiber.NewError(fiber.StatusUnauthorized, "unauthorized")
	}
	id, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid id")
	}
	r, err := h.load(context.Background(), id, claims.UserID)
	if err != nil {
		return err
	}
	if r == nil {
		return fiber.NewError(fiber.StatusNotFound, "ไม่พบใบแจ้งซ่อม")
	}
	return c.JSON(fiber.Map{"success": true, "data": r})
}

// repairPayload is the "data" field (JSON) of the multipart create/update request; files come in "files".
type repairPayload struct {
	Action              string       `json:"action"` // draft | submit
	ProjectCode         string       `json:"project_code"`
	DeptCode            *string      `json:"dept_code"`
	BranchCode          *string      `json:"branch_code"`
	Repairer            string       `json:"repairer"`
	EquipmentCategoryID *int16       `json:"equipment_category_id"`
	NeedDate            *string      `json:"need_date"`
	Priority            string       `json:"priority"`
	Items               []repairItem `json:"items"`
	// RequiresApproval + ApproverID: this request needs approval (077); the approver comes from the REPAIR pool.
	RequiresApproval bool   `json:"requires_approval"`
	ApproverID       *int64 `json:"approver_id"`
	// RemoveAttachmentIDs (update only): attachments of this request to delete.
	RemoveAttachmentIDs []int64 `json:"remove_attachment_ids"`
}

func repairParse(c *fiber.Ctx) (*repairPayload, []erpIssueFile, error) {
	var p repairPayload
	raw := c.FormValue("data")
	if raw == "" {
		raw = string(c.Body())
	}
	if err := json.Unmarshal([]byte(raw), &p); err != nil {
		return nil, nil, fiber.NewError(fiber.StatusBadRequest, "invalid body")
	}
	files, err := erpIssueFormFiles(c)
	if err != nil {
		return nil, nil, err
	}
	for _, f := range files {
		if !repairFileTypes[f.ext] {
			return nil, nil, fiber.NewError(fiber.StatusBadRequest, "แนบได้เฉพาะไฟล์ JPG / PNG / PDF: "+f.name)
		}
	}
	return &p, files, nil
}

// validate normalises p and checks it; submit adds the "complete form" rules. Returns a Thai 400 on the first problem.
func (p *repairPayload) validate() error {
	if p.Action != "draft" && p.Action != "submit" {
		return fiber.NewError(fiber.StatusBadRequest, "action ต้องเป็น draft หรือ submit")
	}
	submit := p.Action == "submit"
	p.ProjectCode = strings.TrimSpace(p.ProjectCode)
	p.DeptCode, p.BranchCode, p.NeedDate = trimPtr(p.DeptCode), trimPtr(p.BranchCode), trimPtr(p.NeedDate)
	p.Repairer = strings.TrimSpace(p.Repairer)
	if p.Repairer == "" {
		p.Repairer = "GNE"
	}
	if p.Priority == "" {
		p.Priority = "NORMAL"
	}
	if p.EquipmentCategoryID != nil && *p.EquipmentCategoryID <= 0 {
		p.EquipmentCategoryID = nil
	}
	switch {
	case p.ProjectCode == "":
		return fiber.NewError(fiber.StatusBadRequest, "กรุณาเลือกโครงการ")
	case !strings.Contains("|"+repairPriorities+"|", "|"+p.Priority+"|"):
		return fiber.NewError(fiber.StatusBadRequest, "ระดับความสำคัญไม่ถูกต้อง")
	case utf8.RuneCountInString(p.Repairer) > 100:
		return fiber.NewError(fiber.StatusBadRequest, "ผู้รับซ่อมยาวเกิน 100 ตัวอักษร")
	case len(p.Items) > repairMaxItems:
		return fiber.NewError(fiber.StatusBadRequest, fmt.Sprintf("รายการได้ไม่เกิน %d รายการ", repairMaxItems))
	}
	if p.NeedDate != nil {
		if _, err := time.Parse("2006-01-02", *p.NeedDate); err != nil {
			return fiber.NewError(fiber.StatusBadRequest, "วันที่ต้องใช้งานไม่ถูกต้อง")
		}
		// request_date is today (Bangkok), so "not before the request date" = not before today
		if submit && *p.NeedDate < bangkokNow().Format("2006-01-02") {
			return fiber.NewError(fiber.StatusBadRequest, "วันที่ต้องใช้งานต้องไม่ก่อนวันที่แจ้งซ่อม")
		}
	}
	if p.ApproverID != nil && *p.ApproverID <= 0 {
		p.ApproverID = nil
	}
	// Owner's rule (2026-11-27): no "needs approval" tick — an approver picked = the request goes for approval
	// (PENDING_APPROVAL); approver left empty = no approval (SUBMITTED). requires_approval just records which.
	p.RequiresApproval = p.ApproverID != nil
	if submit {
		switch {
		case p.DeptCode == nil:
			return fiber.NewError(fiber.StatusBadRequest, "กรุณาเลือกแผนก")
		case p.BranchCode == nil:
			return fiber.NewError(fiber.StatusBadRequest, "กรุณาเลือกสาขา")
		case p.NeedDate == nil:
			return fiber.NewError(fiber.StatusBadRequest, "กรุณาระบุวันที่ต้องใช้งาน")
		case len(p.Items) == 0:
			return fiber.NewError(fiber.StatusBadRequest, "กรุณาเพิ่มรายการอย่างน้อย 1 รายการ")
		}
	}
	for i := range p.Items {
		it := &p.Items[i]
		it.LineNo = i + 1
		it.MachineName = strings.TrimSpace(it.MachineName)
		it.Symptom = strings.TrimSpace(it.Symptom)
		it.MachineCode, it.Unit = trimPtr(it.MachineCode), trimPtr(it.Unit)
		if it.Qty == 0 {
			it.Qty = 1
		}
		switch {
		case it.Qty < 0 || math.IsNaN(it.Qty) || math.IsInf(it.Qty, 0):
			return fiber.NewError(fiber.StatusBadRequest, fmt.Sprintf("รายการที่ %d: จำนวนต้องมากกว่า 0", it.LineNo))
		case utf8.RuneCountInString(it.MachineName) > 100:
			return fiber.NewError(fiber.StatusBadRequest, fmt.Sprintf("รายการที่ %d: ชื่อเครื่องจักรยาวเกิน 100 ตัวอักษร", it.LineNo))
		case it.MachineCode != nil && utf8.RuneCountInString(*it.MachineCode) > 50:
			return fiber.NewError(fiber.StatusBadRequest, fmt.Sprintf("รายการที่ %d: รหัสเครื่องยาวเกิน 50 ตัวอักษร", it.LineNo))
		case it.Unit != nil && utf8.RuneCountInString(*it.Unit) > 50:
			return fiber.NewError(fiber.StatusBadRequest, fmt.Sprintf("รายการที่ %d: หน่วยยาวเกิน 50 ตัวอักษร", it.LineNo))
		case utf8.RuneCountInString(it.Symptom) > 1000:
			return fiber.NewError(fiber.StatusBadRequest, fmt.Sprintf("รายการที่ %d: อาการเสียยาวเกิน 1000 ตัวอักษร", it.LineNo))
		case submit && it.MachineName == "":
			return fiber.NewError(fiber.StatusBadRequest, fmt.Sprintf("รายการที่ %d: กรุณาระบุชื่อเครื่องจักร", it.LineNo))
		case submit && it.Symptom == "":
			return fiber.NewError(fiber.StatusBadRequest, fmt.Sprintf("รายการที่ %d: กรุณาระบุอาการเสีย / ปัญหาที่พบ", it.LineNo))
		}
	}
	return nil
}

// repairSaveFiles writes files under uploads/repair-request/{id}/ and inserts their rows on tx.
func repairSaveFiles(ctx context.Context, c *fiber.Ctx, tx pgx.Tx, id, userID int64, files []erpIssueFile) ([]string, error) {
	if len(files) == 0 {
		return nil, nil
	}
	dir := uploadDiskDir("repair-request", strconv.FormatInt(id, 10))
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
		path := filepath.Join(dir, fmt.Sprintf("%d_%s%s", time.Now().UnixMilli(), hex.EncodeToString(rnd), f.ext))
		if err := c.SaveFile(f.header, path); err != nil {
			erpIssueRemoveFiles(saved)
			return nil, fiber.NewError(fiber.StatusInternalServerError, "ไม่สามารถบันทึกไฟล์ได้")
		}
		saved = append(saved, path)
		if _, err := tx.Exec(ctx, `
			INSERT INTO repair_request_attachment (request_id, file_name, file_path, file_size, file_type, uploaded_by)
			VALUES ($1,$2,$3,$4,$5,$6)`, id, f.name, uploadURLPath(path), f.header.Size, f.mimeType, userID); err != nil {
			erpIssueRemoveFiles(saved)
			return nil, fiber.NewError(fiber.StatusInternalServerError, "ไม่สามารถบันทึกไฟล์แนบได้")
		}
	}
	return saved, nil
}

// checkRefs: the project must be one the user may use (project rule), and dept / branch / category must exist.
func (h *RepairRequestHandler) checkRefs(ctx context.Context, tx pgx.Tx, userID int64, p *repairPayload) error {
	var projectOK, deptOK, branchOK, catOK bool
	if err := tx.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM project WHERE project_code = $2::varchar)
		       AND COALESCE(`+projectRelatedScopeSQL("$1::bigint", "$2::varchar")+`, false),
		       $3::varchar IS NULL OR EXISTS (SELECT 1 FROM departments WHERE dept_code = $3::varchar),
		       $4::varchar IS NULL OR EXISTS (SELECT 1 FROM warehouse WHERE warehouse_code = $4::varchar),
		       $5::smallint IS NULL OR EXISTS (SELECT 1 FROM asset_category WHERE id = $5::smallint)`,
		userID, p.ProjectCode, p.DeptCode, p.BranchCode, p.EquipmentCategoryID).Scan(&projectOK, &deptOK, &branchOK, &catOK); err != nil {
		return err
	}
	switch {
	case !projectOK:
		return fiber.NewError(fiber.StatusBadRequest, "ไม่พบโครงการ หรือไม่มีสิทธิ์ในโครงการนี้")
	case !deptOK:
		return fiber.NewError(fiber.StatusBadRequest, "ไม่พบแผนกที่เลือก")
	case !branchOK:
		return fiber.NewError(fiber.StatusBadRequest, "ไม่พบสาขาที่เลือก")
	case !catOK:
		return fiber.NewError(fiber.StatusBadRequest, "ไม่พบประเภทอุปกรณ์ที่เลือก")
	}
	return nil
}

// targetStatus: what SAVE / Draft leads to.
func (p *repairPayload) targetStatus() string {
	switch {
	case p.Action != "submit":
		return "DRAFT"
	case p.RequiresApproval:
		return "PENDING_APPROVAL"
	default:
		return "SUBMITTED"
	}
}

// checkApprover: a picked approver must be in the REPAIR eligible pool (roles from the Approval Matrix).
func checkRepairApprover(ctx context.Context, tx pgx.Tx, p *repairPayload) error {
	if p.ApproverID == nil {
		return nil
	}
	ok, err := isEligibleApproverPick(ctx, tx, "REPAIR", *p.ApproverID)
	if err != nil {
		return err
	}
	if !ok {
		return fiber.NewError(fiber.StatusBadRequest, "ผู้อนุมัติที่เลือกไม่มีสิทธิ์อนุมัติใบแจ้งซ่อม")
	}
	return nil
}

// repairStatusChanged writes the status log row and, when the request now waits for approval, the PENDING
// approval_request the generic approval engine needs.
func repairStatusChanged(ctx context.Context, tx pgx.Tx, id int64, requestNo string, from *string, to string, userID int64, approverID *int64) error {
	if from != nil && *from == to {
		return nil
	}
	if _, err := tx.Exec(ctx, `INSERT INTO repair_request_status_log (request_id, from_status, to_status, changed_by) VALUES ($1,$2,$3,$4)`,
		id, from, to, userID); err != nil {
		return err
	}
	if to == "PENDING_APPROVAL" {
		if _, err := tx.Exec(ctx, `
			INSERT INTO approval_request (doc_type, doc_id, doc_no, step_no, requested_by, assigned_to, status)
			VALUES ('REPAIR',$1,$2,1,$3,$4,'PENDING')`, id, requestNo, userID, approverID); err != nil {
			return fiber.NewError(fiber.StatusInternalServerError, "ไม่สามารถสร้างคำขออนุมัติได้")
		}
	}
	return nil
}

func (h *RepairRequestHandler) writeItems(ctx context.Context, tx pgx.Tx, id int64, items []repairItem) error {
	if _, err := tx.Exec(ctx, `DELETE FROM repair_request_item WHERE request_id = $1`, id); err != nil {
		return err
	}
	for _, it := range items {
		if _, err := tx.Exec(ctx, `
			INSERT INTO repair_request_item (request_id, line_no, machine_name, machine_code, qty, unit, symptom)
			VALUES ($1,$2,$3,$4,$5,$6,$7)`, id, it.LineNo, it.MachineName, it.MachineCode, it.Qty, it.Unit, it.Symptom); err != nil {
			return err
		}
	}
	return nil
}

// Create  POST /repair-requests  (multipart: data = JSON repairPayload, files = JPG/PNG/PDF, or plain JSON)
func (h *RepairRequestHandler) Create(c *fiber.Ctx) error {
	claims := middleware.GetClaims(c)
	if claims == nil {
		return fiber.NewError(fiber.StatusUnauthorized, "unauthorized")
	}
	p, files, err := repairParse(c)
	if err != nil {
		return err
	}
	if err := p.validate(); err != nil {
		return err
	}
	if len(files) > repairMaxFiles {
		return fiber.NewError(fiber.StatusBadRequest, fmt.Sprintf("แนบไฟล์ได้ไม่เกิน %d ไฟล์", repairMaxFiles))
	}
	ctx := context.Background()
	tx, err := h.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err := h.checkRefs(ctx, tx, claims.UserID, p); err != nil {
		return err
	}
	if err := checkRepairApprover(ctx, tx, p); err != nil {
		return err
	}
	now := bangkokNow()
	seq, err := nextMonthlyNumber(ctx, tx, "repair_request_number_counter", now)
	if err != nil {
		return err
	}
	status := p.targetStatus()
	requestNo := formatRepairNo(now, seq)
	var id int64
	if err := tx.QueryRow(ctx, `
		INSERT INTO repair_request (request_no, request_date, project_code, dept_code, branch_code, repairer,
		                            equipment_category_id, need_date, priority, status, requested_by, updated_by, submitted_at,
		                            requires_approval, approver_id)
		VALUES ($1, $2::date, $3, $4, $5, $6, $7, $8::date, $9, $10::varchar, $11, $11,
		        CASE WHEN $10::varchar <> 'DRAFT' THEN now() END, $12, $13)
		RETURNING id`,
		requestNo, now.Format("2006-01-02"), p.ProjectCode, p.DeptCode, p.BranchCode, p.Repairer,
		p.EquipmentCategoryID, p.NeedDate, p.Priority, status, claims.UserID, p.RequiresApproval, p.ApproverID).Scan(&id); err != nil {
		return err
	}
	if err := repairStatusChanged(ctx, tx, id, requestNo, nil, status, claims.UserID, p.ApproverID); err != nil {
		return err
	}
	if err := h.writeItems(ctx, tx, id, p.Items); err != nil {
		return err
	}
	saved, err := repairSaveFiles(ctx, c, tx, id, claims.UserID, files)
	if err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		erpIssueRemoveFiles(saved)
		return err
	}
	r, err := h.load(ctx, id, claims.UserID)
	if err != nil {
		return err
	}
	return c.Status(fiber.StatusCreated).JSON(fiber.Map{"success": true, "message": repairSavedMsg(status), "data": r})
}

func repairSavedMsg(status string) string {
	switch status {
	case "PENDING_APPROVAL":
		return "ส่งใบแจ้งซ่อมเรียบร้อย รอผู้อนุมัติพิจารณา"
	case "SUBMITTED":
		return "ส่งใบแจ้งซ่อมเรียบร้อย"
	}
	return "บันทึกร่างเรียบร้อย"
}

// Update  PUT /repair-requests/:id — requester only, DRAFT or REJECTED only. Same body as Create (+ remove_attachment_ids).
// Submitting re-stamps request_date to today, so a draft started earlier is never back-dated.
func (h *RepairRequestHandler) Update(c *fiber.Ctx) error {
	claims := middleware.GetClaims(c)
	if claims == nil {
		return fiber.NewError(fiber.StatusUnauthorized, "unauthorized")
	}
	id, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid id")
	}
	p, files, err := repairParse(c)
	if err != nil {
		return err
	}
	if err := p.validate(); err != nil {
		return err
	}
	ctx := context.Background()
	tx, err := h.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var status, requestNo string
	var owner int64
	if err := tx.QueryRow(ctx, `SELECT status, requested_by, request_no FROM repair_request WHERE id = $1 FOR UPDATE`, id).Scan(&status, &owner, &requestNo); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return fiber.NewError(fiber.StatusNotFound, "ไม่พบใบแจ้งซ่อม")
		}
		return err
	}
	if owner != claims.UserID {
		return fiber.NewError(fiber.StatusForbidden, "แก้ไขได้เฉพาะผู้แจ้งซ่อม")
	}
	if status != "DRAFT" && status != "REJECTED" {
		return fiber.NewError(fiber.StatusConflict, "ใบแจ้งซ่อมนี้ส่งแล้ว แก้ไขไม่ได้")
	}
	if err := h.checkRefs(ctx, tx, claims.UserID, p); err != nil {
		return err
	}
	if err := checkRepairApprover(ctx, tx, p); err != nil {
		return err
	}

	// attachments: remove the requested ones (rows only belong to this request), then check the total
	var removedPaths []string
	if len(p.RemoveAttachmentIDs) > 0 {
		rows, err := tx.Query(ctx, `DELETE FROM repair_request_attachment WHERE request_id = $1 AND id = ANY($2) RETURNING file_path`, id, p.RemoveAttachmentIDs)
		if err != nil {
			return err
		}
		for rows.Next() {
			var fp string
			if err := rows.Scan(&fp); err != nil {
				rows.Close()
				return err
			}
			removedPaths = append(removedPaths, fp)
		}
		rows.Close()
	}
	var have int
	if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM repair_request_attachment WHERE request_id = $1`, id).Scan(&have); err != nil {
		return err
	}
	if have+len(files) > repairMaxFiles {
		return fiber.NewError(fiber.StatusBadRequest, fmt.Sprintf("แนบไฟล์ได้ไม่เกิน %d ไฟล์", repairMaxFiles))
	}

	newStatus := p.targetStatus()
	if newStatus == "DRAFT" && status == "REJECTED" {
		newStatus = "REJECTED" // saving a rejected request without sending it keeps it rejected (and editable)
	}
	if _, err := tx.Exec(ctx, `
		UPDATE repair_request SET project_code=$1, dept_code=$2, branch_code=$3, repairer=$4, equipment_category_id=$5,
		       need_date=$6::date, priority=$7, status=$8::varchar, updated_at=now(), updated_by=$9,
		       request_date = CASE WHEN $8::varchar IN ('SUBMITTED','PENDING_APPROVAL') THEN $10::date ELSE request_date END,
		       submitted_at = CASE WHEN $8::varchar IN ('SUBMITTED','PENDING_APPROVAL') THEN now() ELSE submitted_at END,
		       requires_approval=$12, approver_id=$13
		WHERE id=$11`,
		p.ProjectCode, p.DeptCode, p.BranchCode, p.Repairer, p.EquipmentCategoryID,
		p.NeedDate, p.Priority, newStatus, claims.UserID, bangkokNow().Format("2006-01-02"), id,
		p.RequiresApproval, p.ApproverID); err != nil {
		return err
	}
	if err := repairStatusChanged(ctx, tx, id, requestNo, &status, newStatus, claims.UserID, p.ApproverID); err != nil {
		return err
	}
	if err := h.writeItems(ctx, tx, id, p.Items); err != nil {
		return err
	}
	saved, err := repairSaveFiles(ctx, c, tx, id, claims.UserID, files)
	if err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		erpIssueRemoveFiles(saved)
		return err
	}
	for _, fp := range removedPaths { // files of removed attachments: delete from disk after commit
		if rel, err := uploadRelFromValue(fp); err == nil {
			os.Remove(filepath.Join(uploadRoot(), filepath.FromSlash(rel)))
		}
	}
	r, err := h.load(ctx, id, claims.UserID)
	if err != nil {
		return err
	}
	return c.JSON(fiber.Map{"success": true, "message": repairSavedMsg(newStatus), "data": r})
}
