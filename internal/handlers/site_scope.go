package handlers

import (
	"context"
	"log"
	"strconv"

	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Route guards for "SC หน้างาน" (role siteRoleCode, migration 103): endpoints addressed by a project, document or
// warehouse answer 403 unless it belongs to a project the user is listed in. Everyone else passes straight through, so
// adding a guard to a route never changes what other users get. Lists are filtered by projectScopeSQL instead.
const siteRoleCode = "ROLE_SC_SITE"

// siteRoleSQL: does the user hold the site role?
func siteRoleSQL(userParam string) string {
	return `EXISTS (SELECT 1 FROM user_roles xur JOIN roles xr ON xr.id = xur.role_id
	         WHERE xur.user_id = ` + userParam + ` AND xr.role_code = '` + siteRoleCode + `')`
}

type SiteScope struct{ db *pgxpool.Pool }

func NewSiteScope(db *pgxpool.Pool) *SiteScope { return &SiteScope{db: db} }

// guard runs allowSQL ($1 = user id, then the values of params) for site users only.
func (s *SiteScope) guard(allowSQL string, params func(c *fiber.Ctx) ([]any, bool)) fiber.Handler {
	return func(c *fiber.Ctx) error {
		uid := searchUserID(c)
		if uid == 0 {
			return c.Next()
		}
		ctx := context.Background()
		var restricted bool
		if err := s.db.QueryRow(ctx, `SELECT `+siteRoleSQL("$1::bigint")+` AND NOT EXISTS (
			SELECT 1 FROM user_roles aur JOIN roles ar ON ar.id = aur.role_id
			 WHERE aur.user_id = $1 AND ar.role_code IN ('ADMIN_CENTER', 'ROLE_B', 'ROLE_D', 'ROLE_E', 'ROLE_MD'))`,
			uid).Scan(&restricted); err != nil {
			log.Printf("site scope: user %d: %v", uid, err)
			return fiber.NewError(fiber.StatusInternalServerError, "ไม่สามารถตรวจสอบสิทธิ์โครงการได้ กรุณาลองใหม่อีกครั้ง")
		}
		if !restricted {
			return c.Next()
		}
		values, ok := params(c)
		if ok {
			if err := s.db.QueryRow(ctx, allowSQL, append([]any{uid}, values...)...).Scan(&ok); err != nil {
				log.Printf("site scope: %s: %v", c.Path(), err)
				return fiber.NewError(fiber.StatusInternalServerError, "ไม่สามารถตรวจสอบสิทธิ์โครงการได้ กรุณาลองใหม่อีกครั้ง")
			}
		}
		if !ok {
			return fiber.NewError(fiber.StatusForbidden, "คุณไม่มีสิทธิ์เข้าถึงโครงการหรือคลังนี้")
		}
		return c.Next()
	}
}

func siteIDParam(name string) func(c *fiber.Ctx) ([]any, bool) {
	return func(c *fiber.Ctx) ([]any, bool) {
		id, err := strconv.ParseInt(c.Params(name), 10, 64)
		return []any{id}, err == nil
	}
}

// ProjectCode guards routes with :projectCode.
func (s *SiteScope) ProjectCode() fiber.Handler {
	return s.guard(`SELECT COALESCE(`+projectRelatedScopeSQL("$1::bigint", "$2::varchar")+`, false)`,
		func(c *fiber.Ctx) ([]any, bool) { return []any{c.Params("projectCode")}, true })
}

// Movement guards :projectCode/movements/:id — the movement must also belong to that project.
func (s *SiteScope) Movement() fiber.Handler {
	return s.guard(`SELECT COALESCE(`+projectRelatedScopeSQL("$1::bigint", "$2::varchar")+`, false)
		AND EXISTS (SELECT 1 FROM ic_project_movement m WHERE m.id = $3 AND m.project_code = $2)`,
		func(c *fiber.Ctx) ([]any, bool) {
			id, err := strconv.ParseInt(c.Params("id"), 10, 64)
			return []any{c.Params("projectCode"), id}, err == nil
		})
}

// ProjectID guards routes with :projectId.
func (s *SiteScope) ProjectID() fiber.Handler {
	return s.guard(`SELECT EXISTS (SELECT 1 FROM project p WHERE p.id = $2 AND `+
		projectRelatedScopeSQL("$1::bigint", "p.project_code")+`)`, siteIDParam("projectId"))
}

// document guards a document addressed by an id; own lets the user's own / assigned documents through.
func (s *SiteScope) document(table, param, own string) fiber.Handler {
	return s.guard(`SELECT EXISTS (SELECT 1 FROM `+table+` d WHERE d.id = $2 AND (`+
		projectRelatedScopeSQL("$1::bigint", "d.project_code")+own+`))`, siteIDParam(param))
}

func (s *SiteScope) PO() fiber.Handler {
	return s.document("purchase_order", "id", " OR d.created_by = $1 OR d.approver_id = $1")
}

func (s *SiteScope) PR() fiber.Handler {
	return s.document("purchase_request", "id", " OR d.requested_by = $1 OR d.approver_id = $1")
}

func (s *SiteScope) Memo() fiber.Handler {
	return s.document("memo", "id", " OR d.requested_by = $1 OR d.approver_id = $1")
}

// WO guards work order routes; param is "id" or "woId".
func (s *SiteScope) WO(param string) fiber.Handler {
	return s.document("work_order", param, " OR d.created_by = $1 OR d.approver_id = $1")
}

// ICPO guards /ic/pos/:poId/... ; a :docId in the path must be a receive document of that PO.
func (s *SiteScope) ICPO() fiber.Handler {
	return s.guard(`SELECT EXISTS (SELECT 1 FROM purchase_order d WHERE d.id = $2 AND `+
		projectRelatedScopeSQL("$1::bigint", "d.project_code")+`
		AND ($3::bigint = 0 OR EXISTS (SELECT 1 FROM ic_po_receive_document r WHERE r.id = $3 AND r.po_id = d.id)))`,
		func(c *fiber.Ctx) ([]any, bool) {
			poID, err := strconv.ParseInt(c.Params("poId"), 10, 64)
			if err != nil {
				return nil, false
			}
			var docID int64
			if v := c.Params("docId"); v != "" {
				if docID, err = strconv.ParseInt(v, 10, 64); err != nil || docID <= 0 {
					return nil, false
				}
			}
			return []any{poID, docID}, true
		})
}

// ICReturn guards /ic/returns/:id.
func (s *SiteScope) ICReturn() fiber.Handler {
	return s.guard(`SELECT EXISTS (SELECT 1 FROM ic_po_return_document r JOIN purchase_order d ON d.id = r.po_id
		WHERE r.id = $2 AND `+projectRelatedScopeSQL("$1::bigint", "d.project_code")+`)`, siteIDParam("id"))
}

// Warehouse guards ?warehouse_code= : the user must be listed in that warehouse's project.
func (s *SiteScope) Warehouse() fiber.Handler {
	return s.guard(`SELECT EXISTS (SELECT 1 FROM project p WHERE p.warehouse_code = $2 AND `+
		projectRelatedScopeSQL("$1::bigint", "p.project_code")+`)`,
		func(c *fiber.Ctx) ([]any, bool) { return []any{c.Query("warehouse_code")}, true })
}
