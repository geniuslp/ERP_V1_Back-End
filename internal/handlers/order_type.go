package handlers

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5"
)

// order_type values for purchase_request / purchase_order (varchar(30), DB CHECK allows
// exactly these five). 'stock', 'cost' and 'asset_office_equipment' go through the IC receiving flow
// (asset_office_equipment is received/returned exactly like 'stock'); asset_machine and asset_tools
// have NO goods-receiving process and must never appear in IC.
const (
	OrderTypeStock                = "stock"
	OrderTypeCost                 = "cost"
	OrderTypeAssetMachine         = "asset_machine"
	OrderTypeAssetOfficeEquipment = "asset_office_equipment"
	OrderTypeAssetTools           = "asset_tools"
)

// AllowedOrderTypes is the single source of truth for valid order_type values.
var AllowedOrderTypes = []string{
	OrderTypeStock, OrderTypeCost, OrderTypeAssetMachine, OrderTypeAssetOfficeEquipment, OrderTypeAssetTools,
}

// dbJobCodes mirrors the live CHECK on purchase_request.job_code / purchase_order.job_code
// exactly: MS, EE, SN, FF, GS, AC, CS, AR, FS, FP, FB, DE, RE, G. Deliberately separate from JobTypes
// (job_type.go); both lists use "G" for General Code since migration 041 (it used to be "OH" in JobTypes).
var dbJobCodes = map[string]bool{
	"MS": true, "EE": true, "SN": true, "FF": true, "GS": true, "AC": true, "CS": true, "AR": true,
	"FS": true, "FP": true, "FB": true, "DE": true, "RE": true, "G": true,
}

// DefaultAssetJobCode is the job_code default for the 3 asset/office types: 'G' (General), the
// value the DB CHECK allows. 'OH' is only the cost_subject code used by requireOHCostSubgroup —
// never a valid job_code.
const DefaultAssetJobCode = "G"

// ValidateAssetJobCode rejects any job_code outside the 12 DB-allowed values with a Thai 400, so
// the client never sees a raw *_job_code_check violation. Asset/office branches only.
func ValidateAssetJobCode(code string) error {
	if !dbJobCodes[code] {
		return fiber.NewError(fiber.StatusBadRequest, fmt.Sprintf("job_code %q ไม่ถูกต้อง ต้องเป็นหนึ่งใน: MS, EE, SN, FF, GS, AC, CS, AR, FS, FP, FB, DE, RE, G", code))
	}
	return nil
}

const orderTypeErrMsg = "order_type ต้องเป็นหนึ่งใน: stock, cost, asset_machine, asset_office_equipment, asset_tools"

// IsValidOrderType reports whether v is one of the 5 allowed order_type values.
func IsValidOrderType(v string) bool {
	for _, a := range AllowedOrderTypes {
		if v == a {
			return true
		}
	}
	return false
}

// IsAssetOrOfficeType is true only for the 3 non-IC types (asset_machine, asset_office_equipment,
// asset_tools).
func IsAssetOrOfficeType(v string) bool {
	return v == OrderTypeAssetMachine || v == OrderTypeAssetOfficeEquipment || v == OrderTypeAssetTools
}

// validateOrderType returns a 400 with a Thai message when v is not one of the 5 values.
func validateOrderType(v string) error {
	if !IsValidOrderType(v) {
		return fiber.NewError(fiber.StatusBadRequest, orderTypeErrMsg)
	}
	return nil
}

// RequireICPO is route middleware for every /ic/pos/:poId/* endpoint: POs whose order_type is not
// 'stock'/'cost' (i.e. the asset/office types, which have no goods receiving) are rejected with a
// 400 before the real handler — and therefore any DB write — runs. An unknown PO id falls through
// so the handler keeps returning its own existing 404/400.
func (h *ICHandler) RequireICPO(c *fiber.Ctx) error {
	poID, err := strconv.ParseInt(c.Params("poId"), 10, 64)
	if err != nil {
		return c.Next()
	}
	var orderType string
	err = h.db.QueryRow(context.Background(), `SELECT order_type FROM purchase_order WHERE id = $1`, poID).Scan(&orderType)
	if err == pgx.ErrNoRows {
		return c.Next()
	}
	if err != nil {
		return err
	}
	if orderType != OrderTypeStock && orderType != OrderTypeCost && orderType != OrderTypeAssetOfficeEquipment {
		return fiber.NewError(fiber.StatusBadRequest, "PO ประเภทนี้ไม่มีขั้นตอนรับของ จึงไม่อยู่ในระบบ Inventory Control (IC)")
	}
	return c.Next()
}

// validateLinesHaveCostCode is the "submit" gate shared by PR and PO: every line must carry a
// cost_subgroup_id (nil or <= 0 counts as missing). DRAFT saves never call it. ids must be the
// lines as they will be after the request is applied (for PO: after PR-line auto-fill). The
// error names the offending 1-based line numbers.
func validateLinesHaveCostCode(ids []*int64) error {
	var missing []string
	for i, id := range ids {
		if id == nil || *id <= 0 {
			missing = append(missing, strconv.Itoa(i+1))
		}
	}
	if len(missing) > 0 {
		return fiber.NewError(fiber.StatusBadRequest,
			fmt.Sprintf("กรุณาระบุ Cost Code ให้ครบทุกรายการก่อนส่ง (บรรทัดที่ %s)", strings.Join(missing, ", ")))
	}
	return nil
}

type pgRowQuerier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// requireOHCostSubgroup enforces that a PR/PO line of an asset/office order_type carries a
// cost_subgroup_id under cost_subject.subject_code = 'OH'. The check goes all the way up to
// cost_subject — cost_job.job_code = 'G' also exists under subjects L/M/S, so job_code alone
// does not identify OH. label is e.g. "lines[2]" for the error message.
func requireOHCostSubgroup(ctx context.Context, q pgRowQuerier, id *int64, label string) error {
	if id == nil {
		return fiber.NewError(fiber.StatusBadRequest, fmt.Sprintf("%s: ต้องระบุรหัสต้นทุน (cost code) ของกลุ่ม OH/General สำหรับ order_type นี้", label))
	}
	var ok bool
	if err := q.QueryRow(ctx, `
		SELECT EXISTS(
		  SELECT 1 FROM cost_subgroup sg
		  JOIN cost_group g ON g.id = sg.group_id
		  JOIN cost_job j ON j.id = g.job_id
		  JOIN cost_subject sub ON sub.id = j.subject_id
		  WHERE sg.id = $1 AND sub.subject_code = 'OH')`, *id,
	).Scan(&ok); err != nil {
		return err
	}
	if !ok {
		return fiber.NewError(fiber.StatusBadRequest, fmt.Sprintf("%s: รหัสต้นทุนต้องเป็นกลุ่ม OH/General เท่านั้นสำหรับ order_type นี้", label))
	}
	return nil
}
