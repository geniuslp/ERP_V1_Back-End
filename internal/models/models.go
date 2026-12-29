package models

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// ─── Auth / Users ────────────────────────────────────────────────────────────

type User struct {
	ID           int64          `json:"id" db:"id"`
	Username     string         `json:"username" db:"username"`
	FullName     string         `json:"full_name" db:"full_name"`
	FullNameTH   *string        `json:"full_name_th,omitempty" db:"full_name_th"`
	Email        *string        `json:"email,omitempty" db:"email"`
	PasswordHash string         `json:"-" db:"password_hash"`
	LocationCode *string        `json:"location_code,omitempty" db:"location_code"`
	EmployeeCode *string        `json:"employee_code,omitempty" db:"employee_code"`
	Department   *string        `json:"department,omitempty" db:"department"`
	DeptCode     *string        `json:"dept_code,omitempty" db:"dept_code"`
	DeptName     *string        `json:"dept_name,omitempty"`
	// Reference-panel ticks (migration 114); only /auth/me fills them.
	RefSeeProject    *bool          `json:"ref_see_project,omitempty"`
	RefSeeProduction *bool          `json:"ref_see_production,omitempty"`
	IsActive     bool           `json:"is_active" db:"is_active"`
	CreatedAt    time.Time      `json:"created_at" db:"created_at"`
	UpdatedAt    time.Time      `json:"updated_at" db:"updated_at"`
	Roles        []string       `json:"roles,omitempty"`
	RoleInfos    []UserRoleInfo `json:"role_infos,omitempty"`
}

type CreateUserRequest struct {
	Username     string   `json:"username" validate:"required,max=50"`
	Password     string   `json:"password" validate:"required,min=6"`
	FullName     string   `json:"full_name" validate:"required,max=200"`
	FullNameTH   *string  `json:"full_name_th,omitempty" validate:"omitempty,max=200"`
	Email        *string  `json:"email,omitempty"`
	LocationCode *string  `json:"location_code,omitempty"`
	EmployeeCode *string  `json:"employee_code,omitempty"`
	Department   *string  `json:"department,omitempty"`
	DeptCode     *string  `json:"dept_code,omitempty"` // departments.dept_code; empty = none
	RoleCodes    []string `json:"role_codes,omitempty"`
	RoleIDs      []int64  `json:"role_ids,omitempty"` // roles.id (what the user form sends); combined with role_codes
}

type UpdateUserRequest struct {
	Username     *string `json:"username,omitempty"` // nil/empty = keep; else trimmed, max 100, must be unique
	FullName     string  `json:"full_name" validate:"required,max=200"`
	FullNameTH   *string `json:"full_name_th,omitempty" validate:"omitempty,max=200"` // nil = absent (keep stored value); "" = clear
	Email        *string `json:"email,omitempty"`
	LocationCode *string `json:"location_code,omitempty"`
	EmployeeCode *string `json:"employee_code,omitempty"`
	Department   *string `json:"department,omitempty"`
	DeptCode     *string `json:"dept_code,omitempty"`
	RoleID       *int64  `json:"role_id,omitempty"`
}

type UpdateUserRolesRequest struct {
	RoleIDs []int64 `json:"role_ids" validate:"required"`
}

type UserRoleInfo struct {
	RoleID   int64  `json:"role_id"`
	RoleCode string `json:"role_code"`
	RoleName string `json:"role_name"`
}

type LoginRequest struct {
	Username string `json:"username" validate:"required"`
	Password string `json:"password" validate:"required"`
}

type RefreshRequest struct {
	RefreshToken string `json:"refresh_token" validate:"required"`
}

type ChangePasswordRequest struct {
	OldPassword string `json:"old_password" validate:"required"`
	NewPassword string `json:"new_password" validate:"required,min=8"`
}

type ResetPasswordRequest struct {
	NewPassword string `json:"new_password" validate:"required,min=8"`
}

// ─── Master: Location ────────────────────────────────────────────────────────

type Location struct {
	LocationCode string    `json:"location_code" db:"location_code"`
	LocationName string    `json:"location_name" db:"location_name"`
	LocationType string    `json:"location_type" db:"location_type"` // department | project | site
	ParentCode   *string   `json:"parent_code,omitempty" db:"parent_code"`
	IsActive     bool      `json:"is_active" db:"is_active"`
	CreatedAt    time.Time `json:"created_at" db:"created_at"`
}

type CreateLocationRequest struct {
	LocationCode string  `json:"location_code" validate:"required,max=20"`
	LocationName string  `json:"location_name" validate:"required,max=200"`
	LocationType string  `json:"location_type" validate:"required,oneof=department project site"`
	ParentCode   *string `json:"parent_code,omitempty"`
}

// ─── Master: Project ─────────────────────────────────────────────────────────

type ProjectFull struct {
	Id                    int        `json:"id"`
	ProjectCode           string     `json:"project_code"`
	ProjectName           string     `json:"project_name"`
	LocationCode          *string    `json:"location_code,omitempty"`           // free-text project address — no longer an FK/lookup against location.location_code
	DeptCode              *string    `json:"dept_code,omitempty"`               // "แผนก" — FK -> departments.dept_code
	DeptName              *string    `json:"dept_name,omitempty"`               // joined from departments.dept_name via dept_code
	OwnerID               *int64     `json:"owner_id,omitempty"`                // deprecated: superseded by responsible_person_name (kept, unused by new UI — not dropped, same approach as credit)
	OwnerName             *string    `json:"owner_name,omitempty"`              // joined from users.full_name via owner_id ("ผู้รับผิดชอบหลัก" — legacy)
	ProjectOwnerName      *string    `json:"project_owner_name,omitempty"`      // free text ("เจ้าของโครงการ") — legacy, kept for backward compat with existing records
	CustomerID            *int64     `json:"customer_id,omitempty"`             // FK -> customer.cus_id — new dropdown-selected "เจ้าของโครงการ" going forward
	CustomerName          *string    `json:"customer_name,omitempty"`           // joined from customer.customer_name via customer_id
	ResponsiblePersonName *string    `json:"responsible_person_name,omitempty"` // free text ("ผู้รับผิดชอบหลัก"), required on write — replaces the owner_id dropdown
	JobCodes              []string   `json:"job_codes,omitempty"`
	BudgetAmount          float64    `json:"budget_amount"`
	ResponsibleUsers      []ProjectResponsibleUser `json:"responsible_users"`     // detail/create/update only; username only
	ResponsibleUsernames  string     `json:"responsible_usernames"` // usernames joined by ", " (list + detail)
	RelatedUsers          []ProjectResponsibleUser `json:"related_users"` // detail/create/update only: people involved in the project
	RelatedUsernames      string     `json:"related_usernames"`     // usernames joined by ", " (list + detail)
	InUse                 bool       `json:"in_use"`                // project_code already referenced by any work document (owner is then locked)
	InUseBy               []string   `json:"in_use_by"`             // Thai doc-type names behind in_use; [] when unused
	ProjectKind           string     `json:"project_kind"` // NEW | VO — decides which of budget_amount / vo_amount applies
	ProjectTier           *int16     `json:"project_tier"` // 1-5 from the project value (DB-generated); null when no value/contract amount
	VOAmount              float64    `json:"vo_amount"` // "มูลค่า VO" — separate from budget_amount, never summed with it
	CostAmount            float64    `json:"cost_amount"`
	BudgetCurrency        string     `json:"budget_currency"` // THB | USD
	CostCurrency          string     `json:"cost_currency"`
	SpentAmount           float64    `json:"spent_amount"`
	PaidAmount            float64    `json:"paid_amount"`
	RemainingAmount       float64    `json:"remaining_amount"`
	ConsultantName        *string    `json:"consultant_name,omitempty"`
	ConsultantPhone       *string    `json:"consultant_phone,omitempty"` // "เบอร์ติดต่อของที่ปรึกษา", freeform
	StartDate             *time.Time `json:"start_date,omitempty"`
	EndDate               *time.Time `json:"end_date,omitempty"`
	Status                string     `json:"status"`
	IsActive              bool       `json:"is_active"`
	CreatedAt             time.Time  `json:"created_at"`
	UpdatedAt             time.Time  `json:"updated_at"`
	CreatedBy             *int64     `json:"created_by,omitempty"`
	UpdatedBy             *int64     `json:"updated_by,omitempty"`
}

type ProjectResponsibleUser struct {
	ID       int64  `json:"id"`
	Username string `json:"username"`
}

// ProjectJobShareInput is one {job_code, share_percent} entry of job_shares. share_percent is a
// json.Number so the handler can validate it with exact decimal arithmetic.
type ProjectJobShareInput struct {
	JobCode      string      `json:"job_code"`
	SharePercent json.Number `json:"share_percent" swaggertype:"number"`
}

// UnmarshalJSON accepts share_percent as a number, a numeric string, "" or null: an empty /
// missing percent is not an error (the job simply gets no share row), so it must not fail
// request binding either.
func (s *ProjectJobShareInput) UnmarshalJSON(b []byte) error {
	var raw struct {
		JobCode      string          `json:"job_code"`
		SharePercent json.RawMessage `json:"share_percent"`
	}
	if err := json.Unmarshal(b, &raw); err != nil {
		return err
	}
	s.JobCode = raw.JobCode
	s.SharePercent = ""
	sp := strings.TrimSpace(string(raw.SharePercent))
	if sp == "" || sp == "null" {
		return nil
	}
	if strings.HasPrefix(sp, `"`) {
		var str string
		if err := json.Unmarshal(raw.SharePercent, &str); err != nil {
			return err
		}
		sp = strings.TrimSpace(str)
		if sp == "" {
			return nil
		}
	}
	n := json.Number(sp)
	if _, err := n.Float64(); err != nil {
		return fmt.Errorf("share_percent must be a number")
	}
	s.SharePercent = n
	return nil
}

// AmountInput is an optional money field on project requests: a number, a numeric string, ""
// or null all bind (blank/null -> pointer stays nil, saved as 0). No range validation.
type AmountInput float64

func (a *AmountInput) UnmarshalJSON(b []byte) error {
	sp := strings.TrimSpace(string(b))
	if strings.HasPrefix(sp, `"`) {
		var str string
		if err := json.Unmarshal(b, &str); err != nil {
			return err
		}
		sp = strings.TrimSpace(str)
	}
	if sp == "" || sp == "null" {
		*a = 0
		return nil
	}
	f, err := json.Number(sp).Float64()
	if err != nil {
		return fmt.Errorf("amount must be a number")
	}
	*a = AmountInput(f)
	return nil
}

type CreateProjectReq struct {
	ProjectCode           string   `json:"project_code"`
	ProjectName           string   `json:"project_name"`
	LocationCode          *string  `json:"location_code,omitempty"` // free-text project address
	DeptCode              *string  `json:"dept_code,omitempty"`     // "แผนก" — FK -> departments.dept_code
	OwnerID               *int64   `json:"owner_id,omitempty"`      // deprecated, kept for backward compat — not required, not used to drive validation
	ProjectOwnerName      *string  `json:"project_owner_name,omitempty"`
	CustomerID            *int64   `json:"customer_id,omitempty"`                       // FK -> customer.cus_id — new dropdown-selected "เจ้าของโครงการ"
	ResponsiblePersonName string   `json:"responsible_person_name" validate:"required"` // "ผู้รับผิดชอบหลัก" — required free text
	JobCodes              []string `json:"job_codes,omitempty"`                         // subset of MS/EE/SN/FF/GS/AC/G — validated server-side
	ResponsibleUserIDs    []int64  `json:"responsible_user_ids"` // main responsible persons (users.id). nil/absent = legacy responsible_person_name path
	RelatedUserIDs        []int64  `json:"related_user_ids"`     // people involved in the project (users.id). nil/absent = keep current; [] = clear
	JobShares             []ProjectJobShareInput `json:"job_shares"` // share of budget_amount per job in job_codes; see handlers.JobNeedsShare for the exempt codes
	ProjectKind           string   `json:"project_kind"`  // NEW | VO (create: blank -> NEW; update: blank -> keep current)
	BudgetAmount          *AmountInput `json:"budget_amount"` // optional; blank/null -> 0; forced to 0 for VO
	VOAmount              *AmountInput `json:"vo_amount"`     // optional; blank/null -> 0; forced to 0 for NEW
	CostAmount            *AmountInput `json:"cost_amount"`   // optional; blank/null -> 0
	BudgetCurrency        *string  `json:"budget_currency" validate:"omitempty,oneof=THB USD"` // omitted -> THB on create, kept on update
	CostCurrency          *string  `json:"cost_currency" validate:"omitempty,oneof=THB USD"`
	ConsultantName        *string  `json:"consultant_name,omitempty"`
	ConsultantPhone       *string  `json:"consultant_phone,omitempty"` // freeform, no validation
	StartDate             *string  `json:"start_date,omitempty"`
	EndDate               *string  `json:"end_date,omitempty"`
	Status                string   `json:"status"`
}

type UpdateProjectReq struct {
	ProjectCode           string   `json:"project_code"`
	ProjectName           string   `json:"project_name"`
	LocationCode          *string  `json:"location_code,omitempty"` // free-text project address
	DeptCode              *string  `json:"dept_code,omitempty"`     // "แผนก" — FK -> departments.dept_code
	OwnerID               *int64   `json:"owner_id,omitempty"`      // deprecated, kept for backward compat
	ProjectOwnerName      *string  `json:"project_owner_name,omitempty"`
	CustomerID            *int64   `json:"customer_id,omitempty"`                       // FK -> customer.cus_id — new dropdown-selected "เจ้าของโครงการ"
	ResponsiblePersonName string   `json:"responsible_person_name" validate:"required"` // "ผู้รับผิดชอบหลัก" — required free text
	JobCodes              []string `json:"job_codes,omitempty"`                         // subset of MS/EE/SN/FF/GS/AC/G — validated server-side
	ResponsibleUserIDs    []int64  `json:"responsible_user_ids"` // main responsible persons (users.id). nil/absent = legacy responsible_person_name path
	RelatedUserIDs        []int64  `json:"related_user_ids"`     // people involved in the project (users.id). nil/absent = keep current; [] = clear
	JobShares             []ProjectJobShareInput `json:"job_shares"` // share of budget_amount per job in job_codes; see handlers.JobNeedsShare for the exempt codes
	ProjectKind           string   `json:"project_kind"`  // NEW | VO (create: blank -> NEW; update: blank -> keep current)
	BudgetAmount          *AmountInput `json:"budget_amount"` // optional; blank/null -> 0; forced to 0 for VO
	VOAmount              *AmountInput `json:"vo_amount"`     // optional; blank/null -> 0; forced to 0 for NEW
	CostAmount            *AmountInput `json:"cost_amount"`   // optional; blank/null -> 0
	BudgetCurrency        *string  `json:"budget_currency" validate:"omitempty,oneof=THB USD"` // omitted -> THB on create, kept on update
	CostCurrency          *string  `json:"cost_currency" validate:"omitempty,oneof=THB USD"`
	ConsultantName        *string  `json:"consultant_name,omitempty"`
	ConsultantPhone       *string  `json:"consultant_phone,omitempty"` // freeform, no validation
	StartDate             *string  `json:"start_date,omitempty"`       // "YYYY-MM-DD" — pgx casts to date automatically
	EndDate               *string  `json:"end_date,omitempty"`         // "YYYY-MM-DD"
	Status                string   `json:"status"`
	// IsActive: nil (omitted) means "leave unchanged" — Update reads the project's current
	// value and preserves it rather than defaulting to false. See project_handler.go Update.
	IsActive *bool `json:"is_active,omitempty"`
}

type ProjectListFilter struct {
	Search   string `query:"search"`
	Status   string `query:"status"`
	IsActive string `query:"is_active"`
	Page     int    `query:"page"`
	PageSize int    `query:"page_size"`
}

// ─── Master: Warehouse & Zone ────────────────────────────────────────────────

type Warehouse struct {
	WarehouseCode string    `json:"warehouse_code" db:"warehouse_code"`
	WarehouseName string    `json:"warehouse_name" db:"warehouse_name"`
	Address       *string   `json:"address,omitempty" db:"address"`
	IsActive      bool      `json:"is_active" db:"is_active"`
	CreatedAt     time.Time `json:"created_at" db:"created_at"`
}

type StorageZone struct {
	ZoneID        int64  `json:"zone_id" db:"zone_id"`
	WarehouseCode string `json:"warehouse_code" db:"warehouse_code"`
	ZoneCode      string `json:"zone_code" db:"zone_code"`
	ZoneName      string `json:"zone_name" db:"zone_name"`
	ZoneType      string `json:"zone_type" db:"zone_type"` // rack | shelf | bin | area
}

type CreateWarehouseRequest struct {
	WarehouseCode string  `json:"warehouse_code" validate:"required,max=20"`
	WarehouseName string  `json:"warehouse_name" validate:"required,max=200"`
	Address       *string `json:"address,omitempty"`
}

type CreateZoneRequest struct {
	ZoneCode string `json:"zone_code" validate:"required,max=30"`
	ZoneName string `json:"zone_name" validate:"required,max=100"`
	ZoneType string `json:"zone_type" validate:"required,oneof=rack shelf bin area"`
}

// ─── Master: Supplier ────────────────────────────────────────────────────────

type Supplier struct {
	SupplierName string    `json:"supplier_name" db:"supplier_name"`
	TaxID        *string   `json:"tax_id,omitempty" db:"tax_id"`
	Address      *string   `json:"address,omitempty" db:"address"`
	ContactName  *string   `json:"contact_name,omitempty" db:"contact_name"`
	ContactPhone *string   `json:"contact_phone,omitempty" db:"contact_phone"`
	ContactEmail *string   `json:"contact_email,omitempty" db:"contact_email"`
	PaymentTerms *string   `json:"payment_terms,omitempty" db:"payment_terms"`
	IsActive     bool      `json:"is_active" db:"is_active"`
	CreatedAt    time.Time `json:"created_at" db:"created_at"`
}

type CreateSupplierRequest struct {
	SupplierName string  `json:"supplier_name" validate:"required,max=200"`
	TaxID        *string `json:"tax_id,omitempty"`
	Address      *string `json:"address,omitempty"`
	ContactName  *string `json:"contact_name,omitempty"`
	ContactPhone *string `json:"contact_phone,omitempty"`
	ContactEmail *string `json:"contact_email,omitempty" validate:"omitempty,email"`
	PaymentTerms *string `json:"payment_terms,omitempty"`
}

// ─── Master: Material ────────────────────────────────────────────────────────

type MatGroup struct {
	Id        int       `json:"id" db:"id"`
	GroupCode string    `json:"group_code" db:"group_code"`
	GroupName string    `json:"group_name" db:"group_name"`
	CreatedAt time.Time `json:"created_at" db:"created_at"`
	UpdatedAt time.Time `json:"updated_at" db:"updated_at"`
	IsActive  bool      `json:"is_active" db:"is_active"`
	CreatedBy *int64    `json:"created_by,omitempty" db:"created_by"`
	UpdatedBy *int64    `json:"updated_by,omitempty" db:"updated_by"`
}

type CreateGroupRequest struct {
	GroupCode string `json:"group_code" validate:"required,max=20"`
	GroupName string `json:"group_name" validate:"required,max=200"`
	IsActive  bool   `json:"is_active"`
}

type UpdateGroupRequest struct {
	GroupName string `json:"group_name" validate:"required,max=200"`
}

type Subgroup struct {
	SubgroupCode string `json:"subgroup_code" db:"subgroup_code"`
	GroupCode    string `json:"group_code" db:"group_code"`
	SubgroupName string `json:"subgroup_name" db:"subgroup_name"`
}

type CreateSubgroupRequest struct {
	SubgroupCode string `json:"subgroup_code" validate:"required,max=20"`
	GroupCode    string `json:"group_code" validate:"required,max=20"`
	SubgroupName string `json:"subgroup_name" validate:"required,max=200"`
}

type UpdateSubgroupRequest struct {
	SubgroupName string `json:"subgroup_name" validate:"required,max=200"`
}

type MatName struct {
	MatNameCode  string  `json:"mat_name_code" db:"mat_name_code"`
	SubgroupCode string  `json:"subgroup_code" db:"subgroup_code"`
	MatNameTH    string  `json:"mat_name_th" db:"mat_name_th"`
	MatNameEN    *string `json:"mat_name_en,omitempty" db:"mat_name_en"`
}

type CreateMatNameRequest struct {
	MatNameCode  string  `json:"mat_name_code" validate:"required,max=20"`
	SubgroupCode string  `json:"subgroup_code" validate:"required,max=20"`
	MatNameTH    string  `json:"mat_name_th" validate:"required,max=500"`
	MatNameEN    *string `json:"mat_name_en,omitempty"`
}

type UpdateMatNameRequest struct {
	MatNameTH string  `json:"mat_name_th" validate:"required,max=500"`
	MatNameEN *string `json:"mat_name_en,omitempty"`
}

type SpecSize struct {
	SpecCode        string `json:"spec_code" db:"spec_code"`
	MatNameCode     string `json:"mat_name_code" db:"mat_name_code"`
	SpecDescription string `json:"spec_description" db:"spec_description"`
}

type CreateSpecSizeRequest struct {
	SpecCode        string `json:"spec_code" validate:"required,max=20"`
	MatNameCode     string `json:"mat_name_code" validate:"required,max=20"`
	SpecDescription string `json:"spec_description" validate:"required,max=500"`
}

type UpdateSpecSizeRequest struct {
	SpecDescription string `json:"spec_description" validate:"required,max=500"`
}

type Brand struct {
	BrandCode string `json:"brand_code" db:"brand_code"`
	BrandName string `json:"brand_name" db:"brand_name"`
}

type CreateBrandRequest struct {
	BrandCode string `json:"brand_code" validate:"required,max=20"`
	BrandName string `json:"brand_name" validate:"required,max=200"`
}

type UpdateBrandRequest struct {
	BrandName string `json:"brand_name" validate:"required,max=200"`
}

type Unit struct {
	UnitCode string `json:"unit_code" db:"unit_code"`
	UnitName string `json:"unit_name" db:"unit_name"`
}

type CreateUnitRequest struct {
	UnitCode string `json:"unit_code" validate:"required,max=20"`
	UnitName string `json:"unit_name" validate:"required,max=200"`
}

type UpdateUnitRequest struct {
	UnitName string `json:"unit_name" validate:"required,max=200"`
}

// ─── Master: Dropdown handler models ─────────────────────────────────────────
// These are used by the dedicated CRUD handlers under /master/*
// The "slim" structs above (Unit, Subgroup, etc.) are kept for the matcode service.

type UnitFull struct {
	Id        int       `json:"id"`
	UnitCode  string    `json:"unit_code"`
	UnitName  string    `json:"unit_name"`
	IsActive  bool      `json:"is_active"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
	CreatedBy *int64    `json:"created_by,omitempty"`
	UpdatedBy *int64    `json:"updated_by,omitempty"`
}
type CreateUnitReq struct {
	UnitCode string `json:"unit_code"`
	UnitName string `json:"unit_name"`
	IsActive bool   `json:"is_active"`
}
type UpdateUnitReq struct {
	UnitName string `json:"unit_name"`
}

type WarehouseFull struct {
	Id            int       `json:"id"`
	WarehouseCode string    `json:"warehouse_code"`
	WarehouseName string    `json:"warehouse_name"`
	Address       *string   `json:"address,omitempty"`
	IsActive      bool      `json:"is_active"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
	CreatedBy     *int64    `json:"created_by,omitempty"`
	UpdatedBy     *int64    `json:"updated_by,omitempty"`
}
type CreateWarehouseReq struct {
	WarehouseCode string  `json:"warehouse_code"`
	WarehouseName string  `json:"warehouse_name"`
	Address       *string `json:"address,omitempty"`
	IsActive      bool    `json:"is_active"`
}
type UpdateWarehouseReq struct {
	WarehouseName string  `json:"warehouse_name"`
	Address       *string `json:"address,omitempty"`
}

type StorageZoneFull struct {
	Id          int       `json:"id"`
	WarehouseId int       `json:"warehouse_id"`
	ZoneCode    string    `json:"zone_code"`
	ZoneName    string    `json:"zone_name"`
	ZoneType    *string   `json:"zone_type,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
	CreatedBy   *int64    `json:"created_by,omitempty"`
	UpdatedBy   *int64    `json:"updated_by,omitempty"`
}
type CreateZoneReq struct {
	WarehouseId int     `json:"warehouse_id"`
	ZoneCode    string  `json:"zone_code"`
	ZoneName    string  `json:"zone_name"`
	ZoneType    *string `json:"zone_type,omitempty"`
}
type UpdateZoneReq struct {
	ZoneName string  `json:"zone_name"`
	ZoneType *string `json:"zone_type,omitempty"`
}

type LocationFull struct {
	Id           int       `json:"id"`
	LocationCode string    `json:"location_code"`
	LocationName string    `json:"location_name"`
	LocationType string    `json:"location_type"`
	ParentId     *int      `json:"parent_id,omitempty"`
	IsActive     bool      `json:"is_active"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
	CreatedBy    *int64    `json:"created_by,omitempty"`
	UpdatedBy    *int64    `json:"updated_by,omitempty"`
}
type CreateLocationReq struct {
	LocationCode string `json:"location_code"`
	LocationName string `json:"location_name"`
	LocationType string `json:"location_type"`
	ParentId     *int   `json:"parent_id,omitempty"`
	IsActive     bool   `json:"is_active"`
}
type UpdateLocationReq struct {
	LocationCode string `json:"location_code"`
	LocationName string `json:"location_name"`
	LocationType string `json:"location_type"`
	ParentId     *int   `json:"parent_id,omitempty"`
	IsActive     bool   `json:"is_active"`
}

type SupplierFull struct {
	Id               int       `json:"id"`
	SupplierName     string    `json:"supplier_name"`
	TaxID            *string   `json:"tax_id,omitempty"`
	Address          *string   `json:"address,omitempty"`
	ContactName      *string   `json:"contact_name,omitempty"`
	ContactPhone     *string   `json:"contact_phone,omitempty"`
	ContactEmail     *string   `json:"contact_email,omitempty"`
	OfficePhone      *string   `json:"office_phone,omitempty"`
	Fax              *string   `json:"fax,omitempty"`
	SalesPerson      *string   `json:"sales_person,omitempty"`
	SalesPersonPhone *string   `json:"sales_person_phone,omitempty"`
	Currency         *string   `json:"currency,omitempty"`
	PaymentTerms     *string   `json:"payment_terms,omitempty"`
	Remarks          *string   `json:"remarks,omitempty"`
	IsActive         bool      `json:"is_active"`
	CreatedAt        time.Time `json:"created_at"`
	UpdatedAt        time.Time `json:"updated_at"`
	CreatedBy        *int64    `json:"created_by,omitempty"`
	UpdatedBy        *int64    `json:"updated_by,omitempty"`
}
type CreateSupplierReq struct {
	SupplierName     string  `json:"supplier_name"`
	TaxID            *string `json:"tax_id,omitempty"`
	Address          *string `json:"address,omitempty"`
	ContactName      *string `json:"contact_name,omitempty"`
	ContactPhone     *string `json:"contact_phone,omitempty"`
	ContactEmail     *string `json:"contact_email,omitempty"`
	SalesPerson      *string `json:"sales_person,omitempty"`
	SalesPersonPhone *string `json:"sales_person_phone,omitempty"`
	PaymentTerms     *string `json:"payment_terms,omitempty"`
	Remarks          *string `json:"remarks,omitempty"`
	IsActive         bool    `json:"is_active"`
}
type UpdateSupplierReq struct {
	SupplierName     string  `json:"supplier_name"`
	TaxID            *string `json:"tax_id,omitempty"`
	Address          *string `json:"address,omitempty"`
	ContactName      *string `json:"contact_name,omitempty"`
	ContactPhone     *string `json:"contact_phone,omitempty"`
	ContactEmail     *string `json:"contact_email,omitempty"`
	OfficePhone      *string `json:"office_phone,omitempty"`
	Fax              *string `json:"fax,omitempty"`
	SalesPerson      *string `json:"sales_person,omitempty"`
	SalesPersonPhone *string `json:"sales_person_phone,omitempty"`
	Currency         *string `json:"currency,omitempty"`
	PaymentTerms     *string `json:"payment_terms,omitempty"`
	Remarks          *string `json:"remarks,omitempty"`
}

// BulkInsertSupplierLine is one supplier entry in a POST /supplier/bulk request.
// supplier_name is the only required field; everything else is optional and
// unvalidated. There is no supplier_code anymore — supplier.id (auto-increment
// PK) is the only identifier, assigned by the DB on insert.
type BulkInsertSupplierLine struct {
	SupplierName     string  `json:"supplier_name"`
	TaxID            *string `json:"tax_id,omitempty"`
	Address          *string `json:"address,omitempty"`
	ContactName      *string `json:"contact_name,omitempty"`
	ContactPhone     *string `json:"contact_phone,omitempty"`
	ContactEmail     *string `json:"contact_email,omitempty"`
	OfficePhone      *string `json:"office_phone,omitempty"`
	Fax              *string `json:"fax,omitempty"`
	PaymentTerms     *string `json:"payment_terms,omitempty"`
	Currency         *string `json:"currency,omitempty"`
	SalesPerson      *string `json:"sales_person,omitempty"`
	SalesPersonPhone *string `json:"sales_person_phone,omitempty"`
	Remarks          *string `json:"remarks,omitempty"`
}

type BulkInsertSupplierRequest struct {
	Suppliers []BulkInsertSupplierLine `json:"suppliers"`
}

// SupplierID is tagged "id" (not "supplier_id") to match SupplierPage.tsx's
// exact accessor (`s.id`) — see BulkCreateSupplier/BulkInsertSupplier.
type BulkInsertSupplierResultLine struct {
	SupplierID   int64  `json:"id"`
	SupplierName string `json:"supplier_name"`
	// Status: "created" (new tax_id or no tax_id given), "created_no_tax_id"
	// (inserted without a tax_id to dedup on — flagged distinctly per spec),
	// or "updated" (existing row with a matching tax_id was updated instead).
	Status string `json:"status"`
}

type BulkInsertSupplierResponse struct {
	Count      int                            `json:"count"`
	Imported   int                            `json:"imported"`
	Duplicates int                            `json:"duplicates"`
	Suppliers  []BulkInsertSupplierResultLine `json:"suppliers"`
}

type SubgroupFull struct {
	Id           int       `json:"id"`
	SubgroupCode string    `json:"subgroup_code"`
	GroupId      int       `json:"group_id"`
	SubgroupName string    `json:"subgroup_name"`
	IsActive     bool      `json:"is_active"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
	CreatedBy    *int64    `json:"created_by,omitempty"`
	UpdatedBy    *int64    `json:"updated_by,omitempty"`
}
type CreateSubgroupReq struct {
	SubgroupCode string `json:"subgroup_code"`
	GroupId      int    `json:"group_id"`
	SubgroupName string `json:"subgroup_name"`
	IsActive     bool   `json:"is_active"`
}
type UpdateSubgroupReq struct {
	SubgroupName string `json:"subgroup_name"`
}

type MatNameFull struct {
	Id          int       `json:"id"`
	MatNameCode string    `json:"mat_name_code"`
	SubgroupId  int       `json:"subgroup_id"`
	Name        string    `json:"mat_name"`
	IsActive    bool      `json:"is_active"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
	CreatedBy   *int64    `json:"created_by,omitempty"`
	UpdatedBy   *int64    `json:"updated_by,omitempty"`
}
type CreateMatNameReq struct {
	MatNameCode string `json:"mat_name_code"`
	SubgroupId  int    `json:"subgroup_id"`
	Name        string `json:"mat_name"`
	IsActive    bool   `json:"is_active"`
}
type UpdateMatNameReq struct {
	Name string `json:"mat_name"`
}

type SpecSizeFull struct {
	Id              int       `json:"id"`
	SpecCode        string    `json:"spec_code"`
	MatNameId       int       `json:"mat_name_id"`
	SpecDescription string    `json:"spec_description"`
	IsActive        bool      `json:"is_active"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
	CreatedBy       *int64    `json:"created_by,omitempty"`
	UpdatedBy       *int64    `json:"updated_by,omitempty"`
}
type CreateSpecSizeReq struct {
	SpecCode        string `json:"spec_code"`
	MatNameId       int    `json:"mat_name_id"`
	SpecDescription string `json:"spec_description"`
	IsActive        bool   `json:"is_active"`
}
type UpdateSpecSizeReq struct {
	SpecDescription string `json:"spec_description"`
}

type BrandFull struct {
	Id        int       `json:"id"`
	BrandCode string    `json:"brand_code"`
	SpecId    int       `json:"spec_id"`
	BrandName string    `json:"brand_name"`
	IsActive  bool      `json:"is_active"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
	CreatedBy *int64    `json:"created_by,omitempty"`
	UpdatedBy *int64    `json:"updated_by,omitempty"`
}
type CreateBrandReq struct {
	BrandCode string `json:"brand_code"`
	SpecId    int    `json:"spec_id"`
	BrandName string `json:"brand_name"`
	IsActive  bool   `json:"is_active"`
}
type UpdateBrandReq struct {
	BrandName string `json:"brand_name"`
}

type MaterialCode struct {
	MatCode      string    `json:"mat_code" db:"mat_code"`
	GroupCode    string    `json:"group_code" db:"group_code"`
	SubgroupCode string    `json:"subgroup_code" db:"subgroup_code"`
	MatNameCode  string    `json:"mat_name_code" db:"mat_name_code"`
	SpecCode     string    `json:"spec_code" db:"spec_code"`
	BrandCode    string    `json:"brand_code" db:"brand_code"`
	UnitCode     string    `json:"unit_code" db:"unit_code"`
	IsActive     bool      `json:"is_active" db:"is_active"`
	CreatedAt    time.Time `json:"created_at" db:"created_at"`
}

type CreateMaterialCodeRequest struct {
	GroupCode    string `json:"group_code" validate:"required,max=20"`
	SubgroupCode string `json:"subgroup_code" validate:"required,max=20"`
	MatNameCode  string `json:"mat_name_code" validate:"required,max=20"`
	SpecCode     string `json:"spec_code" validate:"required,max=20"`
	BrandCode    string `json:"brand_code" validate:"required,max=20"`
	UnitCode     string `json:"unit_code" validate:"required,max=20"`
}

type UpdateMaterialCodeRequest struct {
	IsActive bool `json:"is_active"`
}

type UpdateMaterialRequest struct {
	SubgroupName    string `json:"subgroup_name" validate:"required,max=200"`
	MatNameTH       string `json:"mat_name_th" validate:"required,max=500"`
	SpecDescription string `json:"spec_description" validate:"required,max=500"`
	BrandName       string `json:"brand_name" validate:"required,max=200"`
	UnitName        string `json:"unit_name" validate:"required,max=200"`
	IsActive        bool   `json:"is_active"`
}

type CreateMaterialRequest struct {
	GroupCode       string `json:"group_code" validate:"required,max=20"`
	SubgroupCode    string `json:"subgroup_code" validate:"required,max=20"`
	SubgroupName    string `json:"subgroup_name" validate:"required,max=200"`
	MatNameCode     string `json:"mat_name_code" validate:"required,max=20"`
	MatNameTH       string `json:"mat_name_th" validate:"required,max=500"`
	SpecCode        string `json:"spec_code" validate:"required,max=20"`
	SpecDescription string `json:"spec_description" validate:"required,max=500"`
	BrandCode       string `json:"brand_code" validate:"required,max=20"`
	BrandName       string `json:"brand_name" validate:"required,max=200"`
	UnitCode        string `json:"unit_code" validate:"required,max=20"`
	UnitName        string `json:"unit_name" validate:"required,max=200"`
}

type MaterialFull struct {
	MatCode         string  `json:"mat_code"`
	GroupName       string  `json:"group_name"`
	SubgroupName    string  `json:"subgroup_name"`
	MatNameTH       string  `json:"mat_name_th"`
	MatNameEN       *string `json:"mat_name_en,omitempty"`
	SpecDescription string  `json:"spec_description"`
	BrandName       string  `json:"brand_name"`
	UnitName        string  `json:"unit_name"`
	IsActive        bool    `json:"is_active"`
}

// MaterialSearchItem is one result of the type-ahead material search (Create PO combobox,
// and — when warehouse_code is passed — the Requisition item picker).
type MaterialSearchItem struct {
	MatCode   string   `json:"mat_code"`
	MatName   string   `json:"mat_name"`
	Unit      string   `json:"unit"`
	LastPrice *float64 `json:"last_price"`            // nullable
	CostCode  *string  `json:"cost_code"`             // nullable
	QtyOnHand *float64 `json:"qty_on_hand,omitempty"` // only populated when warehouse_code is passed
}

// MaterialDetailFull is the full id+name detail view for GET /master/materials/{code},
// joined across every material_code FK — used by the material edit page so it has both
// the display names and the ids needed to pre-select each cascading dropdown.
type MaterialDetailFull struct {
	ID              int64  `json:"id"`
	MatCode         string `json:"mat_code"`
	IsActive        bool   `json:"is_active"`
	GroupID         int64  `json:"group_id"`
	GroupName       string `json:"group_name"`
	SubgroupID      int64  `json:"subgroup_id"`
	SubgroupName    string `json:"subgroup_name"`
	MatNameID       int64  `json:"mat_name_id"`
	MatName         string `json:"mat_name"`
	SpecID          int64  `json:"spec_id"`
	SpecDescription string `json:"spec_description"`
	BrandID         int64  `json:"brand_id"`
	BrandName       string `json:"brand_name"`
	UnitID          int64  `json:"unit_id"`
	UnitName        string `json:"unit_name"`
}

// UpdateMaterialFullRequest is the body for PUT /master/materials/{code}. All fields are
// optional/partial — only provided fields are changed. mat_code is never accepted from the
// client — it is always derived server-side from group/subgroup/mat_name/spec/brand/unit
// codes (see handler) and cascaded to every referencing table when it changes.
type UpdateMaterialFullRequest struct {
	GroupID    *int64 `json:"group_id,omitempty"`
	SubgroupID *int64 `json:"subgroup_id,omitempty"`
	MatNameID  *int64 `json:"mat_name_id,omitempty"`
	SpecID     *int64 `json:"spec_id,omitempty"`
	BrandID    *int64 `json:"brand_id,omitempty"`
	UnitID     *int64 `json:"unit_id,omitempty"`
	IsActive   *bool  `json:"is_active,omitempty"`
}

type MaterialDetail struct {
	GroupCode        string  `json:"group_code"`
	SubgroupCode     string  `json:"subgroup_code"`
	MatNameCode      string  `json:"Mat_name_code"`
	MatCode          string  `json:"mat_code"`
	MatNameTH        string  `json:"mat_name_th"`
	SpecDescription  *string `json:"spec_description"`
	SpecCode         *string `json:"spec_code"`
	BrandCode        *string `json:"brand_code"`
	BrandName        *string `json:"brand_name"`
	UnitCode         string  `json:"unit_code"`
	UnitName         string  `json:"unit_name"`
	IsActive         bool    `json:"is_active"`
	CostCode         *string `json:"cost_code"`
	CostSubgroupName *string `json:"cost_subgroup_name"`
	CostSubgroupID   *int64  `json:"cost_subgroup_id,omitempty"`
	// StockOnHand is only meaningful when project_code was passed to GetAllMaterial —
	// otherwise it stays 0. LEFT JOIN project_stock, per-project reference qty (never a
	// deduction source — see CLAUDE.md's inventory/stock_item vs project_stock split).
	StockOnHand float64 `json:"stock_on_hand,omitempty"`
}

// ─── Inventory ───────────────────────────────────────────────────────────────

type Inventory struct {
	InventoryID   int64    `json:"inventory_id" db:"inventory_id"`
	MatCode       string   `json:"mat_code" db:"mat_code"`
	WarehouseCode string   `json:"warehouse_code" db:"warehouse_code"`
	ZoneID        *int64   `json:"zone_id,omitempty" db:"zone_id"`
	QtyOnHand     float64  `json:"qty_on_hand" db:"qty_on_hand"`
	QtyReserved   float64  `json:"qty_reserved" db:"qty_reserved"`
	QtyOnOrder    float64  `json:"qty_on_order" db:"qty_on_order"`
	QtyAvailable  float64  `json:"qty_available" db:"qty_available"`
	ReorderPoint  *float64 `json:"reorder_point,omitempty" db:"reorder_point"`
	MinStock      *float64 `json:"min_stock,omitempty" db:"min_stock"`
	MaxStock      *float64 `json:"max_stock,omitempty" db:"max_stock"`
	StockStatus   string   `json:"stock_status" db:"stock_status"` // OK | LOW | CRITICAL
}

type InventoryTransaction struct {
	TxnID         int64     `json:"txn_id" db:"txn_id"`
	TxnNo         string    `json:"txn_no" db:"txn_no"`
	TxnType       string    `json:"txn_type" db:"txn_type"`
	MatCode       string    `json:"mat_code" db:"mat_code"`
	FromWarehouse *string   `json:"from_warehouse,omitempty" db:"from_warehouse"`
	ToWarehouse   *string   `json:"to_warehouse,omitempty" db:"to_warehouse"`
	Qty           float64   `json:"qty" db:"qty"`
	RefDocType    *string   `json:"ref_doc_type,omitempty" db:"ref_doc_type"`
	RefDocNo      *string   `json:"ref_doc_no,omitempty" db:"ref_doc_no"`
	LocationCode  *string   `json:"location_code,omitempty" db:"location_code"`
	Reason        *string   `json:"reason,omitempty" db:"reason"`
	TxnDate       time.Time `json:"txn_date" db:"txn_date"`
	CreatedBy     int64     `json:"created_by" db:"created_by"`
	CreatedAt     time.Time `json:"created_at" db:"created_at"`
}

type CreateTransactionRequest struct {
	TxnType       string  `json:"txn_type" validate:"required,oneof=ISSUE RETURN TRANSFER_OUT TRANSFER_IN ADJUST_PLUS ADJUST_MINUS BORROW_OUT BORROW_RETURN"`
	MatCode       string  `json:"mat_code" validate:"required"`
	FromWarehouse *string `json:"from_warehouse,omitempty"`
	ToWarehouse   *string `json:"to_warehouse,omitempty"`
	FromZoneID    *int64  `json:"from_zone_id,omitempty"`
	ToZoneID      *int64  `json:"to_zone_id,omitempty"`
	Qty           float64 `json:"qty" validate:"required,gt=0"`
	LocationCode  *string `json:"location_code,omitempty"`
	Reason        *string `json:"reason,omitempty"`
	TxnDate       *string `json:"txn_date,omitempty"`
}

// ─── Purchase Request ─────────────────────────────────────────────────────────

type PurchaseRequest struct {
	PRID          int64         `json:"pr_id" db:"pr_id"`
	PRNo          string        `json:"pr_no" db:"pr_no"`
	PRDate        time.Time     `json:"pr_date" db:"pr_date"`
	RequestedBy   int64         `json:"requested_by" db:"requested_by"`
	LocationText  string        `json:"location_text" db:"location_text"`
	WarehouseCode *string       `json:"warehouse_code,omitempty" db:"warehouse_code"`
	WarehouseName *string       `json:"warehouse_name,omitempty" db:"warehouse_name"`
	ProjectCode   *string       `json:"project_code,omitempty" db:"project_code"`
	DeptCode      *string       `json:"dept_code,omitempty" db:"dept_code"`
	RequiredDate  *string       `json:"required_date,omitempty" db:"required_date"`
	Status        string        `json:"status" db:"status"`
	Priority      string        `json:"priority" db:"priority"`
	OrderType     string        `json:"order_type" db:"order_type"`
	PRType        string        `json:"pr_type" db:"pr_type"`
	JobCode       string        `json:"job_code" db:"job_code"` // required — one of the 12 fixed job type codes, see handlers.JobTypes
	Remarks       *string       `json:"remarks,omitempty" db:"remarks"`
	CreatedAt     time.Time     `json:"created_at" db:"created_at"`
	UpdatedAt     time.Time     `json:"updated_at" db:"updated_at"`
	MemoID        *int64        `json:"memo_id,omitempty" db:"memo_id"`
	MemoNo        *string       `json:"memo_no,omitempty"`
	MemoTitle     *string       `json:"memo_title,omitempty"`
	Lines         []PRLine      `json:"lines,omitempty"`
	Attachments   PRAttachments `json:"attachments"`
}

type PRAttachments struct {
	PR   []PRAttachment    `json:"pr"`
	Memo *[]MemoAttachment `json:"memo,omitempty"`
}

type PRLine struct {
	LineID       int64   `json:"line_id" db:"line_id"`
	PRID         int64   `json:"pr_id" db:"pr_id"`
	LineNo       int     `json:"line_no" db:"line_no"`
	MatCode      string  `json:"mat_code" db:"mat_code"`
	QtyRequested float64 `json:"qty_requested" db:"qty_requested"`
	QtyReserved  float64 `json:"qty_reserved" db:"qty_reserved"`
	QtyToOrder   float64 `json:"qty_to_order" db:"qty_to_order"`
	QtyOrdered   float64 `json:"qty_ordered" db:"qty_ordered"`
	Remarks      *string `json:"remarks,omitempty" db:"remarks"`
	Status       string  `json:"status" db:"status"`
	DeductStock  bool    `json:"deduct_stock" db:"deduct_stock"`

	// Cost Code — chosen per line item, not tied to the material.
	CostSubgroupID   *int64  `json:"cost_subgroup_id,omitempty" db:"cost_subgroup_id"`
	CostCode         *string `json:"cost_code,omitempty"`          // resolved combined code, e.g. "LE30300"
	CostSubgroupName *string `json:"cost_subgroup_name,omitempty"` // resolved subgroup_name
}

// ReferencedPO is a PO claim against a PR line, returned in PRLineWithPOStatus.referenced_pos.
type ReferencedPO struct {
	POID int64   `json:"po_id"`
	PONo string  `json:"po_no"`
	Qty  float64 `json:"qty"`
}

// PriceHistoryItem is one past purchase of a mat_code, returned in PRLineWithPOStatus.price_history.
type PriceHistoryItem struct {
	Price        float64 `json:"price"`
	Date         string  `json:"date"` // "2006-01-02"
	Qty          float64 `json:"qty"`
	SupplierName string  `json:"supplier_name"`
	PONo         string  `json:"po_no"`
	POID         int64   `json:"po_id"`        // lets the UI link to the PO
	SourcePRNo   *string `json:"source_pr_no"` // nullable: PO not linked to a PR
	ProjectCode  *string `json:"project_code"` // nullable
	ProjectName  *string `json:"project_name"` // nullable
}

// PRLineWithPOStatus is a purchase_request_line row enriched with PO claim status.
type PRLineWithPOStatus struct {
	PRLineID      int64          `json:"pr_line_id"`
	LineNo        int            `json:"line_no"`
	MatCode       string         `json:"mat_code"`
	MatName       string         `json:"mat_name"`
	Unit          string         `json:"unit"`
	SpecName      *string        `json:"spec_name,omitempty"` // resolved spec_size.spec_description, same field name/join as GET /pr/{id}
	BrandName     *string        `json:"brand_name,omitempty"`
	QtyRequested  float64        `json:"qty_requested"`
	QtyReserved   float64        `json:"qty_reserved"`
	QtyOrdered    float64        `json:"qty_ordered"`
	QtyRemaining  float64        `json:"qty_remaining"`
	LineStatus    string         `json:"line_status"`
	ReferencedPOs []ReferencedPO `json:"referenced_pos"`

	LastPrice     *float64           `json:"last_price"`      // nullable: no history
	LastPriceDate *string            `json:"last_price_date"` // nullable, "2006-01-02"
	PriceHistory  []PriceHistoryItem `json:"price_history"`

	// Cost Code — cost_subgroup_id is carried over to the PO line automatically when this PR
	// line is converted. job_code/job_name are the primary display fields for the frontend
	// (job level, not subgroup level); cost_code/cost_subgroup_name are kept for other callers.
	CostSubgroupID   *int64  `json:"cost_subgroup_id,omitempty"`
	CostCode         *string `json:"cost_code,omitempty"`          // resolved combined code, e.g. "LE30300"
	CostSubgroupName *string `json:"cost_subgroup_name,omitempty"` // resolved cost_subgroup.subgroup_name
	JobCode          *string `json:"job_code,omitempty"`           // resolved cost_job.job_code, e.g. "P"
	JobName          *string `json:"job_name,omitempty"`           // resolved cost_job.job_name, e.g. "Metal Structure"
}

type PRLinesWithPOStatusResponse struct {
	PRNo     string               `json:"pr_no"`
	PRStatus string               `json:"pr_status"`
	Lines    []PRLineWithPOStatus `json:"lines"`
}

type CreatePRRequest struct {
	PRNo          string                 `json:"pr_no"` // ignored — pr_no is generated server-side at save time
	PRDate        string                 `json:"pr_date" validate:"required"`
	RequestedBy   int64                  `json:"requested_by" validate:"required"`
	LocationText  string                 `json:"location_text" validate:"required"`
	WarehouseCode *string                `json:"warehouse_code,omitempty"`
	RequiredDate  *string                `json:"required_date,omitempty"`
	ProjectCode   *string                `json:"project_code,omitempty"`
	DeptCode      *string                `json:"dept_code,omitempty" db:"dept_code"`
	MemoID        *int64                 `json:"memo_id,omitempty"`
	MemoPDID      *int64                 `json:"memo_pd_id,omitempty"` // an approved Memo PD this PR is opened against (create only)
	OrderType     string                 `json:"order_type,omitempty"`         // "stock" | "cost" — defaults to "stock"
	PRType        string                 `json:"pr_type,omitempty"`            // "PO_WO" | "PO_ONLY" | "WO_ONLY" — defaults to "PO_WO"
	JobCode       string                 `json:"job_code" validate:"required"` // required — one of the 12 fixed job type codes, see handlers.JobTypes
	Status        string                 `json:"status"` // DRAFT | PENDING_APPROVAL (send for approval; COMPLETED is accepted as the same thing for older callers)
	ApproverID    *int64                 `json:"approver_id,omitempty"` // required when status is a submit status: picked from GET /master/eligible-approvers?doc_type=PR
	Remarks       *string                `json:"remarks,omitempty"`
	CreatedBy     int64                  `json:"created_by" validate:"required"`
	Lines         []CreatePRLine         `json:"lines" validate:"required,min=1"`
	Attachments   []AddAttachmentRequest `json:"attachments,omitempty"`
}

type CreatePRLine struct {
	LineNo         int     `json:"line_no"`
	MatCode        string  `json:"mat_code" validate:"required"`
	QtyRequested   float64 `json:"qty_requested" validate:"required,gt=0"`
	CostSubgroupID *int64  `json:"cost_subgroup_id,omitempty"`
	Remarks        *string `json:"remarks,omitempty"`
	// DeductStock: whether Submit should reserve this line against stock_item.qty.
	// Omit (nil) to keep today's default behavior (true).
	DeductStock *bool `json:"deduct_stock,omitempty"`
	// MemoLineID: optional — the memo_line (of this PR's memo_id) this PR line takes. One memo_line can be
	// taken by only one active PR.
	MemoLineID *int64 `json:"memo_line_id,omitempty"`
	// MemoPDItemID: optional — the memo_pd_item (of this PR's memo_pd_id) this PR line took.
	MemoPDItemID *int64 `json:"memo_pd_item_id,omitempty"`
}

// UpdatePRRequest edits a PR's header and lines. Only allowed while status='DRAFT' (including
// freshly-reopened PRs). pr_no, memo_id, and status are not editable here — pr_no is the
// business key, memo_id linkage and status transitions go through their own dedicated flows.
type UpdatePRRequest struct {
	PRDate        string         `json:"pr_date" validate:"required"`
	RequestedBy   int64          `json:"requested_by" validate:"required"`
	LocationText  string         `json:"location_text" validate:"required"`
	WarehouseCode *string        `json:"warehouse_code,omitempty"`
	RequiredDate  *string        `json:"required_date,omitempty"`
	ProjectCode   *string        `json:"project_code,omitempty"`
	DeptCode      *string        `json:"dept_code,omitempty" db:"dept_code"`
	OrderType     string         `json:"order_type,omitempty"` // "stock" | "cost"
	PRType        string         `json:"pr_type,omitempty"`    // "PO_WO" | "PO_ONLY" | "WO_ONLY"
	JobCode       string         `json:"job_code,omitempty"`   // required overall — omit to keep the PR's current value, see PRHandler.Update
	Status        string         `json:"status,omitempty"`     // "DRAFT" (default) | "PENDING_APPROVAL" — sends the PR for approval like POST /pr/{id}/submit ("COMPLETED" is accepted as the same thing for older callers)
	ApproverID    *int64         `json:"approver_id,omitempty"` // required when the status is a submit status
	Remarks       *string        `json:"remarks,omitempty"`
	Lines         []UpdatePRLine `json:"lines" validate:"required,min=1"`
	// Attachments: files the client holds for this PR (already-saved ones are echoed back too).
	// Update inserts only entries whose file_path isn't already on this PR; it never deletes.
	Attachments []AddAttachmentRequest `json:"attachments,omitempty"`
}

// UpdatePRLine's ID identifies an existing purchase_request_line row to update in place.
// Omit/nil means this is a new line to insert. Any existing line belonging to the PR that
// isn't present in the request's Lines (by ID) is treated as removed — and removal is
// rejected if a purchase_order_line still references it via pr_line_id.
type UpdatePRLine struct {
	ID             *int64  `json:"id,omitempty"`
	LineNo         int     `json:"line_no"`
	MatCode        string  `json:"mat_code" validate:"required"`
	QtyRequested   float64 `json:"qty_requested" validate:"required,gt=0"`
	CostSubgroupID *int64  `json:"cost_subgroup_id,omitempty"`
	Remarks        *string `json:"remarks,omitempty"`
	// DeductStock: whether Submit should reserve this line against stock_item.qty.
	// Omit (nil) to keep today's default behavior (true).
	DeductStock *bool `json:"deduct_stock,omitempty"`
	// MemoLineID: optional — the memo_line (of this PR's memo_id) this PR line takes. One memo_line can be
	// taken by only one active PR.
	MemoLineID *int64 `json:"memo_line_id,omitempty"`
	// MemoPDItemID: optional — the memo_pd_item (of this PR's memo_pd_id) this PR line took.
	MemoPDItemID *int64 `json:"memo_pd_item_id,omitempty"`
}

// ─── Purchase Order ───────────────────────────────────────────────────────────

type PurchaseOrder struct {
	POID             int64     `json:"po_id" db:"po_id"`
	PONo             string    `json:"po_no" db:"po_no"`
	PODate           time.Time `json:"po_date" db:"po_date"`
	SupplierID       *int64    `json:"supplier_id,omitempty" db:"supplier_id"`
	SupplierName     string    `json:"supplier_name,omitempty"`
	PRID             *int64    `json:"pr_id,omitempty" db:"pr_id"`
	PRNo             *string   `json:"pr_no,omitempty"`
	RFQID            *int64    `json:"rfq_id,omitempty" db:"rfq_id"`
	Ref              *string   `json:"ref,omitempty" db:"ref"`
	LocationText     *string   `json:"location_text,omitempty" db:"location_text"`
	WarehouseCode    *string   `json:"warehouse_code,omitempty" db:"warehouse_code"`
	WarehouseAddress *string   `json:"warehouse_address,omitempty"`
	ProjectCode      *string   `json:"project_code,omitempty" db:"project_code"`
	ProjectName      *string   `json:"project_name,omitempty"`
	DeptCode         *string   `json:"dept_code,omitempty" db:"dept_code"`
	DeptName         *string   `json:"dept_name,omitempty"`
	RequestedBy      *int64    `json:"requested_by,omitempty" db:"requested_by"`
	RequestedByName  string    `json:"requested_by_name,omitempty"`
	ApproverID       *int64    `json:"approver_id,omitempty"`
	Currency         string    `json:"currency" db:"currency"`
	TotalAmount      float64   `json:"total_amount" db:"total_amount"`
	VATAmount        float64   `json:"vat_amount" db:"vat_amount"`
	NetAmount        float64   `json:"net_amount" db:"net_amount"`
	ExpectedDate     *string   `json:"expected_date,omitempty" db:"expected_date"`
	UseDiscount      *bool     `json:"use_discount,omitempty"`
	DiscountType     *string   `json:"discount_type,omitempty"`
	DiscountAmount   *float64  `json:"discount_amount,omitempty"`
	UseVAT           *bool     `json:"use_vat,omitempty"`
	UseWHT           *bool     `json:"use_wht,omitempty"`
	WHTAmount        *float64  `json:"wht_amount,omitempty"`
	// Special Discount (end-of-bill, step 2) — see migration 066.
	SpecialDiscountType   string  `json:"special_discount_type"`
	SpecialDiscountValue  float64 `json:"special_discount_value"`
	SpecialDiscountAvg    bool    `json:"special_discount_avg"`
	SpecialDiscountAmount float64 `json:"special_discount_amount"`
	StepDiscountAmount    float64 `json:"step_discount_amount"` // sum of the lines' ส่วนลด 2
	VATAmountManual       *float64 `json:"vat_amount_manual"`    // null = VAT calculated (migration 073)
	Status           string    `json:"status" db:"status"`
	StatusReceive    string    `json:"status_receive" db:"status_receive"`
	OrderType        string    `json:"order_type" db:"order_type"`
	JobCode          string    `json:"job_code" db:"job_code"` // required — one of the 12 fixed job type codes, see handlers.JobTypes. Replaces the old work_type (P|E|S|F|G|H) column.
	PaymentTerms     *string   `json:"payment_terms,omitempty" db:"payment_terms"`
	Remarks          *string   `json:"remarks,omitempty" db:"remarks"`
	ReceiverName     *string   `json:"receiver_name,omitempty" db:"receiver_name"`
	ReceiverPhone    *string   `json:"receiver_phone,omitempty" db:"receiver_phone"`
	// Advance payment: the PO shows on AP once approved, without waiting for receipt.
	IsAdvancePayment   bool `json:"is_advance_payment"`
	AdvancePaymentNote *string `json:"advance_payment_note,omitempty"`
	CreatedBy        int64     `json:"created_by" db:"created_by"`
	CreatedAt        time.Time `json:"created_at" db:"created_at"`
	UpdatedAt        time.Time `json:"updated_at" db:"updated_at"`
	CanEditApproved  bool      `json:"can_edit_approved"`
	// RevisionRound is how many times this PO has been edited-and-resent for re-approval
	// (COUNT of po_edit_log rows for this PO). 0 = original, never edited. po_no itself never
	// changes; the frontend composes a display suffix like "#R2" from this when > 0.
	RevisionRound int           `json:"revision_round"`
	// PaidAmount / PaymentStatus: net payment_log total for this PO and UNPAID | PARTIAL | PAID vs net_amount.
	PaidAmount    float64 `json:"paid_amount"`
	PaymentStatus string  `json:"payment_status"`
	OfficePhone   *string       `json:"office_phone,omitempty"`
	SalesPerson   *string       `json:"sales_person,omitempty"`
	ContactEmail  *string       `json:"contact_email,omitempty"`
	ContactPhone  *string       `json:"contact_phone,omitempty"`
	Lines         []POLine      `json:"lines,omitempty"`
	Attachments   POAttachments `json:"attachments"`
	// ApprovalSignature is populated only when Status == "APPROVED" — see POHandler.Get for the
	// approval_log-first, po.approver_id-fallback resolution.
	ApprovalSignature *UserSignatureInfo `json:"approval_signature"`
}

// UserSignatureInfo is the shared shape embedded into PR/PO/Memo detail responses so a print
// page can render a signature inline without a follow-up request. ApprovedAt is left nil for a
// "requester" signature (PR/Memo requester) — only the approver variant sets it.
type UserSignatureInfo struct {
	UserID           int64      `json:"user_id"`
	FullName         string     `json:"full_name"`
	// Username: what the prints show in the signature box (approval by user ID, no signature images — 2026-11-26).
	Username         string     `json:"username"`
	ApprovedAt       *time.Time `json:"approved_at,omitempty"`
	SignatureDataURL string     `json:"signature_data_url"`
}

type POAttachments struct {
	PO   []POAttachment    `json:"po"`
	PR   *[]PRAttachment   `json:"pr,omitempty"`
	Memo *[]MemoAttachment `json:"memo,omitempty"`
}

type POLine struct {
	LineID       int64    `json:"line_id" db:"line_id"`
	POID         int64    `json:"po_id" db:"po_id"`
	LineNo       int      `json:"line_no" db:"line_no"`
	MatCode      string   `json:"mat_code" db:"mat_code"`
	PRLineID     *int64   `json:"pr_line_id,omitempty" db:"pr_line_id"`
	QtyOrdered   float64  `json:"qty_ordered" db:"qty_ordered"`
	QtyReceived  float64  `json:"qty_received" db:"qty_received"`
	UnitPrice    float64  `json:"unit_price" db:"unit_price"`
	DiscType     string   `json:"disc_type" db:"disc_type"`
	Discount     float64  `json:"discount" db:"discount"`
	LineDiscount float64  `json:"line_discount" db:"line_discount"`
	LineVAT      float64  `json:"line_vat" db:"line_vat"`
	LineWHT      float64  `json:"line_wht" db:"line_wht"`
	LineNet      float64  `json:"line_net" db:"line_net"`
	WhtRate      *float64 `json:"wht_rate,omitempty" db:"wht_rate"`
	Amount       float64  `json:"amount" db:"amount"`
	// SpecialDiscAlloc: this line's equal share of the PO's Special Discount (inside line_discount when averaged).
	SpecialDiscAlloc float64 `json:"special_disc_alloc"`
	Discount2        float64 `json:"discount2"`     // ส่วนลด 2 (%)
	Discount3        float64 `json:"discount3"`     // ส่วนลดที่ 3 (%)
	StepDiscAmt      float64 `json:"step_disc_amt"` // ส่วนลด 2 in baht
	Description  *string  `json:"description,omitempty" db:"description"`
	Remarks      *string  `json:"remarks,omitempty" db:"remarks"`
	Status       string   `json:"status" db:"status"`
	// CostSubgroupID: explicit value wins; auto-filled from the source PR line's
	// cost_subgroup_id when pr_line_id is set and no explicit value is sent — same
	// precedence pattern as PurchaseOrder.JobCode's auto-fill from PR.
	CostSubgroupID *int64 `json:"cost_subgroup_id,omitempty" db:"cost_subgroup_id"`
	// CostCode/CostSubgroupName — resolved via cost_subgroup -> cost_group ->
	// cost_job -> cost_subject, same join/convention as pr_approval.go's
	// PRLineItem.CostCode and PrintData's poPrintItem.Code. Nil when
	// CostSubgroupID is nil (no cost code assigned to this line).
	CostCode          *string  `json:"cost_code,omitempty"`
	CostSubgroupName  *string  `json:"cost_subgroup_name,omitempty"`
	MatName           *string  `json:"mat_name,omitempty"`
	SpecDescription   *string  `json:"spec,omitempty"`
	BrandName         *string  `json:"brand,omitempty"`
	CurrentStock      float64  `json:"current_stock"`
	PRLineQtyReserved *float64 `json:"pr_line_qty_reserved,omitempty"`
	// Added for the PO list line-item modal (GET /po/:id only). All nil when the underlying
	// join is missing. SpecName duplicates `spec`; CostCodeFull duplicates `cost_code`.
	UnitName     *string `json:"unit_name,omitempty"`
	SpecName     *string `json:"spec_name,omitempty"`
	CostCodeFull *string `json:"cost_code_full,omitempty"`
	CostCodeMain *string `json:"cost_code_main,omitempty"`
	CostCodeSub  *string `json:"cost_code_sub,omitempty"`
}

type CreatePORequest struct {
	PONo          string  `json:"po_no"` // ignored — po_no is always generated server-side at save time
	SupplierID    int64   `json:"supplier_id" validate:"required"`
	PRID          *int64  `json:"pr_id,omitempty"`
	RFQID         *int64  `json:"rfq_id,omitempty"`
	LocationText  string  `json:"location_text" validate:"required"`
	WarehouseCode *string `json:"warehouse_code,omitempty"`
	ProjectCode   *string `json:"project_code,omitempty"`
	// DeptCode: optional; with pr_id set it is always taken from that PR (when the PR has one), client value ignored.
	DeptCode      *string `json:"dept_code,omitempty"`
	RequestedBy   *int64  `json:"requested_by,omitempty"`
	ApproverID    *int64  `json:"approver_id,omitempty"`
	Ref           *string `json:"ref,omitempty"`
	Currency      string  `json:"currency"`
	ExpectedDate  *string `json:"expected_date,omitempty"`
	PaymentTerms  *string `json:"payment_terms,omitempty"`
	Remarks       *string `json:"remarks,omitempty"`
	ReceiverName  *string `json:"receiver_name,omitempty"`
	ReceiverPhone *string `json:"receiver_phone,omitempty"`
	// Advance payment: the PO shows on AP once approved, without waiting for receipt. Omitted = keep the stored value.
	IsAdvancePayment   *bool `json:"is_advance_payment,omitempty"`
	AdvancePaymentNote *string `json:"advance_payment_note,omitempty"`
	Status        string  `json:"status" validate:"omitempty,oneof=DRAFT PENDING_APPROVAL"`
	OrderType     string  `json:"order_type,omitempty"` // "stock" | "cost" — defaults to "stock"
	// JobCode: optional here — if omitted, auto-filled from the source PR's job_code when
	// pr_id is set (never silently overwrites an explicit value). Required overall; if
	// omitted with no pr_id (or the PR has no usable value), Create/Update returns 400.
	JobCode      *string        `json:"job_code,omitempty"`
	UseDiscount  *bool          `json:"use_discount,omitempty"`
	DiscountType *string        `json:"discount_type,omitempty" validate:"omitempty,oneof=pct amt"`
	UseVAT       *bool          `json:"use_vat,omitempty"`
	UseWHT       *bool          `json:"use_wht,omitempty"`
	// Special Discount (end-of-bill, step 2): pct of / baht off the total after line discounts; avg = spread
	// equally into every line's discount. Omitted = none.
	SpecialDiscountType  *string  `json:"special_discount_type,omitempty" validate:"omitempty,oneof=pct amt"`
	SpecialDiscountValue *float64 `json:"special_discount_value,omitempty"`
	SpecialDiscountAvg   *bool    `json:"special_discount_avg,omitempty"`
	// VATAmountManual: VAT typed by hand (null = calculated 7%). Only used when use_vat is true.
	VATAmountManual *float64 `json:"vat_amount_manual"`
	Lines        []CreatePOLine `json:"lines" validate:"required,min=1,dive"`
}

type CreatePOLine struct {
	MatCode  string `json:"mat_code" validate:"required"`
	PRLineID *int64 `json:"pr_line_id,omitempty"`
	// CostSubgroupID: explicit value wins; if omitted and pr_line_id is set, auto-filled
	// from that PR line's cost_subgroup_id. Never silently overwrites an explicit value.
	CostSubgroupID *int64   `json:"cost_subgroup_id,omitempty"`
	QtyOrdered     float64  `json:"qty_ordered" validate:"required,gt=0"`
	UnitPrice      float64  `json:"unit_price" validate:"required,gte=0"`
	DiscType       string   `json:"disc_type" validate:"omitempty,oneof=pct amt"`
	Discount       float64  `json:"discount,omitempty"`
	Discount2      float64  `json:"discount2,omitempty"` // ส่วนลด 2 (%), from what is left after Discount
	Discount3      float64  `json:"discount3,omitempty"` // ส่วนลดที่ 3 (%), from what is left after Discount2
	WhtRate        *float64 `json:"wht_rate,omitempty"`
	Description    *string  `json:"description,omitempty"`
	Remarks        *string  `json:"remarks,omitempty"`
}

type AddPOLinesRequest struct {
	Lines []CreatePOLine `json:"lines" validate:"required,min=1,dive"`
}

type UpdatePOLineRequest struct {
	Description *string `json:"description"`
	DiscType    *string `json:"disc_type" validate:"omitempty,oneof=pct amt"`
}

// EditApprovedPOLine is one line in an EditApprovedPORequest. Same shape as CreatePOLine plus
// an optional ID: omitted/null means "insert as a new line," present means "match against an
// existing purchase_order_line.id" so EditApprovedPO can diff per-line instead of replacing the
// whole line set (see EditApprovedPO's per-line rules re: qty_received).
type EditApprovedPOLine struct {
	ID       *int64 `json:"id,omitempty"`
	MatCode  string `json:"mat_code" validate:"required"`
	PRLineID *int64 `json:"pr_line_id,omitempty"`
	// CostSubgroupID: same precedence as CreatePOLine — explicit value wins, else
	// auto-filled from the referenced pr_line_id's cost_subgroup_id, else nil.
	CostSubgroupID *int64   `json:"cost_subgroup_id,omitempty"`
	QtyOrdered     float64  `json:"qty_ordered" validate:"required,gt=0"`
	UnitPrice      float64  `json:"unit_price" validate:"required,gte=0"`
	DiscType       string   `json:"disc_type" validate:"omitempty,oneof=pct amt"`
	Discount       float64  `json:"discount,omitempty"`
	Discount2      float64  `json:"discount2,omitempty"` // ส่วนลด 2 (%), from what is left after Discount
	Discount3      float64  `json:"discount3,omitempty"` // ส่วนลดที่ 3 (%), from what is left after Discount2
	WhtRate        *float64 `json:"wht_rate,omitempty"`
	Description    *string  `json:"description,omitempty"`
	Remarks        *string  `json:"remarks,omitempty"`
}

// EditApprovedPORequest is the body for PUT /po/{id}/edit-approved — editing a PO that is
// already APPROVED. Replaces header fields wholesale (mirrors CreatePORequest, minus
// pr_id/rfq_id/status which cannot change post-approval) and requires a mandatory reason for
// po_edit_log. Lines are diffed per-line (see EditApprovedPOLine), not replaced wholesale —
// this is a breaking change from the old CreatePOLine-based shape: every line the frontend
// already has must now round-trip its `id`, or it will be (incorrectly) treated as a new line.
type EditApprovedPORequest struct {
	SupplierID    int64                `json:"supplier_id" validate:"required"`
	LocationText  string               `json:"location_text" validate:"required"`
	ProjectCode   *string              `json:"project_code,omitempty"`
	RequestedBy   *int64               `json:"requested_by,omitempty"`
	WarehouseCode *string              `json:"warehouse_code,omitempty"`
	Currency      string               `json:"currency"`
	ExpectedDate  *string              `json:"expected_date,omitempty"`
	PaymentTerms  *string              `json:"payment_terms,omitempty"`
	Remarks       *string              `json:"remarks,omitempty"`
	ReceiverName  *string              `json:"receiver_name,omitempty"`
	ReceiverPhone *string              `json:"receiver_phone,omitempty"`
	// Advance payment: the PO shows on AP once approved, without waiting for receipt. Omitted = keep the stored value.
	IsAdvancePayment   *bool `json:"is_advance_payment,omitempty"`
	AdvancePaymentNote *string `json:"advance_payment_note,omitempty"`
	UseDiscount   *bool                `json:"use_discount,omitempty"`
	DiscountType  *string              `json:"discount_type,omitempty" validate:"omitempty,oneof=pct amt"`
	UseVAT        *bool                `json:"use_vat,omitempty"`
	UseWHT        *bool                `json:"use_wht,omitempty"`
	// Special Discount (end-of-bill, step 2): pct of / baht off the total after line discounts; avg = spread
	// equally into every line's discount. Omitted = none.
	SpecialDiscountType  *string  `json:"special_discount_type,omitempty" validate:"omitempty,oneof=pct amt"`
	SpecialDiscountValue *float64 `json:"special_discount_value,omitempty"`
	SpecialDiscountAvg   *bool    `json:"special_discount_avg,omitempty"`
	// VATAmountManual: VAT typed by hand (null = calculated 7%). Only used when use_vat is true.
	VATAmountManual *float64 `json:"vat_amount_manual"`
	// ApproverID is optional: omitted (or equal to the current approver) keeps the original approver; a different
	// one must come from the eligible pool and takes over the re-approval.
	ApproverID *int64               `json:"approver_id,omitempty"`
	Lines      []EditApprovedPOLine `json:"lines" validate:"required,min=1,dive"`
	Reason     string               `json:"reason" validate:"required"`
}

// ─── GRN ─────────────────────────────────────────────────────────────────────

type GRN struct {
	GRNID         int64     `json:"grn_id" db:"grn_id"`
	GRNNo         string    `json:"grn_no" db:"grn_no"`
	GRNDate       time.Time `json:"grn_date" db:"grn_date"`
	POID          int64     `json:"po_id" db:"po_id"`
	WarehouseCode string    `json:"warehouse_code" db:"warehouse_code"`
	SupplierID    *int64    `json:"supplier_id,omitempty" db:"supplier_id"`
	DeliveryNote  *string   `json:"delivery_note,omitempty" db:"delivery_note"`
	DeliveryDate  *string   `json:"delivery_date,omitempty" db:"delivery_date"`
	Status        string    `json:"status" db:"status"`
	QualityStatus string    `json:"quality_status" db:"quality_status"`
	ReceivedBy    int64     `json:"received_by" db:"received_by"`
	Remarks       *string   `json:"remarks,omitempty" db:"remarks"`
	CreatedAt     time.Time `json:"created_at" db:"created_at"`
	Lines         []GRNLine `json:"lines,omitempty"`
}

type GRNLine struct {
	LineID         int64   `json:"line_id" db:"line_id"`
	GRNID          int64   `json:"grn_id" db:"grn_id"`
	LineNo         int     `json:"line_no" db:"line_no"`
	POLineID       int64   `json:"po_line_id" db:"po_line_id"`
	MatCode        string  `json:"mat_code" db:"mat_code"`
	ZoneID         *int64  `json:"zone_id,omitempty" db:"zone_id"`
	QtyReceived    float64 `json:"qty_received" db:"qty_received"`
	QtyAccepted    float64 `json:"qty_accepted" db:"qty_accepted"`
	QtyRejected    float64 `json:"qty_rejected" db:"qty_rejected"`
	QualityRemarks *string `json:"quality_remarks,omitempty" db:"quality_remarks"`
}

type CreateGRNRequest struct {
	GRNNo         string          `json:"grn_no" validate:"required"`
	POID          int64           `json:"po_id" validate:"required"`
	WarehouseCode string          `json:"warehouse_code" validate:"required"`
	DeliveryNote  *string         `json:"delivery_note,omitempty"`
	DeliveryDate  *string         `json:"delivery_date,omitempty" validate:"omitempty,datetime=2006-01-02"`
	Remarks       *string         `json:"remarks,omitempty"`
	Lines         []CreateGRNLine `json:"lines" validate:"required,min=1,dive"`
}

// ConfirmGRNRequest is the optional body for POST /grn/{id}/confirm — currently only carries
// delivery_date since the endpoint otherwise takes no fields from the client.
type ConfirmGRNRequest struct {
	DeliveryDate *string `json:"delivery_date,omitempty" validate:"omitempty,datetime=2006-01-02"`
}

type CreateGRNLine struct {
	POLineID       int64   `json:"po_line_id" validate:"required"`
	MatCode        string  `json:"mat_code" validate:"required"`
	ZoneID         *int64  `json:"zone_id,omitempty"`
	QtyReceived    float64 `json:"qty_received" validate:"required,gt=0"`
	QtyAccepted    float64 `json:"qty_accepted" validate:"gte=0"`
	QtyRejected    float64 `json:"qty_rejected" validate:"gte=0"`
	QualityRemarks *string `json:"quality_remarks,omitempty"`
}

// ─── Approval ────────────────────────────────────────────────────────────────

type ApprovalRequest struct {
	ApprovalID  int64      `json:"approval_id" db:"approval_id"`
	DocType     string     `json:"doc_type" db:"doc_type"`
	DocID       int64      `json:"doc_id" db:"doc_id"`
	DocNo       string     `json:"doc_no" db:"doc_no"`
	StepNo      int        `json:"step_no" db:"step_no"`
	StepName    string     `json:"step_name" db:"step_name"`
	RequestedBy int64      `json:"requested_by" db:"requested_by"`
	AssignedTo  *int64     `json:"assigned_to,omitempty" db:"assigned_to"`
	Status      string     `json:"status" db:"status"`
	DueDate     *time.Time `json:"due_date,omitempty" db:"due_date"`
	Amount      *float64   `json:"amount,omitempty" db:"amount"`
	CreatedAt   time.Time  `json:"created_at" db:"created_at"`
}

type ApprovalLog struct {
	LogID        int64     `json:"log_id" db:"log_id"`
	ApprovalID   int64     `json:"approval_id" db:"approval_id"`
	DocType      string    `json:"doc_type" db:"doc_type"`
	DocNo        string    `json:"doc_no" db:"doc_no"`
	StepNo       int       `json:"step_no" db:"step_no"`
	Action       string    `json:"action" db:"action"`
	ActionBy     int64     `json:"action_by" db:"action_by"`
	ActionByName string    `json:"action_by_name,omitempty" db:"action_by_name"`
	ActionAt     time.Time `json:"action_at" db:"action_at"`
	Comments     *string   `json:"comments,omitempty" db:"comments"`
	OldStatus    *string   `json:"old_status,omitempty" db:"old_status"`
	NewStatus    *string   `json:"new_status,omitempty" db:"new_status"`
}

type ApprovalActionRequest struct {
	Action   string  `json:"action" validate:"required,oneof=APPROVE REJECT RETURN COMMENT"`
	Comments *string `json:"comments,omitempty"`
}

// ─── PR Attachment ────────────────────────────────────────────────────────────

type PRAttachment struct {
	ID         int64     `json:"id"`
	PRID       int64     `json:"pr_id"`
	FileName   string    `json:"file_name"`
	FilePath   string    `json:"file_path"`
	FileSize   int64     `json:"file_size"`
	FileType   string    `json:"file_type"`
	UploadedBy *int64    `json:"uploaded_by,omitempty"`
	UploadedAt time.Time `json:"uploaded_at"`
}

type AddAttachmentRequest struct {
	FilePath string `json:"file_path" validate:"required"`
	FileName string `json:"file_name" validate:"required"`
	FileSize int64  `json:"file_size"`
	FileType string `json:"file_type"`
}

type UploadFileResponse struct {
	FilePath string `json:"file_path"`
	FileName string `json:"file_name"`
	FileSize int64  `json:"file_size"`
	FileType string `json:"file_type"`
}

// ─── PO Attachment ────────────────────────────────────────────────────────────

type POAttachment struct {
	ID         int64     `json:"id"`
	POID       int64     `json:"po_id"`
	FileName   string    `json:"file_name"`
	FilePath   string    `json:"file_path"`
	FileSize   int64     `json:"file_size"`
	FileType   string    `json:"file_type"`
	UploadedBy *int64    `json:"uploaded_by,omitempty"`
	UploadedAt time.Time `json:"uploaded_at"`
}

// ─── Customer ──────────────────────────────────────────────────────────────

type Customer struct {
	CusID        int64     `json:"cus_id"`
	CustomerCode string    `json:"customer_code"`
	CustomerName string    `json:"customer_name"`
	Address      *string   `json:"address,omitempty"`
	Contact      *string   `json:"contact,omitempty"`
	ContactPhone *string   `json:"contact_phone,omitempty"`
	TaxID        *string   `json:"tax_id,omitempty"`
	CreditTerm   *string   `json:"credit_term,omitempty"`
	Remarks      *string   `json:"remarks,omitempty"`
	Tel          *string   `json:"tel,omitempty"`
	IsActive     bool      `json:"is_active"`
	CreatedAt    time.Time `json:"created_at"`
	CreatedBy    *int64    `json:"created_by,omitempty"`
	UpdatedAt    time.Time `json:"updated_at"`
	UpdatedBy    *int64    `json:"updated_by,omitempty"`
}

type CreateCustomerRequest struct {
	CustomerCode string  `json:"customer_code" validate:"required"`
	CustomerName string  `json:"customer_name" validate:"required"`
	Address      *string `json:"address,omitempty"`
	Contact      *string `json:"contact,omitempty"`
	ContactPhone *string `json:"contact_phone,omitempty"`
	TaxID        *string `json:"tax_id,omitempty"`
	CreditTerm   *string `json:"credit_term,omitempty"`
	Remarks      *string `json:"remarks,omitempty"`
	Tel          *string `json:"tel,omitempty"`
}

type UpdateCustomerRequest struct {
	CustomerCode *string `json:"customer_code,omitempty" validate:"omitempty,max=20"`
	CustomerName *string `json:"customer_name,omitempty"`
	Address      *string `json:"address,omitempty"`
	Contact      *string `json:"contact,omitempty"`
	ContactPhone *string `json:"contact_phone,omitempty"`
	TaxID        *string `json:"tax_id,omitempty"`
	CreditTerm   *string `json:"credit_term,omitempty"`
	Remarks      *string `json:"remarks,omitempty"`
	Tel          *string `json:"tel,omitempty"`
	IsActive     *bool   `json:"is_active,omitempty"`
}

// ─── Common responses ─────────────────────────────────────────────────────────

type PaginatedResponse struct {
	Data       interface{} `json:"data"`
	Total      int64       `json:"total"`
	Page       int         `json:"page"`
	PageSize   int         `json:"page_size"`
	TotalPages int         `json:"total_pages"`
}

// ─── Memo ──────────────────────────────────────────────────────────────────

type Memo struct {
	ID                 int64     `json:"id"`
	MemoNo             string    `json:"memo_no"`
	Title              *string   `json:"title,omitempty"` // legacy: no longer collected, NULL for new memos; kept for old rows
	ProjectCode        *string   `json:"project_code"`
	JobCode            *string   `json:"job_code"` // the ONE job (from the project's job_codes) this memo is for; NULL for old memos
	RequestedBy        int64     `json:"requested_by"`
	ApproverID         *int64    `json:"approver_id"`
	Department         *string   `json:"department"`
	DeliveryLocation   *string   `json:"delivery_location,omitempty" db:"delivery_location"`
	SiteDeliveryDate   *string   `json:"site_delivery_date,omitempty" db:"site_delivery_date"`
	ResponsibleFactory *string   `json:"responsible_factory,omitempty" db:"responsible_factory"`
	Note               *string   `json:"note"`
	Status             string    `json:"status"`
	CreatedAt          time.Time `json:"created_at"`
	UpdatedAt          time.Time `json:"updated_at"`
	CreatedBy          *int64    `json:"created_by"`
	UpdatedBy          *int64    `json:"updated_by"`

	// populated via JOIN (ไม่ได้เก็บใน table)
	RequestedByName string           `json:"requested_by_name,omitempty"`
	RequestedByUsername string       `json:"requested_by_username,omitempty"` // printed under the requester signature
	ApproverName    *string          `json:"approver_name,omitempty"`
	EditedByUsername *string         `json:"edited_by_username,omitempty"` // NULL = never edited
	ApproverUsername *string         `json:"approver_username,omitempty"` // list page shows user IDs, not names
	ProjectName     *string          `json:"project_name,omitempty"`
	ApprovedAt      *time.Time       `json:"approved_at,omitempty"`
	IsFlagged       bool             `json:"is_flagged"` // red "important" flag on the status page, shared by all users
	// Line-usage counts — only populated by GET /memo when exclude_used_by_pr=true or include_used=true.
	TotalLines     *int             `json:"total_lines,omitempty"`
	TakenLines     *int             `json:"taken_lines,omitempty"`
	RemainingLines *int             `json:"remaining_lines,omitempty"`
	Lines           []MemoLine       `json:"lines,omitempty"`
	Attachments     []MemoAttachment `json:"attachments,omitempty"`

	// RequesterSignature is populated only when Status != "DRAFT" (same rule as PR's requester
	// signature). ApprovalSignature is populated only when Status == "APPROVED" — see
	// MemoHandler.getByID for the memo_status_log-first, memo.approver_id-fallback resolution
	// (Memo approval does not write approval_log).
	RequesterSignature *UserSignatureInfo `json:"requester_signature"`
	ApprovalSignature  *UserSignatureInfo `json:"approval_signature"`
}

type MemoAttachment struct {
	ID         int64     `json:"id"`
	MemoID     int64     `json:"memo_id"`
	FilePath   string    `json:"file_path"`
	FileName   string    `json:"file_name"`
	FileSize   int64     `json:"file_size"`
	FileType   *string   `json:"file_type"`
	UploadedBy *int64    `json:"uploaded_by"`
	UploadedAt time.Time `json:"uploaded_at"`
}

type AttachmentRef struct {
	FilePath string `json:"file_path"`
	FileName string `json:"file_name"`
	FileSize int64  `json:"file_size"`
	FileType string `json:"file_type"`
}

type MemoLine struct {
	ID          int64   `json:"id"`
	MemoID      int64   `json:"memo_id"`
	LineNo      int     `json:"line_no"`
	Description string  `json:"description"`
	Unit        string  `json:"unit"`
	Quantity    float64 `json:"quantity"`
	Remark      *string `json:"remark"`
}

type CreateMemoRequest struct {
	MemoNo             string            `json:"memo_no"`
	ProjectCode        *string           `json:"project_code"`
	JobCode            *string           `json:"job_code"` // required (and must be in the project's job_codes) when project_code is set and the project has job_codes
	RequestedBy        int64             `json:"requested_by"`
	ApproverID         *int64            `json:"approver_id"`
	Department         *string           `json:"department"`
	DeliveryLocation   *string           `json:"delivery_location,omitempty"`
	SiteDeliveryDate   *string           `json:"site_delivery_date,omitempty"`
	ResponsibleFactory *string           `json:"responsible_factory,omitempty"`
	Note               *string           `json:"note"`
	Status             string            `json:"status,omitempty"` // "DRAFT" | "PENDING_APPROVAL" — defaults to DRAFT
	Lines              []MemoLineRequest `json:"lines"`
	Attachments        []AttachmentRef   `json:"attachments"`
}

type CancelMemoRequest struct {
	Comments string `json:"comments,omitempty"`
}

type MemoLineRequest struct {
	// ID identifies an existing memo_line on update (keeps its id stable so purchase_request_line.memo_line_id
	// references survive). Omit for new lines; ignored on create.
	ID          *int64  `json:"id,omitempty"`
	LineNo      int     `json:"line_no"`
	Description string  `json:"description"`
	Unit        string  `json:"unit"`
	Quantity    float64 `json:"quantity"`
	Remark      *string `json:"remark"`
}

type UpdateMemoRequest = CreateMemoRequest

type MemoListFilter struct {
	Search          string `query:"search"`
	ProjectCode     string `query:"project_code"`
	DateFrom        string `query:"date_from"`
	DateTo          string `query:"date_to"`
	Status          string `query:"status"`
	MyApprovals     string `query:"my_approvals"`
	ExcludeUsedByPR string `query:"exclude_used_by_pr"`
	IncludeUsed     string `query:"include_used"`
	HideReduced     string `query:"hide_reduced"` // true = leave out memos whose every line was reduced to 0
	AllUsers        string `query:"all_users"`
	Page            int    `query:"page"`
	PageSize        int    `query:"page_size"`
}

type StatusUpdateRequest struct {
	Status  string  `json:"status" validate:"required"`
	Remarks *string `json:"remarks,omitempty"`
}

// ── Work Order (หนังสือสั่งจ้าง) ───────────────────────────
// Approval goes through the shared generic approval engine (approval_doc_types +
// approval_config + approval_request, see internal/handlers/generic_approval.go) once
// doc_type='WO' config rows exist — WorkOrderHandler only owns Create/List/Get/Submit,
// not Approve/Reject.

type WorkOrder struct {
	ID               int64   `json:"id"`
	WoNo             string  `json:"wo_no"`
	WoDate           string  `json:"wo_date"`
	EmployerName     string  `json:"employer_name"`
	ProjectCode      *string `json:"project_code"`
	ProjectName      *string `json:"project_name,omitempty"`
	// ProjectNameText is the free-text alternative to ProjectCode (exactly one of the two is set).
	ProjectNameText  *string `json:"project_name_text"`
	ProjectScopeText *string `json:"project_scope_text"`
	SupplierCode     *string `json:"supplier_code"`
	// SupplierID is an optional, decoupled link to supplier.id — unlike PO/GRN,
	// Work Order's supplier is free text (supplier_code/name/address/phone below
	// have no FK to the supplier table), so this stays nullable and non-authoritative.
	SupplierID              *int64    `json:"supplier_id,omitempty"`
	SupplierName            string    `json:"supplier_name"`
	ContactPerson           *string   `json:"contact_person"`
	SupplierAddress         *string   `json:"supplier_address"`
	SupplierPhone           *string   `json:"supplier_phone"`
	ContractType            string    `json:"contract_type"` // LABOR_MATERIAL | LABOR_ONLY | RENTAL | SERVICE
	WorkSystem              []string  `json:"work_system"`   // text[], at least 1; new/edited docs: job codes MS/EE/SN/FF/GS/AC; old docs may hold P | E | S
	ContractDescription     *string   `json:"contract_description"`
	ContractAmount          float64   `json:"contract_amount"`
	VatRate                 float64   `json:"vat_rate"`
	WhtRate                 float64   `json:"wht_rate"`
	AdvancePct              float64   `json:"advance_pct"`
	AdvanceAmount           float64   `json:"advance_amount"`
	ProgressPaymentNote     *string   `json:"progress_payment_note"`
	RetentionPct            float64   `json:"retention_pct"`
	AdvanceDeductPct        float64   `json:"advance_deduct_pct"`
	AdvanceDeductAmount     float64   `json:"advance_deduct_amount"`
	AdvanceReturnPct        float64   `json:"advance_return_pct"`
	ApproverID              *int64    `json:"approver_id"`
	// List/detail display fields: last editor (work_order.updated_by — set only by a real edit of the content),
	// the assigned approver (approver_id; the user who actually approved when approver_id is NULL), and the latest
	// approval event.
	UpdatedBy        *int64     `json:"updated_by"`
	UpdatedByName    *string    `json:"updated_by_name"`
	ApproverName     *string    `json:"approver_name"`
	ApprovedAt       *time.Time `json:"approved_at,omitempty"`
	ApprovedByName   *string    `json:"approved_by_name,omitempty"`
	RevisionRound           int       `json:"revision_round"` // COUNT(work_order_edit_log); wo_no never changes
	// RevisionRoundPrint is the same count under the key the print components read (camelCase, like PO's
	// print-data). Only set by GET /work-order/:id, which is the print data source; nil (omitted) elsewhere.
	RevisionRoundPrint *int `json:"revisionRound,omitempty"`
	OtherDeductionNote      *string   `json:"other_deduction_note"`
	StartDate               *string   `json:"start_date"`
	DurationDays            *int      `json:"duration_days"`
	EndDate                 *string   `json:"end_date"`
	PenaltyPctPerDay        float64   `json:"penalty_pct_per_day"`
	PenaltyUnit             string    `json:"penalty_unit"` // DAY | MONTH | CONTRACT
	WarrantyYears           int       `json:"warranty_years"`
	WarrantyMonths          int       `json:"warranty_months"` // 0-11, on top of the years
	HasPenalty              bool      `json:"has_penalty"`   // 8.1 เบี้ยปรับ มี/ไม่มี (fixed 1.00% of contract value per day)
	WarrantyNote            *string   `json:"warranty_note"` // 8.2 ประกันผลงาน (free text)
	PRID                    *int64    `json:"pr_id"`         // PR this WO was created from (null = none)
	PRNo                    *string   `json:"pr_no"`
	RefNo                   *string   `json:"ref_no"`
	OtherTerms              *string   `json:"other_terms"`
	Status                  string    `json:"status"` // DRAFT|PENDING_APPROVAL|APPROVED|REJECTED|CANCELLED
	// Print only (GET /work-order/:id): same as PO's print-data — the creator's username (first signature box) and,
	// once APPROVED, the approver's signature image / name / approval time (null when not approved or no signature).
	CreatedByUsername *string             `json:"created_by_username,omitempty"`
	CreatedByName      *string `json:"created_by_name"`      // list page "Created By": the creator's username (user ID)
	ApprovedByUsername *string `json:"approved_by_username"` // list page "Approved By": the approver's username
	ApprovalSignature *UserSignatureInfo `json:"approval_signature"`
	EnteredBy               *int64    `json:"entered_by"`
	EnteredByName           *string   `json:"entered_by_name,omitempty"`
	SectionHeadID           *int64    `json:"section_head_id"`
	SectionHeadName         *string   `json:"section_head_name,omitempty"`
	AuthorizedBy            *int64    `json:"authorized_by"`
	AuthorizedByName        *string   `json:"authorized_by_name,omitempty"`
	SubcontractorSignedName *string   `json:"subcontractor_signed_name"`
	Remarks                 *string   `json:"remarks"`
	CreatedAt               time.Time `json:"created_at"`
	UpdatedAt               time.Time `json:"updated_at"`

	// Line-item totals — mirrors purchase_order's use_discount/discount_type/use_vat/use_wht
	// header flags plus aggregate total/discount/vat/wht/net amounts, computed server-side
	// from work_order_line the same way PO aggregates from purchase_order_line.
	UseDiscount    bool            `json:"use_discount"`
	SpecialDiscountAmount float64 `json:"special_discount_amount"` // flat baht, already inside discount_amount
	DiscountType   string          `json:"discount_type"` // pct | amt
	UseVAT         bool            `json:"use_vat"`
	UseWHT         bool            `json:"use_wht"`
	TotalAmount    float64         `json:"total_amount"`
	DiscountAmount float64         `json:"discount_amount"`
	VatAmount      float64         `json:"vat_amount"`
	WhtAmount      float64         `json:"wht_amount"`
	NetAmount      float64         `json:"net_amount"`
	Lines          []WorkOrderLine `json:"lines,omitempty"`

	// Deprecated — superseded by Lines/work_order_line. Kept only so any code still
	// reading old drafts doesn't panic; no longer written to by Create/Update.
	CostCodes []WorkOrderCostCode `json:"cost_codes,omitempty"`
}

type CreateWorkOrderRequest struct {
	// Status is only read by Update (PUT /work-order/:id) — Create always hardcodes 'DRAFT'
	// in its INSERT. Update accepts "DRAFT" (no-op save) or "PENDING_APPROVAL" (the "ส่งอนุมัติ"
	// button submitting inline) — anything else, including jumping straight to APPROVED, is
	// rejected; approval decisions only ever happen through the dedicated Approve/Reject flow.
	WoNo                string   `json:"wo_no"`
	Status              *string  `json:"status,omitempty"`
	WoDate              *string  `json:"wo_date"`
	EmployerName        string   `json:"employer_name" validate:"required"`
	ProjectCode         *string  `json:"project_code"`      // exactly one of project_code / project_name_text
	ProjectNameText     *string  `json:"project_name_text"` // free-text project name (varchar 200)
	ProjectScopeText    *string  `json:"project_scope_text"`
	SupplierCode        *string  `json:"supplier_code"`
	SupplierID          *int64   `json:"supplier_id,omitempty"`
	SupplierName        string   `json:"supplier_name" validate:"required"`
	ContactPerson       *string  `json:"contact_person"`
	SupplierAddress     *string  `json:"supplier_address"`
	SupplierPhone       *string  `json:"supplier_phone"`
	ContractType        string   `json:"contract_type" validate:"required"` // allowed values: woContractTypes in handlers/work_order.go
	WorkSystem          []string `json:"work_system"`                       // at least 1 of MS/EE/SN/FF/GS/AC; validated in validateWorkOrderRequest
	ContractDescription *string  `json:"contract_description"` // free text
	ContractAmount      float64  `json:"contract_amount" validate:"required,gt=0"`
	VatRate             *float64 `json:"vat_rate"`
	WhtRate             *float64 `json:"wht_rate"`
	AdvancePct          *float64 `json:"advance_pct"`
	AdvanceAmount       *float64 `json:"advance_amount"`
	ProgressPaymentNote *string  `json:"progress_payment_note"`
	RetentionPct        *float64 `json:"retention_pct"`
	AdvanceDeductPct    *float64 `json:"advance_deduct_pct"`    // display value, stored as sent
	AdvanceReturnPct    *float64 `json:"advance_return_pct"`    // 7.4 หักเงินคืนล่วงหน้า (%), typed by the user when the contract value is reduced; omitted on PUT keeps the stored value
	ApproverID          *int64   `json:"approver_id"` // chosen from GET /master/eligible-approvers?doc_type=WO; required at submit; omitted on PUT keeps the stored value
	AdvanceDeductAmount *float64 `json:"advance_deduct_amount"` // Create: omitted => ROUND(contract_amount*pct/100,2); Update: omitted => stored amount kept
	OtherDeductionNote  *string  `json:"other_deduction_note"`
	StartDate           *string  `json:"start_date"`
	DurationDays        *int     `json:"duration_days"`
	EndDate             *string  `json:"end_date"`
	PenaltyPctPerDay    *float64 `json:"penalty_pct_per_day"`
	PenaltyUnit         *string  `json:"penalty_unit"` // omitted keeps the stored value
	WarrantyYears       *int     `json:"warranty_years"`
	WarrantyMonths      *int     `json:"warranty_months"` // omitted keeps the stored value
	HasPenalty          *bool    `json:"has_penalty"`   // omitted on PUT keeps the stored value
	WarrantyNote        *string  `json:"warranty_note"`
	// PRID links the WO to an approved PR (pr_type PO_WO / WO_ONLY). Update: omitted/null keeps the stored link, 0 clears it.
	PRID                *int64   `json:"pr_id"`
	RefNo               *string  `json:"ref_no"`
	OtherTerms          *string  `json:"other_terms"`
	SectionHeadID       *int64   `json:"section_head_id"`
	AuthorizedBy        *int64   `json:"authorized_by"`
	Remarks             *string  `json:"remarks"`
	// SubcontractorSignedName is plain free text, nullable; never auto-filled by the backend.
	SubcontractorSignedName *string `json:"subcontractor_signed_name"`

	// Line items + header discount/VAT/WHT flags — mirrors PO's use_discount/discount_type/
	// use_vat/use_wht + purchase_order_line structure, with cost_code replacing mat_code.
	UseDiscount  *bool                `json:"use_discount"`
	SpecialDiscountAmount *float64 `json:"special_discount_amount"` // flat baht before VAT; omitted = keep
	DiscountType *string              `json:"discount_type" validate:"omitempty,oneof=pct amt"`
	UseVAT       *bool                `json:"use_vat"`
	UseWHT       *bool                `json:"use_wht"`
	Lines        []WorkOrderLineInput `json:"lines" validate:"required,min=1,dive"`
}

// WorkOrderLineInput is one line-item row of a Work Order (cost_code in place of PO's mat_code).
type WorkOrderLineInput struct {
	CostCode    string   `json:"cost_code" validate:"required"`
	Description *string  `json:"description"`
	Qty         float64  `json:"qty" validate:"required,gt=0"`
	UnitPrice   float64  `json:"unit_price" validate:"gte=0"`
	Disc        *float64 `json:"disc"`
	DiscType    *string  `json:"disc_type" validate:"omitempty,oneof=pct amt"`
	VatRate     *float64 `json:"vat_rate"`
	WhtRate     *float64 `json:"wht_rate" validate:"omitempty,oneof=1 3 5"`
	Remarks     *string  `json:"remarks"` // per-line รายละเอียด (free text)
	Unit        *string  `json:"unit" validate:"omitempty,max=20"` // per-line หน่วย (เหมา, งาน, รอบ, ครั้ง, ตรม, เครื่อง)
}

// WorkOrderLine mirrors the work_order_line table (db row + response shape).
type WorkOrderLine struct {
	ID          int64     `json:"id"`
	WoID        int64     `json:"wo_id"`
	SortOrder   int       `json:"sort_order"`
	CostCode    string    `json:"cost_code"`
	Description *string   `json:"description"`
	Qty         float64   `json:"qty"`
	UnitPrice   float64   `json:"unit_price"`
	Amount      float64   `json:"amount"` // generated column: qty * unit_price
	Disc        float64   `json:"disc"`
	DiscType    string    `json:"disc_type"`
	VatRate     *float64  `json:"vat_rate"`
	WhtRate     *float64  `json:"wht_rate"`
	CreatedAt   time.Time `json:"created_at"`
	CreatedBy   *int64    `json:"created_by"`
	Remarks     *string   `json:"remarks"`
	Unit        *string   `json:"unit"`
}

// UpdateWorkOrderLinesRequest replaces the full set of lines (+ discount/VAT/WHT flags) for a WO.
type UpdateWorkOrderLinesRequest struct {
	UseDiscount  *bool                `json:"use_discount"`
	SpecialDiscountAmount *float64 `json:"special_discount_amount"` // flat baht before VAT; omitted = keep
	DiscountType *string              `json:"discount_type" validate:"omitempty,oneof=pct amt"`
	UseVAT       *bool                `json:"use_vat"`
	UseWHT       *bool                `json:"use_wht"`
	Lines        []WorkOrderLineInput `json:"lines" validate:"required,min=1,dive"`
}

// WorkOrderCostCode mirrors the deprecated work_order_cost_code table — superseded by
// WorkOrderLine, kept only for reading any pre-existing rows.
type WorkOrderCostCode struct {
	ID        int64     `json:"id"`
	WoID      int64     `json:"wo_id"`
	CostCode  string    `json:"cost_code"`
	Remarks   *string   `json:"remarks"`
	CreatedAt time.Time `json:"created_at"`
	CreatedBy *int64    `json:"created_by"`
}

type WorkOrderFilter struct {
	WoNo        string `query:"wo_no"`
	Supplier    string `query:"supplier"` // ผู้รับจ้าง name
	Project     string `query:"project"`  // project code, name or free-text name
	JobCode     string `query:"job_code"` // one of work_system
	Status      string `query:"status"`
	ProjectCode string `query:"project_code"`
	Search      string `query:"search"`
	DateFrom    string `query:"date_from"`
	DateTo      string `query:"date_to"`
	Page        int    `query:"page"`
	PageSize    int    `query:"page_size"`
}

// ─── Work Order — Payment Conditions (installments / retention / penalty) ───────

// WorkOrderPaymentInstallment mirrors work_order_payment_installment (db row + response shape).
type WorkOrderPaymentInstallment struct {
	ID                int64    `json:"id"`
	InstallmentNo     int      `json:"installment_no"`
	Description       *string  `json:"description"`
	PercentOfContract *float64 `json:"percent_of_contract"`
	Amount            float64  `json:"amount"`
	DueDate           *string  `json:"due_date"`
	PaymentStatus     string   `json:"payment_status"`
	PaidDate          *string  `json:"paid_date"`
	Remarks           *string  `json:"remarks"`
}

// WorkOrderPaymentInstallmentInput is one row of the submitted installments array — ID is
// omitempty/nullable: present + >0 means "update this row", absent/0/nil means "insert new".
type WorkOrderPaymentInstallmentInput struct {
	ID                *int64   `json:"id"`
	InstallmentNo     int      `json:"installment_no"`
	Description       *string  `json:"description"`
	PercentOfContract *float64 `json:"percent_of_contract"`
	Amount            float64  `json:"amount"`
	DueDate           *string  `json:"due_date"`
	PaymentStatus     string   `json:"payment_status"`
	PaidDate          *string  `json:"paid_date"`
	Remarks           *string  `json:"remarks"`
}

// WorkOrderRetention mirrors work_order_retention.
type WorkOrderRetention struct {
	ID                int64    `json:"id"`
	Description       *string  `json:"description"`
	PercentOfContract *float64 `json:"percent_of_contract"`
	Amount            float64  `json:"amount"`
	Remarks           *string  `json:"remarks"`
}

type WorkOrderRetentionInput struct {
	ID                *int64   `json:"id"`
	Description       *string  `json:"description"`
	PercentOfContract *float64 `json:"percent_of_contract"`
	Amount            float64  `json:"amount"`
	Remarks           *string  `json:"remarks"`
}

// WorkOrderPenalty mirrors work_order_penalty.
type WorkOrderPenalty struct {
	ID                int64    `json:"id"`
	Description       *string  `json:"description"`
	PercentPerDay     *float64 `json:"percent_per_day"`
	ContractStartDate *string  `json:"contract_start_date"`
	ContractEndDate   *string  `json:"contract_end_date"`
	Remarks           *string  `json:"remarks"`
}

type WorkOrderPenaltyInput struct {
	ID                *int64   `json:"id"`
	Description       *string  `json:"description"`
	PercentPerDay     *float64 `json:"percent_per_day"`
	ContractStartDate *string  `json:"contract_start_date"`
	ContractEndDate   *string  `json:"contract_end_date"`
	Remarks           *string  `json:"remarks"`
}

// UpdateWorkOrderPaymentConditionsRequest is the full-replace body for
// POST /work-order/{id}/payment-conditions — each array is the whole desired state for its table.
type UpdateWorkOrderPaymentConditionsRequest struct {
	Installments []WorkOrderPaymentInstallmentInput `json:"installments"`
	Retentions   []WorkOrderRetentionInput          `json:"retentions"`
	Penalties    []WorkOrderPenaltyInput            `json:"penalties"`
}

// ─── Finance / Payment Tracking ──────────────────────────────────────────────

type PaymentLog struct {
	Id         int64     `json:"id"`
	DocType    string    `json:"doc_type"`
	DocID      int64     `json:"doc_id"`
	DocNo      string    `json:"doc_no"`
	AmountPaid float64   `json:"amount_paid"`
	PaidDate   time.Time `json:"paid_date"`
	PaidBy     int64     `json:"paid_by"`
	PaidByName *string   `json:"paid_by_name,omitempty"`
	Remark     *string   `json:"remark,omitempty"`
	ReversesID *int64    `json:"reverses_id"`
	CreatedAt  time.Time `json:"created_at"`
	CreatedBy  int64     `json:"created_by"`
	// ApVoucherNo is set only on rows created by paying a petty cash cover page (ใบปะหน้า).
	ApVoucherNo *string `json:"ap_voucher_no"`
}

type CancelPaymentRequest struct {
	Reason string `json:"reason"`
}

type RecordPaymentRequest struct {
	DocType    string  `json:"doc_type"` // 'PO' | 'WO' | 'PC'
	DocID      int64   `json:"doc_id"`
	AmountPaid float64 `json:"amount_paid"`
	PaidDate   *string `json:"paid_date,omitempty"`
	PaidBy     int64   `json:"paid_by"`
	Remark     *string `json:"remark,omitempty"`
	ReversesID *int64  `json:"reverses_id,omitempty"`
	// InstallmentIDs / InstallmentNos (optional): payment_installment rows of this document to mark paid.
	// They do not affect amount_paid, which is always the client-sent amount.
	InstallmentIDs []int64 `json:"installment_ids,omitempty"`
	InstallmentNos []int   `json:"installment_nos,omitempty"`
}

// PayableDoc is the shared row shape for both PO and WO in ListPayableDocs —
// same fields regardless of doc_type, since both tables have net_amount/status/project_code.
type PayableDoc struct {
	Id             int64   `json:"id"`
	DocNo          string  `json:"doc_no"`
	DocType        string  `json:"doc_type"`
	ProjectCode    *string `json:"project_code,omitempty"`
	ProjectName    *string `json:"project_name"`
	// SupplierName: the supplier (ร้านค้า) of a PO / WO; null for petty cash (PC), which has no supplier.
	SupplierName *string `json:"supplier_name"`
	// ApVoucherNos: WO and PO lists — distinct AP Voucher No. of the document's contractor-log bills, comma-joined; null when none.
	ApVoucherNos *string `json:"ap_voucher_nos"`
	// RequestedByName: PC list only — full name of the requester (ผู้ขอเบิก); null for PO / WO.
	RequestedByName *string `json:"requested_by_name"`
	// PayeeName: PC list only — ผู้รับเงิน (the named payee, else the requester); null for PO / WO.
	PayeeName *string `json:"payee_name"`
	NetAmount      float64 `json:"net_amount"`
	Status         string  `json:"status"`
	// ApprovalStatus is the two-value form of Status for the payment-tracking screen:
	// APPROVED (อนุมัติแล้ว) or PENDING_APPROVAL (รออนุมัติ; PO PENDING_REAPPROVAL maps here too).
	// Any other stored status is passed through unchanged.
	ApprovalStatus string  `json:"approval_status"`
	// PaidAmount is the payment_log total only; BillsPaid is what the SAVED AP bills paid (PO/WO: ADV + PROGRESS - ADV_DEDUCT,
	// petty cash: PROGRESS) and RetentionAmount the retention held by them. RemainingToPay already accounts for all three.
	PaidAmount      float64 `json:"paid_amount"`
	BillsPaid       float64 `json:"bills_paid"`
	RetentionAmount float64 `json:"retention_amount"`
	RemainingToPay  float64 `json:"remaining_to_pay"`
	// ReceivingStatus is only populated for doc_type='PO' (nil for WO and any other
	// doc type) — a live-computed aggregate over purchase_order_line vs grn_line, see
	// FinanceHandler.ListPayableDocs. One of FULLY_RECEIVED/PARTIALLY_RECEIVED/NOT_RECEIVED.
	ReceivingStatus *string `json:"receiving_status,omitempty"`
	// CanRecordPayment: false only when a PO is NOT_RECEIVED, true otherwise (approval is separate). See canRecordPayment.
	CanRecordPayment bool `json:"can_record_payment"`
	// PO only: advance payment flag and its note (see purchase_order.is_advance_payment).
	IsAdvancePayment   bool    `json:"is_advance_payment"`
	AdvancePaymentNote *string `json:"advance_payment_note"`
	// ProjectCount/Projects list the distinct projects of the document: one header project for
	// PO/WO, the distinct line projects (line order) for petty cash (doc_type 'PC').
	// project_code/project_name above stay the primary (first) project.
	ProjectCount int                 `json:"project_count"`
	Projects     []PayableDocProject `json:"projects"`
}

type PayableDocProject struct {
	ProjectCode string  `json:"project_code"`
	ProjectName *string `json:"project_name"`
}

type PayableDocFilter struct {
	DocType     string `query:"doc_type"` // required: PO | WO | PC
	ProjectCode string `query:"project_code"`
	// WO / PO tab search boxes: supplier name (ร้านค้า) and AP Voucher No., both partial match.
	Supplier  string `query:"supplier"`
	ApVoucher string `query:"ap_voucher"`
	// PC tab search box: requester (ผู้ขอเบิก) full name, partial match.
	Requester string `query:"requester"`
	// PC tab search boxes: payee (ผู้รับเงิน) name / employee code, partial match; branch (สาขา) code, exact.
	Payee  string `query:"payee"`
	Branch string `query:"branch"`
	// Status: empty (both), PENDING_APPROVAL or APPROVED — see ListPayableDocs.
	Status   string `query:"status"`
	Search   string `query:"search"`
	Page     int    `query:"page"`
	PageSize int    `query:"page_size"`
}

// ── Petty Cash Requisition (ใบเบิกเงินสดย่อย) ───────────────────────────
// Not a stock-issue document — mat_code on each line is reference-only (for the material
// picker / display of project_stock.qty_on_hand). Nothing is deducted from stock_item,
// stock_inventory, or project_stock here. Approval follows the same per-document
// approver_id model as PO/MEMO (see isEligibleApprover's doc comment in approval_status.go)
// and reuses the generic approval engine (approval_doc_types already has a PETTY_CASH row).
//
// One document can span multiple projects — project_code lives on each line, not the header
// (petty_cash_requisition has no project_code column; petty_cash_requisition_line.project_code
// is NOT NULL). The header only ever shows an aggregate (ProjectCodes) built from its lines.

// PettyCashAttachment is one file attached to a petty cash requisition (file_path is an absolute URL in responses).
type PettyCashAttachment struct {
	ID             int64     `json:"id"`
	FileName       string    `json:"file_name"`
	FilePath       string    `json:"file_path"`
	FileSize       *int64    `json:"file_size"`
	FileType       *string   `json:"file_type"`
	UploadedAt     time.Time `json:"uploaded_at"`
	UploadedBy     *int64    `json:"uploaded_by"`
	UploadedByName *string   `json:"uploaded_by_name"`
}

type PettyCashRequisition struct {
	ID             int64     `json:"id" db:"id"`
	PCNo           string    `json:"pc_no" db:"pc_no"`
	PCDate         time.Time `json:"pc_date" db:"pc_date"`
	RequestedBy    int64     `json:"requested_by" db:"requested_by"`
	Purpose        *string   `json:"purpose,omitempty" db:"purpose"`
	Currency       string    `json:"currency" db:"currency"`
	TotalAmount    float64   `json:"total_amount" db:"total_amount"`
	UseDiscount    bool      `json:"use_discount" db:"use_discount"`
	DiscountType   string    `json:"discount_type" db:"discount_type"`
	DiscountAmount float64   `json:"discount_amount" db:"discount_amount"`
	UseVat         bool      `json:"use_vat" db:"use_vat"`
	VatAmount      float64   `json:"vat_amount" db:"vat_amount"`
	UseWht         bool      `json:"use_wht" db:"use_wht"`
	WhtAmount      float64   `json:"wht_amount" db:"wht_amount"`
	NetAmount      float64   `json:"net_amount" db:"net_amount"`
	Status         string    `json:"status" db:"status"`
	ApproverID     *int64    `json:"approver_id,omitempty" db:"approver_id"`
	Remarks        *string   `json:"remarks,omitempty" db:"remarks"`
	CreatedAt      time.Time `json:"created_at" db:"created_at"`
	UpdatedAt      time.Time `json:"updated_at" db:"updated_at"`
	CreatedBy      int64     `json:"created_by" db:"created_by"`
	UpdatedBy      *int64    `json:"updated_by,omitempty" db:"updated_by"`

	// Tab A header fields
	DocType         string  `json:"doc_type" db:"doc_type"`
	BranchCode      *string `json:"branch_code,omitempty" db:"branch_code"`
	PayeeEmpCode    *string `json:"payee_emp_code,omitempty" db:"payee_emp_code"`
	PayeeName       *string `json:"payee_name,omitempty" db:"payee_name"`
	ProjectCode     *string `json:"project_code,omitempty" db:"project_code"`
	ProjectName     *string `json:"project_name,omitempty" db:"project_name"`
	OrderType       *string `json:"order_type,omitempty" db:"order_type"`
	DeptCode        *string `json:"dept_code,omitempty" db:"dept_code"`
	DeptName        *string `json:"dept_name,omitempty" db:"dept_name"`
	RefDocNo        *string `json:"ref_doc_no,omitempty" db:"ref_doc_no"`
	ApproverRemarks *string `json:"approver_remarks,omitempty" db:"approver_remarks"`
	RevisionRound   int     `json:"revision_round"` // "#R": times reopened after approval

	// populated via JOIN/aggregate (ไม่ได้เก็บใน table)
	ProjectCodes    []string        `json:"project_codes,omitempty"`
	// List-only (GET /petty-cash), nil elsewhere: first project (header's, else first line's) and how many
	// distinct projects the document touches; vendor names; and line-based money figures.
	ProjectDisplayCode *string  `json:"project_display_code,omitempty"`
	ProjectDisplayName *string  `json:"project_display_name,omitempty"`
	ProjectCount       *int     `json:"project_count,omitempty"`
	SupplierNames      *string  `json:"supplier_names,omitempty"`
	SupplierCount      *int     `json:"supplier_count,omitempty"`
	WhtTotal           *float64 `json:"wht_total,omitempty"`
	Amount             *float64 `json:"amount,omitempty"`
	NetValue           *float64 `json:"net_value,omitempty"`
	// List only: payment_log total (doc_type 'PC') and UNPAID | PARTIAL | PAID against net_value.
	PaidAmount    *float64 `json:"paid_amount,omitempty"`
	PaymentStatus *string  `json:"payment_status,omitempty"`
	RequestedByName *string         `json:"requested_by_name,omitempty"`
	RequestedByUsername *string     `json:"requested_by_username,omitempty"` // printed under the requester signature
	ApproverName    *string         `json:"approver_name,omitempty"`
	ApproverUsername *string        `json:"approver_username,omitempty"` // GET /petty-cash/:id only — printed in the approver box
	ApprovedAt      *time.Time      `json:"approved_at,omitempty"` // latest APPROVE in approval_log (GET /petty-cash/:id only)
	Lines           []PettyCashLine `json:"lines,omitempty"`
	Attachments     []PettyCashAttachment `json:"attachments"`
	ApprovalChain   any                   `json:"approval_chain,omitempty"` // detail endpoint only
}

type PettyCashLine struct {
	FromPO bool `json:"from_po"` // เบิกค่าใช้จ่ายจาก PO: not project cost
	ID             int64    `json:"id" db:"id"`
	PCID           int64    `json:"pc_id" db:"pc_id"`
	LineNo         int      `json:"line_no" db:"line_no"`
	ProjectCode    *string  `json:"project_code" db:"project_code"` // nullable: department-only line
	MatCode        *string  `json:"mat_code,omitempty" db:"mat_code"`
	CostSubgroupID *int64   `json:"cost_subgroup_id,omitempty" db:"cost_subgroup_id"`
	Description    *string  `json:"description,omitempty" db:"description"`
	Qty            float64  `json:"qty" db:"qty"`
	UnitPrice      float64  `json:"unit_price" db:"unit_price"`
	Amount         float64  `json:"amount" db:"amount"`
	Discount       float64  `json:"discount" db:"discount"`
	DiscType       string   `json:"disc_type" db:"disc_type"`
	LineDiscount   float64  `json:"line_discount" db:"line_discount"`
	LineVat        float64  `json:"line_vat" db:"line_vat"`
	LineWht        float64  `json:"line_wht" db:"line_wht"`
	LineNet        float64  `json:"line_net" db:"line_net"`
	WhtRate        *float64 `json:"wht_rate,omitempty" db:"wht_rate"`
	Remarks        *string  `json:"remarks,omitempty" db:"remarks"`

	// Free-form expense line fields (vendor / tax invoice / withholding tax live on the line).
	SupplierID      *int64   `json:"supplier_id,omitempty" db:"supplier_id"`
	SupplierName    *string  `json:"supplier_name,omitempty" db:"supplier_name"`
	SupplierAddress *string  `json:"supplier_address,omitempty" db:"supplier_address"`
	SupplierTaxID   *string  `json:"supplier_tax_id,omitempty" db:"supplier_tax_id"`
	HasTaxInvoice   bool     `json:"has_tax_invoice" db:"has_tax_invoice"`
	TaxInvoiceNo    *string  `json:"tax_invoice_no,omitempty" db:"tax_invoice_no"`
	TaxInvoiceDate  *string  `json:"tax_invoice_date,omitempty"` // YYYY-MM-DD
	HasWht          bool     `json:"has_wht" db:"has_wht"`
	WhtBaseAmount   *float64 `json:"wht_base_amount,omitempty" db:"wht_base_amount"`
	TaxFormCode     *string  `json:"tax_form_code,omitempty" db:"tax_form_code"`
	WhtIncomeTypeID *int64   `json:"wht_income_type_id,omitempty" db:"wht_income_type_id"`
	WhtPayDate      *string  `json:"wht_pay_date,omitempty"` // YYYY-MM-DD
	InvoiceNo       *string  `json:"invoice_no"`             // plain (non-tax) invoice
	InvoiceDate     *string  `json:"invoice_date"`           // YYYY-MM-DD
	// "ISSUE" (ตัดเบิก: cost to budget only) | "STOCK_IN" (เข้าคลัง: cost to budget + received into stock at APPROVED)
	StockMode string `json:"stock_mode"`

	// read-only, joined at read time
	MatNameTH      *string `json:"mat_name_th,omitempty"`
	CostCode       *string `json:"cost_code,omitempty"` // subject||job||group||subgroup
	CostSubgroupName *string `json:"cost_subgroup_name,omitempty"` // the cost code's name (cost_subgroup.subgroup_name)
	WhtIncomeLabel *string `json:"wht_income_label,omitempty"`

	// display-only, joined at read time (never persisted on this table) — all resolved
	// per-LINE from this line's own project_code, not the header.
	ProjectName *string `json:"project_name,omitempty"`
	ItemName    *string `json:"item_name,omitempty"`
	Unit        *string `json:"unit,omitempty"`
	StockOnHand float64 `json:"stock_on_hand"`
}

type IcProjectMovement struct {
	ID          int64     `json:"id"`
	DocNo       string    `json:"doc_no"`
	DocType     string    `json:"doc_type"` // "ISSUE" | "TRANSFER"
	DocDate     string    `json:"doc_date"`
	ProjectCode string    `json:"project_code"`
	JobCode     string    `json:"job_code"`
	RequestedBy int64     `json:"requested_by"`
	Remarks     *string   `json:"remarks"`
	Status      string    `json:"status"`
	CreatedBy   int64     `json:"created_by"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type IcProjectMovementDetail struct {
	ID              int64     `json:"id"`
	DocNo           string    `json:"doc_no"`
	DocType         string    `json:"doc_type"`
	DocDate         string    `json:"doc_date"`
	ProjectCode     string    `json:"project_code"`
	ProjectName     string    `json:"project_name"`
	JobCode         string    `json:"job_code"`
	JobName         string    `json:"job_name"`
	RequestedBy     int64     `json:"requested_by"`
	RequestedByName string    `json:"requested_by_name"`
	RequestedByUsername string `json:"requested_by_username"`
	Status          string    `json:"status"`
	Remarks         *string   `json:"remarks"`
	CreatedAt       string    `json:"created_at"` // TO_CHAR ISO-8601 with +07:00 offset
}

type IcAvailableMaterial struct {
	MatCode        string  `json:"mat_code"`
	MatName        string  `json:"mat_name"`
	CostSubgroupID int64   `json:"cost_subgroup_id"`
	CostCode       string  `json:"cost_code"`
	CostName       string  `json:"cost_name"`
	Unit           *string `json:"unit"`
	QtyOnHand      float64 `json:"qty_on_hand"`
	// Material subgroup (material_code.subgroup_id -> subgroup) — the picker's "กลุ่มย่อย" filter, same as PO/PR.
	MatSubgroupID   *int64  `json:"mat_subgroup_id"`
	MatSubgroupCode *string `json:"mat_subgroup_code"`
	MatSubgroupName *string `json:"mat_subgroup_name"`
}

type IcCostCodeOption struct {
	CostSubgroupID int64  `json:"cost_subgroup_id"`
	CostCode       string `json:"cost_code"`
	SubgroupName   string `json:"subgroup_name"`
}

type CreateIcProjectMovementLineRequest struct {
	MatCode          string  `json:"mat_code" validate:"required"`
	CostSubgroupID   int64   `json:"cost_subgroup_id" validate:"required"`
	Qty              float64 `json:"qty" validate:"required,gt=0"`
	ToProjectCode    string  `json:"to_project_code"`     // required for TRANSFER, ignored for ISSUE
	ToCostSubgroupID int64   `json:"to_cost_subgroup_id"` // required for TRANSFER, ignored for ISSUE
	Remarks          *string `json:"remarks"`
}

type IcProjectMovementLine struct {
	ID               int64   `json:"id"`
	LineNo           int     `json:"line_no"`
	MatCode          string  `json:"mat_code"`
	MatName          string  `json:"mat_name"`
	CostSubgroupID   int64   `json:"cost_subgroup_id"`
	CostCode         string  `json:"cost_code"`
	CostName         string  `json:"cost_name"`
	Unit             *string `json:"unit"`
	Qty              float64 `json:"qty"`
	ToProjectCode    string  `json:"to_project_code"`
	ToProjectName    string  `json:"to_project_name"`
	ToCostSubgroupID int64   `json:"to_cost_subgroup_id"`
	ToCostCode       string  `json:"to_cost_code"`
	ToCostName       string  `json:"to_cost_name"`
	Remarks          *string `json:"remarks"`
}

type IcProjectMovementListItem struct {
	ID              int64     `json:"id"`
	DocNo           string    `json:"doc_no"`
	DocType         string    `json:"doc_type"`
	DocDate         string    `json:"doc_date"`
	Status          string    `json:"status"`
	JobCode         string    `json:"job_code"`
	JobName         string    `json:"job_name"`
	RequestedByName string    `json:"requested_by_name"`
	RequestedByUsername string `json:"requested_by_username"`
	CreatedAt       string    `json:"created_at"` // TO_CHAR ISO-8601 with +07:00 offset
}

type IcProjectCostTransaction struct {
	ID             int64     `json:"id"`
	Qty            float64   `json:"qty"`
	QtyBefore      float64   `json:"qty_before"`
	QtyAfter       float64   `json:"qty_after"`
	UnitCost       float64   `json:"unit_cost"`
	Remarks        *string   `json:"remarks"`
	TxnDate        string    `json:"txn_date"`
	RefType        string    `json:"ref_type"`
	MatCode        string    `json:"mat_code"`
	MatName        string    `json:"mat_name"`
	CostSubgroupID int64     `json:"cost_subgroup_id"`
	CostCode       string    `json:"cost_code"`
	CostName       string    `json:"cost_name"`
	RefNo          *string   `json:"ref_no"`
	CreatedByName  string    `json:"created_by_name"`
	CreatedByUsername string `json:"created_by_username"`
	CreatedAt      string    `json:"created_at"` // TO_CHAR ISO-8601 with +07:00 offset
}

type IcProjectCostTransactionFilter struct {
	RefType  string `query:"ref_type"`
	Search   string `query:"search"`
	DateFrom string `query:"date_from"`
	DateTo   string `query:"date_to"`
	Page     int    `query:"page"`
	PageSize int    `query:"page_size"`
}

type CreateIcProjectMovementRequest struct {
	DocType     string  `json:"doc_type" validate:"required,oneof=ISSUE TRANSFER"`
	DocDate     string  `json:"doc_date"`
	ProjectCode string  `json:"project_code" validate:"required"`
	JobCode     string  `json:"job_code" validate:"required"`
	RequestedBy int64   `json:"requested_by" validate:"required"`
	Remarks     *string `json:"remarks"`
}

type CreatePettyCashRequest struct {
	Purpose      string                    `json:"purpose"`
	Currency     string                    `json:"currency"`
	UseDiscount  bool                      `json:"use_discount"`
	DiscountType string                    `json:"discount_type"`
	DiscountAmt  float64                   `json:"discount_amount"`
	UseVat       bool                      `json:"use_vat"`
	UseWht       bool                      `json:"use_wht"`
	ApproverID   *int64                    `json:"approver_id"`
	Status       string                    `json:"status,omitempty"` // "DRAFT" | "PENDING_APPROVAL" — defaults to DRAFT
	Remarks      string                    `json:"remarks"`
	DocType      string                    `json:"doc_type"`
	BranchCode   string                    `json:"branch_code"`
	PayeeEmpCode string                    `json:"payee_emp_code"`
	PayeeName    string                    `json:"payee_name"`
	ProjectCode  string                    `json:"project_code"`
	ProjectName  string                    `json:"project_name"`
	OrderType    string                    `json:"order_type"`
	DeptCode     string                    `json:"dept_code"`
	DeptName     string                    `json:"dept_name"`
	RefDocNo     string                    `json:"ref_doc_no"`
	Lines        []CreatePettyCashLineItem `json:"lines"`
}

type CreatePettyCashLineItem struct {
	ProjectCode    string   `json:"project_code" validate:"required"`
	MatCode        string   `json:"mat_code"` // optional — the name goes in description when absent
	CostSubgroupID *int64   `json:"cost_subgroup_id"`
	Description    string   `json:"description"`
	Unit           string   `json:"unit"` // หน่วย, REQUIRED on every line (free text, max 50)
	// Amount (before VAT) is the new-style input; legacy callers may omit it and send qty*unit_price.
	// Qty is the stored quantity (default 1). UnitPrice/Discount/DiscType/WhtRate are only read for the legacy
	// fallback — new-style lines get unit_price = amount / qty, no discount; wht_rate comes from the income type.
	Amount    *float64 `json:"amount"`
	Qty       float64  `json:"qty"`
	UnitPrice float64  `json:"unit_price"`
	Discount  float64  `json:"discount"`
	DiscType  string   `json:"disc_type"`
	WhtRate   *float64 `json:"wht_rate"` // ignored — snapshot from wht_income_type.rate
	Remarks   *string  `json:"remarks"`

	SupplierID      *int64   `json:"supplier_id"`
	SupplierName    string   `json:"supplier_name"`
	SupplierAddress string   `json:"supplier_address"`
	SupplierTaxID   string   `json:"supplier_tax_id"`
	HasTaxInvoice   bool     `json:"has_tax_invoice"`
	TaxInvoiceNo    string   `json:"tax_invoice_no"`
	TaxInvoiceDate  string   `json:"tax_invoice_date"` // YYYY-MM-DD
	HasWht          bool     `json:"has_wht"`
	WhtBaseAmount   *float64 `json:"wht_base_amount"`
	TaxFormCode     string   `json:"tax_form_code"`
	WhtIncomeTypeID *int64   `json:"wht_income_type_id"`
	WhtPayDate      string   `json:"wht_pay_date"` // YYYY-MM-DD
	InvoiceNo       string   `json:"invoice_no"`   // optional plain invoice no (max 50)
	InvoiceDate     string   `json:"invoice_date"` // optional YYYY-MM-DD
	// เบิกค่าใช้จ่ายจาก PO: reimbursement of goods that have a PO; left out of the project cost.
	FromPO bool `json:"from_po"`
	// "ISSUE" (ตัดเบิก) | "STOCK_IN" (เข้าคลัง, needs mat_code). Empty = "ISSUE" (older clients).
	StockMode string `json:"stock_mode"`
	// Optional manual overrides. nil = calculate automatically (amount*7% / base*rate%).
	// Only honoured when the matching has_tax_invoice / has_wht flag is on.
	VatOverride *float64 `json:"vat_override"`
	WhtOverride *float64 `json:"wht_override"`
}

type UpdatePettyCashRequest = CreatePettyCashRequest

type PettyCashListFilter struct {
	Status      string `query:"status"`
	ProjectCode string `query:"project_code"` // header project_code OR any line's project_code
	DeptCode    string `query:"dept_code"`
	OrderType   string `query:"order_type"`
	DateFrom    string `query:"date_from"`
	DateTo      string `query:"date_to"`
	// PaymentStatus: PAID = fully paid; UNPAID = not fully paid yet (UNPAID or PARTIAL). Empty = all.
	PaymentStatus string `query:"payment_status"`
	NotCovered    bool   `query:"not_covered"` // true = leave out documents already printed on a cover page
	Page          int    `query:"page"`
	PageSize      int    `query:"page_size"`
}
