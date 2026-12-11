package handlers

import (
	"context"
	"log"
	"strconv"

	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Route guards: endpoints addressed by a project, document or warehouse answer 403 when
//   - a "Supply Chain Project" user (users.is_sc_project, migration 108) is not listed in the project (or the warehouse
//     is not theirs)
//   - any other user who has warehouses picked opens something of another warehouse
//
// Everyone else passes straight through. Lists are filtered by projectScopeSQL instead.

// siteUserSQL: is the user ticked as "Supply Chain Project"? A flag, not a role, so it never changes permissions.
func siteUserSQL(userParam string) string {
	return `EXISTS (SELECT 1 FROM users xu WHERE xu.id = ` + userParam + ` AND xu.is_sc_project)`
}

// siteRestrictedSQL: is the user limited as a site user (Supply Chain Project, and neither Board nor admin)?
func siteRestrictedSQL(userParam string) string {
	return siteUserSQL(userParam) + ` AND NOT EXISTS (
		SELECT 1 FROM user_roles aur JOIN roles ar ON ar.id = aur.role_id
		 WHERE aur.user_id = ` + userParam + ` AND ar.role_code IN ('ADMIN_CENTER', 'ROLE_B', 'ROLE_D', 'ROLE_E', 'ROLE_MD'))`
}

type SiteScope struct{ db *pgxpool.Pool }

func NewSiteScope(db *pgxpool.Pool) *SiteScope { return &SiteScope{db: db} }

// scopeFunc builds the "may see this project" condition for a user and a project column.
type scopeFunc func(userParam, projectCol string) string

// guard runs allowSQL ($1 = user id, then the values of params) for limited users only: site users get the project
// scope, users who are only limited by warehouse get the warehouse check alone.
func (s *SiteScope) guard(allowSQL func(scope scopeFunc) string, params func(c *fiber.Ctx) ([]any, bool)) fiber.Handler {
	return func(c *fiber.Ctx) error {
		uid := searchUserID(c)
		if uid == 0 {
			return c.Next()
		}
		ctx := context.Background()
		fail := func(err error) error {
			log.Printf("site scope: user %d %s: %v", uid, c.Path(), err)
			return fiber.NewError(fiber.StatusInternalServerError, "ไม่สามารถตรวจสอบสิทธิ์โครงการได้ กรุณาลองใหม่อีกครั้ง")
		}
		var site, warehouse bool
		if err := s.db.QueryRow(ctx, `SELECT `+siteRestrictedSQL("$1::bigint")+`, `+warehouseRestrictedSQL("$1::bigint"),
			uid).Scan(&site, &warehouse); err != nil {
			return fail(err)
		}
		if !site && !warehouse {
			return c.Next()
		}
		scope := scopeFunc(warehouseProjectSQL)
		if site {
			scope = projectRelatedScopeSQL
		}
		values, ok := params(c)
		if ok {
			if err := s.db.QueryRow(ctx, allowSQL(scope), append([]any{uid}, values...)...).Scan(&ok); err != nil {
				return fail(err)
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
	return s.guard(func(scope scopeFunc) string {
		return `SELECT COALESCE(` + scope("$1::bigint", "$2::varchar") + `, false)`
	},
		func(c *fiber.Ctx) ([]any, bool) { return []any{c.Params("projectCode")}, true })
}

// Movement guards :projectCode/movements/:id — the movement must also belong to that project.
func (s *SiteScope) Movement() fiber.Handler {
	return s.guard(func(scope scopeFunc) string {
		return `SELECT COALESCE(` + scope("$1::bigint", "$2::varchar") + `, false)
		AND EXISTS (SELECT 1 FROM ic_project_movement m WHERE m.id = $3 AND m.project_code = $2)`
	},
		func(c *fiber.Ctx) ([]any, bool) {
			id, err := strconv.ParseInt(c.Params("id"), 10, 64)
			return []any{c.Params("projectCode"), id}, err == nil
		})
}

// ProjectID guards routes with :projectId.
func (s *SiteScope) ProjectID() fiber.Handler {
	return s.guard(func(scope scopeFunc) string {
		return `SELECT EXISTS (SELECT 1 FROM project p WHERE p.id = $2 AND ` + scope("$1::bigint", "p.project_code") + `)`
	}, siteIDParam("projectId"))
}

// document guards a document addressed by an id; own lets the user's own / assigned documents through.
func (s *SiteScope) document(table, param, own string) fiber.Handler {
	return s.guard(func(scope scopeFunc) string {
		return `SELECT EXISTS (SELECT 1 FROM ` + table + ` d WHERE d.id = $2 AND (` +
			scope("$1::bigint", "d.project_code") + own + `))`
	}, siteIDParam(param))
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
	return s.guard(func(scope scopeFunc) string {
		return `SELECT EXISTS (SELECT 1 FROM purchase_order d WHERE d.id = $2 AND ` + scope("$1::bigint", "d.project_code") + `
		AND ($3::bigint = 0 OR EXISTS (SELECT 1 FROM ic_po_receive_document r WHERE r.id = $3 AND r.po_id = d.id)))`
	},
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
	return s.guard(func(scope scopeFunc) string {
		return `SELECT EXISTS (SELECT 1 FROM ic_po_return_document r JOIN purchase_order d ON d.id = r.po_id
		WHERE r.id = $2 AND ` + scope("$1::bigint", "d.project_code") + `)`
	}, siteIDParam("id"))
}

// Warehouse guards ?warehouse_code= : the user must be allowed to see that warehouse.
func (s *SiteScope) Warehouse() fiber.Handler {
	return s.guard(func(scopeFunc) string {
		return `SELECT ` + warehouseAllowedSQL("$1::bigint", "$2::varchar")
	},
		func(c *fiber.Ctx) ([]any, bool) { return []any{c.Query("warehouse_code")}, true })
}
