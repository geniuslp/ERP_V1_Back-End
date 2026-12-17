package handlers

import (
	"context"
	"log"
	"strconv"

	"erp-api/internal/middleware"

	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5"
)

// The warehouses a user is stationed at (user_warehouse, migration 107). A user with any sees only those; none = every
// warehouse; Board, Finance and ADMIN_CENTER always see every warehouse. See warehouseAllowedSQL / warehouseProjectSQL.
// The same endpoints carry the "Supply Chain Project" tick (users.is_sc_project, migration 108).

// GetWarehouses godoc
// @Summary      Warehouses a user is stationed at, and the Supply Chain Project tick
// @Tags         Users
// @Security     BearerAuth
// @Produce      json
// @Param        id  path  int  true  "User ID"
// @Success      200  {object}  fiber.Map
// @Router       /users/{id}/warehouses [get]
func (h *UsersHandler) GetWarehouses(c *fiber.Ctx) error {
	id, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid id")
	}
	fail := func(err error) error {
		log.Printf("user warehouse list user=%d: %v", id, err)
		return fiber.NewError(fiber.StatusInternalServerError, "ไม่สามารถโหลดคลังที่ประจำได้ กรุณาลองใหม่อีกครั้ง")
	}
	var scProject, refProject, refProduction bool
	if err := h.db.QueryRow(context.Background(),
		`SELECT is_sc_project, ref_see_project, ref_see_production FROM users WHERE id = $1`, id).
		Scan(&scProject, &refProject, &refProduction); err != nil {
		return fail(err)
	}
	rows, err := h.db.Query(context.Background(),
		`SELECT warehouse_code FROM user_warehouse WHERE user_id = $1 ORDER BY warehouse_code`, id)
	if err != nil {
		return fail(err)
	}
	codes, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return fail(err)
	}
	if codes == nil {
		codes = []string{}
	}
	return c.JSON(fiber.Map{"success": true, "data": codes, "is_sc_project": scProject,
		"ref_see_project": refProject, "ref_see_production": refProduction})
}

// UpdateWarehouses godoc
// @Summary      Set the warehouses a user is stationed at
// @Description  Replaces the whole list; an empty list removes all. is_sc_project is left as is when omitted.
// @Tags         Users
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Param        id  path  int  true  "User ID"
// @Success      200  {object}  fiber.Map
// @Failure      400  {object}  fiber.Map
// @Router       /users/{id}/warehouses [put]
func (h *UsersHandler) UpdateWarehouses(c *fiber.Ctx) error {
	id, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid id")
	}
	var req struct {
		WarehouseCodes []string `json:"warehouse_codes"`
		IsScProject    *bool    `json:"is_sc_project"`
		// Reference-panel ticks (migration 114); left as is when omitted.
		RefSeeProject    *bool `json:"ref_see_project"`
		RefSeeProduction *bool `json:"ref_see_production"`
	}
	if err := c.BodyParser(&req); err != nil || req.WarehouseCodes == nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid request body")
	}

	ctx := context.Background()
	fail := func(err error) error {
		log.Printf("user warehouse save user=%d: %v", id, err)
		return fiber.NewError(fiber.StatusInternalServerError, "บันทึกคลังที่ประจำไม่สำเร็จ กรุณาลองใหม่อีกครั้ง")
	}
	tx, err := h.db.Begin(ctx)
	if err != nil {
		return fail(err)
	}
	defer tx.Rollback(ctx)

	if _, err := tx.Exec(ctx, `DELETE FROM user_warehouse WHERE user_id = $1`, id); err != nil {
		return fail(err)
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO user_warehouse (user_id, warehouse_code, created_by)
		SELECT $1::bigint, code, $3::bigint FROM unnest($2::text[]) AS code
		ON CONFLICT DO NOTHING`, id, req.WarehouseCodes, middleware.GetClaims(c).UserID); err != nil {
		return fail(err)
	}
	if _, err := tx.Exec(ctx, `
		UPDATE users SET is_sc_project = COALESCE($2::bool, is_sc_project),
		                 ref_see_project = COALESCE($3::bool, ref_see_project),
		                 ref_see_production = COALESCE($4::bool, ref_see_production)
		WHERE id = $1`,
		id, req.IsScProject, req.RefSeeProject, req.RefSeeProduction); err != nil {
		return fail(err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fail(err)
	}
	return c.JSON(fiber.Map{"success": true, "message": "warehouses updated"})
}
