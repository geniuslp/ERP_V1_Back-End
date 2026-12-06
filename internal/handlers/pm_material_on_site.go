package handlers

import (
	"context"
	"strings"

	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5/pgxpool"
)

// PMMaterialOnSiteHandler — PM > 2.1 Material on Site (Material Delivery Tracking).
// Qty Order = purchase_order_line.qty_ordered, Qty Shipped (IC) = purchase_order_line.qty_received (written by IC
// receiving); only the On-site date and the delivery status are stored here.
type PMMaterialOnSiteHandler struct{ db *pgxpool.Pool }

func NewPMMaterialOnSiteHandler(db *pgxpool.Pool) *PMMaterialOnSiteHandler {
	return &PMMaterialOnSiteHandler{db: db}
}

const mdtDefaultTopic = "MATERIAL_DELIVERY_TRACKING"

func mdtTopic(v string) (string, bool) {
	switch v {
	case "":
		return mdtDefaultTopic, true
	case mdtDefaultTopic, "TEST_COMMISSIONING":
		return v, true
	}
	return "", false
}

// List — GET /pm/material-on-site?topic=&project_code=&job_code=&year=
func (h *PMMaterialOnSiteHandler) List(c *fiber.Ctx) error {
	topic, ok := mdtTopic(c.Query("topic"))
	if !ok {
		return c.Status(400).JSON(fiber.Map{"success": false, "message": "topic ไม่ถูกต้อง"})
	}
	rows, err := h.db.Query(context.Background(), `
		SELECT t.id, t.topic, t.project_code, pj.project_name, t.job_code, t.po_id, po.po_no, t.po_line_id,
		       pol.mat_code,
		       COALESCE(NULLIF(TRIM(CONCAT_WS(' ', NULLIF(TRIM(mn.mat_name), ''), NULLIF(TRIM(sp.spec_description), ''))), ''), NULLIF(TRIM(pol.description), ''), pol.mat_code) AS description,
		       pol.qty_ordered, pol.qty_received, to_char(t.onsite_date, 'YYYY-MM-DD'), t.delivery_status
		FROM material_delivery_tracking t
		JOIN purchase_order      po  ON po.id  = t.po_id
		JOIN purchase_order_line pol ON pol.id = t.po_line_id
		LEFT JOIN project        pj  ON pj.project_code = t.project_code
		LEFT JOIN material_code  mc  ON mc.mat_code = pol.mat_code
		LEFT JOIN mat_name       mn  ON mn.id = mc.mat_name_id
		LEFT JOIN spec_size      sp  ON sp.id = mc.spec_id
		WHERE t.topic = $1
		  AND ($2 = '' OR t.project_code = $2)
		  AND ($3 = '' OR t.job_code = $3)
		  AND ($4 = '' OR EXTRACT(YEAR FROM t.onsite_date)::text = $4)
		  AND `+projectRelatedScopeSQL("$5", "t.project_code")+`
		ORDER BY t.onsite_date NULLS LAST, t.id`,
		topic, c.Query("project_code"), c.Query("job_code"), c.Query("year"), searchUserID(c))
	if err != nil {
		return err
	}
	defer rows.Close()
	out := []fiber.Map{}
	for rows.Next() {
		var id, poID, lineID int64
		var topicV, projectCode, poNo, matCode, desc, status string
		var projectName, jobCode, onsite *string
		var qOrd, qRec float64
		if err := rows.Scan(&id, &topicV, &projectCode, &projectName, &jobCode, &poID, &poNo, &lineID,
			&matCode, &desc, &qOrd, &qRec, &onsite, &status); err != nil {
			return err
		}
		out = append(out, fiber.Map{
			"id": id, "topic": topicV, "project_code": projectCode, "project_name": projectName, "job_code": jobCode,
			"po_id": poID, "po_no": poNo, "po_line_id": lineID, "mat_code": matCode, "description": desc,
			"qty_ordered": qOrd, "qty_shipped": qRec, "onsite_date": onsite, "delivery_status": status,
		})
	}
	return c.JSON(fiber.Map{"success": true, "data": out})
}

// POOptions — GET /pm/material-on-site/pos?project_code=&job_code= : approved POs of the project (and job).
func (h *PMMaterialOnSiteHandler) POOptions(c *fiber.Ctx) error {
	project := strings.TrimSpace(c.Query("project_code"))
	if project == "" {
		return c.JSON(fiber.Map{"success": true, "data": []fiber.Map{}})
	}
	rows, err := h.db.Query(context.Background(), `
		SELECT po.id, po.po_no, po.job_code
		FROM purchase_order po
		WHERE po.project_code = $1 AND ($2 = '' OR po.job_code = $2)
		  AND po.status IN ('APPROVED','PENDING_REAPPROVAL') AND po.deleted_at IS NULL
		  AND `+projectRelatedScopeSQL("$3", "po.project_code")+`
		ORDER BY po.po_date DESC, po.id DESC`, project, c.Query("job_code"), searchUserID(c))
	if err != nil {
		return err
	}
	defer rows.Close()
	out := []fiber.Map{}
	for rows.Next() {
		var id int64
		var poNo string
		var job *string
		if err := rows.Scan(&id, &poNo, &job); err != nil {
			return err
		}
		out = append(out, fiber.Map{"id": id, "po_no": poNo, "job_code": job})
	}
	return c.JSON(fiber.Map{"success": true, "data": out})
}

// POLines — GET /pm/material-on-site/pos/:poId/lines?topic= : lines of that PO, flagged when already tracked.
func (h *PMMaterialOnSiteHandler) POLines(c *fiber.Ctx) error {
	topic, ok := mdtTopic(c.Query("topic"))
	if !ok {
		return c.Status(400).JSON(fiber.Map{"success": false, "message": "topic ไม่ถูกต้อง"})
	}
	rows, err := h.db.Query(context.Background(), `
		SELECT pol.id, pol.line_no, pol.mat_code,
		       COALESCE(NULLIF(TRIM(CONCAT_WS(' ', NULLIF(TRIM(mn.mat_name), ''), NULLIF(TRIM(sp.spec_description), ''))), ''), NULLIF(TRIM(pol.description), ''), pol.mat_code),
		       pol.qty_ordered, pol.qty_received,
		       EXISTS (SELECT 1 FROM material_delivery_tracking t WHERE t.topic = $2 AND t.po_line_id = pol.id)
		FROM purchase_order_line pol
		LEFT JOIN material_code mc ON mc.mat_code = pol.mat_code
		LEFT JOIN mat_name      mn ON mn.id = mc.mat_name_id
		LEFT JOIN spec_size     sp ON sp.id = mc.spec_id
		WHERE pol.po_id = $1 AND COALESCE(pol.status, '') <> 'CANCELLED'
		ORDER BY pol.line_no, pol.id`, c.Params("poId"), topic)
	if err != nil {
		return err
	}
	defer rows.Close()
	out := []fiber.Map{}
	for rows.Next() {
		var id int64
		var lineNo *int
		var matCode, desc string
		var qOrd, qRec float64
		var tracked bool
		if err := rows.Scan(&id, &lineNo, &matCode, &desc, &qOrd, &qRec, &tracked); err != nil {
			return err
		}
		out = append(out, fiber.Map{"po_line_id": id, "line_no": lineNo, "mat_code": matCode, "description": desc,
			"qty_ordered": qOrd, "qty_shipped": qRec, "tracked": tracked})
	}
	return c.JSON(fiber.Map{"success": true, "data": out})
}

type mdtBody struct {
	Topic          string  `json:"topic"`
	POLineID       int64   `json:"po_line_id"`
	POLineIDs      []int64 `json:"po_line_ids"` // several lines of one PO at once (the Add Item dialog); POLineID is the single-line form
	OnsiteDate     *string `json:"onsite_date"`
	DeliveryStatus string  `json:"delivery_status"`
}

func mdtStatus(v string) (string, bool) {
	switch v {
	case "":
		return "IN_TRANSIT", true
	case "IN_TRANSIT", "DELIVERED":
		return v, true
	}
	return "", false
}

func nullDate(p *string) any {
	if p == nil || strings.TrimSpace(*p) == "" {
		return nil
	}
	return strings.TrimSpace(*p)
}

// Create — POST /pm/material-on-site : one or several PO lines (po_line_ids, or po_line_id for one). Project / job / PO
// come from each line's PO. Lines already tracked under the topic are skipped; 409 only when nothing was added.
func (h *PMMaterialOnSiteHandler) Create(c *fiber.Ctx) error {
	var b mdtBody
	if err := c.BodyParser(&b); err != nil {
		return c.Status(400).JSON(fiber.Map{"success": false, "message": "ข้อมูลไม่ถูกต้อง"})
	}
	ids := b.POLineIDs
	if b.POLineID != 0 {
		ids = append(ids, b.POLineID)
	}
	if len(ids) == 0 {
		return c.Status(400).JSON(fiber.Map{"success": false, "message": "กรุณาเลือกรายการวัสดุ"})
	}
	topic, ok1 := mdtTopic(b.Topic)
	status, ok2 := mdtStatus(b.DeliveryStatus)
	if !ok1 || !ok2 {
		return c.Status(400).JSON(fiber.Map{"success": false, "message": "topic หรือสถานะไม่ถูกต้อง"})
	}
	tag, err := h.db.Exec(context.Background(), `
		INSERT INTO material_delivery_tracking (topic, project_code, job_code, po_id, po_line_id, onsite_date, delivery_status, created_by, updated_by)
		SELECT $1, po.project_code, po.job_code, po.id, pol.id, $3::date, $4, $5, $5
		FROM purchase_order_line pol JOIN purchase_order po ON po.id = pol.po_id
		WHERE pol.id = ANY($2::bigint[]) AND po.project_code IS NOT NULL AND `+projectRelatedScopeSQL("$5", "po.project_code")+`
		ON CONFLICT (topic, po_line_id) DO NOTHING`, topic, ids, nullDate(b.OnsiteDate), status, searchUserID(c))
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return c.Status(409).JSON(fiber.Map{"success": false, "message": "รายการที่เลือกถูกเพิ่มแล้ว หรือ PO ไม่มีโครงการ/ไม่มีสิทธิ์ในโครงการ"})
	}
	return c.Status(201).JSON(fiber.Map{"success": true, "data": fiber.Map{"added": tag.RowsAffected()}})
}

// Update — PUT /pm/material-on-site/:id : only the On-site date and the delivery status are editable.
func (h *PMMaterialOnSiteHandler) Update(c *fiber.Ctx) error {
	var b mdtBody
	if err := c.BodyParser(&b); err != nil {
		return c.Status(400).JSON(fiber.Map{"success": false, "message": "ข้อมูลไม่ถูกต้อง"})
	}
	status, ok := mdtStatus(b.DeliveryStatus)
	if !ok {
		return c.Status(400).JSON(fiber.Map{"success": false, "message": "สถานะไม่ถูกต้อง"})
	}
	tag, err := h.db.Exec(context.Background(), `
		UPDATE material_delivery_tracking SET onsite_date = $2::date, delivery_status = $3, updated_by = $4, updated_at = now()
		WHERE id = $1 AND `+projectRelatedScopeSQL("$4", "project_code"),
		c.Params("id"), nullDate(b.OnsiteDate), status, searchUserID(c))
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return c.Status(404).JSON(fiber.Map{"success": false, "message": "ไม่พบรายการ"})
	}
	return c.JSON(fiber.Map{"success": true})
}

// Delete — DELETE /pm/material-on-site/:id
func (h *PMMaterialOnSiteHandler) Delete(c *fiber.Ctx) error {
	tag, err := h.db.Exec(context.Background(), `
		DELETE FROM material_delivery_tracking WHERE id = $1 AND `+projectRelatedScopeSQL("$2", "project_code"),
		c.Params("id"), searchUserID(c))
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return c.Status(404).JSON(fiber.Map{"success": false, "message": "ไม่พบรายการ"})
	}
	return c.JSON(fiber.Map{"success": true})
}
