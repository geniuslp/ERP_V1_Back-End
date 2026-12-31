package handlers

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"erp-api/internal/middleware"

	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// MemoPDHandler serves Memo > 1. สร้างใบบันทึก > 1.2 (Production) (migration 086).
// Status: DRAFT -> PENDING_DETAIL (รอกรอกรายละเอียด) -> PENDING_APPROVAL (รออนุมัติ) -> APPROVED | REJECTED (migration 122).
// The production manager creates it (ข้อมูลทั่วไป) and is its approver; any production Section Head fills รายละเอียดสินค้า and
// submits it back. Once the Step 4 sheet is printed (check_printed_at) nothing can be changed any more.
// Items: METAL needs the Net Bom / Scrap block (2) when submitted; the IC block (3: A, B, scrap note) is recorded only after
// the goods are received; SUPPORT_FITTING carries neither.
// scrap_pct (% เผื่อ) is typed by the user; scrap_qty_plan = net_bom * scrap_pct / 100, in the Net Bom unit, is always
// computed here. full_weight (migrations 097, 098) is no longer entered or used; the columns keep old values.
// Edit rules: see flags. Visibility = the usual project rule plus requester / approver / production Section Head (not drafts).
type MemoPDHandler struct{ db *pgxpool.Pool }

func NewMemoPDHandler(db *pgxpool.Pool) *MemoPDHandler { return &MemoPDHandler{db: db} }

const (
	memoPDMaxItems = 200
	memoPDMaxFiles = 10

	memoPDManagerRole     = "ROLE_M_PRODUCT"  // creates the document (and approves it)
	memoPDSectionHeadRole = "ROLE_H1_PRODUCT" // fills รายละเอียดสินค้า
)

// hasRole reads the roles from the database, not the token: a role granted after login counts at once.
func (h *MemoPDHandler) hasRole(ctx context.Context, userID int64, role string) (bool, error) {
	var ok bool
	err := h.db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM user_roles ur JOIN roles r ON r.id = ur.role_id
		WHERE ur.user_id = $1 AND r.role_code = $2)`, userID, role).Scan(&ok)
	return ok, err
}

// memoPDWorkGroups: the fixed "แผนกที่รับผิดชอบ" list of a Memo PD item (stored in memo_pd_item.dept_code, migration 087).
var memoPDWorkGroups = map[string]bool{
	"CUT_BEND_PUNCH": true, "TURN_SAW_DRILL": true, "ASSEMBLE_WELD_GRIND": true, "PAINT": true, "ASSEMBLE_TEST": true,
}

func formatMemoPDNo(now time.Time, seq int64) string {
	return fmt.Sprintf("MPD%s-%04d", now.Format("200601"), seq) // MPD + YYYYMM - NNNN (e.g. MPD202612-0001)
}

type memoPDItem struct {
	ID           int64    `json:"id,omitempty"`
	LineNo       int      `json:"line_no"`
	ItemType     string   `json:"item_type"` // METAL | SUPPORT_FITTING
	MatCode      string   `json:"mat_code"`
	MatName      string   `json:"mat_name"`
	Qty          float64  `json:"qty"`
	Unit         string   `json:"unit"`
	NetBom       *float64 `json:"net_bom"`
	NetBomUnit   *string  `json:"net_bom_unit"`
	ScrapQtyPlan *float64 `json:"scrap_qty_plan"`
	ScrapQtyPlanUnit *string `json:"scrap_qty_plan_unit"`
	FullWeight   *float64 `json:"full_weight"`
	FullWeightUnit *string `json:"full_weight_unit"`
	ScrapPct     *float64 `json:"scrap_pct"`
	DeptCode     *string  `json:"dept_code"`
	UsedQty      *float64 `json:"used_qty"`
	ScrapQty     *float64 `json:"scrap_qty"`
	ScrapNote    *string  `json:"scrap_note"`
	UsedQtyUnit  *string  `json:"used_qty_unit"`  // kg | m, written by IcRecord only (migration 101)
	ScrapQtyUnit *string  `json:"scrap_qty_unit"` // kg | m, written by IcRecord only (migration 101)
	ScrapActualUnit *string `json:"scrap_actual_unit"` // unit picked next to % Scrap จริง (migration 101)
	ScrapSheetPrintedAt *time.Time `json:"scrap_sheet_printed_at"` // when the item went onto a ใบตรวจ Scrap (migration 112); read only
	Received     bool     `json:"received"` // this item's goods are in: block 3 of this row may be recorded (read only, see memoPDItemReceivedSQL)
	RejectedAt   *time.Time `json:"rejected_at"`   // rejected back by whoever opens the PR (read only)
	RejectReason *string    `json:"reject_reason"`
}

type memoPDAttachment struct {
	ID         int64     `json:"id"`
	FileName   string    `json:"file_name"`
	FilePath   string    `json:"file_path"`
	FileSize   *int64    `json:"file_size"`
	FileType   *string   `json:"file_type"`
	UploadedAt time.Time `json:"uploaded_at"`
	Section    string    `json:"section"` // GENERAL = manager (tab 1), ITEMS = Section Head (tab 2)
}

type memoPD struct {
	ID                  int64              `json:"id"`
	MemoPDNo            string             `json:"memo_pd_no"`
	ProjectCode         string             `json:"project_code"`
	ProjectName         *string            `json:"project_name"`
	JobCode             *string            `json:"job_code"`
	DeliveryPlace       *string            `json:"delivery_place"`
	JobRef              *string            `json:"job_ref"` // "Job" typed by the user (migration 111)
	ReceivedDrawingDate *string            `json:"received_drawing_date"`
	NeedDate            *string            `json:"need_date"`
	SiteDeliveryDate    *string            `json:"site_delivery_date"`
	RequestedBy         int64              `json:"requested_by"`
	RequestedByName     *string            `json:"requested_by_name"`
	ApproverID          *int64             `json:"approver_id"`
	ApproverName        *string            `json:"approver_name"`
	Remark              *string            `json:"remark"`
	Status              string             `json:"status"`
	SubmittedAt         *time.Time         `json:"submitted_at"`
	CreatedAt           time.Time          `json:"created_at"`
	ApprovedAt          *time.Time         `json:"approved_at"`
	RejectReason        *string            `json:"reject_reason"`
	CanApprove          bool               `json:"can_approve"`
	CanFillIC           bool               `json:"can_fill_ic"` // approver, APPROVED, goods received: may record block 3
	ICNotified          bool               `json:"ic_notified"`  // every PO of this Memo PD was received and the approver was told
	CanEdit             bool               `json:"can_edit"`       // both tabs
	CanEditItems        bool               `json:"can_edit_items"` // Section Head before approval: tab รายละเอียดสินค้า only
	CanEditBom          bool               `json:"can_edit_bom"`   // approved, Step 4 not printed: Net Bom / Scrap only
	CheckPrintedAt      *time.Time         `json:"check_printed_at"`
	RejectedItems       int                `json:"rejected_items"`      // items rejected from PR, waiting for the manager
	CanRemoveRejected   bool               `json:"can_remove_rejected"` // creator: may remove those items
	CanDelete           bool               `json:"can_delete"` // creator only
	RequestedByUsername *string            `json:"requested_by_username"` // login ID: the signature on the prints
	ApproverUsername    *string            `json:"approver_username"`
	Progress            string             `json:"progress,omitempty"` // list only, APPROVED documents: see setProgress
	Items               []memoPDItem       `json:"items,omitempty"`
	Attachments         []memoPDAttachment `json:"attachments,omitempty"`
}

const memoPDSelectSQL = `
	SELECT m.id, m.memo_pd_no, m.project_code, p.project_name, m.job_code, m.delivery_place, m.job_ref,
	       m.received_drawing_date::text, m.need_date::text, m.site_delivery_date::text,
	       m.requested_by, COALESCE(NULLIF(u.full_name, ''), u.username), m.approver_id,
	       COALESCE(NULLIF(au.full_name, ''), au.username), m.remark, m.status, m.submitted_at, m.created_at, m.approved_at, m.reject_reason,
	       u.username, au.username, m.check_printed_at,
	       (SELECT COUNT(*) FROM memo_pd_item ri WHERE ri.memo_pd_id = m.id AND ri.rejected_at IS NOT NULL)
	FROM memo_pd m
	LEFT JOIN project p ON p.project_code = m.project_code
	LEFT JOIN users u ON u.id = m.requested_by
	LEFT JOIN users au ON au.id = m.approver_id`

func memoPDScopeSQL(userParam string) string {
	return projectScopeSQL(userParam, "m.project_code", "m.requested_by = "+userParam+" OR m.approver_id = "+userParam+
		" OR (m.status <> 'DRAFT' AND EXISTS (SELECT 1 FROM user_roles shu JOIN roles shr ON shr.id = shu.role_id"+
		" WHERE shu.user_id = "+userParam+" AND shr.role_code = '"+memoPDSectionHeadRole+"'))")
}

// Before approval: the creator edits everything while DRAFT / PENDING_DETAIL / PENDING_APPROVAL / REJECTED (and may delete),
// so may the approver while pending and ADMIN_CENTER; a production Section Head edits the items only, from PENDING_DETAIL on.
// Once APPROVED only Net Bom / Scrap (creator, approver, Section Head) and block 3 (approver) change, until Step 4 is printed.
func memoPDEditable(status string) bool {
	return status == "DRAFT" || memoPDItemsOpen(status)
}

// memoPDItemsOpen: the statuses in which a Section Head edits the items.
func memoPDItemsOpen(status string) bool {
	return status == "PENDING_DETAIL" || status == "PENDING_APPROVAL" || status == "REJECTED"
}

func (m *memoPD) flags(userID int64, sectionHead bool) {
	approver := m.ApproverID != nil && *m.ApproverID == userID
	open := m.Status == "APPROVED" && m.CheckPrintedAt == nil
	m.CanApprove = m.Status == "PENDING_APPROVAL" && approver
	m.CanDelete = m.RequestedBy == userID && memoPDEditable(m.Status)
	m.CanEdit = m.CanDelete || m.CanApprove
	m.CanEditItems = !m.CanEdit && sectionHead && memoPDItemsOpen(m.Status)
	m.CanEditBom = open && (approver || sectionHead || m.RequestedBy == userID)
	m.CanFillIC = open && approver
	m.CanRemoveRejected = m.RejectedItems > 0 && m.RequestedBy == userID
}

// memoPDGoodsReceivedSQL ($1 = memo_pd.id): the goods of a Memo PD are in, so block 3 may be recorded. It has at least one
// PR, every such PR is approved with nothing left to order (covered by stock and/or PO), and every PO of those PRs is RECEIVED.
const memoPDGoodsReceivedSQL = `
	SELECT EXISTS (SELECT 1 FROM purchase_request pr
	                WHERE pr.memo_pd_id = $1 AND pr.deleted_at IS NULL AND pr.status NOT IN ('CANCELLED','REJECTED'))
	   AND NOT EXISTS (SELECT 1 FROM purchase_request pr
	                    WHERE pr.memo_pd_id = $1 AND pr.deleted_at IS NULL AND pr.status NOT IN ('CANCELLED','REJECTED')
	                      AND (pr.status IN ('DRAFT','PENDING_APPROVAL') OR ` + sqlPRHasOrderableLine + `))
	   AND NOT EXISTS (SELECT 1 FROM fn_memo_pd_po_ids($1) x JOIN purchase_order po ON po.id = x.po_id
	                    WHERE po.status_receive IS DISTINCT FROM 'RECEIVED')`

// memoPDItemReceivedSQL: boolean expression over a memo_pd_item aliased `i` — the goods of THIS item are in, so its block 3 may be
// recorded without waiting for the other items. An item is matched to the PR lines of the Memo PD by material code (there is no
// line-level link): at least one such PR line, every one of them approved with nothing left to order, and every PO line behind
// them RECEIVED (a line covered by stock only counts as in). A code that appears on several items counts for all of them.
const memoPDItemReceivedSQL = `(
	NULLIF(i.mat_code, '') IS NOT NULL
	AND EXISTS (SELECT 1 FROM purchase_request_line l JOIN purchase_request pr ON pr.id = l.pr_id
	             WHERE pr.memo_pd_id = i.memo_pd_id AND pr.deleted_at IS NULL AND pr.status NOT IN ('CANCELLED','REJECTED')
	               AND l.mat_code = i.mat_code)
	AND NOT EXISTS (
	    SELECT 1 FROM purchase_request_line l JOIN purchase_request pr ON pr.id = l.pr_id
	     WHERE pr.memo_pd_id = i.memo_pd_id AND pr.deleted_at IS NULL AND pr.status NOT IN ('CANCELLED','REJECTED')
	       AND l.mat_code = i.mat_code
	       AND (pr.status IN ('DRAFT','PENDING_APPROVAL')
	            OR l.qty_requested - COALESCE(l.qty_reserved,0) - COALESCE(l.qty_ordered,0) > 0
	            OR EXISTS (SELECT 1 FROM purchase_order_line pol JOIN purchase_order po ON po.id = pol.po_id
	                        WHERE pol.pr_line_id = l.id AND pol.status NOT IN ('CANCELLED','RECEIVED')
	                          AND po.deleted_at IS NULL AND po.status NOT IN ('CANCELLED','REJECTED'))
	            OR (COALESCE(l.qty_reserved,0) = 0 AND NOT EXISTS (
	                   SELECT 1 FROM purchase_order_line pol JOIN purchase_order po ON po.id = pol.po_id
	                    WHERE pol.pr_line_id = l.id AND pol.status = 'RECEIVED'
	                      AND po.deleted_at IS NULL AND po.status NOT IN ('CANCELLED','REJECTED')))))
)`

// memoPDAnyItemReceivedSQL ($1 = memo_pd.id): at least one METAL item has its goods in (block 3 can be started).
const memoPDAnyItemReceivedSQL = `
	SELECT EXISTS (SELECT 1 FROM memo_pd_item i WHERE i.memo_pd_id = $1 AND i.item_type = 'METAL' AND ` + memoPDItemReceivedSQL + `)`

// memoPDIcCompleteSQL ($1 = memo_pd.id): block 3 is saved for every METAL row (Qty ที่เบิกใช้ + Scrap Qty; the note is
// optional). From then on it is final and cannot be edited again.
const memoPDIcCompleteSQL = `
	SELECT NOT EXISTS (SELECT 1 FROM memo_pd_item
	                    WHERE memo_pd_id = $1 AND item_type = 'METAL' AND (used_qty IS NULL OR scrap_qty IS NULL))`

// setProgress fills Progress of the APPROVED rows: APPROVED (goods not all in yet), RECEIVED (every PO received,
// block 3 still to be recorded) or DONE (received and block 3 recorded; a document without METAL rows is DONE once received).
func (h *MemoPDHandler) setProgress(ctx context.Context, list []memoPD) error {
	byID := map[int64]*memoPD{}
	ids := []int64{}
	for i := range list {
		if list[i].Status == "APPROVED" {
			byID[list[i].ID] = &list[i]
			ids = append(ids, list[i].ID)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	perRow := func(sql string) string { return "(" + strings.ReplaceAll(sql, "$1", "mp.id") + ")" }
	rows, err := h.db.Query(ctx, `SELECT mp.id, `+perRow(memoPDGoodsReceivedSQL)+`, `+perRow(memoPDIcCompleteSQL)+`
		FROM unnest($1::bigint[]) AS mp(id)`, ids)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var received, recorded bool
		if err := rows.Scan(&id, &received, &recorded); err != nil {
			return err
		}
		switch {
		case received && recorded:
			byID[id].Progress = "DONE"
		case received:
			byID[id].Progress = "RECEIVED"
		default:
			byID[id].Progress = "APPROVED"
		}
	}
	return rows.Err()
}

func (h *MemoPDHandler) load(ctx context.Context, id, userID int64) (*memoPD, error) {
	var m memoPD
	err := h.db.QueryRow(ctx, memoPDSelectSQL+` WHERE m.id = $1 AND `+memoPDScopeSQL("$2::bigint"), id, userID).Scan(
		&m.ID, &m.MemoPDNo, &m.ProjectCode, &m.ProjectName, &m.JobCode, &m.DeliveryPlace, &m.JobRef,
		&m.ReceivedDrawingDate, &m.NeedDate, &m.SiteDeliveryDate,
		&m.RequestedBy, &m.RequestedByName, &m.ApproverID, &m.ApproverName, &m.Remark, &m.Status, &m.SubmittedAt, &m.CreatedAt, &m.ApprovedAt, &m.RejectReason, &m.RequestedByUsername, &m.ApproverUsername, &m.CheckPrintedAt, &m.RejectedItems)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	m.Items = []memoPDItem{}
	rows, err := h.db.Query(ctx, `
		SELECT id, line_no, item_type, mat_code, mat_name, qty::float8, unit, net_bom::float8, net_bom_unit,
		       scrap_qty_plan::float8, scrap_pct::float8, dept_code, used_qty::float8, scrap_qty::float8, scrap_note, full_weight::float8, full_weight_unit, scrap_qty_plan_unit, used_qty_unit, scrap_qty_unit, scrap_actual_unit, scrap_sheet_printed_at,
		       ` + memoPDItemReceivedSQL + ` AS received, rejected_at, reject_reason
		FROM memo_pd_item i WHERE memo_pd_id = $1 ORDER BY line_no`, id)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var it memoPDItem
		if err := rows.Scan(&it.ID, &it.LineNo, &it.ItemType, &it.MatCode, &it.MatName, &it.Qty, &it.Unit, &it.NetBom, &it.NetBomUnit,
			&it.ScrapQtyPlan, &it.ScrapPct, &it.DeptCode, &it.UsedQty, &it.ScrapQty, &it.ScrapNote, &it.FullWeight, &it.FullWeightUnit, &it.ScrapQtyPlanUnit, &it.UsedQtyUnit, &it.ScrapQtyUnit, &it.ScrapActualUnit, &it.ScrapSheetPrintedAt, &it.Received, &it.RejectedAt, &it.RejectReason); err != nil {
			rows.Close()
			return nil, err
		}
		m.Items = append(m.Items, it)
	}
	rows.Close()
	m.Attachments = []memoPDAttachment{}
	rows, err = h.db.Query(ctx, `
		SELECT id, file_name, file_path, file_size, file_type, uploaded_at, section
		FROM memo_pd_attachment WHERE memo_pd_id = $1 ORDER BY id`, id)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var a memoPDAttachment
		if err := rows.Scan(&a.ID, &a.FileName, &a.FilePath, &a.FileSize, &a.FileType, &a.UploadedAt, &a.Section); err != nil {
			rows.Close()
			return nil, err
		}
		a.FilePath = toAbsoluteFileURL(a.FilePath)
		m.Attachments = append(m.Attachments, a)
	}
	rows.Close()
	_ = h.db.QueryRow(ctx, `SELECT ic_notified_at IS NOT NULL FROM memo_pd WHERE id = $1`, id).Scan(&m.ICNotified)
	sectionHead, err := h.hasRole(ctx, userID, memoPDSectionHeadRole)
	if err != nil {
		return nil, err
	}
	m.flags(userID, sectionHead)
	if m.CanFillIC {
		if err := h.db.QueryRow(ctx, memoPDAnyItemReceivedSQL, id).Scan(&m.CanFillIC); err != nil {
			return nil, err
		}
	}
	return &m, nil
}

// Get  GET /memo-pd/:id
func (h *MemoPDHandler) Get(c *fiber.Ctx) error {
	claims := middleware.GetClaims(c)
	if claims == nil {
		return fiber.NewError(fiber.StatusUnauthorized, "unauthorized")
	}
	id, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid id")
	}
	// opened from 1.2 (edit), 2.2 (view) or 3.2 (approve): any of the three read rights is enough
	okMenu := false
	for _, mc := range []string{"MENU_MEMO_PD_CREATE", "MENU_MEMO_PD_LIST", "MENU_MEMO_PD_APPROVAL"} {
		if middleware.UserCanMenu(c.Context(), h.db, claims.UserID, mc, "read") {
			okMenu = true
			break
		}
	}
	if !okMenu {
		return fiber.NewError(fiber.StatusForbidden, "ไม่มีสิทธิ์เข้าถึง")
	}
	m, err := h.load(context.Background(), id, claims.UserID)
	if err != nil {
		return err
	}
	if m == nil {
		return fiber.NewError(fiber.StatusNotFound, "ไม่พบใบบันทึก Memo PD")
	}
	return c.JSON(fiber.Map{"success": true, "data": m})
}

// memoPDPayload is the "data" field (JSON) of the multipart create/update request; files come in "files".
type memoPDPayload struct {
	Action              string       `json:"action"` // draft | submit
	ProjectCode         string       `json:"project_code"`
	JobCode             *string      `json:"job_code"`
	DeliveryPlace       *string      `json:"delivery_place"`
	JobRef              *string      `json:"job_ref"`
	ReceivedDrawingDate *string      `json:"received_drawing_date"`
	NeedDate            *string      `json:"need_date"`
	SiteDeliveryDate    *string      `json:"site_delivery_date"`
	ApproverID          *int64       `json:"approver_id"`
	Remark              *string      `json:"remark"`
	Items               []memoPDItem `json:"items"`
	RemoveAttachmentIDs []int64      `json:"remove_attachment_ids"` // update only
}

// memoPDParse: "files" = the manager's attachments (GENERAL), "item_files" = the Section Head's (ITEMS).
func memoPDParse(c *fiber.Ctx) (*memoPDPayload, []erpIssueFile, []erpIssueFile, error) {
	var p memoPDPayload
	raw := c.FormValue("data")
	if raw == "" {
		raw = string(c.Body())
	}
	if err := json.Unmarshal([]byte(raw), &p); err != nil {
		return nil, nil, nil, fiber.NewError(fiber.StatusBadRequest, "invalid body")
	}
	files, err := erpIssueFormFiles(c)
	if err != nil {
		return nil, nil, nil, err
	}
	itemFiles, err := erpIssueFormFilesField(c, "item_files")
	if err != nil {
		return nil, nil, nil, err
	}
	return &p, files, itemFiles, nil
}

func memoPDValidDate(label string, v *string) error {
	if v == nil {
		return nil
	}
	if _, err := time.Parse("2006-01-02", *v); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, label+"ไม่ถูกต้อง")
	}
	return nil
}

func memoPDBad(f float64) bool { return math.IsNaN(f) || math.IsInf(f, 0) }

// validate normalises p and checks it. Draft only needs a project; submit adds the "complete form" rules.
func (p *memoPDPayload) validate() error {
	if p.Action != "draft" && p.Action != "submit" {
		return fiber.NewError(fiber.StatusBadRequest, "action ต้องเป็น draft หรือ submit")
	}
	submit := p.Action == "submit"
	p.ProjectCode = strings.TrimSpace(p.ProjectCode)
	p.JobCode, p.DeliveryPlace, p.Remark = trimPtr(p.JobCode), trimPtr(p.DeliveryPlace), trimPtr(p.Remark)
	if p.JobRef = trimPtr(p.JobRef); p.JobRef != nil && utf8.RuneCountInString(*p.JobRef) > 100 {
		return fiber.NewError(fiber.StatusBadRequest, "Job ยาวเกิน 100 ตัวอักษร")
	}
	p.ReceivedDrawingDate, p.NeedDate, p.SiteDeliveryDate = trimPtr(p.ReceivedDrawingDate), trimPtr(p.NeedDate), trimPtr(p.SiteDeliveryDate)
	if p.ApproverID != nil && *p.ApproverID <= 0 {
		p.ApproverID = nil
	}
	switch {
	case p.ProjectCode == "":
		return fiber.NewError(fiber.StatusBadRequest, "กรุณาเลือกโครงการ")
	case len(p.Items) > memoPDMaxItems:
		return fiber.NewError(fiber.StatusBadRequest, fmt.Sprintf("รายการได้ไม่เกิน %d รายการ", memoPDMaxItems))
	case p.DeliveryPlace != nil && utf8.RuneCountInString(*p.DeliveryPlace) > 255:
		return fiber.NewError(fiber.StatusBadRequest, "ชื่อผู้ขอผลิตชิ้นงานยาวเกิน 255 ตัวอักษร")
	case p.Remark != nil && utf8.RuneCountInString(*p.Remark) > 200:
		return fiber.NewError(fiber.StatusBadRequest, "หมายเหตุยาวเกิน 200 ตัวอักษร")
	}
	for _, d := range []struct {
		label string
		v     *string
	}{{"วันที่ได้รับแบบ", p.ReceivedDrawingDate}, {"วันที่ต้องการวัตถุดิบ", p.NeedDate}, {"วันที่ต้องส่งชิ้นงาน", p.SiteDeliveryDate}} {
		if err := memoPDValidDate(d.label, d.v); err != nil {
			return err
		}
	}
	if submit {
		switch {
		case p.JobCode == nil:
			return fiber.NewError(fiber.StatusBadRequest, "กรุณาเลือกประเภทงาน (Job)")
		case p.SiteDeliveryDate == nil:
			return fiber.NewError(fiber.StatusBadRequest, "กรุณาระบุวันที่ต้องส่งชิ้นงาน")
		}
	}
	return nil
}

// validateItems normalises the items; complete = the document is (going) on to the approver, so they must be filled in.
func (p *memoPDPayload) validateItems(complete bool) error {
	if len(p.Items) > memoPDMaxItems {
		return fiber.NewError(fiber.StatusBadRequest, fmt.Sprintf("รายการได้ไม่เกิน %d รายการ", memoPDMaxItems))
	}
	if complete && len(p.Items) == 0 {
		return fiber.NewError(fiber.StatusBadRequest, "กรุณาเพิ่มรายการอย่างน้อย 1 รายการ")
	}
	for i := range p.Items {
		if err := p.Items[i].normalise(i+1, complete); err != nil {
			return err
		}
	}
	return nil
}

// normalise trims one item, forces the SUPPORT_FITTING rule (no Net Bom / Scrap / IC data) and computes scrap_qty_plan.
func (it *memoPDItem) normalise(lineNo int, submit bool) error {
	it.LineNo = lineNo
	it.MatCode, it.MatName, it.Unit = strings.TrimSpace(it.MatCode), strings.TrimSpace(it.MatName), strings.TrimSpace(it.Unit)
	if it.ItemType == "" {
		it.ItemType = "METAL"
	}
	bad := func(msg string) error {
		return fiber.NewError(fiber.StatusBadRequest, fmt.Sprintf("รายการที่ %d: %s", lineNo, msg))
	}
	switch {
	case it.ItemType != "METAL" && it.ItemType != "SUPPORT_FITTING":
		return bad("ประเภทต้องเป็น Metal หรือ Support Fitting")
	case it.Qty < 0 || memoPDBad(it.Qty):
		return bad("จำนวนต้องไม่ติดลบ")
	case utf8.RuneCountInString(it.MatCode) > 50:
		return bad("MatCode ยาวเกิน 50 ตัวอักษร")
	case utf8.RuneCountInString(it.MatName) > 500:
		return bad("ชื่อวัสดุยาวเกิน 500 ตัวอักษร")
	case utf8.RuneCountInString(it.Unit) > 50:
		return bad("หน่วยยาวเกิน 50 ตัวอักษร")
	case it.MatCode == "" || it.MatName == "":
		return bad("กรุณาเลือกวัสดุ")
	case it.Unit == "":
		return bad("กรุณาระบุหน่วย")
	}

	if it.ItemType == "SUPPORT_FITTING" { // blocks 2 and 3 are not used
		it.NetBom, it.NetBomUnit, it.ScrapQtyPlan, it.ScrapPct = nil, nil, nil, nil
		it.FullWeight, it.FullWeightUnit, it.ScrapQtyPlanUnit = nil, nil, nil
		it.DeptCode, it.UsedQty, it.ScrapQty, it.ScrapNote = nil, nil, nil, nil
		return nil
	}

	// Block 3 (A, B, scrap note) is recorded only after the goods are received (receiving flow not built yet):
	// whatever a create/update sends for it is ignored.
	it.UsedQty, it.ScrapQty, it.ScrapNote = nil, nil, nil
	// แผนกที่รับผิดชอบ is set at approval time only: whatever a create/update sends for it is ignored.
	it.DeptCode = nil
	it.NetBomUnit = trimPtr(it.NetBomUnit)
	for _, f := range []*float64{it.NetBom, it.FullWeight, it.UsedQty, it.ScrapQty} {
		if f != nil && (*f < 0 || memoPDBad(*f)) {
			return bad("ตัวเลขในส่วน Net Bom / Scrap ต้องไม่ติดลบ")
		}
	}
	if it.NetBomUnit != nil && *it.NetBomUnit != "kg" && *it.NetBomUnit != "m" {
		return bad("หน่วย Net Bom ต้องเป็น kg หรือ m")
	}
	it.FullWeightUnit = trimPtr(it.FullWeightUnit)
	if it.FullWeightUnit != nil && *it.FullWeightUnit != "kg" && *it.FullWeightUnit != "m" {
		return bad("หน่วยน้ำหนักเต็มต้องเป็น kg หรือ m")
	}
	it.ScrapQtyPlanUnit = trimPtr(it.ScrapQtyPlanUnit)
	if it.ScrapQtyPlanUnit != nil && *it.ScrapQtyPlanUnit != "kg" && *it.ScrapQtyPlanUnit != "m" {
		return bad("หน่วย Scrap Qty. ต้องเป็น kg หรือ m")
	}
	if it.ScrapPct != nil && (*it.ScrapPct < 0 || *it.ScrapPct > 100000 || memoPDBad(*it.ScrapPct)) {
		return bad("% เผื่อ ต้องอยู่ระหว่าง 0 ถึง 100000")
	}
	it.ScrapQtyPlan, it.ScrapQtyPlanUnit = nil, nil
	if it.NetBom != nil && it.ScrapPct != nil {
		q := math.Round(*it.NetBom**it.ScrapPct/100*10000) / 10000
		it.ScrapQtyPlan, it.ScrapQtyPlanUnit = &q, it.NetBomUnit
	}
	// METAL: block 2 is required on submit (block 3 is not: it is recorded after the goods are received).
	// แผนกที่รับผิดชอบ (dept_code) is NOT checked here: it is validated when the document is approved (approval flow not wired yet).
	if submit {
		switch {
		case it.NetBom == nil || *it.NetBom <= 0:
			return bad("Metal: กรุณาระบุปริมาณตามแบบ Net Bom")
		case it.NetBomUnit == nil:
			return bad("Metal: กรุณาเลือกหน่วย Net Bom")
		case it.ScrapPct == nil:
			return bad("Metal: กรุณาระบุ % เผื่อ")
		}
	}
	return nil
}

// checkRefs: project usable by the caller and (when given) job_code in the project's job_codes, work groups valid,
// (the approver is always the creator, set by the server).
// keptProject: the project already stored on the document ("" on create). Re-saving it never needs project access,
// so an approver or admin editing someone else's document is not blocked (same as Memo).
func (h *MemoPDHandler) checkRefs(ctx context.Context, tx pgx.Tx, userID int64, p *memoPDPayload, keptProject string) error {
	var projectOK, jobOK bool
	if err := tx.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM project WHERE project_code = $2::varchar)
		       AND ($2::varchar = $4::varchar OR COALESCE(`+projectRelatedScopeSQL("$1::bigint", "$2::varchar")+`, false)),
		       $3::varchar IS NULL OR EXISTS (SELECT 1 FROM project WHERE project_code = $2::varchar AND $3::varchar = ANY(COALESCE(job_codes, '{}')))`,
		userID, p.ProjectCode, p.JobCode, keptProject).Scan(&projectOK, &jobOK); err != nil {
		return err
	}
	switch {
	case !projectOK:
		return fiber.NewError(fiber.StatusBadRequest, "ไม่พบโครงการ หรือไม่มีสิทธิ์ในโครงการนี้")
	case !jobOK:
		return fiber.NewError(fiber.StatusBadRequest, "ประเภทงานนี้ไม่อยู่ในโครงการที่เลือก")
	}
	for _, it := range p.Items {
		if it.DeptCode != nil && !memoPDWorkGroups[*it.DeptCode] {
			return fiber.NewError(fiber.StatusBadRequest, fmt.Sprintf("รายการที่ %d: แผนกที่รับผิดชอบไม่ถูกต้อง", it.LineNo))
		}
	}
	return nil
}

func (h *MemoPDHandler) writeItems(ctx context.Context, tx pgx.Tx, id int64, items []memoPDItem) error {
	if _, err := tx.Exec(ctx, `DELETE FROM memo_pd_item WHERE memo_pd_id = $1`, id); err != nil {
		return err
	}
	for _, it := range items {
		if _, err := tx.Exec(ctx, `
			INSERT INTO memo_pd_item (memo_pd_id, line_no, item_type, mat_code, mat_name, qty, unit, net_bom, net_bom_unit,
			                          scrap_qty_plan, scrap_pct, dept_code, used_qty, scrap_qty, scrap_note, full_weight, full_weight_unit, scrap_qty_plan_unit)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18)`,
			id, it.LineNo, it.ItemType, it.MatCode, it.MatName, it.Qty, it.Unit, it.NetBom, it.NetBomUnit,
			it.ScrapQtyPlan, it.ScrapPct, it.DeptCode, it.UsedQty, it.ScrapQty, it.ScrapNote, it.FullWeight, it.FullWeightUnit, it.ScrapQtyPlanUnit); err != nil {
			return err
		}
	}
	return nil
}

func memoPDSaveFiles(ctx context.Context, c *fiber.Ctx, tx pgx.Tx, id, userID int64, section string, files []erpIssueFile) ([]string, error) {
	if len(files) == 0 {
		return nil, nil
	}
	dir := uploadDiskDir("memo-pd", strconv.FormatInt(id, 10))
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
			INSERT INTO memo_pd_attachment (memo_pd_id, file_name, file_path, file_size, file_type, uploaded_by, section)
			VALUES ($1,$2,$3,$4,$5,$6,$7)`, id, f.name, uploadURLPath(path), f.header.Size, f.mimeType, userID, section); err != nil {
			erpIssueRemoveFiles(saved)
			return nil, fiber.NewError(fiber.StatusInternalServerError, "ไม่สามารถบันทึกไฟล์แนบได้")
		}
	}
	return saved, nil
}

// memoPDWriteAttachments removes the requested files and saves the new ones on tx. sectionHeadOnly: the Section Head
// may only touch the ITEMS section. Returns the paths written (delete if the commit fails) and the paths of the
// removed rows (delete after the commit).
func memoPDWriteAttachments(ctx context.Context, c *fiber.Ctx, tx pgx.Tx, id, userID int64, removeIDs []int64, general, item []erpIssueFile, sectionHeadOnly bool) (saved, removed []string, err error) {
	if len(removeIDs) > 0 {
		rows, err := tx.Query(ctx, `DELETE FROM memo_pd_attachment WHERE memo_pd_id = $1 AND id = ANY($2)
			AND (NOT $3::boolean OR section = 'ITEMS') RETURNING file_path`, id, removeIDs, sectionHeadOnly)
		if err != nil {
			return nil, nil, err
		}
		for rows.Next() {
			var fp string
			if err := rows.Scan(&fp); err != nil {
				rows.Close()
				return nil, nil, err
			}
			removed = append(removed, fp)
		}
		rows.Close()
	}
	if sectionHeadOnly {
		general = nil
	}
	for _, s := range []struct {
		section string
		files   []erpIssueFile
	}{{"GENERAL", general}, {"ITEMS", item}} {
		if len(s.files) == 0 {
			continue
		}
		var have int
		if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM memo_pd_attachment WHERE memo_pd_id = $1 AND section = $2`, id, s.section).Scan(&have); err != nil {
			erpIssueRemoveFiles(saved)
			return nil, nil, err
		}
		if have+len(s.files) > memoPDMaxFiles {
			erpIssueRemoveFiles(saved)
			return nil, nil, fiber.NewError(fiber.StatusBadRequest, fmt.Sprintf("แนบไฟล์ได้ไม่เกิน %d ไฟล์ต่อส่วน", memoPDMaxFiles))
		}
		paths, err := memoPDSaveFiles(ctx, c, tx, id, userID, s.section, s.files)
		if err != nil {
			erpIssueRemoveFiles(saved)
			return nil, nil, err
		}
		saved = append(saved, paths...)
	}
	return saved, removed, nil
}

// memoPDRemoveDiskFiles deletes the files behind removed attachment rows (after the commit).
func memoPDRemoveDiskFiles(paths []string) {
	for _, fp := range paths {
		if rel, err := uploadRelFromValue(fp); err == nil {
			os.Remove(filepath.Join(uploadRoot(), filepath.FromSlash(rel)))
		}
	}
}

func memoPDSavedMsg(status string) string {
	switch status {
	case "DRAFT":
		return "บันทึกร่างเรียบร้อย"
	case "PENDING_DETAIL":
		return "บันทึกและส่งให้ Section Head เรียบร้อย"
	}
	return "บันทึกใบบันทึก Memo PD เรียบร้อย"
}

// Create  POST /memo-pd  (multipart: data = JSON memoPDPayload, files = attachments; or plain JSON)
func (h *MemoPDHandler) Create(c *fiber.Ctx) error {
	claims := middleware.GetClaims(c)
	if claims == nil {
		return fiber.NewError(fiber.StatusUnauthorized, "unauthorized")
	}
	p, files, itemFiles, err := memoPDParse(c)
	if err != nil {
		return err
	}
	if err := p.validate(); err != nil {
		return err
	}
	if len(files) > memoPDMaxFiles || len(itemFiles) > memoPDMaxFiles {
		return fiber.NewError(fiber.StatusBadRequest, fmt.Sprintf("แนบไฟล์ได้ไม่เกิน %d ไฟล์", memoPDMaxFiles))
	}
	ctx := context.Background()
	if !slices.Contains(claims.Roles, "ADMIN_CENTER") {
		manager, err := h.hasRole(ctx, claims.UserID, memoPDManagerRole)
		if err != nil {
			return err
		}
		if !manager {
			return fiber.NewError(fiber.StatusForbidden, "สร้างใบบันทึก Memo PD ได้เฉพาะผู้จัดการฝ่ายผลิต")
		}
	}
	if err := p.validateItems(false); err != nil {
		return err
	}
	tx, err := h.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err := h.checkRefs(ctx, tx, claims.UserID, p, ""); err != nil {
		return err
	}
	now := bangkokNow()
	seq, err := nextMonthlyNumber(ctx, tx, "memo_pd_number_counter", now)
	if err != nil {
		return err
	}
	status := "DRAFT"
	if p.Action == "submit" {
		status = "PENDING_DETAIL"
	}
	var id int64
	if err := tx.QueryRow(ctx, `
		INSERT INTO memo_pd (memo_pd_no, project_code, job_code, delivery_place, received_drawing_date, need_date, site_delivery_date,
		                     requested_by, approver_id, remark, status, submitted_at, updated_by, job_ref)
		VALUES ($1,$2,$3,$4,$5::date,$6::date,$7::date,$8,$9,$10,$11::varchar, CASE WHEN $11::varchar <> 'DRAFT' THEN now() END, $8, $12)
		RETURNING id`,
		formatMemoPDNo(now, seq), p.ProjectCode, p.JobCode, p.DeliveryPlace, p.ReceivedDrawingDate, p.NeedDate, p.SiteDeliveryDate,
		claims.UserID, claims.UserID, p.Remark, status, p.JobRef).Scan(&id); err != nil {
		return err
	}
	if err := h.writeItems(ctx, tx, id, p.Items); err != nil {
		return err
	}
	saved, _, err := memoPDWriteAttachments(ctx, c, tx, id, claims.UserID, nil, files, itemFiles, false)
	if err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		erpIssueRemoveFiles(saved)
		return err
	}
	m, err := h.load(ctx, id, claims.UserID)
	if err != nil {
		return err
	}
	return c.Status(fiber.StatusCreated).JSON(fiber.Map{"success": true, "message": memoPDSavedMsg(status), "data": m})
}

// Update  PUT /memo-pd/:id — same body as Create (+ remove_attachment_ids, item ids). Who may change what: see flags.
// A Section Head's request changes the items only; on an APPROVED document only Net Bom / Scrap of the items (by id) changes.
func (h *MemoPDHandler) Update(c *fiber.Ctx) error {
	claims := middleware.GetClaims(c)
	if claims == nil {
		return fiber.NewError(fiber.StatusUnauthorized, "unauthorized")
	}
	id, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid id")
	}
	p, files, itemFiles, err := memoPDParse(c)
	if err != nil {
		return err
	}
	ctx := context.Background()
	sectionHead, err := h.hasRole(ctx, claims.UserID, memoPDSectionHeadRole)
	if err != nil {
		return err
	}
	tx, err := h.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var status, oldProject string
	var owner int64
	var oldApprover *int64
	var printedAt *time.Time
	if err := tx.QueryRow(ctx, `SELECT status, requested_by, approver_id, project_code, check_printed_at FROM memo_pd WHERE id = $1 FOR UPDATE`, id).
		Scan(&status, &owner, &oldApprover, &oldProject, &printedAt); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return fiber.NewError(fiber.StatusNotFound, "ไม่พบใบบันทึก Memo PD")
		}
		return err
	}
	assigned := oldApprover != nil && *oldApprover == claims.UserID
	isOwner := owner == claims.UserID && middleware.UserCanMenu(c.Context(), h.db, claims.UserID, "MENU_MEMO_PD_CREATE", "write")
	full := isOwner || (assigned && status == "PENDING_APPROVAL") || slices.Contains(claims.Roles, "ADMIN_CENTER")

	if status == "APPROVED" {
		if !full && !assigned && !sectionHead {
			return fiber.NewError(fiber.StatusForbidden, "ไม่มีสิทธิ์แก้ไขใบบันทึกนี้")
		}
		if printedAt != nil {
			return fiber.NewError(fiber.StatusConflict, "พิมพ์ใบสำหรับตรวจสอบ (Step 4) แล้ว แก้ไขไม่ได้")
		}
		if err := memoPDUpdateBom(ctx, tx, id, p.Items); err != nil {
			return err
		}
		return h.finishUpdate(ctx, c, tx, id, claims.UserID, status)
	}
	if !full && !(sectionHead && memoPDItemsOpen(status)) {
		return fiber.NewError(fiber.StatusForbidden, "ไม่มีสิทธิ์แก้ไขใบบันทึกนี้ในสถานะปัจจุบัน")
	}
	if !memoPDEditable(status) {
		return fiber.NewError(fiber.StatusConflict, "ใบบันทึกนี้ถูกยกเลิก แก้ไขไม่ได้")
	}
	if p.Action != "draft" && p.Action != "submit" {
		return fiber.NewError(fiber.StatusBadRequest, "action ต้องเป็น draft หรือ submit")
	}

	// submit moves the document on: creator DRAFT / REJECTED -> Section Head; Section Head -> creator. Otherwise it stays.
	newStatus := status
	if p.Action == "submit" {
		switch {
		case full && (status == "DRAFT" || status == "REJECTED"):
			newStatus = "PENDING_DETAIL"
		case !full && (status == "PENDING_DETAIL" || status == "REJECTED"):
			newStatus = "PENDING_APPROVAL"
		}
	}
	if err := p.validateItems(newStatus == "PENDING_APPROVAL"); err != nil {
		return err
	}
	if !full {
		if _, err := tx.Exec(ctx, `UPDATE memo_pd SET status = $1::varchar, updated_at = now(), updated_by = $2 WHERE id = $3`, newStatus, claims.UserID, id); err != nil {
			return err
		}
		if err := h.writeItems(ctx, tx, id, p.Items); err != nil {
			return err
		}
		saved, removed, err := memoPDWriteAttachments(ctx, c, tx, id, claims.UserID, p.RemoveAttachmentIDs, nil, itemFiles, true)
		if err != nil {
			return err
		}
		if err := tx.Commit(ctx); err != nil {
			erpIssueRemoveFiles(saved)
			return err
		}
		memoPDRemoveDiskFiles(removed)
		m, err := h.load(ctx, id, claims.UserID)
		if err != nil {
			return err
		}
		return c.JSON(fiber.Map{"success": true, "message": memoPDSavedMsg(newStatus), "data": m})
	}
	if err := p.validate(); err != nil {
		return err
	}
	if err := h.checkRefs(ctx, tx, claims.UserID, p, oldProject); err != nil {
		return err
	}
	approver := owner
	if status != "DRAFT" && oldApprover != nil {
		approver = *oldApprover
	}

	if _, err := tx.Exec(ctx, `
		UPDATE memo_pd SET project_code=$1, job_code=$2, delivery_place=$3, received_drawing_date=$4::date, need_date=$5::date,
		       site_delivery_date=$6::date, approver_id=$7, remark=$8, status=$9::varchar, updated_at=now(), updated_by=$10, job_ref=$12,
		       submitted_at = CASE WHEN $9::varchar <> 'DRAFT' AND submitted_at IS NULL THEN now() ELSE submitted_at END
		WHERE id=$11`,
		p.ProjectCode, p.JobCode, p.DeliveryPlace, p.ReceivedDrawingDate, p.NeedDate, p.SiteDeliveryDate,
		approver, p.Remark, newStatus, claims.UserID, id, p.JobRef); err != nil {
		return err
	}
	if err := h.writeItems(ctx, tx, id, p.Items); err != nil {
		return err
	}
	saved, removed, err := memoPDWriteAttachments(ctx, c, tx, id, claims.UserID, p.RemoveAttachmentIDs, files, itemFiles, false)
	if err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		erpIssueRemoveFiles(saved)
		return err
	}
	memoPDRemoveDiskFiles(removed)
	m, err := h.load(ctx, id, claims.UserID)
	if err != nil {
		return err
	}
	return c.JSON(fiber.Map{"success": true, "message": memoPDSavedMsg(newStatus), "data": m})
}

// memoPDUpdateBom: after approval only the Net Bom / Scrap block changes. Rows are updated in place (PR lines and block 3
// point at them); materials, quantities and the set of rows stay.
func memoPDUpdateBom(ctx context.Context, tx pgx.Tx, id int64, items []memoPDItem) error {
	for i := range items {
		it := items[i]
		if it.ID == 0 || it.ItemType == "SUPPORT_FITTING" {
			continue
		}
		if err := it.normalise(i+1, true); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE memo_pd_item SET net_bom = $1, net_bom_unit = $2, scrap_qty_plan = $3, scrap_qty_plan_unit = $4,
			full_weight = $5, full_weight_unit = $6, scrap_pct = $7 WHERE id = $8 AND memo_pd_id = $9 AND item_type = 'METAL'`,
			it.NetBom, it.NetBomUnit, it.ScrapQtyPlan, it.ScrapQtyPlanUnit, it.FullWeight, it.FullWeightUnit, it.ScrapPct, it.ID, id); err != nil {
			return err
		}
	}
	_, err := tx.Exec(ctx, `UPDATE memo_pd SET updated_at = now() WHERE id = $1`, id)
	return err
}

func (h *MemoPDHandler) finishUpdate(ctx context.Context, c *fiber.Ctx, tx pgx.Tx, id, userID int64, status string) error {
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	m, err := h.load(ctx, id, userID)
	if err != nil {
		return err
	}
	return c.JSON(fiber.Map{"success": true, "message": memoPDSavedMsg(status), "data": m})
}

// CheckPrinted  PUT /memo-pd/:id/check-printed — the Step 4 sheet (ใบสำหรับตรวจสอบ) is being printed: from now on the
// document is locked. Needs an APPROVED document with block 3 complete.
func (h *MemoPDHandler) CheckPrinted(c *fiber.Ctx) error {
	claims := middleware.GetClaims(c)
	if claims == nil {
		return fiber.NewError(fiber.StatusUnauthorized, "unauthorized")
	}
	id, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid id")
	}
	ctx := context.Background()
	m, err := h.load(ctx, id, claims.UserID)
	if err != nil {
		return err
	}
	if m == nil {
		return fiber.NewError(fiber.StatusNotFound, "ไม่พบใบบันทึก Memo PD")
	}
	var complete bool
	if err := h.db.QueryRow(ctx, memoPDIcCompleteSQL, id).Scan(&complete); err != nil {
		return err
	}
	if m.Status != "APPROVED" || !complete {
		return fiber.NewError(fiber.StatusConflict, "พิมพ์ได้เมื่ออนุมัติแล้วและบันทึกส่วนที่ 3 (IC) ครบ")
	}
	if _, err := h.db.Exec(ctx, `UPDATE memo_pd SET check_printed_at = now(), check_printed_by = $2 WHERE id = $1 AND check_printed_at IS NULL`, id, claims.UserID); err != nil {
		return err
	}
	return c.JSON(fiber.Map{"success": true})
}

// List  GET /memo-pd?search=&status=&page=&limit=  — same visibility as Get (project scope + requester / approver).
func (h *MemoPDHandler) List(c *fiber.Ctx) error { return h.list(c, false) }

// ListApproval  GET /memo-pd/approval — the same list limited to documents assigned to the caller as approver (page 3.2).
func (h *MemoPDHandler) ListApproval(c *fiber.Ctx) error { return h.list(c, true) }

func (h *MemoPDHandler) list(c *fiber.Ctx, approvalOnly bool) error {
	claims := middleware.GetClaims(c)
	if claims == nil {
		return fiber.NewError(fiber.StatusUnauthorized, "unauthorized")
	}
	page := c.QueryInt("page", 1)
	if page < 1 {
		page = 1
	}
	limit := c.QueryInt("limit", 20)
	if limit < 1 || limit > 200 {
		limit = 20
	}
	search := strings.TrimSpace(c.Query("search"))
	status := strings.TrimSpace(c.Query("status"))
	dateFrom := strings.TrimSpace(c.Query("date_from"))
	dateTo := strings.TrimSpace(c.Query("date_to"))
	if err := memoPDValidDate("วันที่เริ่มต้น", &dateFrom); err != nil && dateFrom != "" {
		return err
	}
	if err := memoPDValidDate("วันที่สิ้นสุด", &dateTo); err != nil && dateTo != "" {
		return err
	}

	where := ` WHERE ` + memoPDScopeSQL("$1::bigint") +
		` AND ($2 = '' OR m.status = $2)` +
		` AND ($3 = '' OR m.memo_pd_no ILIKE '%'||$3||'%' OR m.project_code ILIKE '%'||$3||'%' OR p.project_name ILIKE '%'||$3||'%')` +
		` AND ($4 = '' OR m.created_at::date >= $4::date) AND ($5 = '' OR m.created_at::date <= $5::date)`
	if approvalOnly {
		where += ` AND m.approver_id = $1::bigint`
	}
	ctx := context.Background()
	var total int
	if err := h.db.QueryRow(ctx, `SELECT COUNT(*) FROM memo_pd m LEFT JOIN project p ON p.project_code = m.project_code`+where,
		claims.UserID, status, search, dateFrom, dateTo).Scan(&total); err != nil {
		return err
	}
	rows, err := h.db.Query(ctx, memoPDSelectSQL+where+` ORDER BY m.id DESC LIMIT $6 OFFSET $7`,
		claims.UserID, status, search, dateFrom, dateTo, limit, (page-1)*limit)
	if err != nil {
		return err
	}
	defer rows.Close()
	sectionHead, err := h.hasRole(ctx, claims.UserID, memoPDSectionHeadRole)
	if err != nil {
		return err
	}
	list := []memoPD{}
	for rows.Next() {
		var m memoPD
		if err := rows.Scan(&m.ID, &m.MemoPDNo, &m.ProjectCode, &m.ProjectName, &m.JobCode, &m.DeliveryPlace, &m.JobRef,
			&m.ReceivedDrawingDate, &m.NeedDate, &m.SiteDeliveryDate,
			&m.RequestedBy, &m.RequestedByName, &m.ApproverID, &m.ApproverName, &m.Remark, &m.Status, &m.SubmittedAt, &m.CreatedAt, &m.ApprovedAt, &m.RejectReason, &m.RequestedByUsername, &m.ApproverUsername, &m.CheckPrintedAt, &m.RejectedItems); err != nil {
			return err
		}
		m.flags(claims.UserID, sectionHead)
		list = append(list, m)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if err := h.setProgress(ctx, list); err != nil {
		log.Printf("memo pd list progress: %v", err)
		return fiber.NewError(fiber.StatusInternalServerError, "ไม่สามารถโหลดสถานะความคืบหน้าได้ กรุณาลองใหม่อีกครั้ง")
	}
	return c.JSON(fiber.Map{"success": true, "data": list, "total": total, "page": page, "limit": limit})
}

// Delete  DELETE /memo-pd/:id — requester only, DRAFT / PENDING_APPROVAL / REJECTED (items / attachments cascade; files removed from disk).
func (h *MemoPDHandler) Delete(c *fiber.Ctx) error {
	claims := middleware.GetClaims(c)
	if claims == nil {
		return fiber.NewError(fiber.StatusUnauthorized, "unauthorized")
	}
	id, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid id")
	}
	ctx := context.Background()
	tx, err := h.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var status string
	var owner int64
	if err := tx.QueryRow(ctx, `SELECT status, requested_by FROM memo_pd WHERE id = $1 FOR UPDATE`, id).Scan(&status, &owner); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return fiber.NewError(fiber.StatusNotFound, "ไม่พบใบบันทึก Memo PD")
		}
		return err
	}
	if owner != claims.UserID {
		return fiber.NewError(fiber.StatusForbidden, "ลบได้เฉพาะผู้จัดทำ")
	}
	if !memoPDEditable(status) {
		return fiber.NewError(fiber.StatusConflict, "ลบไม่ได้: ใบบันทึกอนุมัติแล้วหรือถูกยกเลิก")
	}
	var paths []string
	rows, err := tx.Query(ctx, `SELECT file_path FROM memo_pd_attachment WHERE memo_pd_id = $1`, id)
	if err != nil {
		return err
	}
	for rows.Next() {
		var fp string
		if err := rows.Scan(&fp); err != nil {
			rows.Close()
			return err
		}
		paths = append(paths, fp)
	}
	rows.Close()
	if _, err := tx.Exec(ctx, `DELETE FROM memo_pd WHERE id = $1`, id); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	for _, fp := range paths {
		if rel, err := uploadRelFromValue(fp); err == nil {
			os.Remove(filepath.Join(uploadRoot(), filepath.FromSlash(rel)))
		}
	}
	return c.JSON(fiber.Map{"success": true, "message": "ลบใบบันทึก Memo PD เรียบร้อย"})
}

// Approve  PUT /memo-pd/:id/approve — the assigned approver only, PENDING_APPROVAL only.
// Body: {"items":[{"id":<item id>,"dept_code":"..."}]} — แผนกที่รับผิดชอบ is chosen here and every METAL item must have a valid one.
func (h *MemoPDHandler) Approve(c *fiber.Ctx) error {
	claims := middleware.GetClaims(c)
	if claims == nil {
		return fiber.NewError(fiber.StatusUnauthorized, "unauthorized")
	}
	id, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid id")
	}
	var body struct {
		Items []struct {
			ID       int64   `json:"id"`
			DeptCode *string `json:"dept_code"`
		} `json:"items"`
	}
	if len(c.Body()) > 0 {
		if err := c.BodyParser(&body); err != nil {
			return fiber.NewError(fiber.StatusBadRequest, "ข้อมูลไม่ถูกต้อง")
		}
	}
	ctx := context.Background()
	tx, err := h.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err := memoPDLockForDecision(ctx, tx, id, claims.UserID); err != nil {
		return err
	}
	for _, it := range body.Items {
		dc := trimPtr(it.DeptCode)
		if dc != nil && !memoPDWorkGroups[*dc] {
			return fiber.NewError(fiber.StatusBadRequest, "แผนกที่รับผิดชอบไม่ถูกต้อง")
		}
		if _, err := tx.Exec(ctx, `UPDATE memo_pd_item SET dept_code = $1 WHERE id = $2 AND memo_pd_id = $3 AND item_type = 'METAL'`, dc, it.ID, id); err != nil {
			return err
		}
	}
	var missing int
	if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM memo_pd_item WHERE memo_pd_id = $1 AND item_type = 'METAL' AND dept_code IS NULL`, id).Scan(&missing); err != nil {
		return err
	}
	if missing > 0 {
		return fiber.NewError(fiber.StatusBadRequest, fmt.Sprintf("กรุณาเลือกแผนกที่รับผิดชอบให้ครบทุกรายการ Metal (ยังขาด %d รายการ)", missing))
	}
	if _, err := tx.Exec(ctx, `UPDATE memo_pd SET status='APPROVED', approved_at=now(), approved_by=$2, reject_reason=NULL, updated_at=now(), updated_by=$2 WHERE id=$1`, id, claims.UserID); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	m, err := h.load(ctx, id, claims.UserID)
	if err != nil {
		return err
	}
	return c.JSON(fiber.Map{"success": true, "message": "อนุมัติใบบันทึก Memo PD เรียบร้อย", "data": m})
}

// Reject  PUT /memo-pd/:id/reject {"reason": "..."} — the assigned approver only; the reason is required.
func (h *MemoPDHandler) Reject(c *fiber.Ctx) error {
	claims := middleware.GetClaims(c)
	if claims == nil {
		return fiber.NewError(fiber.StatusUnauthorized, "unauthorized")
	}
	id, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid id")
	}
	var body struct {
		Reason string `json:"reason"`
	}
	if err := c.BodyParser(&body); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "ข้อมูลไม่ถูกต้อง")
	}
	reason := strings.TrimSpace(body.Reason)
	if reason == "" {
		return fiber.NewError(fiber.StatusBadRequest, "กรุณาระบุเหตุผลที่ไม่อนุมัติ")
	}
	if utf8.RuneCountInString(reason) > 500 {
		return fiber.NewError(fiber.StatusBadRequest, "เหตุผลยาวเกิน 500 ตัวอักษร")
	}
	ctx := context.Background()
	tx, err := h.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err := memoPDLockForDecision(ctx, tx, id, claims.UserID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE memo_pd SET status='REJECTED', reject_reason=$3, approved_at=NULL, approved_by=NULL, updated_at=now(), updated_by=$2 WHERE id=$1`, id, claims.UserID, reason); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	m, err := h.load(ctx, id, claims.UserID)
	if err != nil {
		return err
	}
	return c.JSON(fiber.Map{"success": true, "message": "ไม่อนุมัติใบบันทึก Memo PD เรียบร้อย", "data": m})
}

// memoPDLockForDecision: row lock + "assigned approver, still PENDING_APPROVAL" check shared by Approve / Reject.
func memoPDLockForDecision(ctx context.Context, tx pgx.Tx, id, userID int64) error {
	var status string
	var approver *int64
	if err := tx.QueryRow(ctx, `SELECT status, approver_id FROM memo_pd WHERE id = $1 FOR UPDATE`, id).Scan(&status, &approver); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return fiber.NewError(fiber.StatusNotFound, "ไม่พบใบบันทึก Memo PD")
		}
		return err
	}
	if approver == nil || *approver != userID {
		return fiber.NewError(fiber.StatusForbidden, "อนุมัติได้เฉพาะผู้อนุมัติที่ถูกมอบหมาย")
	}
	if status != "PENDING_APPROVAL" {
		return fiber.NewError(fiber.StatusConflict, "ใบบันทึกนี้ไม่ได้อยู่ในสถานะรออนุมัติ")
	}
	return nil
}

// IcRecord  PUT /memo-pd/:id/ic-record — block 3 of the items (A Qty ที่เบิกใช้, B Scrap Qty, scrap note), filled in by the
// assigned approver after the goods are received. APPROVED documents only; METAL items only; may be saved and changed
// until the Step 4 sheet is printed (check_printed_at).
// Body: {"items":[{"id":<item id>,"used_qty":1,"used_qty_unit":"kg","scrap_qty":0,"scrap_qty_unit":"kg","scrap_actual_unit":"kg","scrap_note":"..."}]}
// A unit left out falls back to the row's Net Bom unit; a quantity left empty clears its unit.
func (h *MemoPDHandler) IcRecord(c *fiber.Ctx) error {
	claims := middleware.GetClaims(c)
	if claims == nil {
		return fiber.NewError(fiber.StatusUnauthorized, "unauthorized")
	}
	id, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid id")
	}
	var body struct {
		Items []struct {
			ID        int64    `json:"id"`
			UsedQty   *float64 `json:"used_qty"`
			ScrapQty  *float64 `json:"scrap_qty"`
			ScrapNote *string  `json:"scrap_note"`
			UsedUnit  *string  `json:"used_qty_unit"`
			ScrapUnit *string  `json:"scrap_qty_unit"`
			PctUnit   *string  `json:"scrap_actual_unit"`
		} `json:"items"`
	}
	if err := c.BodyParser(&body); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "ข้อมูลไม่ถูกต้อง")
	}
	if len(body.Items) == 0 {
		return fiber.NewError(fiber.StatusBadRequest, "ไม่มีรายการให้บันทึก")
	}
	ctx := context.Background()
	tx, err := h.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var status string
	var approver *int64
	var printedAt *time.Time
	if err := tx.QueryRow(ctx, `SELECT status, approver_id, check_printed_at FROM memo_pd WHERE id = $1 FOR UPDATE`, id).Scan(&status, &approver, &printedAt); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return fiber.NewError(fiber.StatusNotFound, "ไม่พบใบบันทึก Memo PD")
		}
		return err
	}
	if approver == nil || *approver != claims.UserID {
		return fiber.NewError(fiber.StatusForbidden, "บันทึกได้เฉพาะผู้อนุมัติของใบนี้")
	}
	if status != "APPROVED" {
		return fiber.NewError(fiber.StatusConflict, "บันทึกได้เฉพาะใบบันทึกที่อนุมัติแล้ว")
	}
	var anyReceived bool
	if err := tx.QueryRow(ctx, memoPDAnyItemReceivedSQL, id).Scan(&anyReceived); err != nil {
		return err
	}
	if !anyReceived {
		return fiber.NewError(fiber.StatusConflict, "ยังไม่มีรายการที่รับของ จึงบันทึกการเบิกใช้ไม่ได้")
	}
	if printedAt != nil {
		return fiber.NewError(fiber.StatusConflict, "พิมพ์ใบสำหรับตรวจสอบ (Step 4) แล้ว แก้ไขไม่ได้")
	}
	for _, it := range body.Items {
		for _, f := range []*float64{it.UsedQty, it.ScrapQty} {
			if f != nil && (*f < 0 || memoPDBad(*f)) {
				return fiber.NewError(fiber.StatusBadRequest, "จำนวนต้องไม่ติดลบ")
			}
		}
		// block 3 of a row opens as soon as that row's goods are in; a row still waiting is left untouched
		var itemReceived bool
		var itemName string
		if err := tx.QueryRow(ctx, `SELECT `+memoPDItemReceivedSQL+`, i.mat_name FROM memo_pd_item i WHERE i.id = $1 AND i.memo_pd_id = $2 AND i.item_type = 'METAL'`,
			it.ID, id).Scan(&itemReceived, &itemName); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				continue
			}
			return err
		}
		if !itemReceived {
			if it.UsedQty != nil || it.ScrapQty != nil {
				return fiber.NewError(fiber.StatusConflict, "รายการ "+itemName+" ยังรับของไม่ครบ จึงบันทึกการเบิกใช้ไม่ได้")
			}
			continue
		}
		usedUnit, scrapUnit := trimPtr(it.UsedUnit), trimPtr(it.ScrapUnit)
		pctUnit := trimPtr(it.PctUnit)
		for _, u := range []*string{usedUnit, scrapUnit, pctUnit} {
			if u != nil && *u != "kg" && *u != "m" {
				return fiber.NewError(fiber.StatusBadRequest, "หน่วยต้องเป็น kg หรือ m")
			}
		}
		note := trimPtr(it.ScrapNote)
		if note != nil && utf8.RuneCountInString(*note) > 500 {
			return fiber.NewError(fiber.StatusBadRequest, "หมายเหตุ Scrap ยาวเกิน 500 ตัวอักษร")
		}
		if _, err := tx.Exec(ctx, `UPDATE memo_pd_item SET used_qty = $1::numeric, scrap_qty = $2::numeric, scrap_note = $3,
			used_qty_unit  = CASE WHEN $1::numeric IS NULL THEN NULL ELSE COALESCE($6::varchar, net_bom_unit) END,
			scrap_qty_unit = CASE WHEN $2::numeric IS NULL THEN NULL ELSE COALESCE($7::varchar, net_bom_unit) END,
			scrap_actual_unit = CASE WHEN $1::numeric IS NULL THEN NULL ELSE COALESCE($8::varchar, net_bom_unit) END
			WHERE id = $4 AND memo_pd_id = $5 AND item_type = 'METAL'`, it.UsedQty, it.ScrapQty, note, it.ID, id, usedUnit, scrapUnit, pctUnit); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(ctx, `UPDATE memo_pd SET ic_recorded_at = now(), updated_at = now(), updated_by = $2 WHERE id = $1`, id, claims.UserID); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	m, err := h.load(ctx, id, claims.UserID)
	if err != nil {
		return err
	}
	return c.JSON(fiber.Map{"success": true, "message": "บันทึกข้อมูลการเบิกใช้เรียบร้อย", "data": m})
}

// ScrapSheetPrinted  PUT /memo-pd/scrap-sheet-printed — the items just sent to print on a ใบตรวจ Scrap are remembered, so the
// pick list shows them as Completed from then on. Body: {"item_ids":[1,2,3]}. Only items of APPROVED documents; an item
// already marked keeps its first print time. Returns how many items were newly marked.
func (h *MemoPDHandler) ScrapSheetPrinted(c *fiber.Ctx) error {
	claims := middleware.GetClaims(c)
	if claims == nil {
		return fiber.NewError(fiber.StatusUnauthorized, "unauthorized")
	}
	var body struct {
		ItemIDs []int64 `json:"item_ids"`
	}
	if err := c.BodyParser(&body); err != nil || len(body.ItemIDs) == 0 {
		return fiber.NewError(fiber.StatusBadRequest, "ไม่มีรายการให้บันทึก")
	}
	tag, err := h.db.Exec(context.Background(), `
		UPDATE memo_pd_item i SET scrap_sheet_printed_at = now(), scrap_sheet_printed_by = $2
		  FROM memo_pd m
		 WHERE m.id = i.memo_pd_id AND m.status = 'APPROVED' AND i.id = ANY($1) AND i.scrap_sheet_printed_at IS NULL`,
		body.ItemIDs, claims.UserID)
	if err != nil {
		return err
	}
	return c.JSON(fiber.Map{"success": true, "marked": tag.RowsAffected()})
}

// RejectItem  PUT /memo-pd/:id/items/:itemId/reject {"reason": "..."} — whoever opens the PR sends one item of an APPROVED
// Memo PD back to the production manager. An item already on a live PR cannot be rejected.
func (h *MemoPDHandler) RejectItem(c *fiber.Ctx) error {
	claims := middleware.GetClaims(c)
	if claims == nil {
		return fiber.NewError(fiber.StatusUnauthorized, "unauthorized")
	}
	id, err := strconv.ParseInt(c.Params("id"), 10, 64)
	itemID, err2 := strconv.ParseInt(c.Params("itemId"), 10, 64)
	if err != nil || err2 != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid id")
	}
	var body struct {
		Reason string `json:"reason"`
	}
	if err := c.BodyParser(&body); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "ข้อมูลไม่ถูกต้อง")
	}
	reason := strings.TrimSpace(body.Reason)
	if reason == "" {
		return fiber.NewError(fiber.StatusBadRequest, "กรุณาระบุเหตุผลที่ Reject")
	}
	if utf8.RuneCountInString(reason) > 500 {
		return fiber.NewError(fiber.StatusBadRequest, "เหตุผลยาวเกิน 500 ตัวอักษร")
	}
	ctx := context.Background()
	tx, err := h.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var no, name string
	var requester int64
	if err := tx.QueryRow(ctx, `SELECT m.memo_pd_no, m.requested_by FROM memo_pd m
		WHERE m.id = $2 AND m.status = 'APPROVED' AND `+memoPDScopeSQL("$1::bigint")+` FOR UPDATE`, claims.UserID, id).Scan(&no, &requester); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return fiber.NewError(fiber.StatusNotFound, "ไม่พบใบบันทึก Memo PD ที่อนุมัติแล้ว")
		}
		return err
	}
	if err := tx.QueryRow(ctx, `UPDATE memo_pd_item i SET rejected_at = now(), rejected_by = $3, reject_reason = $4
		WHERE i.id = $1 AND i.memo_pd_id = $2 AND i.rejected_at IS NULL
		  AND NOT EXISTS (SELECT 1 FROM purchase_request_line prl JOIN purchase_request pr ON pr.id = prl.pr_id
		                   WHERE prl.memo_pd_item_id = i.id AND pr.status <> 'CANCELLED' AND pr.deleted_at IS NULL)
		RETURNING i.mat_name`, itemID, id, claims.UserID, reason).Scan(&name); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return fiber.NewError(fiber.StatusConflict, "รายการนี้ถูก Reject แล้ว หรือถูกเปิด PR ไปแล้ว")
		}
		return err
	}
	if _, err := tx.Exec(ctx, `SELECT fn_push_notification($1::bigint, 'MEMO_PD_ITEM_REJECTED', 'รายการใน Memo PD ถูก Reject',
		$2::text, 'MEMO_PD', $3::bigint, $4::varchar, '/memo-pd/' || $3::bigint)`,
		requester, "ใบบันทึกขอซื้อ (Memo PD) "+no+" รายการ "+name+" : "+reason, id, no); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	return c.JSON(fiber.Map{"success": true, "message": "Reject รายการกลับไปหาผู้จัดการฝ่ายผลิตเรียบร้อย"})
}

// RemoveRejectedItem  DELETE /memo-pd/:id/items/:itemId — the creator (or ADMIN_CENTER) removes a rejected item.
func (h *MemoPDHandler) RemoveRejectedItem(c *fiber.Ctx) error {
	claims := middleware.GetClaims(c)
	if claims == nil {
		return fiber.NewError(fiber.StatusUnauthorized, "unauthorized")
	}
	id, err := strconv.ParseInt(c.Params("id"), 10, 64)
	itemID, err2 := strconv.ParseInt(c.Params("itemId"), 10, 64)
	if err != nil || err2 != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid id")
	}
	ctx := context.Background()
	tx, err := h.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var requester int64
	if err := tx.QueryRow(ctx, `SELECT requested_by FROM memo_pd WHERE id = $1 FOR UPDATE`, id).Scan(&requester); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return fiber.NewError(fiber.StatusNotFound, "ไม่พบใบบันทึก Memo PD")
		}
		return err
	}
	if requester != claims.UserID && !slices.Contains(claims.Roles, "ADMIN_CENTER") {
		return fiber.NewError(fiber.StatusForbidden, "นำรายการออกได้เฉพาะผู้จัดการที่จัดทำใบนี้")
	}
	tag, err := tx.Exec(ctx, `DELETE FROM memo_pd_item WHERE id = $1 AND memo_pd_id = $2 AND rejected_at IS NOT NULL`, itemID, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return fiber.NewError(fiber.StatusConflict, "นำออกได้เฉพาะรายการที่ถูก Reject")
	}
	// the bell rows go with the last rejected item
	if _, err := tx.Exec(ctx, `
		WITH gone AS (
			DELETE FROM notification WHERE type = 'MEMO_PD_ITEM_REJECTED' AND doc_type = 'MEMO_PD' AND doc_id = $1
			   AND NOT EXISTS (SELECT 1 FROM memo_pd_item WHERE memo_pd_id = $1 AND rejected_at IS NOT NULL)
			RETURNING id, user_id)
		SELECT pg_notify('erp_notification', json_build_object('action', 'remove', 'id', id, 'user_id', user_id)::text) FROM gone`, id); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE memo_pd SET updated_at = now(), updated_by = $2 WHERE id = $1`, id, claims.UserID); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	return c.JSON(fiber.Map{"success": true, "message": "นำรายการออกเรียบร้อย"})
}

// ForPR  GET /memo-pd/for-pr?search=&project_code= — approved Memo PD the caller may attach to a new PR
// (the "Production" tab of the Memo Reference panel on the PR page).
// PRLines — GET /memo-pd/:id/pr-lines : the item lines of an APPROVED Memo PD, for the PR create page to import
// (mat_code, name and unit come from the material master when the code exists there).
func (h *MemoPDHandler) PRLines(c *fiber.Ctx) error {
	claims := middleware.GetClaims(c)
	if claims == nil {
		return fiber.NewError(fiber.StatusUnauthorized, "unauthorized")
	}
	id, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid id")
	}
	rows, err := h.db.Query(context.Background(), `
		SELECT i.id, i.line_no, i.item_type, COALESCE(i.mat_code,''), COALESCE(i.mat_name,''), i.qty::float8, COALESCE(i.unit,''), i.reject_reason,
		       i.rejected_at IS NOT NULL
		  FROM memo_pd_item i
		  JOIN memo_pd m ON m.id = i.memo_pd_id
		 WHERE m.id = $2 AND m.status = 'APPROVED' AND `+memoPDScopeSQL("$1::bigint")+`
		 ORDER BY i.line_no`, claims.UserID, id)
	if err != nil {
		return err
	}
	defer rows.Close()
	type line struct {
		ID       int64   `json:"id"`
		LineNo   int     `json:"line_no"`
		ItemType string  `json:"item_type"`
		MatCode  string  `json:"mat_code"`
		MatName  string  `json:"mat_name"`
		Qty      float64 `json:"qty"`
		Unit     string  `json:"unit"`
		RejectReason *string `json:"reject_reason"`
		Rejected     bool    `json:"rejected"`
	}
	out := []line{}
	for rows.Next() {
		var l line
		if err := rows.Scan(&l.ID, &l.LineNo, &l.ItemType, &l.MatCode, &l.MatName, &l.Qty, &l.Unit, &l.RejectReason, &l.Rejected); err != nil {
			return err
		}
		out = append(out, l)
	}
	return c.JSON(fiber.Map{"success": true, "data": out})
}

func (h *MemoPDHandler) ForPR(c *fiber.Ctx) error {
	claims := middleware.GetClaims(c)
	if claims == nil {
		return fiber.NewError(fiber.StatusUnauthorized, "unauthorized")
	}
	project := strings.TrimSpace(c.Query("project_code"))
	search := strings.TrimSpace(c.Query("search"))
	rows, err := h.db.Query(context.Background(), `
		SELECT m.id, m.memo_pd_no, m.project_code, p.project_name, m.job_code, m.created_at, m.remark,
		       (SELECT COUNT(*) FROM memo_pd_item i WHERE i.memo_pd_id = m.id),
		       (SELECT COALESCE(NULLIF(u.full_name, ''), u.username) FROM users u WHERE u.id = m.requested_by),
		       (SELECT COUNT(*) FROM memo_pd_item i WHERE i.memo_pd_id = m.id AND i.rejected_at IS NOT NULL)
		  FROM memo_pd m
		  LEFT JOIN project p ON p.project_code = m.project_code
		 WHERE m.status = 'APPROVED' AND ($2 = '' OR m.project_code = $2)
			   -- hide a Memo PD once every item is on a live PR (not CANCELLED, not soft-deleted) ...
			   AND (EXISTS (SELECT 1 FROM memo_pd_item i WHERE i.memo_pd_id = m.id
			                      AND (i.rejected_at IS NOT NULL -- stays listed, waiting for the manager
			                       OR NOT EXISTS (SELECT 1 FROM purchase_request_line prl
			                                        JOIN purchase_request pr ON pr.id = prl.pr_id
			                                       WHERE prl.memo_pd_item_id = i.id AND pr.status <> 'CANCELLED' AND pr.deleted_at IS NULL
			                  ))))
			   -- ... or when a live PR references it without any item link (legacy whole-document link)
			   AND NOT EXISTS (SELECT 1 FROM purchase_request pr
			                    WHERE pr.memo_pd_id = m.id AND pr.status <> 'CANCELLED' AND pr.deleted_at IS NULL
			                      AND NOT EXISTS (SELECT 1 FROM purchase_request_line x WHERE x.pr_id = pr.id AND x.memo_pd_item_id IS NOT NULL))
		   AND ($3 = '' OR m.memo_pd_no ILIKE '%'||$3||'%' OR m.project_code ILIKE '%'||$3||'%' OR p.project_name ILIKE '%'||$3||'%')
		   AND `+memoPDScopeSQL("$1::bigint")+`
		 ORDER BY m.id DESC LIMIT 200`, claims.UserID, project, search)
	if err != nil {
		return err
	}
	defer rows.Close()
	type opt struct {
		ID          int64     `json:"id"`
		MemoPDNo    string    `json:"memo_pd_no"`
		ProjectCode string    `json:"project_code"`
		ProjectName *string   `json:"project_name"`
		JobCode     *string   `json:"job_code"`
		CreatedAt   time.Time `json:"created_at"`
		Remark      *string   `json:"remark"`
		ItemCount   int       `json:"item_count"`
		Requester   *string   `json:"requested_by_name"`
		Rejected    int       `json:"rejected_count"` // > 0: the whole document cannot be referenced until the manager acts
	}
	out := []opt{}
	for rows.Next() {
		var o opt
		if err := rows.Scan(&o.ID, &o.MemoPDNo, &o.ProjectCode, &o.ProjectName, &o.JobCode, &o.CreatedAt, &o.Remark, &o.ItemCount, &o.Requester, &o.Rejected); err != nil {
			return err
		}
		out = append(out, o)
	}
	return c.JSON(fiber.Map{"success": true, "data": out})
}

// ProductStatus  GET /memo-pd/product-status — menu "Product Status": one line per submitted Memo PD the caller may see.
// Start = approval date, finished = the day the Step 4 sheet was printed, department = the work groups picked on the items.
func (h *MemoPDHandler) ProductStatus(c *fiber.Ctx) error {
	claims := middleware.GetClaims(c)
	if claims == nil {
		return fiber.NewError(fiber.StatusUnauthorized, "unauthorized")
	}
	rows, err := h.db.Query(context.Background(), `
		SELECT m.id, m.memo_pd_no, m.project_code, p.project_name, m.job_ref, m.delivery_place,
		       COALESCE((SELECT array_agg(DISTINCT i.dept_code ORDER BY i.dept_code) FROM memo_pd_item i
		                  WHERE i.memo_pd_id = m.id AND i.dept_code IS NOT NULL), '{}')::text[],
		       m.created_at::date::text, m.approved_at::date::text, m.site_delivery_date::text, m.check_printed_at::date::text, m.remark
		FROM memo_pd m
		LEFT JOIN project p ON p.project_code = m.project_code
		WHERE m.status NOT IN ('DRAFT', 'CANCELLED') AND `+memoPDScopeSQL("$1::bigint")+`
		ORDER BY m.id DESC LIMIT 1000`, claims.UserID)
	if err != nil {
		return err
	}
	defer rows.Close()
	type row struct {
		ID           int64    `json:"id"`
		MemoPDNo     string   `json:"memo_pd_no"`
		ProjectCode  string   `json:"project_code"`
		ProjectName  *string  `json:"project_name"`
		JobRef       *string  `json:"job_ref"`
		Requester    *string  `json:"requester"` // "ผู้ขอผลิตชิ้นงาน"
		DeptCodes    []string `json:"dept_codes"`
		CreatedDate  string   `json:"created_date"`
		StartDate    *string  `json:"start_date"`
		DueDate      *string  `json:"due_date"`
		FinishedDate *string  `json:"finished_date"`
		Remark       *string  `json:"remark"`
	}
	list := []row{}
	for rows.Next() {
		var r row
		if err := rows.Scan(&r.ID, &r.MemoPDNo, &r.ProjectCode, &r.ProjectName, &r.JobRef, &r.Requester, &r.DeptCodes,
			&r.CreatedDate, &r.StartDate, &r.DueDate, &r.FinishedDate, &r.Remark); err != nil {
			return err
		}
		list = append(list, r)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	return c.JSON(fiber.Map{"success": true, "data": list})
}
