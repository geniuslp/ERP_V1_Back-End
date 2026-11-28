package handlers

import (
	"context"
	"fmt"
	"strings"

	"github.com/gofiber/fiber/v2"
)

// woReportLineJobSQL: the job of a WO line = job of the cost subgroup its cost code matches (alias wcs), mapped to the
// current job codes; NULL when the code matches nothing or is an overhead code.
const woReportLineJobSQL = `(CASE
	WHEN wcs.subject_code IS NULL OR wcs.subject_code = 'OH' THEN NULL
	ELSE (CASE wcs.subject_code || wcs.job_code
		WHEN 'MP' THEN 'MS' WHEN 'ME' THEN 'EE' WHEN 'MS' THEN 'SN' WHEN 'MF' THEN 'FF'
		WHEN 'MG' THEN 'GS' WHEN 'MH' THEN 'AC' WHEN 'MC' THEN 'CS' WHEN 'MA' THEN 'AR'
		ELSE wcs.subject_code || wcs.job_code END)
END)`

// woGroups returns the work orders matching the same filters as the PO part of the report (project, supplier, job,
// date range): one group per WO (any status, like the PO history) with all its lines. A WO line stores the combined
// cost code text, so its job is rebuilt from the cost subgroup that text matches. A WO has no delivery place.
func (h *POReportHandler) woGroups(c *fiber.Ctx, allProjects bool) ([]*poReportGroup, error) {
	where := []string{"TRUE"}
	args := []any{}
	add := func(cond string, v any) {
		args = append(args, v)
		where = append(where, strings.Replace(cond, "?", fmt.Sprintf("$%d", len(args)), 1))
	}
	if v := strings.TrimSpace(c.Query("project_code")); v != "" && !allProjects {
		add("wo.project_code = ?", v)
	}
	if v := strings.TrimSpace(c.Query("supplier_id")); v != "" {
		add("wo.supplier_id = ?::bigint", v)
	}
	if v := strings.TrimSpace(c.Query("job_code")); v != "" {
		add(woReportLineJobSQL+" = ?", v)
	}
	if v := strings.TrimSpace(c.Query("date_from")); v != "" {
		add("wo.wo_date >= ?::date", v)
	}
	if v := strings.TrimSpace(c.Query("date_to")); v != "" {
		add("wo.wo_date <= ?::date", v)
	}

	rows, err := h.db.Query(context.Background(), `
		SELECT wo.id, wo.wo_no, to_char(wo.wo_date, 'YYYY-MM-DD'), wo.status, wo.supplier_name, wo.project_code,
		       COALESCE(p.project_name, wo.project_name_text),
		       wol.sort_order, `+woReportLineJobSQL+`, wol.cost_code, COALESCE(wol.description, ''),
		       COALESCE(wol.qty, 0)::float8, wol.unit, COALESCE(wol.unit_price, 0)::float8,
		       COALESCE(wol.amount, wol.qty * wol.unit_price, 0)::float8, wol.remarks
		FROM work_order wo
		JOIN work_order_line wol ON wol.wo_id = wo.id
		LEFT JOIN project p ON p.project_code = wo.project_code
		LEFT JOIN LATERAL (
			SELECT csb2.subject_code, cj2.job_code
			FROM cost_subgroup cs2
			JOIN cost_group    cg2  ON cg2.id  = cs2.group_id
			JOIN cost_job      cj2  ON cj2.id  = cg2.job_id
			JOIN cost_subject  csb2 ON csb2.id = cj2.subject_id
			WHERE NOT cs2.is_head AND NOT cs2.is_major
			  AND `+costCodeSQL("csb2", "cj2", "cg2", "cs2")+` = wol.cost_code
			ORDER BY cs2.id LIMIT 1
		) wcs ON true
		WHERE `+strings.Join(where, " AND ")+`
		ORDER BY wo.supplier_name, wo.wo_no, wol.sort_order`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []*poReportGroup{}
	byID := map[int64]*poReportGroup{}
	for rows.Next() {
		var g poReportGroup
		var l poReportLine
		g.DocType = "WO"
		var supplier *string
		if err := rows.Scan(&g.POID, &g.PONo, &g.PODate, &g.Status, &supplier, &g.ProjectCode, &g.ProjectName,
			&l.LineNo, &l.JobCode, &l.CostCode, &l.Description, &l.Qty, &l.UnitName, &l.UnitPrice, &l.Amount, &l.Remarks); err != nil {
			return nil, err
		}
		g.SupplierName = supplier
		cur, ok := byID[g.POID]
		if !ok {
			g.Lines = []poReportLine{}
			cur = &g
			byID[g.POID] = cur
			out = append(out, cur)
		}
		cur.Lines = append(cur.Lines, l)
		cur.Subtotal += l.Amount
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for _, g := range out {
		g.Subtotal = woRound2(g.Subtotal)
	}
	return out, nil
}
