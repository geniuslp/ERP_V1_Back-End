package handlers

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"erp-api/internal/middleware"

	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// AssetHandler serves the asset register (IC > คลัง > คลัง Asset, migration 074).
// One asset row = one physical unit; units of the same material share mat_code and get asset_no '{mat_code}-{NNNN}'.
type AssetHandler struct{ db *pgxpool.Pool }

func NewAssetHandler(db *pgxpool.Pool) *AssetHandler { return &AssetHandler{db: db} }

const assetMaxPerCreate = 500

var assetStatuses = map[string]bool{"IN_STOCK": true, "IN_USE": true, "REPAIR": true, "LOST": true, "DISPOSED": true}

// assetMatNameSQL: "name spec" of material_code mc (joins mn / ss).
const assetMatNameSQL = `TRIM(COALESCE(mn.mat_name, '') || ' ' || COALESCE(ss.spec_description, ''))`

// formatAssetNo: mat_code + '-' + at least 4 digits.
func formatAssetNo(matCode string, seq int) string { return fmt.Sprintf("%s-%04d", matCode, seq) }

// assetFKError turns a foreign-key / check violation into a Thai 400 (the API sanitizer would otherwise hide it).
func assetFKError(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.Code {
		case "23503":
			switch {
			case strings.Contains(pgErr.ConstraintName, "warehouse"):
				return fiber.NewError(fiber.StatusBadRequest, "ไม่พบคลังที่เลือก")
			case strings.Contains(pgErr.ConstraintName, "location"):
				return fiber.NewError(fiber.StatusBadRequest, "ไม่พบตำแหน่งที่เลือก")
			case strings.Contains(pgErr.ConstraintName, "project"):
				return fiber.NewError(fiber.StatusBadRequest, "ไม่พบโครงการที่เลือก")
			case strings.Contains(pgErr.ConstraintName, "custodian"):
				return fiber.NewError(fiber.StatusBadRequest, "ไม่พบผู้ถือครองที่เลือก")
			case strings.Contains(pgErr.ConstraintName, "mat_code"):
				return fiber.NewError(fiber.StatusBadRequest, "ไม่พบรหัสวัสดุ")
			}
			return fiber.NewError(fiber.StatusBadRequest, "ข้อมูลอ้างอิงไม่ถูกต้อง")
		case "23514":
			return fiber.NewError(fiber.StatusBadRequest, "ข้อมูลไม่ถูกต้อง (ค่าติดลบหรือสถานะไม่ถูกต้อง)")
		}
	}
	return err
}

// checkLocationInWarehouse: a location that belongs to a warehouse must match the asset's warehouse.
func checkLocationInWarehouse(ctx context.Context, q interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}, location *string, warehouse string) error {
	if location == nil {
		return nil
	}
	var wh *string
	if err := q.QueryRow(ctx, `SELECT warehouse_code FROM location WHERE location_code=$1`, *location).Scan(&wh); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return fiber.NewError(fiber.StatusBadRequest, "ไม่พบตำแหน่งที่เลือก")
		}
		return err
	}
	if wh != nil && *wh != "" && *wh != warehouse {
		return fiber.NewError(fiber.StatusBadRequest, fmt.Sprintf("ตำแหน่ง %s ไม่ได้อยู่ในคลัง %s", *location, warehouse))
	}
	return nil
}

func trimPtr(s *string) *string {
	if s == nil {
		return nil
	}
	v := strings.TrimSpace(*s)
	if v == "" {
		return nil
	}
	return &v
}

// assetHome checks "exactly one home": a warehouse (คลัง Fac) or a project (คลังโครงการ). Returns them normalised.
func assetHome(warehouse string, project *string) (*string, *string, error) {
	wh := trimPtr(&warehouse)
	pj := trimPtr(project)
	if (wh == nil) == (pj == nil) {
		return nil, nil, fiber.NewError(fiber.StatusBadRequest, "กรุณาเลือกคลัง หรือ โครงการ อย่างใดอย่างหนึ่ง")
	}
	return wh, pj, nil
}

// assetHomeAllowed: may this user see / keep an asset at this home? Same rule as other project data
// (projectRelatedScopeSQL): unrestricted users (outside the Project department, ADMIN_CENTER, Board) may use any home;
// a Project-department user only their own projects — never a warehouse (project = nil).
func assetHomeAllowed(ctx context.Context, q interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}, userID int64, project *string) (bool, error) {
	var ok bool
	err := q.QueryRow(ctx, `SELECT COALESCE(`+projectRelatedScopeSQL("$1::bigint", "$2::varchar")+`, false)`, userID, project).Scan(&ok)
	return ok, err
}

var errAssetHomeForbidden = fiber.NewError(fiber.StatusForbidden, "ไม่มีสิทธิ์จัดการ Asset ของคลัง/โครงการนี้")

// Categories  GET /asset/categories
func (h *AssetHandler) Categories(c *fiber.Ctx) error {
	rows, err := h.db.Query(context.Background(),
		`SELECT id, code, name, order_type FROM asset_category WHERE is_active ORDER BY sort_order, id`)
	if err != nil {
		return err
	}
	defer rows.Close()
	type cat struct {
		ID        int16   `json:"id"`
		Code      string  `json:"code"`
		Name      string  `json:"name"`
		OrderType *string `json:"order_type"`
	}
	out := []cat{}
	for rows.Next() {
		var x cat
		if err := rows.Scan(&x.ID, &x.Code, &x.Name, &x.OrderType); err != nil {
			return err
		}
		out = append(out, x)
	}
	return c.JSON(fiber.Map{"success": true, "data": out})
}

// Materials  GET /asset/materials?search=  — small picker source: mat_code / name / unit (max 30 rows).
func (h *AssetHandler) Materials(c *fiber.Ctx) error {
	search := strings.TrimSpace(c.Query("search"))
	args := []any{}
	cond := matSearchSQL(search, &args, "mc.mat_code", assetMatNameSQL)
	order := matSearchRank(search, &args, "mc.mat_code", assetMatNameSQL)
	rows, err := h.db.Query(context.Background(), `
		SELECT mc.mat_code, `+assetMatNameSQL+`, u.unit_name
		FROM material_code mc
		JOIN mat_name mn ON mn.id = mc.mat_name_id
		LEFT JOIN spec_size ss ON ss.id = mc.spec_id
		LEFT JOIN unit u ON u.id = mc.unit_id
		WHERE `+cond+`
		ORDER BY `+order+`, mc.mat_code
		LIMIT 30`, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	type mat struct {
		MatCode  string  `json:"mat_code"`
		MatName  string  `json:"mat_name"`
		UnitName *string `json:"unit_name"`
	}
	out := []mat{}
	for rows.Next() {
		var m mat
		if err := rows.Scan(&m.MatCode, &m.MatName, &m.UnitName); err != nil {
			return err
		}
		out = append(out, m)
	}
	return c.JSON(fiber.Map{"success": true, "data": out})
}

type assetRow struct {
	ID              int64    `json:"id"`
	AssetNo         string   `json:"asset_no"`
	MatCode         string   `json:"mat_code"`
	MatName         string   `json:"mat_name"`
	UnitName        *string  `json:"unit_name"`
	CategoryID      int16    `json:"category_id"`
	CategoryCode    string   `json:"category_code"`
	CategoryName    string   `json:"category_name"`
	SerialNo        *string  `json:"serial_no"`
	BrandModel      *string  `json:"brand_model"`
	WarehouseCode   *string  `json:"warehouse_code"` // home = warehouse (คลัง Fac), or
	WarehouseName   *string  `json:"warehouse_name"`
	LocationCode    *string  `json:"location_code"`
	LocationName    *string  `json:"location_name"`
	ProjectCode     *string  `json:"project_code"` // home = project (คลังโครงการ) — exactly one of the two
	ProjectName     *string  `json:"project_name"`
	CustodianUserID *int64   `json:"custodian_user_id"`
	CustodianName   *string  `json:"custodian_name"`
	Status          string   `json:"status"`
	AcquiredDate    *string  `json:"acquired_date"`
	Cost            *float64 `json:"cost"`
	Remark          *string  `json:"remark"`
	UpdatedAt       string   `json:"updated_at"`
}

const assetSelectSQL = `
	SELECT a.id, a.asset_no, a.mat_code, ` + assetMatNameSQL + `, un.unit_name,
	       a.category_id, ac.code, ac.name, a.serial_no, a.brand_model,
	       a.warehouse_code, w.warehouse_name, a.location_code, l.location_name,
	       a.project_code, p.project_name, a.custodian_user_id, COALESCE(NULLIF(cu.full_name, ''), cu.username),
	       a.status, a.acquired_date::text, a.cost::float8, a.remark, to_char(a.updated_at, 'YYYY-MM-DD"T"HH24:MI:SS')
	FROM asset a
	JOIN asset_category ac ON ac.id = a.category_id
	JOIN material_code mc ON mc.mat_code = a.mat_code
	JOIN mat_name mn ON mn.id = mc.mat_name_id
	LEFT JOIN spec_size ss ON ss.id = mc.spec_id
	LEFT JOIN unit un ON un.id = mc.unit_id
	LEFT JOIN warehouse w ON w.warehouse_code = a.warehouse_code
	LEFT JOIN location l ON l.location_code = a.location_code
	LEFT JOIN project p ON p.project_code = a.project_code
	LEFT JOIN users cu ON cu.id = a.custodian_user_id`

func scanAsset(row pgx.Row) (assetRow, error) {
	var a assetRow
	err := row.Scan(&a.ID, &a.AssetNo, &a.MatCode, &a.MatName, &a.UnitName,
		&a.CategoryID, &a.CategoryCode, &a.CategoryName, &a.SerialNo, &a.BrandModel,
		&a.WarehouseCode, &a.WarehouseName, &a.LocationCode, &a.LocationName,
		&a.ProjectCode, &a.ProjectName, &a.CustodianUserID, &a.CustodianName,
		&a.Status, &a.AcquiredDate, &a.Cost, &a.Remark, &a.UpdatedAt)
	return a, err
}

// List  GET /asset?category=TOOL&home=warehouse|project&warehouse_code=&project_code=&status=&search=&page=&limit=
// search matches asset_no, mat_code, material name, serial no. Cost is hidden from users who may not see stock prices.
// Rows are limited by the project rule: a Project-department user sees only their projects' assets.
func (h *AssetHandler) List(c *fiber.Ctx) error {
	page := max(c.QueryInt("page", 1), 1)
	limit := min(max(c.QueryInt("limit", 20), 1), 200)
	where := []string{"TRUE"}
	args := []any{}
	add := func(cond string, v any) {
		args = append(args, v)
		where = append(where, strings.ReplaceAll(cond, "?", "$"+strconv.Itoa(len(args))))
	}
	if v := strings.TrimSpace(c.Query("category")); v != "" {
		add("ac.code = ?", v)
	}
	if v := strings.TrimSpace(c.Query("warehouse_code")); v != "" {
		add("a.warehouse_code = ?", v)
	}
	if v := strings.TrimSpace(c.Query("project_code")); v != "" {
		add("a.project_code = ?", v)
	}
	switch c.Query("home") {
	case "warehouse":
		where = append(where, "a.warehouse_code IS NOT NULL")
	case "project":
		where = append(where, "a.project_code IS NOT NULL")
	}
	if v := strings.TrimSpace(c.Query("status")); v != "" {
		add("a.status = ?", v)
	}
	if v := strings.TrimSpace(c.Query("mat_code")); v != "" {
		add("a.mat_code = ?", v)
	}
	if v := strings.TrimSpace(c.Query("search")); v != "" {
		add("(a.asset_no ILIKE '%' || ? || '%' OR a.serial_no ILIKE '%' || ? || '%' OR "+assetMatNameSQL+" ILIKE '%' || ? || '%')", v)
	}
	args = append(args, searchUserID(c))
	where = append(where, projectRelatedScopeSQL("$"+strconv.Itoa(len(args))+"::bigint", "a.project_code"))
	whereSQL := " WHERE " + strings.Join(where, " AND ")
	ctx := context.Background()

	var total int64
	if err := h.db.QueryRow(ctx, `SELECT COUNT(*) FROM asset a
		JOIN asset_category ac ON ac.id = a.category_id
		JOIN material_code mc ON mc.mat_code = a.mat_code
		JOIN mat_name mn ON mn.id = mc.mat_name_id
		LEFT JOIN spec_size ss ON ss.id = mc.spec_id`+whereSQL, args...).Scan(&total); err != nil {
		return err
	}
	listArgs := append(append([]any{}, args...), limit, (page-1)*limit)
	rows, err := h.db.Query(ctx, assetSelectSQL+whereSQL+`
		ORDER BY a.mat_code, a.asset_no
		LIMIT $`+strconv.Itoa(len(args)+1)+` OFFSET $`+strconv.Itoa(len(args)+2), listArgs...)
	if err != nil {
		return err
	}
	defer rows.Close()
	showPrice := canViewStockPrice(c, h.db)
	items := []assetRow{}
	for rows.Next() {
		a, err := scanAsset(rows)
		if err != nil {
			return err
		}
		if !showPrice {
			a.Cost = nil
		}
		items = append(items, a)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	return c.JSON(fiber.Map{"success": true, "data": items, "total": total, "page": page, "limit": limit, "show_price": showPrice})
}

type assetCreateRequest struct {
	MatCode       string   `json:"mat_code"`
	CategoryID    int16    `json:"category_id"`
	WarehouseCode string   `json:"warehouse_code"` // home: warehouse_code OR project_code, exactly one
	ProjectCode   *string  `json:"project_code"`
	LocationCode  *string  `json:"location_code"`
	Qty           int      `json:"qty"`
	SerialNo      *string  `json:"serial_no"` // only when qty = 1
	BrandModel    *string  `json:"brand_model"`
	AcquiredDate  *string  `json:"acquired_date"` // YYYY-MM-DD
	Cost          *float64 `json:"cost"`          // per unit
	Remark        *string  `json:"remark"`
}

// Create  POST /asset — registers qty units of one material; numbers are issued here, in the same transaction.
func (h *AssetHandler) Create(c *fiber.Ctx) error {
	claims := middleware.GetClaims(c)
	if claims == nil {
		return fiber.NewError(fiber.StatusUnauthorized, "unauthorized")
	}
	var req assetCreateRequest
	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid body")
	}
	req.MatCode = strings.TrimSpace(req.MatCode)
	req.LocationCode, req.SerialNo, req.BrandModel, req.Remark = trimPtr(req.LocationCode), trimPtr(req.SerialNo), trimPtr(req.BrandModel), trimPtr(req.Remark)
	req.AcquiredDate = trimPtr(req.AcquiredDate)
	homeWh, homePj, err := assetHome(req.WarehouseCode, req.ProjectCode)
	if err != nil {
		return err
	}
	switch {
	case req.MatCode == "":
		return fiber.NewError(fiber.StatusBadRequest, "กรุณาเลือกรหัสวัสดุ")
	case req.CategoryID <= 0:
		return fiber.NewError(fiber.StatusBadRequest, "กรุณาเลือกประเภท Asset")
	case req.Qty < 1 || req.Qty > assetMaxPerCreate:
		return fiber.NewError(fiber.StatusBadRequest, fmt.Sprintf("จำนวนต้องอยู่ระหว่าง 1 ถึง %d", assetMaxPerCreate))
	case req.SerialNo != nil && req.Qty != 1:
		return fiber.NewError(fiber.StatusBadRequest, "ระบุ Serial No. ได้เมื่อเพิ่มทีละ 1 ชิ้นเท่านั้น")
	case req.Cost != nil && (*req.Cost < 0 || math.IsNaN(*req.Cost) || math.IsInf(*req.Cost, 0)):
		return fiber.NewError(fiber.StatusBadRequest, "ราคาต้องไม่ติดลบ")
	}
	if req.AcquiredDate != nil {
		if _, err := time.Parse("2006-01-02", *req.AcquiredDate); err != nil {
			return fiber.NewError(fiber.StatusBadRequest, "วันที่ได้มาไม่ถูกต้อง")
		}
	}

	ctx := context.Background()
	tx, err := h.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var catOK bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM asset_category WHERE id=$1 AND is_active)`, req.CategoryID).Scan(&catOK); err != nil {
		return err
	}
	if !catOK {
		return fiber.NewError(fiber.StatusBadRequest, "ไม่พบประเภท Asset")
	}
	if ok, err := assetHomeAllowed(ctx, tx, claims.UserID, homePj); err != nil {
		return err
	} else if !ok {
		return errAssetHomeForbidden
	}
	if err := checkLocationInWarehouse(ctx, tx, req.LocationCode, derefStr(homeWh)); err != nil {
		return err
	}

	// Reserve qty numbers for this mat_code. The counter row is locked by the upsert, so concurrent creates
	// of the same material wait and never get the same numbers. A first-time counter starts after any
	// asset_no already in the table (e.g. imported with their own numbers).
	var lastSeq int
	if err := tx.QueryRow(ctx, `
		INSERT INTO asset_number_counter (mat_code, last_seq)
		VALUES ($1::varchar, COALESCE((SELECT MAX(NULLIF(regexp_replace(substr(asset_no, length($1::varchar) + 2), '\D', '', 'g'), '')::int)
		                       FROM asset WHERE mat_code = $1::varchar AND asset_no LIKE $1::varchar || '-%'), 0) + $2::int)
		ON CONFLICT (mat_code) DO UPDATE SET last_seq = asset_number_counter.last_seq + $2::int
		RETURNING last_seq`, req.MatCode, req.Qty).Scan(&lastSeq); err != nil {
		return assetFKError(err)
	}
	first := lastSeq - req.Qty + 1

	nos := make([]string, 0, req.Qty)
	for seq := first; seq <= lastSeq; seq++ {
		no := formatAssetNo(req.MatCode, seq)
		var id int64
		if err := tx.QueryRow(ctx, `
			INSERT INTO asset (asset_no, mat_code, category_id, serial_no, brand_model, warehouse_code, project_code, location_code,
			                   acquired_date, cost, remark, created_by, updated_by)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9::date,$10,$11,$12,$12)
			RETURNING id`,
			no, req.MatCode, req.CategoryID, req.SerialNo, req.BrandModel, homeWh, homePj, req.LocationCode,
			req.AcquiredDate, req.Cost, req.Remark, claims.UserID).Scan(&id); err != nil {
			return assetFKError(err)
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO asset_movement (asset_id, action, to_warehouse_code, to_project_code, to_location_code, to_status, remark, moved_by)
			VALUES ($1,'CREATE',$2,$3,$4,'IN_STOCK',$5,$6)`, id, homeWh, homePj, req.LocationCode, req.Remark, claims.UserID); err != nil {
			return err
		}
		nos = append(nos, no)
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	return c.Status(fiber.StatusCreated).JSON(fiber.Map{"success": true, "message": fmt.Sprintf("เพิ่ม Asset %d ชิ้นเรียบร้อย", len(nos)), "data": fiber.Map{"asset_nos": nos}})
}

type assetUpdateRequest struct {
	SerialNo        *string  `json:"serial_no"`
	BrandModel      *string  `json:"brand_model"`
	WarehouseCode   string   `json:"warehouse_code"` // home: warehouse_code OR project_code, exactly one
	ProjectCode     *string  `json:"project_code"`
	LocationCode    *string  `json:"location_code"`
	CustodianUserID *int64   `json:"custodian_user_id"`
	Status          string   `json:"status"`
	AcquiredDate    *string  `json:"acquired_date"`
	Cost            *float64 `json:"cost"`
	Remark          *string  `json:"remark"`
	// MovementRemark: why it changed (stored on the history row only).
	MovementRemark *string `json:"movement_remark"`
}

func strPtrEq(a, b *string) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}
func int64PtrEq(a, b *int64) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

// Update  PUT /asset/:id — full replace of the editable fields; home (warehouse / project) / location / custodian /
// status changes are written to asset_movement. The user must be allowed both the old and the new home.
// Cost is only changed by users who may see stock prices (others' requests keep the stored cost).
func (h *AssetHandler) Update(c *fiber.Ctx) error {
	claims := middleware.GetClaims(c)
	if claims == nil {
		return fiber.NewError(fiber.StatusUnauthorized, "unauthorized")
	}
	id, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid id")
	}
	var req assetUpdateRequest
	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid body")
	}
	req.SerialNo, req.BrandModel, req.LocationCode, req.Remark = trimPtr(req.SerialNo), trimPtr(req.BrandModel), trimPtr(req.LocationCode), trimPtr(req.Remark)
	req.AcquiredDate, req.MovementRemark = trimPtr(req.AcquiredDate), trimPtr(req.MovementRemark)
	homeWh, homePj, err := assetHome(req.WarehouseCode, req.ProjectCode)
	if err != nil {
		return err
	}
	if !assetStatuses[req.Status] {
		return fiber.NewError(fiber.StatusBadRequest, "สถานะไม่ถูกต้อง")
	}
	if req.Cost != nil && (*req.Cost < 0 || math.IsNaN(*req.Cost) || math.IsInf(*req.Cost, 0)) {
		return fiber.NewError(fiber.StatusBadRequest, "ราคาต้องไม่ติดลบ")
	}
	if req.AcquiredDate != nil {
		if _, err := time.Parse("2006-01-02", *req.AcquiredDate); err != nil {
			return fiber.NewError(fiber.StatusBadRequest, "วันที่ได้มาไม่ถูกต้อง")
		}
	}
	if req.CustodianUserID != nil && *req.CustodianUserID <= 0 {
		req.CustodianUserID = nil
	}

	ctx := context.Background()
	tx, err := h.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var oldStatus string
	var oldWh, oldLoc, oldProject *string
	var oldCust *int64
	var oldCost *float64
	if err := tx.QueryRow(ctx, `
		SELECT warehouse_code, location_code, project_code, custodian_user_id, status, cost::float8
		FROM asset WHERE id=$1 FOR UPDATE`, id).Scan(&oldWh, &oldLoc, &oldProject, &oldCust, &oldStatus, &oldCost); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return fiber.NewError(fiber.StatusNotFound, "ไม่พบ Asset")
		}
		return err
	}
	for _, pj := range []*string{oldProject, homePj} {
		if ok, err := assetHomeAllowed(ctx, tx, claims.UserID, pj); err != nil {
			return err
		} else if !ok {
			return errAssetHomeForbidden
		}
	}
	if err := checkLocationInWarehouse(ctx, tx, req.LocationCode, derefStr(homeWh)); err != nil {
		return err
	}
	cost := req.Cost
	if !canViewStockPrice(c, h.db) {
		cost = oldCost
	}

	if _, err := tx.Exec(ctx, `
		UPDATE asset SET serial_no=$1, brand_model=$2, warehouse_code=$3, location_code=$4, custodian_user_id=$5,
		       status=$6, acquired_date=$7::date, cost=$8, remark=$9, updated_at=now(), updated_by=$10, project_code=$12
		WHERE id=$11`,
		req.SerialNo, req.BrandModel, homeWh, req.LocationCode, req.CustodianUserID,
		req.Status, req.AcquiredDate, cost, req.Remark, claims.UserID, id, homePj); err != nil {
		return assetFKError(err)
	}

	whChanged := !strPtrEq(oldWh, homeWh)
	pjChanged := !strPtrEq(oldProject, homePj)
	locChanged := !strPtrEq(oldLoc, req.LocationCode)
	custChanged := !int64PtrEq(oldCust, req.CustodianUserID)
	statusChanged := oldStatus != req.Status
	if whChanged || pjChanged || locChanged || custChanged || statusChanged || req.MovementRemark != nil {
		pick := func(changed bool, from, to any) (any, any) {
			if !changed {
				return nil, nil
			}
			return from, to
		}
		fw, tw := pick(whChanged, oldWh, homeWh)
		fp, tp := pick(pjChanged, oldProject, homePj)
		fl, tl := pick(locChanged, oldLoc, req.LocationCode)
		fc, tc := pick(custChanged, oldCust, req.CustodianUserID)
		fs, ts := pick(statusChanged, oldStatus, req.Status)
		if _, err := tx.Exec(ctx, `
			INSERT INTO asset_movement (asset_id, action, from_warehouse_code, to_warehouse_code, from_location_code, to_location_code,
			                            from_custodian_id, to_custodian_id, from_status, to_status, remark, moved_by,
			                            from_project_code, to_project_code)
			VALUES ($1,'UPDATE',$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)`,
			id, fw, tw, fl, tl, fc, tc, fs, ts, req.MovementRemark, claims.UserID, fp, tp); err != nil {
			return err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	return c.JSON(fiber.Map{"success": true, "message": "บันทึกเรียบร้อย"})
}

// Movements  GET /asset/:id/movements — history, newest first (same visibility rule as the list).
func (h *AssetHandler) Movements(c *fiber.Ctx) error {
	id, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid id")
	}
	var project *string
	if err := h.db.QueryRow(context.Background(), `SELECT project_code FROM asset WHERE id=$1`, id).Scan(&project); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return fiber.NewError(fiber.StatusNotFound, "ไม่พบ Asset")
		}
		return err
	}
	if ok, err := assetHomeAllowed(context.Background(), h.db, searchUserID(c), project); err != nil {
		return err
	} else if !ok {
		return fiber.NewError(fiber.StatusNotFound, "ไม่พบ Asset")
	}
	rows, err := h.db.Query(context.Background(), `
		SELECT m.id, m.action, m.from_warehouse_code, m.to_warehouse_code, m.from_location_code, m.to_location_code,
		       m.from_project_code, m.to_project_code,
		       COALESCE(NULLIF(fu.full_name, ''), fu.username), COALESCE(NULLIF(tu.full_name, ''), tu.username),
		       m.from_status, m.to_status, m.remark, to_char(m.moved_at, 'YYYY-MM-DD"T"HH24:MI:SS'),
		       COALESCE(NULLIF(mu.full_name, ''), mu.username, '')
		FROM asset_movement m
		LEFT JOIN users fu ON fu.id = m.from_custodian_id
		LEFT JOIN users tu ON tu.id = m.to_custodian_id
		LEFT JOIN users mu ON mu.id = m.moved_by
		WHERE m.asset_id = $1
		ORDER BY m.moved_at DESC, m.id DESC`, id)
	if err != nil {
		return err
	}
	defer rows.Close()
	type mv struct {
		ID            int64   `json:"id"`
		Action        string  `json:"action"`
		FromWarehouse *string `json:"from_warehouse_code"`
		ToWarehouse   *string `json:"to_warehouse_code"`
		FromLocation  *string `json:"from_location_code"`
		ToLocation    *string `json:"to_location_code"`
		FromProject   *string `json:"from_project_code"`
		ToProject     *string `json:"to_project_code"`
		FromCustodian *string `json:"from_custodian_name"`
		ToCustodian   *string `json:"to_custodian_name"`
		FromStatus    *string `json:"from_status"`
		ToStatus      *string `json:"to_status"`
		Remark        *string `json:"remark"`
		MovedAt       string  `json:"moved_at"`
		MovedBy       string  `json:"moved_by_name"`
	}
	out := []mv{}
	for rows.Next() {
		var m mv
		if err := rows.Scan(&m.ID, &m.Action, &m.FromWarehouse, &m.ToWarehouse, &m.FromLocation, &m.ToLocation,
			&m.FromProject, &m.ToProject, &m.FromCustodian, &m.ToCustodian, &m.FromStatus, &m.ToStatus, &m.Remark,
			&m.MovedAt, &m.MovedBy); err != nil {
			return err
		}
		out = append(out, m)
	}
	return c.JSON(fiber.Map{"success": true, "data": out})
}
