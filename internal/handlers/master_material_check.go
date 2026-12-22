package handlers

import (
	"context"

	"github.com/gofiber/fiber/v2"
)

const maxCheckMatCodes = 5000

type existingMaterial struct {
	MatCode         string  `json:"mat_code"`
	MatName         *string `json:"mat_name"`
	SpecDescription *string `json:"spec_description"`
	BrandName       *string `json:"brand_name"`
	UnitName        *string `json:"unit_name"`
	IsActive        bool    `json:"is_active"`
}

// similarMaterial is an existing material that differs from a row of the file in exactly ONE of sub group /
// material name / spec / brand / unit (the group follows the sub group), so it has another mat_code.
// Diff says which one: subgroup | name | spec | brand | unit.
type similarMaterial struct {
	ForCode         string  `json:"for_code"` // the file row's own mat_code
	MatCode         string  `json:"mat_code"`
	Diff            string  `json:"diff"`
	SubgroupCode    string  `json:"subgroup_code"`
	MatNameCode     string  `json:"mat_name_code"`
	SpecCode        string  `json:"spec_code"`
	BrandCode       string  `json:"brand_code"`
	UnitCode        string  `json:"unit_code"`
	MatName         *string `json:"mat_name"`
	SpecDescription *string `json:"spec_description"`
	BrandName       *string `json:"brand_name"`
	UnitName        *string `json:"unit_name"`
}

const similarMaterialsSQL = `
WITH k AS (
	SELECT * FROM unnest($1::text[], $2::text[], $3::text[], $4::text[], $5::text[], $6::text[], $7::text[])
	       AS k(for_code, g, sg, mn, sp, br, un)
), m AS (
	SELECT mc.mat_code, g.group_code AS g, sg.subgroup_code AS sg, mn.mat_name_code AS mn, ss.spec_code AS sp,
	       b.brand_code AS br, u.unit_code AS un, mn.mat_name, ss.spec_description, b.brand_name, u.unit_name
	FROM material_code mc
	JOIN mat_group g  ON g.id  = mc.group_id
	JOIN subgroup sg  ON sg.id = mc.subgroup_id
	JOIN mat_name mn  ON mn.id = mc.mat_name_id
	JOIN spec_size ss ON ss.id = mc.spec_id
	JOIN brand b      ON b.id  = mc.brand_id
	JOIN unit u       ON u.id  = mc.unit_id
)
SELECT k.for_code, m.mat_code, 'subgroup' AS diff, m.sg, m.mn, m.sp, m.br, m.un, m.mat_name, m.spec_description, m.brand_name, m.unit_name
  FROM k JOIN m ON m.g = k.g AND m.mn = k.mn AND m.sp = k.sp AND m.br = k.br AND m.un = k.un AND m.sg <> k.sg
UNION ALL
SELECT k.for_code, m.mat_code, 'name', m.sg, m.mn, m.sp, m.br, m.un, m.mat_name, m.spec_description, m.brand_name, m.unit_name
  FROM k JOIN m ON m.g = k.g AND m.sg = k.sg AND m.sp = k.sp AND m.br = k.br AND m.un = k.un AND m.mn <> k.mn
UNION ALL
SELECT k.for_code, m.mat_code, 'spec', m.sg, m.mn, m.sp, m.br, m.un, m.mat_name, m.spec_description, m.brand_name, m.unit_name
  FROM k JOIN m ON m.g = k.g AND m.sg = k.sg AND m.mn = k.mn AND m.br = k.br AND m.un = k.un AND m.sp <> k.sp
UNION ALL
SELECT k.for_code, m.mat_code, 'brand', m.sg, m.mn, m.sp, m.br, m.un, m.mat_name, m.spec_description, m.brand_name, m.unit_name
  FROM k JOIN m ON m.g = k.g AND m.sg = k.sg AND m.mn = k.mn AND m.sp = k.sp AND m.un = k.un AND m.br <> k.br
UNION ALL
SELECT k.for_code, m.mat_code, 'unit', m.sg, m.mn, m.sp, m.br, m.un, m.mat_name, m.spec_description, m.brand_name, m.unit_name
  FROM k JOIN m ON m.g = k.g AND m.sg = k.sg AND m.mn = k.mn AND m.sp = k.sp AND m.br = k.br AND m.un <> k.un
ORDER BY 1, 2`

type checkMatItem struct {
	MatCode      string `json:"mat_code"`
	GroupCode    string `json:"group_code"`
	SubgroupCode string `json:"subgroup_code"`
	MatNameCode  string `json:"mat_name_code"`
	SpecCode     string `json:"spec_code"`
	BrandCode    string `json:"brand_code"`
	UnitCode     string `json:"unit_code"`
}

// CheckMaterialCodes godoc
// @Summary      Which of these materials already exist, or exist with another unit
// @Description  Used by the material import preview before anything is saved: POST /master/materials/bulk is an upsert, so a code that already exists would be silently overwritten. Body items[] = the file rows (mat_code + its group / subgroup / name / spec / brand / unit codes). Returns data = existing rows for those mat_codes, and similar = existing materials that differ from a file row in exactly one of subgroup / name / spec / brand / unit (diff says which), tagged with for_code. At most 5000 items per call.
// @Tags         Master
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Success      200  {object}  fiber.Map
// @Router       /master/materials/check-codes [post]
func (h *MasterHandler) CheckMaterialCodes(c *fiber.Ctx) error {
	var req struct {
		Items []checkMatItem `json:"items"`
	}
	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "ข้อมูลที่ส่งมาไม่ถูกต้อง")
	}
	if len(req.Items) > maxCheckMatCodes {
		return fiber.NewError(fiber.StatusBadRequest, "ตรวจได้ครั้งละไม่เกิน 5,000 รายการ")
	}
	failed := fiber.NewError(fiber.StatusInternalServerError, "ไม่สามารถตรวจรหัสวัสดุได้ กรุณาลองใหม่อีกครั้ง")
	existing := []existingMaterial{}
	similar := []similarMaterial{}
	if len(req.Items) > 0 {
		n := len(req.Items)
		codes, gs, sgs, mns, sps, brs, uns := make([]string, n), make([]string, n), make([]string, n), make([]string, n), make([]string, n), make([]string, n), make([]string, n)
		for i, it := range req.Items {
			codes[i], gs[i], sgs[i], mns[i], sps[i], brs[i], uns[i] = it.MatCode, it.GroupCode, it.SubgroupCode, it.MatNameCode, it.SpecCode, it.BrandCode, it.UnitCode
		}
		ctx := context.Background()

		rows, err := h.db.Query(ctx, `
			SELECT mc.mat_code, mn.mat_name, ss.spec_description, b.brand_name, u.unit_name, mc.is_active
			FROM material_code mc
			LEFT JOIN mat_name  mn ON mn.id = mc.mat_name_id
			LEFT JOIN spec_size ss ON ss.id = mc.spec_id
			LEFT JOIN brand     b  ON b.id  = mc.brand_id
			LEFT JOIN unit      u  ON u.id  = mc.unit_id
			WHERE mc.mat_code = ANY($1)`, codes)
		if err != nil {
			return failed
		}
		for rows.Next() {
			var m existingMaterial
			if err := rows.Scan(&m.MatCode, &m.MatName, &m.SpecDescription, &m.BrandName, &m.UnitName, &m.IsActive); err != nil {
				rows.Close()
				return failed
			}
			existing = append(existing, m)
		}
		rows.Close()
		if rows.Err() != nil {
			return failed
		}

		srows, err := h.db.Query(ctx, similarMaterialsSQL, codes, gs, sgs, mns, sps, brs, uns)
		if err != nil {
			return failed
		}
		for srows.Next() {
			var m similarMaterial
			if err := srows.Scan(&m.ForCode, &m.MatCode, &m.Diff, &m.SubgroupCode, &m.MatNameCode, &m.SpecCode, &m.BrandCode, &m.UnitCode, &m.MatName, &m.SpecDescription, &m.BrandName, &m.UnitName); err != nil {
				srows.Close()
				return failed
			}
			similar = append(similar, m)
		}
		srows.Close()
		if srows.Err() != nil {
			return failed
		}
	}
	return c.JSON(fiber.Map{"success": true, "data": existing, "similar": similar})
}
