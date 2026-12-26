package handlers

import (
	"context"
	"log"
	"strconv"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
)

type costBudgetPOLine struct {
	POID        int64   `json:"po_id"`
	PONo        string  `json:"po_no"`
	ProjectCode string  `json:"project_code"`
	ProjectName *string `json:"project_name"`
	LineNo      int     `json:"line_no"`
	MatCode     *string `json:"mat_code"`
	ItemName    *string `json:"item_name"`
	Quantity    float64 `json:"quantity"`
	Unit        *string `json:"unit"`
	Remarks     *string `json:"remarks"`
	POStatus    string  `json:"po_status"`
	Amount      float64 `json:"amount"` // PO: qty_ordered * unit_price (reference); PC: amount - line_discount (ex-VAT)
	// ExpenseAmount (ยอดรายจ่าย) = this row's share of what the finance page has paid on its document (SAVED
	// contractor-log bills, before VAT / WHT, spread over the document's lines by value); a transfer row carries its
	// amount (cost moves with the transfer). SUM = the cost code's ac_cost on cost-budget-detail.
	ExpenseAmount float64 `json:"expense_amount"`
	SupplierName  *string `json:"supplier_name"`   // PO / WO supplier, petty cash: the shop of that line; null for a transfer
	CreatedByName *string `json:"created_by_name"` // username of whoever created the document
	Source      string  `json:"source"` // "PO", "WO" (approved work order), "PC" (petty cash) or "TR" (project transfer)
	// TR rows: po_id / po_no / po_status hold the movement id / TF doc_no / status, project_* is the OTHER
	// project of the transfer (the source for money coming in, the destination for money going out),
	// quantity and amount are negative when the goods leave this project.
	UpdatedAt      *time.Time `json:"updated_at"`                 // last update of the document
	UpdatedByName  *string    `json:"updated_by_name"`            // who made that update (full name, else username)
	CreatedAt      *time.Time `json:"created_at"`                 // when the document (PO / petty cash / transfer) was created
	DocProjectCode *string    `json:"doc_project_code,omitempty"` // project that owns the TR document (for its detail route)
}

// CostBudgetPOLines godoc
// @Summary      Cost Budget — PO and petty cash lines charged to one cost code of a project
// @Description  Rows behind the Pu.Cost figure of one ITEM row of GET /po/{projectCode}/cost-budget-detail. Filtered by ids only (project_code + cost_subgroup_id, never the displayed cost code) with EXACTLY the Pu rule: po.deleted_at IS NULL, po.status NOT IN (DRAFT, REJECTED, CANCELLED), line status <> CANCELLED. So SUM(amount) = the row's pu_cost. quantity = qty_ordered; amount = qty_ordered * unit_price (reference only). item_name = material name + spec, falling back to the line description (same as the purchases drill-down). unit = material_code unit. Ordered by po_no, line_no; not paginated (one cost code in one project). 404 when the cost code is not an ITEM of this project's budget page (no budget row, no PO line and no APPROVED petty cash line).
// @Description  Every row has source: "PO" (the rows above) or "PC" — APPROVED petty cash lines (header status APPROVED, the LINE's project_code = this project, cost_subgroup_id = this cost code) mapped as: po_id = petty cash header id, po_no = petty cash document number (PC-YYYYMM-NNNN), po_status = petty cash status, item_name = line description else material name + spec, quantity = line qty, amount = amount - line_discount (EX-VAT/ex-WHT; spent_amount in GET /master/projects uses line_net, VAT-inclusive). The PC amounts sum to the row's pc_cost on cost-budget-detail; PO amounts stay qty_ordered * unit_price as before. costSubgroupId may be the literal "none": returns only the PC rows of the project with no cost code (the unassigned row), 404 if there are none. Order: PO rows first, then PC, each by document number, line_no.
// @Tags         Purchase Order
// @Security     BearerAuth
// @Produce      json
// @Param        projectCode      path  string  true  "Project code"
// @Param        costSubgroupId   path  string  true  "cost_subgroup.id, or none for petty cash lines without a cost code"
// @Success      200  {object}  fiber.Map
// @Failure      400  {object}  fiber.Map
// @Failure      404  {object}  fiber.Map
// @Router       /po/cost-budget/{projectCode}/cost-codes/{costSubgroupId}/po-lines [get]
func (h *POHandler) CostBudgetPOLines(c *fiber.Ctx) error {
	projectCode := strings.TrimSpace(c.Params("projectCode"))
	if projectCode == "" {
		return fiber.NewError(fiber.StatusBadRequest, "กรุณาระบุรหัสโครงการ")
	}
	if err := requireProjectAccess(c, h.db, projectCode); err != nil {
		return err
	}
	// nil = the "none" row: petty cash lines of the project that carry no cost code.
	var subgroupID *int64
	if raw := strings.TrimSpace(c.Params("costSubgroupId")); !strings.EqualFold(raw, "none") {
		id, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || id <= 0 {
			return fiber.NewError(fiber.StatusBadRequest, "รหัสต้นทุนไม่ถูกต้อง")
		}
		subgroupID = &id
	}
	ctx := context.Background()
	const loadErr = "ไม่สามารถโหลดรายการ PO ได้ กรุณาลองใหม่อีกครั้ง"

	// The cost code must be an ITEM row of this project's page: a non-Head, non-Major subgroup that has a
	// project_cost_budget row, a counted PO line or an APPROVED petty cash line (the "keys" set of
	// CostBudgetDetail). "none" belongs when the project has an APPROVED petty cash line with no cost code.
	var belongs bool
	var err error
	if subgroupID == nil {
		err = h.db.QueryRow(ctx, `
			SELECT EXISTS (
				SELECT 1 FROM petty_cash_requisition_line l
				JOIN petty_cash_requisition h ON h.id = l.pc_id
				WHERE h.status = 'APPROVED' AND l.project_code = $1 AND l.cost_subgroup_id IS NULL)`,
			projectCode).Scan(&belongs)
	} else {
		err = h.db.QueryRow(ctx, `
			SELECT EXISTS (
				SELECT 1 FROM cost_subgroup cs
				WHERE cs.id = $2 AND NOT cs.is_head AND NOT cs.is_major
				  AND (EXISTS (SELECT 1 FROM project_cost_budget b
				               JOIN project p ON p.id = b.project_id
				               WHERE p.project_code = $1 AND b.cost_subgroup_id = cs.id)
				    OR EXISTS (SELECT 1 FROM purchase_order_line pol
				               JOIN purchase_order po ON po.id = pol.po_id
				               WHERE po.project_code = $1 AND pol.cost_subgroup_id = cs.id
				                 AND po.deleted_at IS NULL
				                 AND po.status NOT IN ('DRAFT','REJECTED','CANCELLED')
				                 AND pol.status <> 'CANCELLED')
				    OR EXISTS (SELECT 1 FROM petty_cash_requisition_line l
				               JOIN petty_cash_requisition h ON h.id = l.pc_id
				               WHERE h.status = 'APPROVED' AND l.project_code = $1
				                 AND l.cost_subgroup_id = cs.id)
				    OR EXISTS (SELECT 1 FROM ic_project_movement_line l
				               JOIN ic_project_movement m ON m.id = l.movement_id
				               WHERE m.doc_type = 'TRANSFER' AND m.status = 'POSTED'
				                 AND ((l.to_project_code = $1 AND l.to_cost_subgroup_id = cs.id)
				                   OR (m.project_code = $1 AND l.cost_subgroup_id = cs.id)))
				    OR EXISTS (SELECT 1 FROM work_order_line wol
				               JOIN work_order wo ON wo.id = wol.wo_id AND wo.project_code = $1 AND wo.status = 'APPROVED'
				               `+woLineCostSubgroupJoin()+`
				               WHERE wom.cost_subgroup_id = cs.id)))`,
			projectCode, *subgroupID).Scan(&belongs)
	}
	if err != nil {
		log.Printf("cost-budget po-lines belongs project=%s sub=%v: %v", projectCode, subgroupID, err)
		return fiber.NewError(fiber.StatusInternalServerError, loadErr)
	}
	if !belongs {
		return fiber.NewError(fiber.StatusNotFound, "ไม่พบรหัสต้นทุนในโครงการนี้")
	}

	// PO rows (none when $2 is NULL: PO lines without a cost code are not on the page) UNION ALL petty cash
	// rows, one query. src_ord keeps PO first.
	rows, err := h.db.Query(ctx, `
		SELECT x.po_id, x.po_no, x.project_code, x.project_name, x.line_no, x.mat_code, x.item_name,
		       x.quantity, x.unit, x.remarks, x.po_status, x.amount, x.source, x.doc_project_code, x.created_at, x.updated_at, x.updated_by_name, x.expense, x.supplier_name, x.created_by_name
		FROM (
			SELECT 0 AS src_ord, 'PO' AS source, NULL::text AS doc_project_code, po.id AS po_id, po.po_no, po.project_code, pj.project_name, pol.line_no, pol.mat_code,
			       COALESCE(
			           NULLIF(TRIM(CONCAT_WS(' ', mn.mat_name, ss.spec_description)), ''),
			           NULLIF(TRIM(pol.description), '')
			       ) AS item_name,
			       pol.qty_ordered::float8 AS quantity, un.unit_name AS unit, COALESCE(NULLIF(TRIM(pol.remarks), ''), NULLIF(TRIM(po.remarks), '')) AS remarks,
			       po.status AS po_status,
			       (pol.qty_ordered * pol.unit_price)::float8 AS amount,
			       po.created_at AS created_at, po.updated_at AS updated_at,
			       COALESCE(NULLIF(TRIM(uu.full_name), ''), uu.username) AS updated_by_name,
			       (CASE WHEN COALESCE(pt.tw, 0) > 0
			            THEN COALESCE(pw.w, 0) * COALESCE((SELECT SUM(bl.amount * `+billSignSQL+`) FROM wo_contractor_log lg JOIN wo_contractor_log_bill b ON b.log_id = lg.id AND b.status = 'SAVED' JOIN wo_contractor_log_bill_line bl ON bl.bill_id = b.id AND bl.line_code IN ('ADV', 'PROGRESS', 'ADV_DEDUCT', 'RETENTION') WHERE lg.po_id = po.id), 0) / pt.tw
			       WHEN COALESCE((SELECT SUM(l2.qty_received * l2.unit_price) FROM purchase_order_line l2 WHERE l2.po_id = po.id AND l2.status <> 'CANCELLED'), 0) > 0
			            THEN pol.qty_received * pol.unit_price * COALESCE((SELECT SUM(bl.amount * `+billSignSQL+`) FROM wo_contractor_log lg JOIN wo_contractor_log_bill b ON b.log_id = lg.id AND b.status = 'SAVED' JOIN wo_contractor_log_bill_line bl ON bl.bill_id = b.id AND bl.line_code IN ('ADV', 'PROGRESS', 'ADV_DEDUCT', 'RETENTION') WHERE lg.po_id = po.id), 0) / (SELECT SUM(l2.qty_received * l2.unit_price) FROM purchase_order_line l2 WHERE l2.po_id = po.id AND l2.status <> 'CANCELLED')
			            ELSE pol.qty_ordered * pol.unit_price * COALESCE((SELECT SUM(bl.amount * `+billSignSQL+`) FROM wo_contractor_log lg JOIN wo_contractor_log_bill b ON b.log_id = lg.id AND b.status = 'SAVED' JOIN wo_contractor_log_bill_line bl ON bl.bill_id = b.id AND bl.line_code IN ('ADV', 'PROGRESS', 'ADV_DEDUCT', 'RETENTION') WHERE lg.po_id = po.id), 0) / NULLIF((SELECT SUM(l2.qty_ordered * l2.unit_price) FROM purchase_order_line l2 WHERE l2.po_id = po.id AND l2.status <> 'CANCELLED'), 0) END)::float8 AS expense,
			       NULLIF(TRIM(sup.supplier_name), '') AS supplier_name, cu.username AS created_by_name
			FROM purchase_order_line pol
			JOIN purchase_order po ON po.id = pol.po_id
			LEFT JOIN (`+poPaidLineWeightSQL+`) pw ON pw.po_line_id = pol.id
			LEFT JOIN (SELECT pf.po_id, SUM(pf.w) AS tw FROM (`+poPaidLineWeightSQL+`) pf GROUP BY pf.po_id) pt ON pt.po_id = po.id
			LEFT JOIN project pj ON pj.project_code = po.project_code
			LEFT JOIN users uu ON uu.id = COALESCE(po.updated_by, po.created_by)
			LEFT JOIN users cu ON cu.id = po.created_by
			LEFT JOIN supplier sup ON sup.id = po.supplier_id
			LEFT JOIN material_code mc ON mc.mat_code = pol.mat_code
			LEFT JOIN mat_name mn ON mn.id = mc.mat_name_id
			LEFT JOIN spec_size ss ON ss.id = mc.spec_id
			LEFT JOIN unit un ON un.id = mc.unit_id
			WHERE po.project_code = $1 AND pol.cost_subgroup_id = $2::bigint
			  AND po.deleted_at IS NULL
			  AND po.status NOT IN ('DRAFT','REJECTED','CANCELLED')
			  AND pol.status <> 'CANCELLED'
			UNION ALL
			-- APPROVED work orders of this project whose line is charged to this cost code.
			SELECT 1, 'WO', NULL::text, wo.id, wo.wo_no, wo.project_code, pj.project_name, wol.sort_order, NULL::text,
			       NULLIF(TRIM(wol.description), ''),
			       wol.qty::float8, NULL::text, COALESCE(NULLIF(TRIM(wol.remarks), ''), NULLIF(TRIM(wo.remarks), '')),
			       wo.status,
			       (wol.qty * wol.unit_price)::float8,
			       wo.created_at, wo.updated_at,
			       COALESCE(NULLIF(TRIM(uu.full_name), ''), uu.username),
			       (wol.qty * wol.unit_price * COALESCE((SELECT SUM(bl.amount * `+billSignSQL+`) FROM wo_contractor_log lg JOIN wo_contractor_log_bill b ON b.log_id = lg.id AND b.status = 'SAVED' JOIN wo_contractor_log_bill_line bl ON bl.bill_id = b.id AND bl.line_code IN ('ADV', 'PROGRESS', 'ADV_DEDUCT', 'RETENTION') WHERE lg.wo_id = wo.id), 0) / NULLIF((SELECT SUM(l2.qty * l2.unit_price) FROM work_order_line l2 WHERE l2.wo_id = wo.id), 0))::float8,
			       COALESCE(NULLIF(TRIM(wo.supplier_name), ''), sup.supplier_name), cu.username
			FROM work_order_line wol
			JOIN work_order wo ON wo.id = wol.wo_id AND wo.project_code = $1 AND wo.status = 'APPROVED'
			`+woLineCostSubgroupJoin()+`
			LEFT JOIN project pj ON pj.project_code = wo.project_code
			LEFT JOIN users uu ON uu.id = COALESCE(wo.updated_by, wo.created_by)
			LEFT JOIN users cu ON cu.id = wo.created_by
			LEFT JOIN supplier sup ON sup.id = wo.supplier_id
			WHERE wom.cost_subgroup_id = $2::bigint
			UNION ALL
			SELECT 2, 'PC', NULL::text, h.id, h.pc_no, l.project_code, pj.project_name, l.line_no, l.mat_code,
			       COALESCE(
			           NULLIF(TRIM(l.description), ''),
			           NULLIF(TRIM(CONCAT_WS(' ', mn.mat_name, ss.spec_description)), '')
			       ),
			       l.qty::float8, un.unit_name, COALESCE(NULLIF(TRIM(l.remarks), ''), NULLIF(TRIM(h.remarks), '')),
			       h.status,
			       `+pcExVatSQL+`::float8,
			       h.created_at, h.updated_at,
			       COALESCE(NULLIF(TRIM(uu.full_name), ''), uu.username),
			       ((`+pcExVatSQL+`) * COALESCE((SELECT SUM(bl.amount * `+billSignSQL+`) FROM wo_contractor_log lg JOIN wo_contractor_log_bill b ON b.log_id = lg.id AND b.status = 'SAVED' JOIN wo_contractor_log_bill_line bl ON bl.bill_id = b.id AND bl.line_code IN ('ADV', 'PROGRESS', 'ADV_DEDUCT', 'RETENTION') WHERE lg.pc_id = h.id), 0) / NULLIF((SELECT SUM(`+pcExVatSQL+`) FROM petty_cash_requisition_line l WHERE l.pc_id = h.id), 0))::float8,
			       COALESCE(NULLIF(TRIM(l.supplier_name), ''), sup.supplier_name), cu.username
			FROM petty_cash_requisition_line l
			JOIN petty_cash_requisition h ON h.id = l.pc_id
			LEFT JOIN users uu ON uu.id = COALESCE(h.updated_by, h.created_by)
			LEFT JOIN users cu ON cu.id = h.created_by
			LEFT JOIN supplier sup ON sup.id = l.supplier_id
			LEFT JOIN project pj ON pj.project_code = l.project_code
			LEFT JOIN material_code mc ON mc.mat_code = l.mat_code
			LEFT JOIN mat_name mn ON mn.id = mc.mat_name_id
			LEFT JOIN spec_size ss ON ss.id = mc.spec_id
			LEFT JOIN unit un ON un.id = mc.unit_id
			WHERE h.status = 'APPROVED' AND l.project_code = $1
			  AND ((l.cost_subgroup_id IS NULL AND $2::bigint IS NULL) OR l.cost_subgroup_id = $2::bigint)
			  AND `+pcNotFromPOSQL("l.id")+`
			UNION ALL
			-- Project transfers (POSTED) booked on this cost code. Coming in: counterpart = the source project;
			-- going out: counterpart = the destination project, quantity / amount negative.
			SELECT 3, 'TR', m.project_code, m.id, m.doc_no,
			       CASE WHEN l.to_project_code = $1 THEN m.project_code ELSE l.to_project_code END,
			       CASE WHEN l.to_project_code = $1 THEN sp.project_name ELSE dp.project_name END,
			       l.line_no, l.mat_code,
			       NULLIF(TRIM(CONCAT_WS(' ', NULLIF(TRIM(mn.mat_name), ''), NULLIF(TRIM(ss.spec_description), ''), NULLIF(REGEXP_REPLACE(TRIM(br.brand_name), '^-+$', ''), ''))), ''),
			       (CASE WHEN l.to_project_code = $1 THEN l.qty ELSE -l.qty END)::float8, un.unit_name,
			       NULLIF(TRIM(COALESCE(l.remarks, m.remarks)), ''), m.status,
			       (CASE WHEN l.to_project_code = $1 THEN l.qty ELSE -l.qty END * COALESCE(t.unit_cost, 0))::float8,
			       m.created_at, m.updated_at,
			       COALESCE(NULLIF(TRIM(uu.full_name), ''), uu.username),
			       (CASE WHEN l.to_project_code = $1 THEN l.qty ELSE -l.qty END * COALESCE(t.unit_cost, 0))::float8,
			       NULL::text, cu.username
			FROM ic_project_movement_line l
			JOIN ic_project_movement m ON m.id = l.movement_id AND m.doc_type = 'TRANSFER' AND m.status = 'POSTED'
			JOIN material_code mc ON mc.mat_code = l.mat_code
			LEFT JOIN users uu ON uu.id = COALESCE(m.updated_by, m.created_by)
			LEFT JOIN users cu ON cu.id = m.created_by
			LEFT JOIN project sp ON sp.project_code = m.project_code
			LEFT JOIN project dp ON dp.project_code = l.to_project_code
			LEFT JOIN mat_name mn ON mn.id = mc.mat_name_id
			LEFT JOIN spec_size ss ON ss.id = mc.spec_id
			LEFT JOIN brand br ON br.id = mc.brand_id
			LEFT JOIN unit un ON un.id = mc.unit_id
			LEFT JOIN LATERAL (SELECT unit_cost FROM ic_project_cost_item_transaction
			                    WHERE movement_line_id = l.id ORDER BY id LIMIT 1) t ON true
			WHERE $2::bigint IS NOT NULL
			  AND ((l.to_project_code = $1 AND l.to_cost_subgroup_id = $2::bigint)
			    OR (m.project_code = $1 AND COALESCE(NULLIF(l.cost_subgroup_id, 0), mc.cost_subgroup_id) = $2::bigint))
		) x
		ORDER BY x.src_ord, x.po_no, x.line_no`, projectCode, subgroupID)
	if err != nil {
		log.Printf("cost-budget po-lines query project=%s sub=%v: %v", projectCode, subgroupID, err)
		return fiber.NewError(fiber.StatusInternalServerError, loadErr)
	}
	defer rows.Close()

	out := []costBudgetPOLine{}
	for rows.Next() {
		var l costBudgetPOLine
		if err := rows.Scan(&l.POID, &l.PONo, &l.ProjectCode, &l.ProjectName, &l.LineNo, &l.MatCode, &l.ItemName,
			&l.Quantity, &l.Unit, &l.Remarks, &l.POStatus, &l.Amount, &l.Source, &l.DocProjectCode, &l.CreatedAt, &l.UpdatedAt, &l.UpdatedByName, &l.ExpenseAmount, &l.SupplierName, &l.CreatedByName); err != nil {
			log.Printf("cost-budget po-lines scan: %v", err)
			return fiber.NewError(fiber.StatusInternalServerError, loadErr)
		}
		out = append(out, l)
	}
	if err := rows.Err(); err != nil {
		log.Printf("cost-budget po-lines rows: %v", err)
		return fiber.NewError(fiber.StatusInternalServerError, loadErr)
	}
	return c.JSON(fiber.Map{"success": true, "data": out})
}

// poPaidLineWeightSQL: per PO line, the value (qty x unit price) of the goods that arrived under the IC receive documents
// whose invoice no. (tax invoice, else temporary delivery note) sits on a SAVED AP bill of that PO. A PO's payments are
// charged to its lines by this weight, so paying the invoice of the first delivery lands on the lines of that delivery.
const poPaidLineWeightSQL = `SELECT d.po_id, x.po_line_id, SUM(x.w)::float8 AS w FROM (
		SELECT t.receive_document_id AS doc_id, t.po_line_id, t.qty * pol.unit_price AS w
		FROM ic_project_receipt_pool_transaction t
		JOIN purchase_order_line pol ON pol.id = t.po_line_id
		WHERE t.txn_type = 'RECEIVE' AND t.qty > 0 AND t.receive_document_id IS NOT NULL
		UNION ALL
		SELECT st.receive_document_id, pol.id, st.qty * pol.unit_price
		FROM stock_transaction st
		JOIN stock_item si ON si.id = st.item_id
		JOIN ic_po_receive_document d2 ON d2.id = st.receive_document_id
		JOIN purchase_order_line pol ON pol.po_id = d2.po_id AND pol.mat_code = si.mat_code
		WHERE st.txn_type = 'IN' AND st.receive_document_id IS NOT NULL
	) x
	JOIN ic_po_receive_document d ON d.id = x.doc_id
	WHERE EXISTS (SELECT 1 FROM wo_contractor_log lg
	              JOIN wo_contractor_log_bill b ON b.log_id = lg.id AND b.status = 'SAVED'
	              JOIN wo_contractor_log_bill_invoice i ON i.bill_id = b.id
	              WHERE lg.po_id = d.po_id AND i.invoice_no = COALESCE(NULLIF(d.tax_invoice_no, ''), d.temp_delivery_no))
	GROUP BY d.po_id, x.po_line_id`
