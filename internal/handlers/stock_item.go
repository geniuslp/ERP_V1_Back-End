package handlers

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/xuri/excelize/v2"

	"erp-api/internal/middleware"
	"erp-api/internal/models"
)

type StockItemHandler struct{ db *pgxpool.Pool }

func NewStockItemHandler(db *pgxpool.Pool) *StockItemHandler {
	return &StockItemHandler{db: db}
}

func (h *StockItemHandler) generateItemCode(ctx context.Context) (string, error) {
	var seq int64
	if err := h.db.QueryRow(ctx, "SELECT nextval('stock_item_seq')").Scan(&seq); err != nil {
		return "", err
	}
	return fmt.Sprintf("STK-%s-%04d", time.Now().Format("0601"), seq), nil
}

// ListCategories godoc
// @Summary      รายการ Stock Category
// @Tags         Stock
// @Security     BearerAuth
// @Produce      json
// @Success      200  {object}  fiber.Map
// @Router       /stock/categories [get]
func (h *StockItemHandler) ListCategories(c *fiber.Ctx) error {
	ctx := context.Background()
	rows, err := h.db.Query(ctx, `
		SELECT id, code, name, description, is_active, created_at
		FROM stock_category
		WHERE is_active = true
		ORDER BY name`)
	if err != nil {
		return err
	}
	defer rows.Close()

	var cats []models.StockCategory
	for rows.Next() {
		var cat models.StockCategory
		if err := rows.Scan(&cat.ID, &cat.Code, &cat.Name, &cat.Description, &cat.IsActive, &cat.CreatedAt); err != nil {
			return err
		}
		cats = append(cats, cat)
	}
	if cats == nil {
		cats = []models.StockCategory{}
	}
	return c.JSON(fiber.Map{"success": true, "data": cats})
}

// List godoc
// @Summary      รายการ Stock Item
// @Description  cost_code is joined from material_code (matched by mat_code — stock_item and material_code are separate parallel stock systems with no FK between them, only a shared mat_code value) -> cost_subgroup -> cost_group -> cost_job -> cost_subject, using the same subject_code+job_code+group_code+subgroup_code concatenation as every other cost-code query in this codebase. Always-on filter: only items whose material_code has a cost_subgroup_id set are returned (not a query param), so cost_code is always non-null.
// @Tags         Stock
// @Security     BearerAuth
// @Produce      json
// @Param        search         query  string  false  "Search"
// @Param        item_type      query  string  false  "RETURNABLE|CONSUMABLE"
// @Param        is_active      query  string  false  "true|false"
// @Param        warehouse_code query  string  false  "Scope results to one warehouse's stock_item rows (e.g. requisition item picker)"
// @Param        page      query  int     false  "Page"
// @Param        page_size query  int     false  "Page size"
// @Success      200  {object}  fiber.Map
// @Router       /stock/items [get]
func (h *StockItemHandler) List(c *fiber.Ctx) error {
	var f models.StockItemListFilter
	if err := c.QueryParser(&f); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid query params")
	}
	if f.Page < 1 {
		f.Page = 1
	}
	if f.PageSize < 1 {
		f.PageSize = 20
	}

	ctx := context.Background()

	// Always-on: only items whose material has a cost_subgroup_id assigned
	// (the cost-coded set /master/stock is meant to show). Not opt-in.
	where := []string{"mc.cost_subgroup_id IS NOT NULL"}
	args := []interface{}{}
	i := 1

	if f.Search != "" {
		where = append(where, fmt.Sprintf("(si.mat_code ILIKE $%d OR si.item_name ILIKE $%d)", i, i+1))
		like := "%" + f.Search + "%"
		args = append(args, like, like)
		i += 2
	}
	if f.ItemType != "" {
		where = append(where, fmt.Sprintf("si.item_type = $%d", i))
		args = append(args, f.ItemType)
		i++
	}
	if f.IsActive != "" {
		active := f.IsActive == "true"
		where = append(where, fmt.Sprintf("si.is_active = $%d", i))
		args = append(args, active)
		i++
	}
	if f.WarehouseCode != "" {
		where = append(where, fmt.Sprintf("si.warehouse_code = $%d", i))
		args = append(args, f.WarehouseCode)
		i++
	}

	whereClause := strings.Join(where, " AND ")

	var total int64
	countArgs := make([]interface{}, len(args))
	copy(countArgs, args)
	err := h.db.QueryRow(ctx, fmt.Sprintf(`
		SELECT COUNT(*) FROM stock_item si
		LEFT JOIN stock_category sc ON sc.id = si.category_id
		LEFT JOIN material_code mc  ON mc.mat_code = si.mat_code
		WHERE %s`, whereClause), countArgs...).Scan(&total)
	if err != nil {
		return err
	}

	offset := (f.Page - 1) * f.PageSize
	args = append(args, f.PageSize, offset)

	rows, err := h.db.Query(ctx, fmt.Sprintf(`
		SELECT si.id, si.mat_code, si.item_name, si.description, si.description_store,
		       si.category_id, sc.name AS category_name,
		       si.item_type, si.tracking_type, si.unit, si.qty, si.unit_cost,
		       si.qr_code, si.warehouse_code, si.location_code,
		       si.is_active, si.created_at, si.updated_at,
		       (SELECT file_path FROM stock_item_image
		        WHERE item_id = si.id AND is_primary = true LIMIT 1) AS thumbnail_url,
		       ` + costCodeSQL("csub","cj","cg","csg") + ` AS cost_code
		FROM stock_item si
		LEFT JOIN stock_category sc ON sc.id = si.category_id
		LEFT JOIN material_code mc  ON mc.mat_code = si.mat_code
		LEFT JOIN cost_subgroup csg ON csg.id = mc.cost_subgroup_id
		LEFT JOIN cost_group    cg  ON cg.id  = csg.group_id
		LEFT JOIN cost_job      cj  ON cj.id  = cg.job_id
		LEFT JOIN cost_subject  csub ON csub.id = cj.subject_id
		WHERE %s
		ORDER BY si.mat_code
		LIMIT $%d OFFSET $%d`, whereClause, i, i+1), args...)
	if err != nil {
		return err
	}
	defer rows.Close()

	var items []models.StockItem
	for rows.Next() {
		var it models.StockItem
		if err := rows.Scan(
			&it.ID, &it.MatCode, &it.ItemName, &it.Description, &it.DescriptionStore,
			&it.CategoryID, &it.CategoryName,
			&it.ItemType, &it.TrackingType, &it.Unit, &it.Qty, &it.UnitCost,
			&it.QRCode, &it.WarehouseCode, &it.LocationCode, &it.IsActive, &it.CreatedAt, &it.UpdatedAt,
			&it.ThumbnailURL, &it.CostCode,
		); err != nil {
			return err
		}
		it.ThumbnailURL = toAbsoluteFileURLPtr(it.ThumbnailURL)
		items = append(items, it)
	}
	if items == nil {
		items = []models.StockItem{}
	}

	totalPages := int(total) / f.PageSize
	if int(total)%f.PageSize != 0 {
		totalPages++
	}
	return c.JSON(fiber.Map{
		"success": true,
		"data": models.PaginatedResponse{
			Data: items, Total: total, Page: f.Page, PageSize: f.PageSize, TotalPages: totalPages,
		},
	})
}

// GetByID godoc
// @Summary      ดู Stock Item ตาม ID
// @Tags         Stock
// @Security     BearerAuth
// @Produce      json
// @Param        id  path  int  true  "Item ID"
// @Success      200  {object}  fiber.Map
// @Router       /stock/items/{id} [get]
func (h *StockItemHandler) GetByID(c *fiber.Ctx) error {
	id, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid id")
	}
	ctx := context.Background()

	var it models.StockItem
	err = h.db.QueryRow(ctx, `
		SELECT si.id, si.mat_code, si.item_name, si.description,
		       si.category_id, sc.name AS category_name,
		       si.item_type, si.tracking_type, si.unit, si.qty, si.unit_cost,
		       si.qr_code,
		       si.is_active, si.created_at, si.updated_at,
		       (SELECT file_path FROM stock_item_image
		        WHERE item_id = si.id AND is_primary = true LIMIT 1) AS thumbnail_url
		FROM stock_item si
		LEFT JOIN stock_category sc ON sc.id = si.category_id
		WHERE si.id = $1`, id,
	).Scan(
		&it.ID, &it.MatCode, &it.ItemName, &it.Description,
		&it.CategoryID, &it.CategoryName,
		&it.ItemType, &it.TrackingType, &it.Unit, &it.Qty, &it.UnitCost,
		&it.QRCode, &it.IsActive, &it.CreatedAt, &it.UpdatedAt,
		&it.ThumbnailURL,
	)
	if err != nil {
		return fiber.NewError(fiber.StatusNotFound, "item not found")
	}
	it.ThumbnailURL = toAbsoluteFileURLPtr(it.ThumbnailURL)
	return c.JSON(fiber.Map{"success": true, "data": it})
}

// Create godoc
// @Summary      สร้าง Stock Item
// @Tags         Stock
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Param        body  body  models.CreateStockItemRequest  true  "Request body"
// @Success      201  {object}  fiber.Map
// @Router       /stock/items [post]
func (h *StockItemHandler) Create(c *fiber.Ctx) error {
	var req models.CreateStockItemRequest
	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid body")
	}
	if req.ItemName == "" {
		return fiber.NewError(fiber.StatusBadRequest, "item_name is required")
	}
	if req.ItemType != "RETURNABLE" && req.ItemType != "CONSUMABLE" {
		return fiber.NewError(fiber.StatusBadRequest, "item_type must be RETURNABLE or CONSUMABLE")
	}
	if req.Unit == "" {
		return fiber.NewError(fiber.StatusBadRequest, "unit is required")
	}
	if req.MatCode == "" {
		return fiber.NewError(fiber.StatusBadRequest, "mat_code is required")
	}

	ctx := context.Background()

	var matExists bool
	if err := h.db.QueryRow(ctx,
		`SELECT EXISTS(SELECT 1 FROM material_code WHERE mat_code=$1)`, req.MatCode,
	).Scan(&matExists); err != nil {
		return err
	}
	if !matExists {
		return fiber.NewError(fiber.StatusBadRequest, "mat_code does not exist in material_code")
	}

	itemCode := req.MatCode
	qrCode := itemCode

	var id int64
	err := h.db.QueryRow(ctx, `
		INSERT INTO stock_item (mat_code, item_name, description, category_id, item_type, unit, qty, unit_cost, qr_code)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)
		RETURNING id`,
		itemCode, req.ItemName, req.Description, req.CategoryID,
		req.ItemType, req.Unit, req.Qty, req.UnitCost, qrCode,
	).Scan(&id)
	if err != nil {
		return err
	}

	return c.Status(fiber.StatusCreated).JSON(fiber.Map{"success": true, "data": fiber.Map{"id": id, "mat_code": itemCode}})
}

// Update godoc
// @Summary      แก้ไข Stock Item
// @Tags         Stock
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Param        id    path  int                            true  "Item ID"
// @Param        body  body  models.UpdateStockItemRequest  true  "Request body"
// @Success      200  {object}  fiber.Map
// @Router       /stock/items/{id} [put]
func (h *StockItemHandler) Update(c *fiber.Ctx) error {
	id, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid id")
	}
	var req models.UpdateStockItemRequest
	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid body")
	}
	if req.ItemName == "" {
		return fiber.NewError(fiber.StatusBadRequest, "item_name is required")
	}
	if req.ItemType != "RETURNABLE" && req.ItemType != "CONSUMABLE" {
		return fiber.NewError(fiber.StatusBadRequest, "item_type must be RETURNABLE or CONSUMABLE")
	}
	if req.Unit == "" {
		return fiber.NewError(fiber.StatusBadRequest, "unit is required")
	}

	ctx := context.Background()
	claims := middleware.GetClaims(c)

	tx, err := h.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var qtyBefore float64
	var matCode string
	if err := tx.QueryRow(ctx,
		`SELECT qty, mat_code FROM stock_item WHERE id=$1 FOR UPDATE`, id,
	).Scan(&qtyBefore, &matCode); err != nil {
		if err == pgx.ErrNoRows {
			return fiber.NewError(fiber.StatusNotFound, "item not found")
		}
		return err
	}

	tag, err := tx.Exec(ctx, `
		UPDATE stock_item
		SET item_name=$1, description=$2, category_id=$3, item_type=$4, unit=$5, qty=$6, unit_cost=$7, updated_at=NOW()
		WHERE id=$8`,
		req.ItemName, req.Description, req.CategoryID, req.ItemType, req.Unit, req.Qty, req.UnitCost, id,
	)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return fiber.NewError(fiber.StatusNotFound, "item not found")
	}

	qtyAfter := req.Qty
	if qtyAfter != qtyBefore {
		txnType := "ADJUST_PLUS"
		if qtyAfter < qtyBefore {
			txnType = "ADJUST_MINUS"
		}
		qtyDelta := qtyAfter - qtyBefore
		if qtyDelta < 0 {
			qtyDelta = -qtyDelta
		}

		txnNo, err := generateTxnNo(ctx, tx)
		if err != nil {
			return err
		}

		var createdBy *int64
		if claims != nil {
			createdBy = &claims.UserID
		}

		if _, err := tx.Exec(ctx, `
			INSERT INTO stock_transaction
			    (txn_no, txn_type, item_id, qty, qty_before, qty_after, ref_doc_type, ref_doc_id, remarks, txn_date, created_by)
			VALUES ($1,$2,$3,$4,$5,$6,NULL,NULL,$7,CURRENT_DATE,$8)`,
			txnNo, txnType, id, qtyDelta, qtyBefore, qtyAfter,
			fmt.Sprintf("ปรับปรุงจำนวนสต็อกด้วยตนเองผ่านหน้าแก้ไขรายการ (รหัสวัสดุ %s)", matCode),
			createdBy,
		); err != nil {
			return err
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return err
	}
	return c.JSON(fiber.Map{"success": true})
}

// SoftDelete godoc
// @Summary      ลบ Stock Item (soft delete)
// @Tags         Stock
// @Security     BearerAuth
// @Produce      json
// @Param        id  path  int  true  "Item ID"
// @Success      200  {object}  fiber.Map
// @Router       /stock/items/{id} [delete]
func (h *StockItemHandler) SoftDelete(c *fiber.Ctx) error {
	id, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid id")
	}
	ctx := context.Background()

	var count int
	err = h.db.QueryRow(ctx, `
		SELECT COUNT(*) FROM borrow b
		JOIN borrow_line bl ON bl.borrow_id = b.id
		WHERE bl.stock_item_id = $1
		  AND b.status NOT IN ('RETURNED','CANCELLED','REJECTED')`, id).Scan(&count)
	if err != nil {
		return err
	}
	if count > 0 {
		return fiber.NewError(fiber.StatusConflict, "item has active borrow requests")
	}

	tag, err := h.db.Exec(ctx, `UPDATE stock_item SET is_active=false, updated_at=NOW() WHERE id=$1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return fiber.NewError(fiber.StatusNotFound, "item not found")
	}
	return c.JSON(fiber.Map{"success": true})
}

// parsedStockItemRow is one successfully-parsed data row from the stock item
// import Excel sheet. Shared between ImportExcel and PreviewImportExcel so
// the two stay in sync.
type parsedStockItemRow struct {
	RowNo            int    // 1-based Excel row number
	DescriptionStore string // raw "DESCRIPTION" column text — stored as-is, never auto-generated
	Qty              float64
	Unit             string
	MatCode          string
	UnitCost         float64
	CostCode         string // "COST CODE" column, e.g. "FS10101" — blank if not provided
}

// parseStockItemExcelRows reads the stock item import sheet and returns the
// successfully-parsed rows plus any per-row error messages.
//
// Source file has a 3-row merged header (row 1-3); data starts at row 4 (index 3).
// Columns, per the real template's header (confirmed 2026-09-09, screenshot-verified —
// do not trust column semantics without checking an actual file first, same lesson as
// CLAUDE.md's other schema-drift notes): 0 ITEM (no.), 1 JOB (unrelated, not read here),
// 2 DESCRIPTION, 3 QTY, 4 UNIT, 5 UNIT CODE (not read here — see note below), 6 MAT CODE,
// 7 COST CODE material — parsed and resolved to material_code.cost_subgroup_id, 8 COST
// CODE labor, 9 unit_price, 10 amount.
//
// There is no item-name column in this file at all — item_name is resolved from the
// material master by mat_code at write time (see fetchStockItemMaterialMaster), not
// parsed from Excel. DESCRIPTION (col 2) is stored verbatim as description_store; it is
// NOT the source of stock_item.description (that's auto-composed from the master's
// mat_name + spec_description instead — see ImportExcel).
func parseStockItemExcelRows(rows [][]string) ([]parsedStockItemRow, []string) {
	var parsed []parsedStockItemRow
	var errs []string

	for rowIdx, row := range rows {
		if rowIdx < 3 {
			continue
		}
		descriptionStore := strings.TrimSpace(getCell(row, 2))
		qtyStr := strings.TrimSpace(getCell(row, 3))
		unit := strings.TrimSpace(getCell(row, 4))
		matCode := strings.TrimSpace(getCell(row, 6))
		costCode := strings.TrimSpace(getCell(row, 7))
		unitCostStr := strings.TrimSpace(getCell(row, 9))

		if descriptionStore == "" && matCode == "" {
			continue // blank trailing row
		}
		if matCode == "" {
			errs = append(errs, fmt.Sprintf("row %d: mat_code is required", rowIdx+1))
			continue
		}

		qty := 0.0
		if qtyStr != "" {
			var perr error
			qty, perr = strconv.ParseFloat(sanitizeNumericCell(qtyStr), 64)
			if perr != nil {
				errs = append(errs, fmt.Sprintf("row %d: จำนวนไม่ถูกต้อง (ค่า: '%s')", rowIdx+1, qtyStr))
				continue
			}
		}
		unitCost := 0.0
		if unitCostStr != "" {
			var perr error
			unitCost, perr = strconv.ParseFloat(sanitizeNumericCell(unitCostStr), 64)
			if perr != nil {
				errs = append(errs, fmt.Sprintf("row %d: ราคาต้นทุนไม่ถูกต้อง (ค่า: '%s')", rowIdx+1, unitCostStr))
				continue
			}
		}

		parsed = append(parsed, parsedStockItemRow{
			RowNo:            rowIdx + 1,
			DescriptionStore: descriptionStore,
			Qty:              qty,
			Unit:             unit,
			MatCode:          matCode,
			UnitCost:         unitCost,
			CostCode:         costCode,
		})
	}

	return parsed, errs
}

// stockItemMaterialMaster is the material_code master-data lookup used to derive
// stock_item.item_name and the auto-composed stock_item.description
// (mat_name + " " + spec_description) — shared between ImportExcel (write) and
// PreviewImportExcel (comparison), so both stay in sync with a single query.
type stockItemMaterialMaster struct {
	GroupName       *string
	MatCode         string
	SubgroupName    *string
	MatName         *string
	SpecDescription *string
	BrandName       *string
	UnitName        *string
}

// composedDescription is the single formula for stock_item.description: mat_name + " " +
// spec_description, trimmed. Reused everywhere a description needs deriving — the import
// write path, PreviewImportExcel's comparison, and CreateMaterial's auto-created stock_item.
func (mi stockItemMaterialMaster) composedDescription() string {
	return strings.TrimSpace(deref(mi.MatName) + " " + deref(mi.SpecDescription))
}

func uniqueMatCodes(rows []parsedStockItemRow) []string {
	matCodes := make([]string, 0, len(rows))
	seen := map[string]bool{}
	for _, row := range rows {
		if !seen[row.MatCode] {
			seen[row.MatCode] = true
			matCodes = append(matCodes, row.MatCode)
		}
	}
	return matCodes
}

// fetchStockItemMaterialMaster batch-loads material_code master data (joined out to
// mat_group/subgroup/mat_name/spec_size/brand/unit) for the given mat_codes, keyed by
// mat_code. Shared by ImportExcel and PreviewImportExcel.
func fetchStockItemMaterialMaster(ctx context.Context, db *pgxpool.Pool, matCodes []string) (map[string]stockItemMaterialMaster, error) {
	masterByCode := map[string]stockItemMaterialMaster{}
	if len(matCodes) == 0 {
		return masterByCode, nil
	}
	dbRows, err := db.Query(ctx, `
		SELECT mc.mat_code, mg.group_name, sg.subgroup_name, mn.mat_name,
		       ss.spec_description, br.brand_name, u.unit_name
		FROM material_code mc
		LEFT JOIN mat_group mg ON mg.id = mc.group_id
		LEFT JOIN subgroup  sg ON sg.id = mc.subgroup_id
		LEFT JOIN mat_name   mn ON mn.id = mc.mat_name_id
		LEFT JOIN spec_size  ss ON ss.id = mc.spec_id
		LEFT JOIN brand      br ON br.id = mc.brand_id
		LEFT JOIN unit       u  ON u.id  = mc.unit_id
		WHERE mc.mat_code = ANY($1) AND mc.is_active = true`,
		matCodes,
	)
	if err != nil {
		return nil, err
	}
	defer dbRows.Close()
	for dbRows.Next() {
		var code string
		var mi stockItemMaterialMaster
		if err := dbRows.Scan(&code, &mi.GroupName, &mi.SubgroupName, &mi.MatName,
			&mi.SpecDescription, &mi.BrandName, &mi.UnitName); err != nil {
			return nil, err
		}
		mi.MatCode = code
		masterByCode[code] = mi
	}
	if err := dbRows.Err(); err != nil {
		return nil, err
	}
	return masterByCode, nil
}

// readStockItemExcelUpload extracts the first sheet's rows from the uploaded
// "file" form field. Shared between ImportExcel and PreviewImportExcel.
func readStockItemExcelUpload(c *fiber.Ctx) ([][]string, error) {
	file, err := c.FormFile("file")
	if err != nil {
		return nil, fiber.NewError(fiber.StatusBadRequest, "file is required")
	}
	f, err := file.Open()
	if err != nil {
		return nil, fiber.NewError(fiber.StatusBadRequest, "cannot open file")
	}
	defer f.Close()

	xlsx, err := excelize.OpenReader(f)
	if err != nil {
		return nil, fiber.NewError(fiber.StatusBadRequest, "invalid excel file")
	}

	sheetName := xlsx.GetSheetName(0)
	rows, err := xlsx.GetRows(sheetName)
	if err != nil {
		return nil, fiber.NewError(fiber.StatusBadRequest, "cannot read sheet")
	}
	return rows, nil
}

// ImportExcel godoc
// @Summary      Import Stock Items จาก Excel
// @Tags         Stock
// @Security     BearerAuth
// @Accept       multipart/form-data
// @Produce      json
// @Param        file  formData  file  true  "Excel file"
// @Success      200   {object}  fiber.Map
// @Router       /stock/items/import [post]
func (h *StockItemHandler) ImportExcel(c *fiber.Ctx) error {
	rows, err := readStockItemExcelUpload(c)
	if err != nil {
		return err
	}

	parsedRows, errs := parseStockItemExcelRows(rows)

	ctx := context.Background()

	// Every stock_item row must link to an existing material_code — batch-check
	// so a typo'd/nonexistent mat_code is rejected per-row instead of silently
	// creating an unlinked stock_item.
	matCodes := make([]string, 0, len(parsedRows))
	seenCodes := map[string]bool{}
	for _, row := range parsedRows {
		if !seenCodes[row.MatCode] {
			seenCodes[row.MatCode] = true
			matCodes = append(matCodes, row.MatCode)
		}
	}
	existingCodes := map[string]bool{}
	if len(matCodes) > 0 {
		dbRows, qerr := h.db.Query(ctx,
			`SELECT mat_code FROM material_code WHERE mat_code = ANY($1)`, matCodes)
		if qerr != nil {
			return qerr
		}
		for dbRows.Next() {
			var code string
			if err := dbRows.Scan(&code); err != nil {
				dbRows.Close()
				return err
			}
			existingCodes[code] = true
		}
		dbRows.Close()
	}

	// Resolve each row's "COST CODE" (e.g. "FS10101") to a cost_subgroup_id by
	// matching the full concatenated subject_code||job_code||group_code||subgroup_code
	// against cost_subgroup's join chain — same convention as pr_approval.go/po.go's
	// forward resolution, done in reverse. A code with no match is left unresolved;
	// per the pattern PreviewImportExcel already uses for an unmatched mat_code
	// (code_not_found doesn't block the row), an unmatched cost_code doesn't fail
	// the row either — it's reported as a warning and the row still imports with
	// cost_subgroup_id left untouched.
	costCodes := make([]string, 0, len(parsedRows))
	seenCostCodes := map[string]bool{}
	for _, row := range parsedRows {
		if row.CostCode != "" && !seenCostCodes[row.CostCode] {
			seenCostCodes[row.CostCode] = true
			costCodes = append(costCodes, row.CostCode)
		}
	}
	costSubgroupByCode := map[string]int64{}
	if len(costCodes) > 0 {
		dbRows, qerr := h.db.Query(ctx, `
			SELECT ` + costCodeSQL("csub","cj","cg","csg") + ` AS cost_code,
			       ` + costCodeLegacySQL("csub","cj","cg","csg") + ` AS legacy_code,
			       csg.id
			FROM cost_subgroup csg
			JOIN cost_group   cg   ON cg.id   = csg.group_id
			JOIN cost_job     cj   ON cj.id   = cg.job_id
			JOIN cost_subject csub ON csub.id = cj.subject_id
			WHERE ` + costCodeSQL("csub","cj","cg","csg") + ` = ANY($1)
			   OR ` + costCodeLegacySQL("csub","cj","cg","csg") + ` = ANY($1)`,
			costCodes,
		)
		if qerr != nil {
			return qerr
		}
		for dbRows.Next() {
			var code, legacy string
			var id int64
			if err := dbRows.Scan(&code, &legacy, &id); err != nil {
				dbRows.Close()
				return err
			}
			costSubgroupByCode[code] = id
			costSubgroupByCode[legacy] = id // old-style input (OHG100100) keeps resolving
		}
		dbRows.Close()
	}

	// item_name and the auto-composed description both come from the material master
	// (mat_name + spec_description), not from any Excel column — see parseStockItemExcelRows'
	// header comment. description_store, in contrast, is the raw Excel DESCRIPTION cell,
	// stored verbatim and never auto-generated.
	masterByCode, err := fetchStockItemMaterialMaster(ctx, h.db, matCodes)
	if err != nil {
		return err
	}

	tx, err := h.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	imported := 0
	for _, row := range parsedRows {
		if !existingCodes[row.MatCode] {
			errs = append(errs, fmt.Sprintf("row %d: mat_code %s does not exist in material_code", row.RowNo, row.MatCode))
			continue
		}
		mi := masterByCode[row.MatCode] // zero value if inactive/not found despite existingCodes — item_name/description fall back to ""
		itemName := deref(mi.MatName)
		description := mi.composedDescription()
		descriptionStore := nullableCell(row.DescriptionStore)
		_, err = tx.Exec(ctx, `
			INSERT INTO stock_item (mat_code, item_name, description, description_store, item_type, unit, qty, unit_cost)
			VALUES ($1,$2,$3,$4,'CONSUMABLE',$5,$6,$7)
			ON CONFLICT (mat_code, warehouse_code) DO UPDATE
			SET item_name=EXCLUDED.item_name,
			    description=EXCLUDED.description,
			    description_store=EXCLUDED.description_store,
			    unit=EXCLUDED.unit,
			    qty=EXCLUDED.qty,
			    unit_cost=EXCLUDED.unit_cost,
			    updated_at=NOW()`,
			row.MatCode, itemName, description, descriptionStore, row.Unit, row.Qty, row.UnitCost,
		)
		if err != nil {
			errs = append(errs, fmt.Sprintf("row %d: %s", row.RowNo, err.Error()))
			continue
		}

		if row.CostCode != "" {
			if costSubgroupID, ok := costSubgroupByCode[row.CostCode]; ok {
				// Head cost codes can't be newly assigned; keeping the material's current code is fine.
				var curCost []int64
				var cur *int64
				if qerr := tx.QueryRow(ctx, `SELECT cost_subgroup_id FROM material_code WHERE mat_code=$1`, row.MatCode).Scan(&cur); qerr == nil && cur != nil {
					curCost = []int64{*cur}
				}
				if herr := requireNonHeadCostCodes(ctx, tx, []*int64{ptrID(costSubgroupID)}, curCost); herr != nil {
					errs = append(errs, fmt.Sprintf("row %d: %s — imported without setting Cost Code", row.RowNo, herr.Error()))
					continue
				}
				// cost_subgroup_id lives on material_code (joined out to stock_item via
				// mat_code), not on stock_item itself — that's what /master/stock's
				// "Cost Code" column actually reads.
				if _, err = tx.Exec(ctx,
					`UPDATE material_code SET cost_subgroup_id=$1, updated_at=NOW() WHERE mat_code=$2`,
					costSubgroupID, row.MatCode,
				); err != nil {
					errs = append(errs, fmt.Sprintf("row %d: failed to set cost_code: %s", row.RowNo, err.Error()))
					continue
				}
			} else {
				errs = append(errs, fmt.Sprintf("row %d: cost_code %s not found — imported without setting Cost Code", row.RowNo, row.CostCode))
			}
		}

		imported++
	}

	if err := tx.Commit(ctx); err != nil {
		return err
	}

	return c.JSON(fiber.Map{"success": true, "data": fiber.Map{
		"imported": imported,
		"errors":   errs,
	}})
}

// PreviewImportExcel godoc
// @Summary      Preview Stock Item import (ตรวจสอบ mat_code + รายละเอียดสินค้าเต็มรูปแบบ กับ material_code master ก่อนบันทึกจริง)
// @Description  Parses the same Excel file as /stock/items/import but does not write anything. Each row's mat_code is checked against material_code, joined out to mat_group/subgroup/mat_name/spec_size/brand/unit (LEFT JOIN — any link can be null). Per row: code_found, master (object with mat_code/group_name/subgroup_name/mat_name/spec_description/brand_name/unit_name, or null if code_found is false), description_store (the raw DESCRIPTION cell), and a derived status ("ok"|"code_not_found"). Response also includes a summary count of ok/code_not_found. Name-matching against the file's DESCRIPTION column was removed — the real file has no item-name column to compare against the master's composed mat_name + spec_description.
// @Tags         Stock
// @Security     BearerAuth
// @Accept       multipart/form-data
// @Produce      json
// @Param        file  formData  file  true  "Excel file"
// @Success      200   {object}  fiber.Map
// @Router       /stock/items/bulk/preview [post]
func (h *StockItemHandler) PreviewImportExcel(c *fiber.Ctx) error {
	rows, err := readStockItemExcelUpload(c)
	if err != nil {
		return err
	}

	parsedRows, errs := parseStockItemExcelRows(rows)

	ctx := context.Background()

	matCodes := uniqueMatCodes(parsedRows)
	masterByCode, err := fetchStockItemMaterialMaster(ctx, h.db, matCodes)
	if err != nil {
		return err
	}

	// Name-matching was dropped: there is no item-name column in the real file to compare
	// against the master's composed mat_name + spec_description (see conversation notes
	// "PART E") — every row with a resolvable mat_code is "ok", the only other outcome is
	// "code_not_found".
	previewRows := make([]fiber.Map, 0, len(parsedRows))
	okCount, notFoundCount := 0, 0
	for _, row := range parsedRows {
		mi, codeFound := masterByCode[row.MatCode]

		var masterOut any
		status := "code_not_found"
		if codeFound {
			masterOut = fiber.Map{
				"mat_code":         mi.MatCode,
				"group_name":       mi.GroupName,
				"subgroup_name":    mi.SubgroupName,
				"mat_name":         mi.MatName,
				"spec_description": mi.SpecDescription,
				"brand_name":       mi.BrandName,
				"unit_name":        mi.UnitName,
			}
			status = "ok"
		}

		switch status {
		case "ok":
			okCount++
		case "code_not_found":
			notFoundCount++
		}

		previewRows = append(previewRows, fiber.Map{
			"row_no":            row.RowNo,
			"mat_code":          row.MatCode,
			"description_store": row.DescriptionStore,
			"qty":               row.Qty,
			"unit":              row.Unit,
			"unit_cost":         row.UnitCost,
			"code_found":        codeFound,
			"master":            masterOut,
			"status":            status,
		})
	}

	return c.JSON(fiber.Map{"success": true, "data": fiber.Map{
		"rows": previewRows,
		"summary": fiber.Map{
			"total":          len(parsedRows),
			"ok":             okCount,
			"code_not_found": notFoundCount,
		},
		"errors": errs,
	}})
}

// deref returns the empty string for a nil pointer, otherwise the pointed-to value.
func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// normalizeItemName trims whitespace and collapses internal whitespace runs
// to a single space before a case-insensitive comparison, so cosmetic
// spacing differences between the Excel file and the material master don't
// register as a name mismatch.
func normalizeItemName(s string) string {
	return strings.ToLower(strings.Join(strings.Fields(s), " "))
}

func getCell(row []string, idx int) string {
	if idx < len(row) {
		return row[idx]
	}
	return ""
}

// sanitizeNumericCell strips thousands separators, currency symbols, and
// whitespace so values like "1,500.00" or "฿1,500" parse with ParseFloat.
func sanitizeNumericCell(s string) string {
	s = strings.TrimSpace(s)
	s = strings.ReplaceAll(s, ",", "")
	s = strings.ReplaceAll(s, "฿", "")
	s = strings.ReplaceAll(s, "$", "")
	s = strings.ReplaceAll(s, " ", "")
	return s
}

// Lookup godoc
// @Summary      หา stock qty_on_hand จาก mat_code (สำหรับหน้า PO)
// @Tags         Stock
// @Security     BearerAuth
// @Produce      json
// @Param        mat_code  query  string  true  "Material code"
// @Success      200  {object}  fiber.Map
// @Router       /stock/lookup [get]
func (h *StockItemHandler) Lookup(c *fiber.Ctx) error {
	matCode := strings.TrimSpace(c.Query("mat_code"))
	if matCode == "" {
		return fiber.NewError(fiber.StatusBadRequest, "mat_code is required")
	}
	ctx := context.Background()

	var itemName string
	var qtyOnHand float64
	// COUNT(inv.id) = 0 means the LEFT JOIN found no stock_inventory rows for this item at
	// all — trust stock_item.qty as authoritative in that case (per CLAUDE.md, stock_item.qty
	// is supposed to be a rollup of stock_inventory, but drift between the two is a known,
	// undetected issue since nothing enforces it — see mat_code=PA0200401300007, item_id=77).
	// When stock_inventory DOES have rows, keep summing those as the real per-location
	// breakdown, since that's the more granular source once it actually exists.
	err := h.db.QueryRow(ctx, `
		SELECT MAX(x.item_name), SUM(x.qty_on_hand) -- total of every warehouse
		FROM (
			SELECT si.item_name,
			       CASE WHEN COUNT(inv.id) = 0 THEN si.qty
			            ELSE COALESCE(SUM(inv.qty_on_hand), 0)
			       END AS qty_on_hand
			FROM stock_item si
			LEFT JOIN stock_inventory inv ON inv.item_id = si.id
			WHERE si.mat_code = $1
			GROUP BY si.id, si.item_name, si.qty
		) x
		HAVING COUNT(*) > 0`, matCode,
	).Scan(&itemName, &qtyOnHand)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return c.JSON(fiber.Map{"success": true, "data": fiber.Map{"mat_code": matCode, "found": false}})
		}
		return fiber.NewError(fiber.StatusInternalServerError, "stock lookup failed: "+err.Error())
	}

	return c.JSON(fiber.Map{"success": true, "data": fiber.Map{
		"mat_code":    matCode,
		"item_name":   itemName,
		"qty_on_hand": qtyOnHand,
		"found":       true,
	}})
}
