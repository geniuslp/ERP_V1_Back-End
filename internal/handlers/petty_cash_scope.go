package handlers

import (
	"context"

	"github.com/gofiber/fiber/v2"
)

// pettyCashAllSQL: Board, ADMIN_CENTER, Finance (department FN or an FN role) and Supply Chain Center (department SC
// without the "Supply Chain Project" tick) work with every project.
func pettyCashAllSQL(userParam string) string {
	return `(EXISTS (SELECT 1 FROM users pu WHERE pu.id = ` + userParam + `
			AND (pu.dept_code = 'FN' OR (pu.dept_code = 'SC' AND NOT pu.is_sc_project)))
		OR EXISTS (SELECT 1 FROM user_roles pur JOIN roles pr ON pr.id = pur.role_id WHERE pur.user_id = ` + userParam + `
			AND (pr.role_code IN ('ADMIN_CENTER', 'ROLE_B', 'ROLE_D', 'ROLE_E', 'ROLE_MD') OR pr.dept_code = 'FN')))`
}

// pettyCashOwnProjectSQL: for everyone else, is project row pp theirs? Listed as responsible / related person, or a
// warehouse project of their picked warehouses (a Supply Chain Project user with no pick: every warehouse project).
func pettyCashOwnProjectSQL(userParam string) string {
	listed := `(EXISTS (SELECT 1 FROM project_responsible_person pra WHERE pra.project_id = pp.id AND pra.user_id = ` + userParam + `)
		OR EXISTS (SELECT 1 FROM project_related_person prb WHERE prb.project_id = pp.id AND prb.user_id = ` + userParam + `))`
	return warehouseProjectSQL(userParam, "pp.project_code") + `
		AND (` + listed + ` OR (NULLIF(pp.warehouse_code, '') IS NOT NULL AND (` + siteUserSQL(userParam) + `
			OR EXISTS (SELECT 1 FROM user_warehouse puw WHERE puw.user_id = ` + userParam + `))))`
}

// pettyCashScopeSQL limits the petty cash list (alias pc): everything for pettyCashAllSQL users, otherwise the
// documents they requested or approve and those with one of their projects on the header or any line.
func pettyCashScopeSQL(userParam string) string {
	return `(` + pettyCashAllSQL(userParam) + `
		OR pc.requested_by = ` + userParam + ` OR pc.approver_id = ` + userParam + `
		OR EXISTS (SELECT 1 FROM approval_request par WHERE par.doc_type = 'PETTY_CASH' AND par.doc_id = pc.id
			AND par.assigned_to = ` + userParam + `)
		OR EXISTS (SELECT 1 FROM project pp
			WHERE (pp.project_code = pc.project_code OR pp.project_code IN
				(SELECT pl.project_code FROM petty_cash_requisition_line pl WHERE pl.pc_id = pc.id))
			AND ` + pettyCashOwnProjectSQL(userParam) + `))`
}

// requirePettyCashProjects answers 403 when a new / changed petty cash uses a project the caller may not pick.
// Codes already saved on the document (pcID > 0) are accepted as they are.
func (h *PettyCashHandler) requirePettyCashProjects(ctx context.Context, userID, pcID int64, codes []string) error {
	var bad string
	err := h.db.QueryRow(ctx, `
		SELECT COALESCE(string_agg(DISTINCT x.code, ', '), '') FROM unnest($2::text[]) AS x(code)
		 WHERE x.code <> '' AND NOT `+pettyCashAllSQL("$1::bigint")+`
		   AND NOT EXISTS (SELECT 1 FROM project pp WHERE pp.project_code = x.code AND `+pettyCashOwnProjectSQL("$1::bigint")+`)
		   AND x.code NOT IN (
				SELECT COALESCE(project_code, '') FROM petty_cash_requisition WHERE id = $3
				UNION SELECT COALESCE(project_code, '') FROM petty_cash_requisition_line WHERE pc_id = $3)`,
		userID, codes, pcID).Scan(&bad)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, "ไม่สามารถตรวจสอบสิทธิ์โครงการได้ กรุณาลองใหม่อีกครั้ง")
	}
	if bad != "" {
		return fiber.NewError(fiber.StatusForbidden, "คุณไม่มีสิทธิ์เบิกให้โครงการ "+bad)
	}
	return nil
}
