package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"erp-api/internal/middleware"

	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5/pgconn"
)

// Petty cash cover page history (ใบปะหน้าเงินสดย่อย): printing stores a snapshot of the cover and marks its documents,
// so they leave the "to print" lists (GET /petty-cash?not_covered=true) and can be reprinted later.

type pettyCashCoverRow struct {
	ID             int64           `json:"id"`
	PrintedAt      time.Time       `json:"printed_at"`
	PrintedByName  *string         `json:"printed_by_name"`
	PCNos          []string        `json:"pc_nos"`
	PCIDs          []int64         `json:"pc_ids"`          // same order as pc_nos
	RequesterNames []string        `json:"requester_names"` // distinct ผู้ขอเบิก of the cover's documents
	AllPaid        bool            `json:"all_paid"`        // every document on the cover is fully paid
	Data           json.RawMessage `json:"data"`
}

// CreateCover godoc
// @Summary      Record a printed petty cash cover page
// @Description  Stores the printed snapshot (data) and marks pc_ids as printed. Every document must be APPROVED and not already on another cover (409).
// @Tags         Petty Cash
// @Security     BearerAuth
// @Success      201  {object}  fiber.Map
// @Router       /petty-cash/covers [post]
func (h *PettyCashHandler) CreateCover(c *fiber.Ctx) error {
	var req struct {
		PCIDs []int64         `json:"pc_ids"`
		Data  json.RawMessage `json:"data"`
	}
	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid request body")
	}
	if len(req.PCIDs) == 0 || len(req.Data) == 0 || !json.Valid(req.Data) {
		return fiber.NewError(fiber.StatusBadRequest, "กรุณาเลือกใบเบิกเงินสดย่อยอย่างน้อย 1 ใบ")
	}
	claims := middleware.GetClaims(c)
	ctx := context.Background()

	tx, err := h.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var approved int
	if err := tx.QueryRow(ctx,
		`SELECT COUNT(*) FROM petty_cash_requisition WHERE id = ANY($1) AND status = 'APPROVED'`, req.PCIDs,
	).Scan(&approved); err != nil {
		return err
	}
	if approved != len(req.PCIDs) {
		return fiber.NewError(fiber.StatusBadRequest, "พิมพ์ใบปะหน้าได้เฉพาะใบเบิกที่อนุมัติแล้ว")
	}

	var coverID int64
	if err := tx.QueryRow(ctx,
		`INSERT INTO petty_cash_cover (printed_by, data) VALUES ($1, $2) RETURNING id`, claims.UserID, string(req.Data),
	).Scan(&coverID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx,
		`INSERT INTO petty_cash_cover_doc (cover_id, pc_id) SELECT $1, unnest($2::bigint[])`, coverID, req.PCIDs,
	); err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return fiber.NewError(fiber.StatusConflict, "มีใบเบิกที่พิมพ์ใบปะหน้าไปแล้ว กรุณารีเฟรชรายการ")
		}
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	return c.Status(fiber.StatusCreated).JSON(fiber.Map{"success": true, "data": fiber.Map{"id": coverID}})
}

// ListCovers godoc
// @Summary      List printed petty cash cover pages (newest first)
// @Tags         Petty Cash
// @Security     BearerAuth
// @Param        project_code  query  string  false  "cover has a document of this project"
// @Param        date_from     query  string  false  "printed date from (YYYY-MM-DD, Bangkok)"
// @Param        date_to       query  string  false  "printed date to"
// @Success      200  {object}  fiber.Map
// @Router       /petty-cash/covers [get]
func (h *PettyCashHandler) ListCovers(c *fiber.Ctx) error {
	page := max(c.QueryInt("page", 1), 1)
	size := c.QueryInt("page_size", 20)
	if size < 1 || size > 100 {
		size = 20
	}
	where := "WHERE 1=1"
	args := []any{}
	if v := c.Query("project_code"); v != "" {
		args = append(args, v)
		where += fmt.Sprintf(` AND EXISTS (SELECT 1 FROM petty_cash_cover_doc d
			JOIN petty_cash_requisition pc ON pc.id = d.pc_id
			WHERE d.cover_id = cv.id AND (pc.project_code = $%[1]d OR EXISTS (
				SELECT 1 FROM petty_cash_requisition_line l WHERE l.pc_id = pc.id AND l.project_code = $%[1]d)))`, len(args))
	}
	// payment_status: UNPAID = at least one document on the cover is not fully paid; PAID = all are.
	const coverHasUnpaidSQL = `EXISTS (SELECT 1 FROM petty_cash_cover_doc d JOIN petty_cash_requisition pc ON pc.id = d.pc_id
			WHERE d.cover_id = cv.id AND ` + pcPaymentStatusSQL + ` <> 'PAID')`
	switch strings.ToUpper(c.Query("payment_status")) {
	case "UNPAID":
		where += " AND " + coverHasUnpaidSQL
	case "PAID":
		where += " AND NOT " + coverHasUnpaidSQL
	}
	if id := c.QueryInt("id", 0); id > 0 {
		args = append(args, id)
		where += fmt.Sprintf(" AND cv.id = $%d", len(args))
	}
	if v := c.Query("date_from"); v != "" {
		args = append(args, v)
		where += fmt.Sprintf(" AND (cv.printed_at AT TIME ZONE 'Asia/Bangkok')::date >= $%d", len(args))
	}
	if v := c.Query("date_to"); v != "" {
		args = append(args, v)
		where += fmt.Sprintf(" AND (cv.printed_at AT TIME ZONE 'Asia/Bangkok')::date <= $%d", len(args))
	}

	ctx := context.Background()
	var total int64
	if err := h.db.QueryRow(ctx, "SELECT COUNT(*) FROM petty_cash_cover cv "+where, args...).Scan(&total); err != nil {
		return err
	}

	args = append(args, size, (page-1)*size)
	rows, err := h.db.Query(ctx, fmt.Sprintf(`
		SELECT cv.id, cv.printed_at, u.full_name,
		       ARRAY(SELECT pc.pc_no::text FROM petty_cash_cover_doc d
		             JOIN petty_cash_requisition pc ON pc.id = d.pc_id
		             WHERE d.cover_id = cv.id ORDER BY pc.pc_no),
		       ARRAY(SELECT pc.id FROM petty_cash_cover_doc d
		             JOIN petty_cash_requisition pc ON pc.id = d.pc_id
		             WHERE d.cover_id = cv.id ORDER BY pc.pc_no),
		       ARRAY(SELECT DISTINCT COALESCE(NULLIF(ru.full_name, ''), ru.username)::text FROM petty_cash_cover_doc d
		             JOIN petty_cash_requisition pc ON pc.id = d.pc_id
		             JOIN users ru ON ru.id = pc.requested_by
		             WHERE d.cover_id = cv.id),
		       NOT `+coverHasUnpaidSQL+`,
		       cv.data::text
		FROM petty_cash_cover cv
		LEFT JOIN users u ON u.id = cv.printed_by
		%s
		ORDER BY cv.id DESC
		LIMIT $%d OFFSET $%d`, where, len(args)-1, len(args)), args...)
	if err != nil {
		return err
	}
	defer rows.Close()

	items := []pettyCashCoverRow{}
	for rows.Next() {
		var r pettyCashCoverRow
		var data string
		if err := rows.Scan(&r.ID, &r.PrintedAt, &r.PrintedByName, &r.PCNos, &r.PCIDs, &r.RequesterNames, &r.AllPaid, &data); err != nil {
			return err
		}
		r.Data = json.RawMessage(data)
		items = append(items, r)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	return c.JSON(fiber.Map{"success": true, "data": fiber.Map{"data": items, "total": total, "page": page, "page_size": size}})
}
