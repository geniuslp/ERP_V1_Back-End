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
	"github.com/jackc/pgx/v5/pgconn"
)

// Bulk import of the asset register (Excel template on the คลัง Asset page).

const assetBulkMaxRows = 2000
const assetBulkMaxUnits = 5000

type assetBulkRow struct {
	RowNo         int      `json:"row_no"` // Excel row number, echoed in errors
	MatCode       string   `json:"mat_code"`
	Category      string   `json:"category"`       // OFFICE_EQUIPMENT | MACHINE | TOOL (asset_category.code)
	WarehouseCode string   `json:"warehouse_code"` // home: warehouse_code OR project_code, exactly one
	ProjectCode   *string  `json:"project_code"`
	LocationCode  *string  `json:"location_code"`
	Qty           int      `json:"qty"`      // used when asset_no is empty: that many units get new numbers
	AssetNo       *string  `json:"asset_no"` // existing number of an old unit ('{mat_code}-{digits}'); qty must be 1
	SerialNo      *string  `json:"serial_no"`
	BrandModel    *string  `json:"brand_model"`
	AcquiredDate  *string  `json:"acquired_date"`
	Cost          *float64 `json:"cost"`
	Remark        *string  `json:"remark"`
}

type assetBulkError struct {
	RowNo   int    `json:"row_no"`
	Message string `json:"message"`
}

// assetNoSeq returns the running number of '{matCode}-{digits}', or ok=false when the number has another shape.
func assetNoSeq(matCode, assetNo string) (int, bool) {
	prefix := matCode + "-"
	if !strings.HasPrefix(assetNo, prefix) {
		return 0, false
	}
	digits := assetNo[len(prefix):]
	if digits == "" {
		return 0, false
	}
	for _, ch := range digits {
		if ch < '0' || ch > '9' {
			return 0, false
		}
	}
	n, err := strconv.Atoi(digits)
	return n, err == nil && n > 0
}

// BulkCreate  POST /asset/bulk  {rows: [...]}
// Every row is checked first; if any row is wrong nothing is saved and the answer is 400 with errors[] (row_no +
// Thai message). Otherwise everything is saved in one transaction: rows with asset_no keep that number (old units
// already labelled), the per-material counters are moved past them, then rows without asset_no get new numbers.
func (h *AssetHandler) BulkCreate(c *fiber.Ctx) error {
	claims := middleware.GetClaims(c)
	if claims == nil {
		return fiber.NewError(fiber.StatusUnauthorized, "unauthorized")
	}
	var req struct {
		Rows []assetBulkRow `json:"rows"`
	}
	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid body")
	}
	if len(req.Rows) == 0 {
		return fiber.NewError(fiber.StatusBadRequest, "ไม่มีข้อมูลที่จะนำเข้า")
	}
	if len(req.Rows) > assetBulkMaxRows {
		return fiber.NewError(fiber.StatusBadRequest, fmt.Sprintf("นำเข้าได้ครั้งละไม่เกิน %d แถว", assetBulkMaxRows))
	}
	ctx := context.Background()

	// normalise + collect lookups
	matSet, whSet, locSet, noSet, pjSet := map[string]bool{}, map[string]bool{}, map[string]bool{}, map[string]bool{}, map[string]bool{}
	for i := range req.Rows {
		r := &req.Rows[i]
		if r.RowNo <= 0 {
			r.RowNo = i + 2 // header is row 1
		}
		r.MatCode = strings.TrimSpace(r.MatCode)
		r.Category = strings.ToUpper(strings.TrimSpace(r.Category))
		r.WarehouseCode = strings.TrimSpace(r.WarehouseCode)
		r.ProjectCode = trimPtr(r.ProjectCode)
		r.LocationCode, r.AssetNo, r.SerialNo = trimPtr(r.LocationCode), trimPtr(r.AssetNo), trimPtr(r.SerialNo)
		r.BrandModel, r.AcquiredDate, r.Remark = trimPtr(r.BrandModel), trimPtr(r.AcquiredDate), trimPtr(r.Remark)
		if r.AssetNo != nil && r.Qty == 0 {
			r.Qty = 1
		}
		matSet[r.MatCode] = true
		whSet[r.WarehouseCode] = true
		if r.ProjectCode != nil {
			pjSet[*r.ProjectCode] = true
		}
		if r.LocationCode != nil {
			locSet[*r.LocationCode] = true
		}
		if r.AssetNo != nil {
			noSet[*r.AssetNo] = true
		}
	}
	keys := func(m map[string]bool) []string {
		out := make([]string, 0, len(m))
		for k := range m {
			out = append(out, k)
		}
		return out
	}
	existsSet := func(sql string, vals []string) (map[string]bool, error) {
		out := map[string]bool{}
		rows, err := h.db.Query(ctx, sql, vals)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		for rows.Next() {
			var v string
			if err := rows.Scan(&v); err != nil {
				return nil, err
			}
			out[v] = true
		}
		return out, rows.Err()
	}
	mats, err := existsSet(`SELECT mat_code FROM material_code WHERE mat_code = ANY($1)`, keys(matSet))
	if err != nil {
		return err
	}
	whs, err := existsSet(`SELECT warehouse_code FROM warehouse WHERE warehouse_code = ANY($1)`, keys(whSet))
	if err != nil {
		return err
	}
	takenNos, err := existsSet(`SELECT asset_no FROM asset WHERE asset_no = ANY($1)`, keys(noSet))
	if err != nil {
		return err
	}
	pjs, err := existsSet(`SELECT project_code FROM project WHERE project_code = ANY($1)`, keys(pjSet))
	if err != nil {
		return err
	}
	// visibility per home (nil key "" = warehouse assets)
	allowed := map[string]bool{}
	allowedHome := func(pj *string) (bool, error) {
		key := ""
		if pj != nil {
			key = *pj
		}
		if v, ok := allowed[key]; ok {
			return v, nil
		}
		v, err := assetHomeAllowed(ctx, h.db, claims.UserID, pj)
		allowed[key] = v
		return v, err
	}
	locWh := map[string]*string{}
	locRows, err := h.db.Query(ctx, `SELECT location_code, warehouse_code FROM location WHERE location_code = ANY($1)`, keys(locSet))
	if err != nil {
		return err
	}
	for locRows.Next() {
		var code string
		var wh *string
		if err := locRows.Scan(&code, &wh); err != nil {
			locRows.Close()
			return err
		}
		locWh[code] = wh
	}
	locRows.Close()
	cats := map[string]int16{}
	catRows, err := h.db.Query(ctx, `SELECT code, id FROM asset_category WHERE is_active`)
	if err != nil {
		return err
	}
	for catRows.Next() {
		var code string
		var id int16
		if err := catRows.Scan(&code, &id); err != nil {
			catRows.Close()
			return err
		}
		cats[code] = id
	}
	catRows.Close()

	// validate every row
	errs := []assetBulkError{}
	bad := func(r assetBulkRow, msg string) { errs = append(errs, assetBulkError{r.RowNo, msg}) }
	seenNo := map[string]int{}
	units := 0
	for _, r := range req.Rows {
		before := len(errs)
		switch {
		case r.MatCode == "":
			bad(r, "ไม่ได้ระบุ mat_code")
		case !mats[r.MatCode]:
			bad(r, "ไม่พบ mat_code "+r.MatCode)
		}
		if _, ok := cats[r.Category]; !ok {
			bad(r, "category ต้องเป็น OFFICE_EQUIPMENT, MACHINE หรือ TOOL")
		}
		switch {
		case (r.WarehouseCode == "") == (r.ProjectCode == nil):
			bad(r, "ระบุ warehouse_code หรือ project_code อย่างใดอย่างหนึ่ง")
		case r.WarehouseCode != "" && !whs[r.WarehouseCode]:
			bad(r, "ไม่พบคลัง "+r.WarehouseCode)
		case r.ProjectCode != nil && !pjs[*r.ProjectCode]:
			bad(r, "ไม่พบโครงการ "+*r.ProjectCode)
		default:
			if ok, err := allowedHome(r.ProjectCode); err != nil {
				return err
			} else if !ok {
				if r.ProjectCode != nil {
					bad(r, "ไม่มีสิทธิ์เพิ่ม Asset ในโครงการ "+*r.ProjectCode)
				} else {
					bad(r, "ไม่มีสิทธิ์เพิ่ม Asset ในคลัง "+r.WarehouseCode)
				}
			}
		}
		if r.LocationCode != nil {
			wh, ok := locWh[*r.LocationCode]
			if !ok {
				bad(r, "ไม่พบตำแหน่ง "+*r.LocationCode)
			} else if wh != nil && *wh != "" && *wh != r.WarehouseCode {
				bad(r, fmt.Sprintf("ตำแหน่ง %s ไม่ได้อยู่ในคลัง %s", *r.LocationCode, r.WarehouseCode))
			}
		}
		if r.AssetNo != nil {
			if r.Qty != 1 {
				bad(r, "แถวที่ระบุ asset_no ต้องมี qty = 1")
			}
			if _, ok := assetNoSeq(r.MatCode, *r.AssetNo); !ok {
				bad(r, fmt.Sprintf("asset_no %s ต้องเป็นรูปแบบ %s-0001", *r.AssetNo, r.MatCode))
			} else if takenNos[*r.AssetNo] {
				bad(r, "asset_no "+*r.AssetNo+" มีอยู่ในระบบแล้ว")
			} else if prev, dup := seenNo[*r.AssetNo]; dup {
				bad(r, fmt.Sprintf("asset_no %s ซ้ำกับแถว %d", *r.AssetNo, prev))
			} else {
				seenNo[*r.AssetNo] = r.RowNo
			}
		} else if r.Qty < 1 || r.Qty > assetMaxPerCreate {
			bad(r, fmt.Sprintf("qty ต้องอยู่ระหว่าง 1 ถึง %d", assetMaxPerCreate))
		}
		if r.SerialNo != nil && r.Qty != 1 {
			bad(r, "ระบุ serial_no ได้เมื่อ qty = 1 เท่านั้น")
		}
		if r.AcquiredDate != nil {
			if _, err := time.Parse("2006-01-02", *r.AcquiredDate); err != nil {
				bad(r, "acquired_date ต้องเป็นรูปแบบ YYYY-MM-DD")
			}
		}
		if r.Cost != nil && (*r.Cost < 0 || math.IsNaN(*r.Cost) || math.IsInf(*r.Cost, 0)) {
			bad(r, "cost ต้องไม่ติดลบ")
		}
		if len(errs) == before {
			units += r.Qty
		}
	}
	if units > assetBulkMaxUnits {
		errs = append(errs, assetBulkError{0, fmt.Sprintf("นำเข้าได้ครั้งละไม่เกิน %d ชิ้น (ไฟล์นี้ %d ชิ้น)", assetBulkMaxUnits, units)})
	}
	if len(errs) > 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"success": false, "error": fmt.Sprintf("พบข้อผิดพลาด %d รายการ ยังไม่ได้บันทึกข้อมูล", len(errs)), "errors": errs,
		})
	}

	tx, err := h.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	insert := func(r assetBulkRow, no string) error {
		var id int64
		if err := tx.QueryRow(ctx, `
			INSERT INTO asset (asset_no, mat_code, category_id, serial_no, brand_model, warehouse_code, project_code, location_code,
			                   acquired_date, cost, remark, created_by, updated_by)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9::date,$10,$11,$12,$12)
			RETURNING id`,
			no, r.MatCode, cats[r.Category], r.SerialNo, r.BrandModel, trimPtr(&r.WarehouseCode), r.ProjectCode, r.LocationCode,
			r.AcquiredDate, r.Cost, r.Remark, claims.UserID).Scan(&id); err != nil {
			return assetFKError(err)
		}
		_, err := tx.Exec(ctx, `
			INSERT INTO asset_movement (asset_id, action, to_warehouse_code, to_project_code, to_location_code, to_status, remark, moved_by)
			VALUES ($1,'CREATE',$2,$3,$4,'IN_STOCK',$5,$6)`, id, trimPtr(&r.WarehouseCode), r.ProjectCode, r.LocationCode, "นำเข้าจาก Excel", claims.UserID)
		return err
	}

	// 1. units that already have a number
	maxSeq := map[string]int{}
	created := 0
	for _, r := range req.Rows {
		if r.AssetNo == nil {
			continue
		}
		if err := insert(r, *r.AssetNo); err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "23505" {
				return fiber.NewError(fiber.StatusConflict, fmt.Sprintf("แถว %d: asset_no %s มีอยู่ในระบบแล้ว", r.RowNo, *r.AssetNo))
			}
			return err
		}
		seq, _ := assetNoSeq(r.MatCode, *r.AssetNo)
		maxSeq[r.MatCode] = max(maxSeq[r.MatCode], seq)
		created++
	}
	// 2. move each touched counter past the highest imported number (never backwards)
	for mat, seq := range maxSeq {
		if _, err := tx.Exec(ctx, `
			INSERT INTO asset_number_counter (mat_code, last_seq) VALUES ($1, $2)
			ON CONFLICT (mat_code) DO UPDATE SET last_seq = GREATEST(asset_number_counter.last_seq, EXCLUDED.last_seq)`,
			mat, seq); err != nil {
			return err
		}
	}
	// 3. new numbers for the rest (same counter rule as Create)
	for _, r := range req.Rows {
		if r.AssetNo != nil {
			continue
		}
		var lastSeq int
		if err := tx.QueryRow(ctx, `
			INSERT INTO asset_number_counter (mat_code, last_seq)
			VALUES ($1::varchar, COALESCE((SELECT MAX(NULLIF(regexp_replace(substr(asset_no, length($1::varchar) + 2), '\D', '', 'g'), '')::int)
			                       FROM asset WHERE mat_code = $1::varchar AND asset_no LIKE $1::varchar || '-%'), 0) + $2::int)
			ON CONFLICT (mat_code) DO UPDATE SET last_seq = asset_number_counter.last_seq + $2::int
			RETURNING last_seq`, r.MatCode, r.Qty).Scan(&lastSeq); err != nil {
			return assetFKError(err)
		}
		for seq := lastSeq - r.Qty + 1; seq <= lastSeq; seq++ {
			if err := insert(r, formatAssetNo(r.MatCode, seq)); err != nil {
				return err
			}
			created++
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	return c.JSON(fiber.Map{"success": true, "message": fmt.Sprintf("นำเข้า Asset %d ชิ้นเรียบร้อย", created), "data": fiber.Map{"created": created}})
}
