package handlers

// pettyCashScopeSQL limits the petty cash list (alias pc). Board, ADMIN_CENTER, Finance (department FN or an FN role)
// and Supply Chain Center (department SC without the "Supply Chain Project" tick) see every document. Everyone else sees
// the documents they requested or approve, and those with a project (header or any line) they are listed in as
// responsible / related person on the project master. A warehouse project follows the user page instead: not excluded by
// the picked warehouses, and for a Supply Chain Project user (or anyone with a pick) no listing is needed.
func pettyCashScopeSQL(userParam string) string {
	listed := `(EXISTS (SELECT 1 FROM project_responsible_person pra WHERE pra.project_id = pp.id AND pra.user_id = ` + userParam + `)
		OR EXISTS (SELECT 1 FROM project_related_person prb WHERE prb.project_id = pp.id AND prb.user_id = ` + userParam + `))`
	return `(EXISTS (SELECT 1 FROM users pu WHERE pu.id = ` + userParam + `
			AND (pu.dept_code = 'FN' OR (pu.dept_code = 'SC' AND NOT pu.is_sc_project)))
		OR EXISTS (SELECT 1 FROM user_roles pur JOIN roles pr ON pr.id = pur.role_id WHERE pur.user_id = ` + userParam + `
			AND (pr.role_code IN ('ADMIN_CENTER', 'ROLE_B', 'ROLE_D', 'ROLE_E', 'ROLE_MD') OR pr.dept_code = 'FN'))
		OR pc.requested_by = ` + userParam + ` OR pc.approver_id = ` + userParam + `
		OR EXISTS (SELECT 1 FROM approval_request par WHERE par.doc_type = 'PETTY_CASH' AND par.doc_id = pc.id
			AND par.assigned_to = ` + userParam + `)
		OR EXISTS (SELECT 1 FROM project pp
			WHERE (pp.project_code = pc.project_code OR pp.project_code IN
				(SELECT pl.project_code FROM petty_cash_requisition_line pl WHERE pl.pc_id = pc.id))
			AND ` + warehouseProjectSQL(userParam, "pp.project_code") + `
			AND (` + listed + ` OR (NULLIF(pp.warehouse_code, '') IS NOT NULL AND (` + siteUserSQL(userParam) + `
				OR EXISTS (SELECT 1 FROM user_warehouse puw WHERE puw.user_id = ` + userParam + `))))))`
}
