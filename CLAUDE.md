# ERP API — Claude Code Context (BACKEND: erp-api / Go Fiber v2)

> ⚠️ ปรับปรุงจาก DB dump ล่าสุด (ERP_V12, 2026-07-09) — เจอ table/behavior ที่ต่างจากเอกสารเดิมหลายจุด
> ดูหัวข้อ **"🔴 ความต่างจาก DB dump ล่าสุด"** ด้านล่างก่อนแก้โค้ด

## Project overview
Go Fiber v2 REST API สำหรับระบบ ERP ครอบคลุม PR / PO / RFQ / GRN / Stock (2 ระบบคู่ขนาน) / Borrow-Return / Memo / Approval Workflow / Menu-Permission (RBAC ละเอียดระดับ user+role+dept+menu)
เชื่อมต่อ PostgreSQL ผ่าน pgx/v5 pool, Auth ด้วย JWT + bcrypt, Docs ด้วย Swagger

---

## ⚙️ Working rules — Claude Code prompting

เวลาทำงานกับ Claude Code ในโปรเจกต์นี้ (ไม่ว่าจะเป็นฝั่งนี้หรือฝั่ง frontend):

1. **Prompt ที่ส่งให้ Claude Code ต้องเขียนเป็นภาษาอังกฤษเสมอ** (context/comment ในเอกสารนี้เขียนไทยได้ตามเดิม แต่ตัว prompt/instruction ที่สั่งงานจริงต้องแปลเป็นอังกฤษก่อนส่ง)
2. **ต้องแยก prompt ออกเป็นสามส่วนตาม layer เสมอ**: `Frontend`, `Backend`, `SQL` — ห้ามรวมเป็น prompt เดียวแบบผสมทุก layer แม้ว่างานนั้นจะกระทบหลาย layer พร้อมกัน (เช่น เพิ่ม field ใหม่ที่ต้องมี migration + handler + UI ก็ให้แยกเป็น 3 prompt ตามลำดับ SQL → Backend → Frontend)
3. **ลำดับการส่งงานที่กระทบหลาย layer: SQL ก่อน → Backend → Frontend ทีหลังสุด** (ให้ backend อ้างอิง schema ที่ apply แล้วจริง และ frontend อ้างอิง API ที่ backend ทำเสร็จแล้ว)
4. กฎนี้ถือเป็น default ของโปรเจกต์ — ไม่ต้องพิมพ์บอกซ้ำทุกรอบ

---

## 🔴 ตัวเลขเงิน — ต้องมีทศนิยม 2 ตำแหน่งเสมอ (ทุกที่)

ค่าที่เป็นเงิน/ราคา/มูลค่า/ยอดรวม/ภาษี/ส่วนลด ต้องปัดและแสดงที่ทศนิยม 2 ตำแหน่ง ทั้งในค่าที่คำนวณ (round 2), ข้อความที่ backend ประกอบเอง (เช่น error message, Excel export, ข้อมูลใบพิมพ์)
เก็บใน DB เป็น NUMERIC และคำนวณแล้วปัดด้วย `round2` ก่อนส่ง ไม่ส่ง float ที่มีเศษยาว (เช่น 0.1+0.2) ให้ frontend
กฎการแสดงผลฝั่ง UI ดู `erp-frontend` CLAUDE.md หัวข้อ "กฎการแสดงตัวเลข" — ใช้ `formatMoney()` ทุกที่ที่เป็นเงิน

## Tech stack
| Layer | Library | Version |
|---|---|---|
| Framework | github.com/gofiber/fiber/v2 | v2.52.5 |
| Database driver | github.com/jackc/pgx/v5 | v5.6.0 |
| Auth | github.com/golang-jwt/jwt/v5 | v5.2.1 |
| Password hash | golang.org/x/crypto (bcrypt) | v0.24.0 |
| Swagger gen | github.com/swaggo/swag | v1.16.3 |
| Swagger UI | github.com/gofiber/swagger | v1.1.0 |
| Env loader | github.com/joho/godotenv | v1.5.1 |
| UUID | github.com/google/uuid | v1.6.0 |

---

## 🔴 ความต่างจาก DB dump ล่าสุด (ERP_V12) — สำคัญมาก

1. **ไม่มี VIEW ใดๆ ใน dump เลย** — เอกสารเดิมอ้างถึง `v_material_full`, `v_inventory_full`,
   `v_pending_approvals`, `v_pr_full`, `v_po_full` แต่ dump ปัจจุบัน**ไม่มี CREATE VIEW แม้แต่ตัวเดียว**
   → ถ้า handler ไหน query จาก view เหล่านี้ จะ error แน่นอน ต้องเช็คว่ายัง apply migration ที่สร้าง view อยู่หรือเปล่า
   หรือเปลี่ยนไป join ตรงใน query แทน

2. **`purchase_request.status` ไม่มี PENDING_APPROVAL/APPROVED/REJECTED**
   ค่าจริงใน DB คือ: `DRAFT, COMPLETED, STOCK_CHECK, PARTIALLY_FILLED, FULFILLED, CANCELLED`
   → การอนุมัติ PR ไม่ได้เก็บอยู่ที่ field `status` ของ PR โดยตรง แต่ต้องดูผ่าน `approval_request` / `approval_log`
   (field `status` ของ PR สะท้อน "สถานะการเติมของ/สต๊อก" มากกว่า "สถานะอนุมัติ")
   PR ยังมี `priority` (LOW/NORMAL/HIGH/URGENT), `project_code`, `memo_id` ที่เอกสารเดิมไม่เคยพูดถึง

3. **`purchase_order.status`** — 🔴 2026-07-27: แยกออกจาก receiving flow แล้ว ดูหัวข้อ
   "Session learnings (2026-07-27)" ท้ายไฟล์ ตอนนี้ `status` เก็บแค่ approval flow:
   `DRAFT → PENDING_APPROVAL → APPROVED/REJECTED/PENDING_REAPPROVAL → CANCELLED`
   ส่วนการรับของอยู่ที่ field ใหม่ `status_receive` (`NOT_SENT|SENT|PARTIALLY_RECEIVED|RECEIVED`)
   PO ยังมี field คำนวณเงินเพิ่มที่เอกสารเดิมไม่มี: `use_discount`, `discount_type(pct/amt)`, `discount_amount`,
   `use_vat`, `vat_amount`, `use_wht`, `wht_amount`, `net_amount`, `currency`

4. **RFQ มีตารางจริงแล้ว** (`rfq`, `rfq_line`) — ไม่ใช่ "ยังไม่มี handler" อย่างเดียวแล้ว table พร้อมใช้
   `rfq.status`: `SENT, RECEIVED, SELECTED, REJECTED`

5. **Borrow/Return มีตารางจริงแล้ว** (`borrow`, `borrow_line`, `borrow_status_log`)
   `borrow.status`: `DRAFT, PENDING_APPROVAL, APPROVED, REJECTED, BORROWED, RETURNED, PARTIALLY_RETURNED, CANCELLED`

6. **Stock Count มีตารางจริงแล้ว** (`stock_count`, `stock_count_line`)
   `stock_count.status`: `DRAFT, IN_PROGRESS, COMPLETED`

7. **มี 2 ระบบ stock คู่ขนานกัน — ตัดสินใจแล้ว (2026-07-27), ไม่ใช่ TODO อีกต่อไป**:
   - **`inventory` + `inventory_transaction`** (ผูกกับ `mat_code`, คู่กับ PR→PO→GRN, txn_type
     GRN_IN/ISSUE/RETURN/TRANSFER/ADJUST/BORROW ตามที่เคยเขียนไว้ใน SKILL.md เดิม)
     **❌ ไม่ได้ใช้งานจริง — ห้ามเพิ่ม logic update `inventory`/`inventory_transaction` ในทุก
     handler (GRN confirm, Borrow, Stock Count) จนกว่าจะมีคนสั่งเปลี่ยนนโยบายนี้อย่างชัดเจน**
   - **`stock_item` + `stock_category` + `stock_inventory` + `stock_transaction` + `stock_reservation`**
     (ผูกกับ `item_id` — ไม่มี FK กับ `mat_code` แม้ค่าจะซ้ำกันได้)
     **✅ ระบบนี้คือของจริงที่ใช้งาน** — คู่กับ Borrow/Return module, `stock_item.qty` ตัดตรงนี้
     ตอน borrow/requisition ได้รับอนุมัติ
     🔴 **2026-08-04 — ผูกเข้ากับ GRN receiving แล้ว** (ดูหัวข้อ "Session learnings (2026-08-04)"
     ท้ายไฟล์): `POST /grn/receive` ตอนนี้ upsert `stock_inventory.qty_on_hand` ต่อ
     `item_id + location_code` จริง แล้ว roll up `stock_item.qty` เป็นผลรวมของทุก location ของ
     item นั้น — ไม่ได้ update `stock_item.qty` ตรง ๆ อีกต่อไป (เดิมทำแบบนั้นชั่วคราวก่อนมี
     `stock_inventory` breakdown). `CreateMaterial` auto-create `stock_item` แถวเปล่า (`qty=0`)
     ให้ทุก material ใหม่ เพื่อให้ GRN receive หา stock_item เจอเสมอ
   - **กฎ**: เจอคำว่า "stock"/"inventory" ในงานใหม่ ต้องเช็คก่อนเสมอว่ากำลังหมายถึงระบบไหน อย่าเดา
     เพราะชื่อคล้ายกันมากและเป็นต้นเหตุ schema-drift ที่เจอไปแล้วรอบนึง (ดู #2 ด้านล่าง)

8. **Memo module ใหม่** (`memo`, `memo_line`, `memo_status_log`) — เชื่อมกับ PR ผ่าน `purchase_request.memo_id`
   `memo.status`: `DRAFT, PENDING_APPROVAL, APPROVED, REJECTED, CANCELLED`

9. **ระบบ Menu/Permission ละเอียดกว่าที่บอกไว้มาก** ไม่ใช่แค่ role-based ธรรมดา:
   - `modules`, `menus`, `permissions`
   - `role_menus`, `role_menu_permissions`, `role_permissions`
   - `user_menu_permissions`, `user_permissions`
   - `dept_menu_permissions`, `departments`
   - `permission_audit_logs`
   → มี trigger `enforce_read_before_write()`: ถ้า `can_read = false` จะ auto force `can_write/can_update/can_delete = false` ด้วย
   → RBAC จริงคือ **ผสมกันได้ 4 ชั้น**: role permission, user permission (override เฉพาะคน), dept permission, menu permission — ไม่ใช่แค่ `RequireRole()` middleware เดิม

10. **Master data ละเอียดขึ้น**: มี `mat_name`, `material_code`, `brand`, `spec_size`, `project`
    (เดิมเอกสารพูดถึงแค่ `mat_group`, `subgroup`, unit ระดับบนๆ)

11. **Audit/Log เพิ่มเติม**: `po_edit_log`, `pr_attachment`, `permission_audit_logs`

---

## Directory structure
```
erp-api/
├── cmd/server/main.go              # Entry point, Fiber app init, Swagger @annotations
├── internal/
│   ├── auth/service.go             # JWT generate/validate, bcrypt hash/check
│   ├── config/config.go            # Load .env → Config struct
│   ├── database/database.go        # pgxpool.New, ping, pool settings
│   ├── middleware/jwt.go           # JWTProtected(), RequireRole(), GetClaims(), ErrorHandler()
│   ├── models/models.go            # All domain structs, request/response types
│   ├── handlers/
│   │   ├── auth.go                 # Login, RefreshToken, Me, ChangePassword
│   │   ├── master.go               # Material, Location, Warehouse, Supplier, Brand, SpecSize, Project
│   │   ├── inventory.go            # Inventory balance, Transaction ledger (legacy inventory module)
│   │   ├── stock.go                # ⚠️ ถ้ายังไม่มี ต้องสร้าง — stock_item/stock_inventory/stock_transaction
│   │   ├── pr.go                   # Purchase Request CRUD + submit + approve + logs
│   │   ├── po.go                   # Purchase Order CRUD + approve + send + logs
│   │   ├── rfq.go                  # ⚠️ table พร้อมแล้ว handler ยังต้องสร้างตาม SKILL.md
│   │   ├── borrow.go               # ⚠️ table พร้อมแล้ว handler ยังต้องสร้าง
│   │   ├── stock_count.go          # ⚠️ table พร้อมแล้ว handler ยังต้องสร้าง
│   │   ├── memo.go                 # ⚠️ table พร้อมแล้ว handler ยังต้องสร้าง
│   │   ├── menu_permission.go      # ⚠️ ระบบ menu/permission ละเอียด — handler ยังต้องสร้าง
│   │   └── grn_approval.go         # GRN create/confirm + Approval/Audit log queries
│   └── routes/routes.go            # Register all routes + attach middleware
├── migrations/
│   └── 001_master_ddl.sql          # Full DDL — ⚠️ ล้าหลังกว่า ERP_V12 dump มาก ควร sync ใหม่
├── docs/                           # Generated by: swag init -g cmd/server/main.go -o docs
├── Dockerfile                      # Multi-stage build (golang:1.22-alpine → alpine:3.19)
├── docker-compose.yml              # Services: postgres + api + pgadmin (profile: tools)
├── .env.example                    # Template — copy เป็น .env แล้วแก้ค่า
└── go.mod
```

---

## Environment variables (.env)
```
PORT=8080
DATABASE_URL=postgres://postgres:PASSWORD@localhost:5432/postgres?sslmode=disable
JWT_SECRET=change-me-in-production-use-32chars!!
JWT_EXPIRY_HOURS=8
JWT_REFRESH_HOURS=168
CORS_ORIGINS=*
APP_ENV=development
BCRYPT_COST=12
```

---

## How to run (Windows, no Docker for API)
```powershell
go install github.com/swaggo/swag/cmd/swag@latest
$env:PATH += ";$env:GOPATH\bin"
swag init -g cmd/server/main.go -o docs --parseDependency --parseInternal
go run ./cmd/server/main.go
```
- API: http://localhost:8080
- Swagger UI: http://localhost:8080/swagger/index.html

## How to run (Docker — Postgres only)
```powershell
docker compose up postgres -d
go run ./cmd/server/main.go
```

## How to run (Full Docker)
```powershell
docker compose up --build -d
# pgAdmin: docker compose --profile tools up -d → http://localhost:5050
```

---

## Database conventions
- **Schema**: `public`
- **Primary keys**: ⚠️ ผสมกัน — table เก่าใช้ `BIGSERIAL`, table ใหม่ใน dump (เช่น `approval_config`,
  `approval_request`, `menus` ฯลฯ) ใช้ `GENERATED ALWAYS AS IDENTITY` แทน — พฤติกรรมใช้งานเหมือนกัน
  แต่เวลาเขียน migration ใหม่ให้ตาม pattern `GENERATED ALWAYS AS IDENTITY` ของไฟล์ล่าสุด
- **Timestamps**: `created_at`, `updated_at` เป็น `TIMESTAMP NOT NULL DEFAULT NOW()`
- **Soft delete**: ใช้ `is_active BOOLEAN` ไม่มี hard delete
- **Document numbers**: generate ใน handler เช่น `PR-2026-000001`, `PO-2026-000001`
- **All queries**: ใช้ `pgxpool` โดยตรง ไม่มี ORM — raw SQL ทั้งหมด
- **Transactions**: ใช้ `db.Begin()` / `tx.Commit()` / `defer tx.Rollback()`
- **ไม่มี VIEW ใน DB จริง** (ดูข้อ 1 ด้านบน) — join ตรงใน query แทนถ้า view หาย

## Key views (PostgreSQL) — ⚠️ ตามเอกสารเดิม แต่ไม่พบใน dump ล่าสุด ต้องตรวจสอบก่อนใช้
| View | Description |
|---|---|
| `v_material_full` | Material พร้อม group/subgroup/spec/brand/unit |
| `v_inventory_full` | Inventory + material info + stock_status (OK/LOW/CRITICAL) |
| `v_pending_approvals` | Approval requests ที่ status = PENDING |
| `v_pr_full` | PR พร้อม requested_by name, location, warehouse |
| `v_po_full` | PO พร้อม supplier name, warehouse, PR reference |

---

## Auth flow
```
POST /api/v1/auth/login → { access_token, refresh_token, expires_at }
Header: Authorization: Bearer <access_token>
POST /api/v1/auth/refresh → new token pair
```

## JWT Claims structure
```go
type Claims struct {
    UserID   int64
    Username string
    FullName string
    Roles    []string  // role_code จาก roles table
    jwt.RegisteredClaims
}
```

## RBAC — 4 ชั้น (อัปเดตจาก dump จริง)
เดิมเอกสารบอกว่าใช้แค่ role ธรรมดา แต่ dump มีระบบ permission ละเอียดกว่านั้น:

| ชั้น | Table | ความหมาย |
|---|---|---|
| Role | `roles`, `role_permissions`, `role_menus`, `role_menu_permissions` | สิทธิ์ตาม role (เดิม) |
| User override | `user_permissions`, `user_menu_permissions` | override เฉพาะคน (ใหม่) |
| Department | `dept_menu_permissions`, `departments` | สิทธิ์ตามแผนก (ใหม่) |
| Menu/Module | `menus`, `modules` | โครงสร้างเมนู/สิทธิ์การเข้าถึงหน้า (ใหม่) |

Trigger `enforce_read_before_write()`: ถ้า `can_read=false` → auto set `can_write/can_update/can_delete=false`
ทุก permission table ที่มี 4 field นี้ต้องคำนึงถึง trigger นี้ตอน insert/update

| Role code | สิทธิ์ |
|---|---|
| `ADMIN` | Full access |
| `SENIOR_TEAM` | Approve PR step 1 |
| `MANAGER` | Approve PR step 2 + PO |
| `DIRECTOR` | Approve PO |
| `MD` | Approve PO |
| `PURCHASING` | Create PO, RFQ, GRN |
| `STOCK` | Inventory transactions |
| `ENGINEERING` | Create PR |

---

## PR → PO → GRN flow (แก้ตาม dump จริง)
```
PR (DRAFT)
  → approval ผ่าน approval_request/approval_log (ไม่ใช่ pr.status โดยตรง — ดูข้อ 2)
  → pr.status: DRAFT → STOCK_CHECK → PARTIALLY_FILLED/FULFILLED/COMPLETED (หรือ CANCELLED)
  → RFQ (SENT → RECEIVED → SELECTED/REJECTED) → select supplier
  → PO (DRAFT) → submit → PENDING_APPROVAL
    → MANAGER/DIRECTOR/MD approve → APPROVED (หรือ PENDING_REAPPROVAL ถ้าถูกตีกลับ) → SENT
    → GRN (DRAFT) → confirm → CONFIRMED → POSTED
      → auto inventory_transaction (GRN_IN)
      → auto update inventory.qty_on_hand
```

## Status transitions (ค่าจริงจาก DB CHECK constraint)
- **PR**: `DRAFT, COMPLETED, STOCK_CHECK, PARTIALLY_FILLED, FULFILLED, CANCELLED` (ไม่มี approval status ใน field นี้)
- **PO**: `DRAFT, PENDING_APPROVAL, APPROVED, REJECTED, PENDING_REAPPROVAL, SENT, PARTIALLY_RECEIVED, RECEIVED, CANCELLED`
- **GRN**: `DRAFT, CONFIRMED, POSTED` (+ `quality_status`: `PENDING, PASSED, FAILED, PARTIAL`)
- **RFQ**: `SENT, RECEIVED, SELECTED, REJECTED`
- **Borrow**: `DRAFT, PENDING_APPROVAL, APPROVED, REJECTED, BORROWED, RETURNED, PARTIALLY_RETURNED, CANCELLED`
- **Stock Count**: `DRAFT, IN_PROGRESS, COMPLETED`
- **Memo**: `DRAFT, PENDING_APPROVAL, APPROVED, REJECTED, CANCELLED`
- **Requisition** (ใบเบิกของ, `internal/handlers/requisition.go`): `DRAFT, SUBMITTED, ISSUED, CANCELLED`
- **Stock Transfer**: `DRAFT / CONFIRMED / CANCELLED`
- **Approval action** (`approval_log.action`): `SUBMIT, APPROVE, REJECT, RETURN, CANCEL, ESCALATE, COMMENT`
- **Approval request status** (`approval_request.status`): `PENDING, APPROVED, REJECTED, CANCELLED, ESCALATED`

---

## Audit & logging tables
| Table | Purpose |
|---|---|
| `approval_log` | Immutable log ทุก approve/reject action พร้อม ip_address |
| `erp_audit_log` | Generic audit ทุก table — old_data/new_data เป็น JSONB |
| `pr_status_log` | PR status history |
| `po_status_log` | PO status history |
| `po_edit_log` | **ใหม่** — log การแก้ไข PO (แยกจาก status_log) |
| `borrow_status_log` | **ใหม่** — Borrow status history |
| `memo_status_log` | **ใหม่** — Memo status history |
| `permission_audit_logs` | **ใหม่** — log การเปลี่ยนแปลง permission |
| `pr_attachment` | **ใหม่** — ไฟล์แนบของ PR |

---

## Common patterns

### Handler structure
```go
type XxxHandler struct { db *pgxpool.Pool }
func NewXxxHandler(db *pgxpool.Pool) *XxxHandler { return &XxxHandler{db: db} }
func (h *XxxHandler) MethodName(c *fiber.Ctx) error { ... }
```

### Get current user in handler
```go
claims := middleware.GetClaims(c)
// claims.UserID, claims.Username, claims.Roles
```

### Return paginated response
```go
return c.JSON(fiber.Map{
    "success": true,
    "data": models.PaginatedResponse{
        Data: items, Total: total, Page: page, PageSize: size, TotalPages: totalPages,
    },
})
```

### Error response
```go
return fiber.NewError(fiber.StatusBadRequest, "message")
// GlobalErrorHandler จะ format เป็น {"success": false, "error": "message"}
```

### Database transaction
```go
tx, err := h.db.Begin(context.Background())
if err != nil { return err }
defer tx.Rollback(context.Background())
// ... queries ...
return tx.Commit(context.Background())
```

---

## Swagger annotation pattern (ทุก handler ต้องมี)
```go
// MethodName godoc
// @Summary      Short description
// @Description  Longer description
// @Tags         TagName
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Param        id    path  int               true  "ID"
// @Param        body  body  models.XxxRequest true  "Request body"
// @Success      200   {object}  models.XxxModel
// @Failure      400   {object}  fiber.Map
// @Router       /path/{id} [method]
```

Re-generate หลังแก้ annotation:
```powershell
swag init -g cmd/server/main.go -o docs --parseDependency --parseInternal
```

---

## 🧭 Session learnings (2026-07-22) — read before touching PR/PO/Memo approval or writing raw SQL

### 1. Document approval flow — who actually requires approval (easy to get wrong)
- **Memo**: REQUIRES approval. Role-based via `approval_config`, PLUS extra eligible approvers
  from `approval_delegation` (see #6). A specific approver is chosen from the eligible pool and
  stored as `memo.approver_id` — it is NOT purely role-based routing.
- **PR**: does **NOT** require approval at all. Flow is `DRAFT → COMPLETED` directly.
  There are **no PR approve/reject endpoints** — they were removed entirely. **Never re-add
  PR approval UI or routes** — this was a deliberate design decision, not an oversight.
- **PO**: REQUIRES approval, same "select a specific approver from the eligible pool" model as
  Memo (`purchase_order.approver_id`), NOT purely role-based. Flow:
  `DRAFT → PENDING_APPROVAL → APPROVED/REJECTED`. Approved POs can still be edited within 1 year
  via `PUT /po/:id/edit-approved` (reason is mandatory) — this transitions the PO to
  `PENDING_REAPPROVAL`. **Approver (rule changed 2026-11-05, supersedes "always the same approver"):** the
  request takes an optional `approver_id`. Omitted, or equal to the current approver → routes back to the
  **same** original approver (not re-validated). A different one must be an eligible approver
  (`requireApprovalReady` + `isEligibleApproverPick("PO")`); it then updates both `purchase_order.approver_id`
  and the reopened `approval_request.assigned_to`. Plain `PUT /po/:id` while `PENDING_APPROVAL` also moves the open
  `approval_request.assigned_to` when the approver changes (it used to update only `purchase_order.approver_id`,
  so the old approver kept the document in their inbox).

### 2. Schema-drift bug class — ~20 instances found this session, check proactively
- **Symptom**: Go SQL references a column name that doesn't match the real DB schema — e.g.
  using `po_id`/`pr_id`/`approval_id`/`grn_id`/`line_id`/`log_id` when the actual PK/FK column
  is almost always just `id`.
- **Root cause**: SQL copy-pasted between similar handlers without checking the live schema.
- **Rule**: before writing SQL for a table you haven't touched recently, verify real column
  names against `information_schema.columns` — never assume based on the table's "logical" name.
- **Silent field drop at the SQL layer**: a field being correctly present in the request struct
  AND correctly present in the handler's in-memory payload does **not** guarantee it's in the
  actual `INSERT`/`UPDATE` column list. This session found `approver_id`, `warehouse_code`,
  `ref`, and supplier contact fields all silently missing from the SQL despite being correct
  everywhere else in the call chain. When a field "isn't saving," check the SQL column list
  directly first — don't assume the struct/payload layer is at fault.

### 3. Nullable FK joins — use LEFT JOIN, never INNER JOIN
Any join on an optional/nullable foreign key must be `LEFT JOIN`, not `INNER JOIN`:
`requested_by → users`, `location_code → location`, `warehouse_code → warehouse`,
`project_code → project`, `supplier_code → supplier` (for contact fields). An `INNER JOIN`
silently excludes the entire row when the FK is `NULL` — this caused a confusing "PO not found"
bug for older records created before newer nullable columns existed.

### 4. Route registration order matters
Static routes (e.g. `/search`) MUST be registered **before** dynamic param routes (e.g. `/:id`)
in the same Fiber route group, or the router matches the dynamic route first and the static
route becomes unreachable — a request to `/po/search` gets captured as `/po/:id` with
`id="search"`. Always check registration order first when a static sub-route 404s unexpectedly
— but also verify it's actually a routing issue and not the handler's own query logic returning
a 404 (see below: an exact-match `WHERE po_no = $1` returning no rows looks identical to a
route being unreachable from the client's point of view).

### 5. Supplier contact data — live-joined, not snapshotted
`purchase_order` does **NOT** store its own copy of supplier contact fields (`office_phone`,
`fax`, `sales_person`, `contact_email`, `contact_phone`). These are always live-joined from the
`supplier` table via `supplier_code` at read time (`GET /po/:id` uses `LEFT JOIN supplier`).
Do not add these as `purchase_order` columns — this was explicitly decided against, reversing
an earlier snapshot-based design.

### 6. `approval_delegation` table
Columns: `id`, `doc_type` (nullable — `NULL` means it applies to **all** doc types), `user_id`,
`reason`, `created_at`, `created_by`. This is the "extra approver" mechanism, **additive** to
role-based `approval_config`, not a replacement for it. No from/to fields, no date range —
inserting a row makes it active immediately, deleting a row removes it immediately.

### 7. Debugging protocol for "field silently doesn't persist" reports
When a PR/PO/Memo form field looks correct in the frontend but doesn't save, the protocol that
actually worked this session:
1. Capture the real network payload via browser DevTools and confirm it's correct.
2. Confirm the field is in the handler's parsed request struct.
3. **Demand a pasted, actually-executed `SELECT` result after a real save** — never accept
   "should be fixed now" as a status. This session had multiple false "fixed" claims that
   turned out untested when actually queried. The bug is almost always in the SQL column list
   (see #2), not the struct or the frontend.

---

## 🧭 Session learnings (2026-07-27) — GRN receiving / "รับเข้า" logic

### 1. PO ↔ GRN receiving relationship — สอง level ต้องคู่กันเสมอ
- `purchase_order.status` = ภาพรวมทั้งใบ ใช้ตอน filter list/badge หน้า list ทั่วไป
- `purchase_order_line.status` (`OPEN|PARTIAL|RECEIVED|CANCELLED`) + `qty_received` vs
  `qty_ordered` = ความจริงระดับบรรทัด ใช้คำนวณว่า "เหลืออะไรให้รับอีก"
- หัว PO เป็นแค่ **ผลสรุป (derived)** จากทุกบรรทัด ไม่ใช่ source of truth เดี่ยว ๆ — ห้าม stamp
  แค่ `purchase_order.status` อย่างเดียวโดยไม่อัปเดต `purchase_order_line` ด้วย เพราะ 1 PO รับของ
  เป็นงวด ๆ ได้ (หลาย GRN ต่อ PO ใบเดียว, แต่ละบรรทัดรับไม่พร้อมกัน)
- `purchase_order.status` เป็น `NOT NULL DEFAULT 'DRAFT'` ระดับ DB — สร้าง PO ใหม่จะไม่มีทาง
  เป็น null

### 2. Endpoint search PO สำหรับหน้า "รับเข้า" (GRN) — query ที่ควรใช้
> 🔴 อัปเดตหลังแยก `status`/`status_receive` — ดู #4 ด้านล่าง
```sql
SELECT po.id, po.po_no, po.po_date, po.supplier_code, po.status, po.status_receive
FROM purchase_order po
WHERE po.status = 'APPROVED'
  AND po.status_receive IN ('NOT_SENT', 'SENT', 'PARTIALLY_RECEIVED')
  AND EXISTS (
    SELECT 1 FROM purchase_order_line pol
    WHERE pol.po_id = po.id AND pol.status IN ('OPEN', 'PARTIAL')
  )
```
โหลด PO detail สำหรับกรอกฟอร์ม GRN ก็ select เฉพาะ line ที่ `status IN ('OPEN','PARTIAL')`
พร้อมส่ง `qty_ordered - qty_received` (qty คงเหลือที่รับได้) ไปด้วย กัน over-receive ฝั่ง UI

### 3. GRN confirm flow (`POST /grn/:id/confirm`) — 5 ขั้นตอนใน transaction เดียว, ไม่มี inventory
1. `SELECT ... FOR UPDATE` ล็อก `grn` แถวเดียวกัน + update `grn.status → CONFIRMED` (กัน confirm ซ้ำ)
2. insert `grn_line` (`qty_accepted` ต่อบรรทัด)
3. update `purchase_order_line.qty_received += qty_accepted` แล้ว set `status`:
   `qty_received >= qty_ordered` → `RECEIVED`, ไม่งั้น → `PARTIAL`
4. recompute `purchase_order.status_receive` (🔴 ไม่ใช่ `status` แล้ว — `status` คือ approval
   flow ห้ามแตะตอน confirm GRN) จากทุกบรรทัดที่ไม่ใช่ `CANCELLED`:
   ทุกบรรทัด `RECEIVED` ครบ → `status_receive = RECEIVED`, ไม่ครบ → `PARTIALLY_RECEIVED`
5. insert `po_status_log` (from/to ของ `status_receive` — พิจารณาเพิ่มคอลัมน์ระบุว่า log นี้เป็น
   approval change หรือ receive change ถ้า `po_status_log` ยังไม่แยกประเภทไว้)
6. commit

**ห้ามเพิ่ม step insert `inventory_transaction` / upsert `inventory` กลับเข้ามาในนี้** — ตัดสินใจ
แล้วว่าไม่ใช้ระบบ `inventory` (ดู #7 ในหัวข้อ "ความต่างจาก DB dump ล่าสุด" ด้านบน) ถ้าจะเชื่อม stock
จริง ๆ ต้องเป็น `stock_item`/`stock_inventory` และต้องเป็น task แยกที่คุยกันก่อน ไม่ใช่ผูกอัตโนมัติกับ
GRN confirm

### 4. `purchase_order.status` แยกออกจาก `status_receive` แล้ว (migration `003_po_split_receive_status.sql`)
เหตุผล: field เดียวเดิมรวม approval flow + receiving flow ปนกัน ทำให้ `PENDING_REAPPROVAL`
ทับ `PARTIALLY_RECEIVED` ไม่ได้ (เก็บพร้อมกันไม่ได้ในค่าเดียว) ตอนนี้:
- `status` = approval เท่านั้น: `DRAFT|PENDING_APPROVAL|APPROVED|REJECTED|PENDING_REAPPROVAL|CANCELLED`
- `status_receive` = receiving เท่านั้น: `NOT_SENT|SENT|PARTIALLY_RECEIVED|RECEIVED`
- สอง field เป็นอิสระต่อกัน — PO ที่ `PENDING_REAPPROVAL` แต่รับของไปแล้วบางส่วนจะเป็น
  `status='PENDING_REAPPROVAL', status_receive='PARTIALLY_RECEIVED'` พร้อมกันได้ปกติ
- **จุดที่ต้องแก้ตาม**: endpoint `POST /po/:id/send` ต้อง update `status_receive='SENT'` แทนที่
  จะ update `status`; `PUT /po/:id/edit-approved` set `status=PENDING_REAPPROVAL` โดยไม่ต้องแตะ
  `status_receive` เลย; ทุก handler เก่าที่เคย query `status IN ('SENT','PARTIALLY_RECEIVED',...)`
  ต้องแก้เป็น query `status_receive` แทน
- migration รันแล้วตอนที่ระบบมีข้อมูลจริงแค่ 1 แถว (`status='APPROVED'`) จึงไม่ต้อง backfill

---

## 🧭 Session learnings (2026-08-04) — GRN receiving ↔ stock_item/stock_inventory wiring

### 1. Material create auto-creates a matching `stock_item`
`MasterHandler.CreateMaterial` (`internal/handlers/master.go`) now inserts a zero-qty
`stock_item` row (`mat_code`, `item_name`, `unit`, `qty=0`) for every new material inside the
same transaction, if one doesn't already exist for that `mat_code`. Reason: `POST /grn/receive`
(below) requires a `stock_item` row to exist for every `mat_code` it receives — without this,
materials created before a GRN would have no stock target and receiving would fail.

### 2. `POST /grn/receive` (`GoodsReceiptHandler.Receive`, `internal/handlers/goods_receipt.go`)
now writes real per-location stock, not just a flat `stock_item.qty` bump
- **`stock_inventory`** has a unique constraint on `(item_id, location_code)` only —
  `warehouse_code` is **not** part of the uniqueness key, it's just descriptive. Both
  `location_code` and `warehouse_code` are FKs (`location.location_code`, `warehouse.warehouse_code`)
  — inserting a `location_code` that isn't a real row in `location` will fail the FK, so never
  invent one.
- Per line: upsert `stock_inventory` via `ON CONFLICT (item_id, location_code) DO UPDATE SET
  qty_on_hand = stock_inventory.qty_on_hand + EXCLUDED.qty_on_hand` (additive, not overwrite),
  then roll up `stock_item.qty = SUM(qty_on_hand) FROM stock_inventory WHERE item_id = ...` —
  `stock_item.qty` is now a **derived total**, never written to directly outside this rollup.
- **`location_code` resolution order**: `purchase_order.location_code` (nullable — currently
  unused by any existing PO, so expect it to usually be null) wins if set, otherwise fall back
  to the receiving `stock_item`'s own `location_code` (defaults to `'SAL'` per
  `CreateMaterial`/DB default). Don't hardcode `'SAL'` — always read it from `stock_item` so a
  future default change doesn't silently break receiving.
- `stock_transaction.qty_before`/`qty_after` record the **item-level total** (sum across all
  locations), matching what `stock_item.qty` represents — not the single location's before/after.
  Mixing the two scopes was an early mistake this session; keep them at the same (item) level.
- This is a **different handler** from the legacy `GRNHandler.Confirm` (`POST /grn/:id/confirm`,
  see "Session learnings (2026-07-27)" #3 above) — that legacy flow explicitly does **not** touch
  stock. The prohibition there is unchanged; it does not apply to `GoodsReceiptHandler`, which is
  the intended, decided-on path for stock to move on receipt.

---

## 🧭 Session learnings (2026-08-16) — Stock Requisition + Stock Transfer

### 1. Two separate systems, not one — despite similar names
`internal/handlers/requisition.go` (ใบเบิกของ, คลัง→โครงการ) and
`internal/handlers/stock_transfer.go` (ย้ายคลัง, WH↔WH/project) are **deliberately separate**,
each with its own DB tables and status flow:
- `requisition` / `requisition_line` / `requisition_status_log` — pre-existing tables (already in
  the DB before this session), status `DRAFT → SUBMITTED → ISSUED / CANCELLED`.
- `stock_transfer` / `stock_transfer_line` / `stock_transfer_status_log` — status
  `DRAFT → CONFIRMED / CANCELLED`, `transfer_type` = `WH_TO_WH | WH_TO_PROJECT | PROJECT_TO_WH`.
They only share `stock_transaction` for movement history (`ref_doc_type = 'REQUISITION'` vs
`'STOCK_TRANSFER'`) via `GET /stock-transfer/history`, which reads both. Do **not** try to merge
these into one table later without a deliberate decision — they were kept apart because
`requisition` already existed with a different shape and re-doing it wasn't worth the churn.

### 2. `stock_item.mat_code` uniqueness — 🔴 CORRECTED 2026-08-27, this entry was stale
This entry originally claimed the constraint was changed from `UNIQUE(mat_code)` to
`UNIQUE(mat_code, warehouse_code)` to support cross-warehouse transfer. **Verified against the
live DB on 2026-08-27: the actual constraint is `stock_item_code_uq UNIQUE(mat_code)` — single
column, exactly like before this note claimed the change happened.** Whatever migration this note
described either was never run or was rolled back — don't trust this note's original claim, and
don't assume multi-warehouse `stock_item` rows are possible until you've re-checked
`information_schema.table_constraints` yourself. Any code doing
`SELECT ... FROM stock_item WHERE mat_code=$1` is currently safe (one row per `mat_code`
system-wide) — this is another instance of the general rule: **don't trust a CLAUDE.md session
note's claimed schema state without verifying against `information_schema` first**, same lesson as
the `supplier.supplier_name` and `001_master_ddl.sql` staleness found the same day (see below).

### 3. Movement math works on `stock_item.qty` directly, not `stock_inventory`
Both Requisition Issue and Stock Transfer Confirm decrement/increment `stock_item.qty` directly
(`SELECT ... FOR UPDATE` + `UPDATE stock_item SET qty=...`) — they do **not** touch
`stock_inventory.qty_on_hand`. This matches the schema actually given for these two features
(`stock_transfer_line`/`requisition_line` have no `location_code` column, so there's no
sub-location breakdown to update) but is **inconsistent** with `stock_borrow.go` and
`stock_inventory.go`'s `Transfer`, which write `stock_inventory.qty_on_hand` per
`(item_id, location_code)` instead and never roll that up into `stock_item.qty`. This drift
between `stock_item.qty` and `stock_inventory.qty_on_hand` already existed before this session
(no trigger keeps them in sync) — it is not something this session introduced or fixed, just
another instance of it. Don't assume either column is authoritative without checking which flow
last touched the item.

### 4. `stock_transaction.txn_type` CHECK constraint is stricter than the constants suggest — 🔴 CORRECTED 2026-08-27
The live CHECK constraint only allows `IN, OUT, TRANSFER, ADJUST_PLUS, ADJUST_MINUS, BORROW_OUT,
BORROW_RETURN` — **not** `ISSUE`/`RECEIVE`/`RETURN`, even though `stock_constants.go` defines
`TxnTypeIssue = "ISSUE"` etc. This entry originally claimed "Requisition Issue and Stock Transfer
Confirm use the constraint-legal literal values directly" — **that was wrong for Requisition**.
A full-codebase audit on 2026-08-27 found `RequisitionHandler.Confirm` (`requisition.go`,
`POST /requisition/{id}/confirm`) was hardcoding `txn_type='REQUISITION_ISSUE'`, a value that was
never in the constraint's allowed list at all — every requisition confirm was 500ing on
`stock_txn_type_check`, the same failure mode as the PR-submit bug this note originally flagged.
Fixed to `'OUT'` (matching the direction convention `WH_TO_PROJECT` uses in `stock_transfer.go`).
`StockTransfer.Confirm` was verified correct as originally claimed (`'TRANSFER'`/`'OUT'`/`'IN'`).
Also fixed the same session: `pr.go`'s `deductStockOnSubmit`/`Reopen` (`TxnTypeIssue`/`TxnTypeReturn`
→ `'OUT'`/`'IN'`) and `stock_transaction.go`'s `Create` `allowedTxnTypes` allow-list (dropped
`TxnTypeReceive`/`TxnTypeIssue`/`TxnTypeReturn`, added `'IN'`/`'OUT'`). Verified clean at the same
time: `stock_borrow.go` (`'BORROW_OUT'`/`'BORROW_RETURN'`), `stock_inventory.go`
(`AdjustStock`/`Transfer`), `goods_receipt.go` (`'IN'`) — all already used constraint-legal values.
`inventory.go`/`inventory_transaction` is a **separate table with its own separate CHECK
constraint** that actually does allow `ISSUE/RETURN/TRANSFER_OUT/TRANSFER_IN/ADJUST_PLUS/
ADJUST_MINUS/GRN_IN/BORROW_OUT/BORROW_RETURN` — confirmed self-consistent, not part of this drift,
don't conflate the two tables. The `TxnTypeReceive`/`TxnTypeIssue`/`TxnTypeReturn` constants in
`stock_constants.go` now have zero callers anywhere in the codebase — flagged as removable but not
deleted, in case a frontend contract still depends on the string values (unverified, backend-only
repo). **Rule going forward**: any new insert into `stock_transaction` must use one of `IN, OUT,
TRANSFER, ADJUST_PLUS, ADJUST_MINUS, BORROW_OUT, BORROW_RETURN` as a literal — never trust the
`TxnType*` constants, and never assume a CLAUDE.md note claiming "X already does this correctly"
without re-checking the actual code, per the same lesson as the `stock_item` constraint note above.

### 5. No granular per-warehouse permission check exists yet
The task asked for "caller must have rights on `to_warehouse_code`" style checks using the 4-layer
RBAC (`role_menu_permissions`/`user_menu_permissions`/`dept_menu_permissions`). No middleware or
handler in this codebase enforces that anywhere yet (confirmed — `internal/middleware` only
exports `RequireRole`; the permission tables have no handler built on them, matching the
"Menu/Permission handler ยังไม่มี" TODO below). `Requisition.Issue` and `StockTransfer.Confirm`
use `middleware.RequireRole("STOCK", "ADMIN")` instead, matching how `stock_borrow.go`'s `Approve`
gates its confirm-style action. Building real per-warehouse permission checks is a separate,
larger task — don't assume it's covered.

### 6. Menu rows already existed
`MENU_STOCK_REQUISITION` (id 46), `MENU_STOCK_TRANSFER` (id 47), `MENU_STOCK_HISTORY` (id 48)
already existed under the `MENU_STOCK` (id 13, "คลังสินค้า") parent menu before this session — no
SQL needed to create them. However `role_menus` has **zero** rows for these 3 menu IDs, meaning no
role currently has menu-level access to them via the role-based path; someone needs to wire that
up (outside this session's scope — it's a data/admin-UI task, not a code change).

---

## 🔴 Work Order (WO) — main module, key decisions locked in (อัปเดตล่าสุด)

**Tables**: `work_order`, `work_order_line` (ของใหม่ แทนที่ `work_order_cost_code` ที่
deprecated แล้ว), `work_order_status_log`, `work_order_attachment`. ดู `database.md` สำหรับ
field list เต็ม

**RBAC — ล็อคแล้ว**: ห้าม hardcode role ใดๆ ใน Go code เด็ดขาด (ทั้ง route middleware และ
handler logic) ทุกจุดต้องใช้ mechanism เดียวกับที่ PO ใช้ตรวจสอบ
role_menu_permissions/user_menu_permissions/dept_menu_permissions ผูกกับ MENU_WO_APPROVAL
สิทธิ์อนุมัติตั้งผ่าน Approval Matrix (`approval_config`) ไม่ seed จาก SQL

**employer_name**: ไม่ใช่ free text จาก backend มุมมอง — ยัง insert เป็น varchar ปกติ
แต่ frontend compose ข้อความมาให้แล้วจาก branch dropdown (HO/FAC-S/FAC-P/BO) ก่อนส่งมา
backend ไม่ต้องรู้เรื่อง branch logic เลย รับ string ธรรมดา

**Line items — เปลี่ยนจาก multi-select cost_codes เป็น full line-item table แล้ว**:
`CreateWorkOrderRequest.lines []WorkOrderLineInput` (cost_code, description, qty, unit_price,
disc, disc_type, vat_rate, wht_rate) + header flags (use_discount, discount_type, use_vat,
use_wht) — field names เหล่านี้ **mirror มาจาก PO's frontend types โดยตรง** (ยืนยันจาก frontend
session ที่อ่าน `POItemsTable.tsx`/`TaxSidebarPanel.tsx` จริง) ต้องใช้ชื่อนี้เป๊ะ ห้ามคิดชื่อเอง

**คำนวณ**: subtotal → discount → VAT → WHT → net ต้อง mirror ลำดับการคำนวณจริงของ PO
(หาฟังก์ชัน/service ที่ PO ใช้คำนวณจริงแล้ว replicate เป๊ะ อย่า derive สูตรเอง)

**wo_no numbering**: ยังไม่ confirm pattern สุดท้าย ตัวอย่างจากภาพต้นฉบับ `W0202607001`
ไม่ตรงกับปีปัจจุบันเป๊ะ — ใช้ pattern ชั่วคราว `WO`+เดือนปี+running 6 หลัก ต้องยืนยันจริงกับทีม
ก่อน production

**vat_rate/wht_rate ระดับ work_order (คอลัมน์เดิม)**: ไม่ได้ใช้จากโค้ดใหม่แล้ว — แทนที่ด้วย
per-line vat_rate/wht_rate ใน work_order_line บวก use_vat/use_wht ระดับ header ยังไม่ลบคอลัมน์
เดิม รอ confirm

**SQL ที่ยังไม่ได้รัน**: `work_order_line_items_schema.sql` (มีคอลัมน์ header totals +
work_order_line table เต็ม) — ต้องรันก่อนโค้ด Create/Update handler ใหม่จะทำงานได้จริง

---

## Known issues / TODO (อัปเดตตาม dump จริง)
- [ ] **ตรวจสอบว่า view (`v_material_full` ฯลฯ) ยังจำเป็นหรือหายไปจริง** — ถ้าหายจริงต้อง refactor query ที่พึ่งพา view เหล่านี้
- [x] ~~สอบถามทีมเรื่อง 2 ระบบ stock ซ้อนกัน~~ — ตัดสินใจแล้ว 2026-07-27: `inventory` ไม่ใช้,
  `stock_item`/`stock_inventory` ใช้จริงคู่กับ Borrow/Return (ดูหัวข้อ #7 ด้านบน)
- [ ] **สร้าง endpoint `GET /grn/po-search` (หรือเทียบเท่า)** สำหรับหน้ารับเข้า — ยังไม่มี handler
  ที่ filter PO ตาม logic ใน session note ด้านบน (query PO ที่ status ไม่ครบรับ + มี line เหลือ)
- [ ] `go.sum` ต้อง generate ก่อนด้วย `go mod tidy` (ต้องมี internet)
- [ ] Swagger docs ต้อง `swag init` ก่อน run API ครั้งแรก
- [ ] `docs/docs.go` ปัจจุบันเป็น stub — จะถูก overwrite เมื่อ swag init
- [ ] ยังไม่มี unit tests — TODO เพิ่ม `_test.go` ในแต่ละ package
- [ ] **RFQ handler** — table พร้อมแล้ว (`rfq`, `rfq_line`) แต่ handler ยังต้องสร้างตาม pattern ใน SKILL.md
- [ ] **Borrow/Return handler** — table พร้อมแล้ว (`borrow`, `borrow_line`, `borrow_status_log`)
- [ ] **Stock Count handler** — table พร้อมแล้ว (`stock_count`, `stock_count_line`)
- [ ] **Memo handler** — table พร้อมแล้ว (`memo`, `memo_line`, `memo_status_log`)
- [ ] **Menu/Permission handler** — ระบบ 4 ชั้น (role/user/dept/menu) ยังไม่มี handler ใน CLAUDE.md เดิม
- [ ] **Work Order (line items)** (`internal/handlers/work_order.go`) — tables: `work_order`,
  `work_order_line`, `work_order_status_log`, `work_order_attachment` — ⚠️ ต้องรัน
  `work_order_line_items_schema.sql` ก่อน ไม่งั้น Create/Get จะ error เพราะคอลัมน์/ตารางยังไม่มีจริง
- [ ] `migrations/001_master_ddl.sql` ล้าหลังกว่า schema จริงมาก — ควร dump migration ใหม่จาก ERP_V12 แล้วแยกเป็นไฟล์ 00X ตาม module

---
## 🧭 Session learnings (2026-08-24) — PR → PO split ordering (แบ่ง PR line เป็นหลาย PO)

### 1. Design เดิมรองรับอยู่แล้ว — ไม่ต้องแก้ schema
`purchase_order_line.pr_line_id` เป็น nullable FK แบบไม่มี unique constraint → **1 PR line
ผูกกับหลาย PO line ได้** (คนละ PO ก็ได้) นี่คือกลไกที่ทำให้แบ่งสั่งซื้อ PR line เดียวกับหลาย
supplier/หลายรอบได้ (เช่น PR 100 ชิ้น → PO ใบแรกร้าน A 50 ชิ้น, PO ใบสองร้าน B 50 ชิ้น)

### 2. `purchase_request_line.qty_ordered` = ยอดสะสมจากทุก PO ที่อ้างถึง line นี้
ไม่ใช่ qty ของ PO ใบล่าสุด — ต้อง `qty_ordered = qty_ordered + $delta` (accumulate) ทุกครั้งที่
สร้าง/แก้ PO line ที่อ้าง `pr_line_id` นี้ ห้าม overwrite ตรงๆ

### 3. ต้อง validate ไม่ให้สั่งเกิน remaining ตอนสร้าง PO line
คำนวณ `remaining = pr_line.qty_requested - pr_line.qty_ordered` **ตอน query PR line มาแสดงในหน้า
สร้าง PO** (ไม่ใช่ qty_requested เฉยๆ) และ validate ฝั่ง handler อีกชั้นตอน submit ว่า
`qty_ordered (PO line ใหม่) <= remaining` — กันเคส 2 คนเปิดหน้าสร้าง PO จาก PR เดียวกันพร้อมกัน
แล้วสั่งเกินรวมกัน (race condition เดิมมีความเสี่ยงแบบเดียวกับ over-receive ฝั่ง GRN ที่บันทึกไว้
ในหัวข้อ 2026-07-27)

### 4. อัปเดต qty_ordered ต้องอยู่ใน transaction เดียวกับการ insert PO line
Pattern เดียวกับ `inventory.qty_on_hand` ใน `SKILL.md` — insert `purchase_order_line` +
update `purchase_request_line.qty_ordered` ต้องอยู่ใน tx เดียวกัน ถ้า fail ต้อง rollback ทั้งคู่

### 5. PR line status เมื่อสั่งครบ/ไม่ครบ
`qty_ordered >= qty_requested` → PR line ถือว่าสั่งครบ (ปิดไม่ให้เลือกมาสร้าง PO ซ้ำได้อีก)
ยังไม่ครบ → ยังต้องโผล่ในรายการ "PR line ที่ยังสั่งได้" พร้อมโชว์ remaining ที่เหลือ

---

## 🧭 Session learnings (2026-08-27) — `internal/handlers/users.go` TODO note is stale + read-side bug

### 1. SKILL.md's "User handler ยังไม่ได้สร้าง" TODO is out of date
`internal/handlers/users.go` (`UsersHandler`) already fully implements `List`, `Get`, `Create`,
`Update`, `UpdateRoles`, `ResetPassword`, `Delete` with bcrypt hashing, transactions, and
Swagger annotations, wired up in `routes.go` under `/users` gated by
`middleware.RequireRole("ADMIN_CENTER")`. Don't re-create this handler from scratch on a future
task that cites the old TODO — check the file first.

### 2. `users.department` vs `departments.dept_name` — two different things sharing a JSON key was the bug
`users` table has both a free-text `department` column (used in this system as "ตำแหน่ง"/position)
**and** a `dept_code` FK into the `departments` table (แผนก/department, joined for `dept_name`).
`models.User` already models these as two separate fields (`Department` vs `DeptName`), but
before this session `List` and `Get` both `SELECT`ed only `d.dept_name` (via `LEFT JOIN
departments`) and returned it under the JSON key `"department"` — silently discarding
`u.department` on every read. `Update` writes `u.department` correctly and commits the
transaction fine (write side was never broken), so the symptom looked like "save succeeds but
reverts after refresh": the saved position text was actually persisted, just never returned by
any GET path, which showed the joined `dept_name` instead. Fixed by selecting both columns and
returning them under distinct keys (`department` = free text/position, `dept_name` = joined
department name) in both `List` and `Get`. **Rule**: when a model has two fields that could both
plausibly map to a JSON key like `department`/`position`, check the SQL SELECT list actually
returns the right one — this is the same class of schema-drift bug as the "20 instances" noted in
Session learnings (2026-07-22) #2, just on the read side instead of the write side.

### 3. Role updates (`user_roles`) were never actually buggy
Both `Update` (single `role_id`) and `UpdateRoles` (`role_ids[]`) correctly do
`DELETE FROM user_roles WHERE user_id=$1` followed by fresh `INSERT`s inside a transaction that
calls `tx.Commit(context.Background())` before returning success — no early return before commit,
no rollback-only path. `fetchRoleInfos` re-queries `user_roles` live on every `List`/`Get` call
(no caching), so role changes have always shown correctly after refresh. When a "role/position
revert after refresh" report comes in, check `department` (position) first — that's the field with
the read-side bug, not roles.

---

## 🧭 Session learnings (2026-08-27, cont'd) — `supplier.supplier_name` was VARCHAR(60) in live DB, not 200

### 1. `001_master_ddl.sql` is stale for `supplier` too — always check `information_schema.columns` live
The checked-in DDL says `supplier_name VARCHAR(200)`, but the actual live DB had it as
`VARCHAR(60)` until this session (widened via manual `ALTER TABLE ... ALTER COLUMN supplier_name
TYPE VARCHAR(200)`, run in pgAdmin, matching `models.CreateSupplierReq.SupplierName`'s existing
`validate:"required,max=200"` tag which was already correct — only the DB column and the two bulk
insert handlers were out of sync). This caused `POST /master/suppliers/bulk` to 500 with a raw
`SQLSTATE 22001` on any row with a supplier name over 60 characters (common for full Thai legal
company names) instead of a clean 400. Same class of bug as "ไม่มี VIEW ใดๆ ใน dump เลย" at the top
of this file — **never trust `001_master_ddl.sql` for current column widths; query
`information_schema.columns` against the live DB (or ask the user to run a one-off `\d <table>`
in pgAdmin) before assuming a length limit.**

### 2. Bulk insert handlers now validate varchar lengths before the INSERT, not after
`BulkCreateSupplier` (`/master/suppliers/bulk`) and `BulkInsertSupplier` (`/supplier/bulk`) in
`internal/handlers/supplier_handler.go` both now check every string field's length against the
real `supplier` column limits (`supplier_name` 200, `supplier_short_name` 30, `tax_id` 50,
`contact_name`/`contact_email` 200, `contact_phone`/`office_phone`/`fax` 50, `payment_terms` 100,
`currency` 10 — `address` is `TEXT` and `sales_person` is unlimited `VARCHAR`, so neither is
checked) before opening the transaction, returning `400 {"item[N]: field exceeds max length X
(got Y)"}` instead of letting a DB `SQLSTATE 22001` reach the client as a raw 500. **Pattern to
reuse for any future bulk-insert handler**: validate all row-level length constraints up front, in
a loop over the whole batch, before `tx.Begin()` — don't rely on the DB error surfacing something
debuggable, since the current all-or-nothing transaction scope means one bad row aborts the whole
batch and the raw pgx error alone doesn't reliably indicate which item/field the "60" or "200" in
the message actually refers to.

### 3. `len(string)` counts bytes, not characters — use `utf8.RuneCountInString` for length checks
Postgres `VARCHAR(n)` counts *characters*, but Go's `len(string)` counts *bytes*. Thai text is
multi-byte UTF-8, so `len(thaiString)` overcounts relative to what Postgres enforces — a
59-character Thai company name could report `len() == 90+` and get rejected by an over-eager Go
check even though Postgres would accept it. Always use `unicode/utf8`'s
`utf8.RuneCountInString(value)` when validating a field's length against a DB `VARCHAR(n)` limit,
never plain `len()`. This matters everywhere in this codebase given how much user-facing text
(supplier names, material names, addresses, contact names) is Thai.

---

## 🧭 Session learnings (2026-08-27, cont'd) — GRN receiving/confirm brought back in line with the stock_item/inventory decision

### 1. `BulkCreateMaterial` (`internal/handlers/master.go`) now auto-creates `stock_item`, matching `CreateMaterial` — 🔴 CORRECTED 2026-09-07, this entry was premature
`POST /grn/receive` (`GoodsReceiptHandler.Receive`) requires a `stock_item` row for every
`mat_code` it receives (see "Session learnings (2026-08-04)" #1-2 above). Single `CreateMaterial`
already auto-created one per new material, but `BulkCreateMaterial` — the Excel/bulk-import path —
never did, so any material created in bulk had no `stock_item` row and `POST /grn/receive` always
rejected it with `"mat_code X: not found in stock_item"`, even though the material itself was
completely valid. **This entry originally claimed the fix (a batched `INSERT INTO stock_item
... SELECT UNNEST(...) ... ON CONFLICT (mat_code) DO NOTHING` step in the same transaction as the
`material_code` bulk upsert) was already applied — it was not; the code change actually landed on
2026-09-07**, using each row's `MatNameTH`/`UnitName` (joined via `mat_name`/`unit`) as
`item_name`/`unit`. A one-time backfill (6,449 rows) was run the same day to create `stock_item`
rows for materials that had been bulk-imported before the fix, clearing the historical gap.
**This was the real root cause of what looked like a "GRN validates against the wrong table"
bug** — the check against `stock_item` was correct and intentional; the gap was that one of the
two material-creation paths never populated it. **Rule reinforced**: don't trust a CLAUDE.md
session note's claimed code state without checking the actual file first — same lesson as the
`stock_item` constraint and `txn_type` notes above.

### 2. `GRNHandler.Confirm` (`POST /grn/{id}/confirm`, `internal/handlers/grn_approval.go`) no longer writes to `inventory`/`inventory_transaction`
The code had drifted from the documented policy in "Session learnings (2026-07-27) #3" above,
which explicitly bans inventory writes from this endpoint. The live code was still doing both: an
`inventory_transaction` insert (`txn_type='GRN_IN'`, sequence via
`SELECT COALESCE(MAX(id),0)+1 FROM inventory_transaction` — the same sequence pattern also used,
separately, by the legacy `internal/handlers/inventory.go` module) and an `inventory.qty_on_hand`
upsert. Removed both; `Confirm` now only updates `grn.status` and `purchase_order_line.qty_received`.
**Known dependency, not fully verified**: `GET /inventory` / `GET /inventory/transactions`
(`internal/handlers/inventory.go`, routed at `/inventory`) read exactly the tables this removal
stops writing to. Those routes are still live/reachable — if any frontend page still calls them
expecting post-GRN-confirm balances, they'll stop updating going forward (historical rows are
unaffected). This module is documented elsewhere in this file as the deliberately-unused legacy
inventory system, so this is presumed fine, but wasn't confirmed against an actual frontend.
**Separately noted, not fixed**: the actual code in `Confirm` never matched the fuller "5-step"
flow described in the 2026-07-27 entry (no `SELECT ... FOR UPDATE` lock, no `grn_line` insert, no
`purchase_order.status_receive` recompute, no `po_status_log` insert) — that gap is unrelated to
the inventory-writes fix and still needs its own task if the fuller flow is actually wanted.

---

## 🧭 Session learnings (2026-08-28) — attachment file_path absolute URLs + orphaned-attachment-row root cause

### 1. `file_path` in every attachment/image response is now an absolute URL, not a relative path
Added `PUBLIC_BASE_URL` env var (`internal/config/config.go`, default `http://localhost:8080`)
and `internal/handlers/fileurl.go` (`toAbsoluteFileURL`/`toAbsoluteFileURLPtr`/`toRelativeDiskPath`,
package-level, set once via `handlers.SetPublicBaseURL` in `routes.Register`). Every handler that
returns a `file_path`/`thumbnail_url` read from `pr_attachment`, `po_attachment`,
`memo_attachment`, or `stock_item_image` now absolutizes it before sending to the client — this
was the fix for "clicking an attachment link opens a new tab that redirects to login": links were
bare relative paths (`uploads/pr/...`) with no origin, so the frontend's own prepend logic was
guessing the wrong host. Root cause was **not** the `/uploads` static route being JWT-protected —
it never was; `app.Static("/uploads", "./uploads")` in `routes.go` is registered before any
middleware and remains fully public (a separate, deliberately-deferred security concern, not
touched here). DB storage of `file_path` is still the bare relative path — only API responses are
absolutized, keeping the conversion idempotent (`toAbsoluteFileURL` passes through anything
already starting with `http://`/`https://`) so old and new rows behave the same on read.

### 2. `POST /pr/{id}/attachments` and `POST /po/{id}/attachments` now accept the file directly (multipart), no more two-step upload+link
Old flow: `POST /upload/pr` (or `/upload/po`) wrote the file to disk and hand the client back a
`file_path` string; a **separate** later request, `POST /{pr,po}/{id}/attachments`, took whatever
`file_path` the client sent in its JSON body and inserted the DB row — with **no check that the
file actually existed on disk**. This is the confirmed root cause of orphaned attachment rows
(DB row present, file missing on disk): the two steps are decoupled HTTP requests with a client-
trust gap in between, not an atomicity issue inside one handler. `Add`/`AddPO`
(`internal/handlers/attachment.go`) were rewritten to accept `multipart/form-data` with a `file`
field directly: write to disk first, `os.Remove` the just-written file and return the DB error if
the `INSERT` fails, otherwise return the new row's absolute `file_path`. **`POST /upload/po` was
removed entirely** (nothing else referenced it — PO attachments are only ever added to an existing
PO, so there's no "PO doesn't exist yet" case needing a pre-upload step).
**`POST /upload/pr` and `POST /upload/memo` were deliberately kept** — `CreatePRRequest.Attachments`
and Memo's `Create`/`Update` still accept a *batch* of pre-uploaded attachment refs in the same
JSON body as the rest of the document (lines, header fields, etc.), submitted before the PR/Memo
row exists yet, so there's no id to multipart-POST a single file to. Merging those into a single
multipart request would mean restructuring PR-create and Memo-create/update into multipart-with-
JSON-fields entirely — a much larger, separate change, not done here.
**🔴 Frontend impact — breaking change**: any frontend code calling the old two-step
`POST /upload/pr` (or `/upload/po`) then `POST /po/{id}/attachments` / `POST /pr/{id}/attachments`
with a JSON `{file_path, file_name, ...}` body **must be updated** to call the attachment endpoint
directly with a multipart `file` field instead, for the *add-attachment-to-an-existing-PR-or-PO*
flow specifically. The PR-create and Memo-create/update flows (which still pre-upload via
`/upload/pr`/`/upload/memo` and submit a JSON attachments array) are unaffected.

### 3. Quick-fix guard added to every remaining client-supplied-`file_path` insert path
Since `CreatePRRequest.Attachments` and Memo's `Create`/`Update` still trust a client-supplied
`file_path`, added an `os.Stat(toRelativeDiskPath(att.FilePath))` check immediately before each
`INSERT` (`pr.go`'s `Create`, `memo.go`'s `Create` and `Update`) — rejects with 400
(`"attachment %q was not found on disk — please re-upload"`) instead of silently creating another
orphaned row. `toRelativeDiskPath` strips the `PUBLIC_BASE_URL` prefix back off before the
filesystem check, since `/upload/pr`'s response `file_path` is now an absolute URL (see #1).

### 4. 🔴 Known data-durability risk, NOT fixed — CORRECTED 2026-08-28: it's Docker's ephemeral writable layer, not git
**This entry originally claimed `uploads/` was gitignored/untracked — that was wrong, verified and
retracted the same day.** `git log --all -- uploads/` shows 79 files already committed across 8
commits going back to the first commit, `.gitignore` has no `uploads/` pattern at all, and
`git status uploads/` reports a clean tree — runtime-uploaded files **do** get swept into commits
here (evidently via routine `git add -A`/`git commit` in this repo's actual workflow), they were
never excluded. So a fresh `git checkout` on its own would NOT lose committed files.

**The real, verified mechanism is Docker's container writable layer, confirmed by reading
`docker-compose.yml` and `Dockerfile` directly:**
- `docker-compose.yml`'s `api` service declares **no `volumes:` section at all** — nothing maps
  `/app/uploads` (or anything else) to a host path or named volume.
- `Dockerfile`'s final stage (`FROM alpine:3.19`) only `COPY --from=builder`s the compiled binary
  and `docs/` — it never `COPY`s `uploads/` from the build context into the image, so even the 79
  files committed to git are **not** baked into the image at build time either.
- The app writes uploads to `./uploads` relative to its `WORKDIR /app` inside the container —
  with no volume mount, that path lives entirely in the running container's writable layer.
- **Any `docker compose build --no-cache && up -d --force-recreate` (or any command that discards
  the existing container and starts a new one from the image) throws away that writable layer —
  meaning every file uploaded since the container last started is lost, unconditionally,
  regardless of whether it was ever committed to git.** This fully explains the missing file
  without needing the git-tracking theory: the container's `uploads/` and the git repo's
  `uploads/` are two entirely separate copies of the data that only stay in sync if someone
  manually re-syncs them (e.g. committing from inside the container, or copying files out before
  a rebuild) — nothing in the current Dockerfile/compose setup keeps them consistent automatically.

**Action needed** (infra/deploy change, not application code, not done as part of this session):
add a named volume or bind mount for `/app/uploads` in `docker-compose.yml` so the writable-layer
discard on rebuild/recreate stops mattering. Until that's done, any deploy step that rebuilds or
recreates the `api` container should copy `uploads/` out of the old container first (or restore it
into the new one from git/backup) — a plain `git pull` immediately before the rebuild is not
sufficient by itself, since the final image never picks the directory up regardless.

---

## 🧭 Session learnings (2026-09-21) — Inventory Control (IC) module built end-to-end

### 1. New IC module — project list → PO Receive → PO Return, 3 submenus under `MENU_IC`
Built `internal/handlers/ic.go` (`ICHandler`) from scratch, routed under `/ic` (`internal/routes/routes.go`).
Flow: a project list page → **PO Receive** (Tab 1 "document details" + Tab 2 "line items", with
stock/cost branching by `purchase_order.order_type`, plus print) → **PO Return** (mirrors receive:
subtracts instead of adds, reuses the same `receive_no`, no separate document number of its own).
A 4th "project balance" page was discussed and **decided against** — only 3 submenus exist under
the new `MENU_IC` parent menu.
- **Tab 1 (`POST /ic/pos/{poId}/receive-document`)** creates one [ic_po_receive_document](database.md#ic_po_receive_document)
  row per PO (409 on a second submit) — `tax_invoice_no/date`, `temp_delivery_no/date`,
  `exchange_rate`, `remarks`; `due_date` is server-computed from `tax_invoice_date + credit_days`,
  `credit_days` parsed out of the PO's supplier's `payment_terms` text.
- **Tab 2 (`POST /ic/pos/{poId}/receive-lines`)** is one DB transaction: locks the PO + each
  touched `purchase_order_line` (`SELECT ... FOR UPDATE`), validates `receive_qty` against the
  line's remaining balance, then posts to `stock_item`/`stock_transaction` when
  `order_type='stock'` or to the new [ic_project_cost_item](database.md#ic_project_cost_item) /
  [ic_project_cost_item_transaction](database.md#ic_project_cost_item_transaction) when
  `order_type='cost'`, and recomputes `purchase_order.status_receive`. On the **first successful**
  line-item submission it also issues a `receive_no` (via [por_number_counter](database.md#por_number_counter),
  monthly-reset, format `IC-YYYYMM-NNNN`) and stamps it onto the `ic_po_receive_document` row —
  later partial-receive rounds against the same PO do **not** regenerate it (idempotent by design,
  the document's receive number stays stable across multiple receive rounds).
- **PO Return** (`POST /ic/pos/{poId}/return-lines`) is the same transactional shape in reverse:
  validates `return_qty` against the line's current `qty_received`, subtracts from
  `stock_item`/`stock_transaction` or `ic_project_cost_item`/`ic_project_cost_item_transaction`
  depending on `order_type`, recomputes `status_receive`, and never touches `receive_no` at all.
  Returning against `ic_project_cost_item` never auto-creates the row — returning an item that was
  never received errors out (unlike receive, which auto-creates via the `material_code` join).
- Cost-side (`order_type='cost'`) balance tracking is genuinely new: `ic_project_cost_item` is the
  cost-flow equivalent of `stock_item`, keyed on `(project_code, mat_code, cost_subgroup_id)` —
  there was no prior balance table for goods received into a project as a cost line item (only the
  stock side had `stock_item`/`stock_inventory` before this).

### 2. Fixed (frontend bug, found while testing IC, unrelated to IC itself): `po_no` missing from PO create payload
While testing the IC flow end-to-end against freshly-created POs, found the PO create page's
`POST /po` payload was missing `po_no` entirely — a frontend bug, not a backend one (the backend
already expected/accepted it correctly). Flagged and fixed on the frontend side; noted here only
because it was found and fixed during this session's testing pass, not because it's a backend change.

### 3. PO numbering — save-time, monthly-resetting counter (UPDATED 2026-10-01)
`po_no`, `pr_no` and `memo_no` are generated ONLY at save time, inside the same DB transaction as the
header INSERT, via `nextMonthlyNumber` (`internal/handlers/doc_number.go`: UPSERT into
`po_number_counter` / `pr_number_counter` / `memo_number_counter` ... RETURNING `last_seq`, table name
whitelisted). A failed save rolls the counter back (no new gaps). The client no longer reserves or sends a
number — any `pr_no`/`po_no` in the body is ignored; the create response returns the generated number.
`GET /pr|po/reserve-number` and `GET /pr|po/next-number` (and `/memo/reserve-number`) were REMOVED (2026-10-01);
the create response is the only source of the number. See
"Session learnings (2026-10-01) — save-time numbering" at the end of this file.

### 4. Fixed: CostCode display was showing the wrong (non-unique) field
`purchase_order_line.cost_subgroup_id` display was resolving to just `cost_subgroup.subgroup_code`
alone — not unique across the whole cost-code hierarchy, so different cost codes under different
subject/job/group could collide on-screen. Corrected in `ic.go`'s receive-lines/return-lines
queries (and matches the same 4-level concatenation pattern already used elsewhere in `po.go`,
e.g. its cost-allocation report query) to the full concatenation:
`cost_subject.subject_code || cost_job.job_code || cost_group.group_code || cost_subgroup.subgroup_code`
(e.g. `"MP01013"`). Use this same 4-level concat pattern for any future cost-code display — never
show `subgroup_code` alone.

### 5. Fixed: `GetReceiveDocument` was missing `receive_no` in its response
`GET /ic/pos/{poId}/receive-document` (Tab 1's "load existing document" endpoint) was not selecting
`receive_no` in its response payload — this broke the frontend's print-button enable check, since
the button's enabled/disabled state depends on whether a `receive_no` has been issued yet. Fixed by
adding `receive_no` to the `SELECT` list.

### 6. Fixed: Stock Transaction History "Doc No" column didn't resolve PO/PO_RETURN refs
The history page's "Doc No" column resolves `ref_doc_type` + `ref_doc_id`/`ref_doc_no` into a
human-readable document number per source type, but had no case for `ref_doc_type IN ('PO',
'PO_RETURN')` — rows from the new IC receive/return flow showed a blank or raw ID instead of a doc
number. Fixed to resolve both `'PO'` and `'PO_RETURN'` to the owning PO's `receive_no` via a join
through [ic_po_receive_document](database.md#ic_po_receive_document) (`ic_po_receive_document.po_id
= purchase_order.id`), rather than trying to show the PO's own `po_no` — the receive/return
transaction is conceptually tied to the receive document, not the PO document itself.

### 7. Migration-file policy reconfirmed — still no new files, despite legacy 001–016 existing
This project's policy remains: **schema changes go through pgAdmin manually, never new files under
`migrations/`** (per user's standing instruction). All of the new tables/columns documented in this
session (`ic_po_receive_document`, `ic_project_cost_item`, `ic_project_cost_item_transaction`,
`po_number_counter`, `por_number_counter`, `work_order_payment_installment`,
`work_order_retention`, `work_order_penalty`, plus `purchase_order.job_code`/`order_type` and
`purchase_order_line.cost_subgroup_id`) were applied directly against the live DB, not via a
migration file. `migrations/001`–`016` are legacy files that predate this policy — they document
history, but nothing new should be added there going forward.

---

## 🧭 Session learnings (2026-09-24) — IC Project Movement (ตัดเบิก/โอน) built end-to-end [Backend]

### 1. New feature: `ic_project_movement` / `ic_project_movement_line`
Header + line-item tables for "ตัดเบิก" (`ISSUE`) / "โอน" (`TRANSFER`) documents against a project's
[ic_project_cost_item](database.md#ic_project_cost_item) balance. Handler: `internal/handlers/ic_project_movement.go`,
routed under `/ic/projects/:projectCode/movements`.

### 2. Submit design (`POST /ic/projects/:projectCode/movements/:id/submit`)
Single transaction:
- Locks **all** touched `ic_project_cost_item` rows (source + destination, across all lines) with
  `SELECT ... FOR UPDATE`, sorted by `id` ascending to avoid deadlocks between concurrent submits.
- Re-validates `qty_on_hand` at submit time, not just at add-line time (balance may have moved since).
- Destination row **must already exist** — does NOT auto-create. Rejects with
  `"โครงการปลายทางยังไม่มีรายการนี้"` if missing. This differs deliberately from PO-receive, which
  auto-creates `ic_project_cost_item` on receive.
- All-or-nothing across every line.
- Status `DRAFT → POSTED` (reused the existing column, no new status values).
- Idempotent: re-submitting an already-`POSTED` document is rejected.

### 3. `ic_project_cost_item_transaction` schema change
`po_id`/`po_line_id` made nullable; added `movement_id`, `movement_line_id`, `ref_type`
(`'PO' | 'MOVEMENT_ISSUE' | 'MOVEMENT_TRANSFER'`) with a CHECK constraint enforcing exactly one
reference type is populated per row. Submit logs a negative (source) **and** a positive
(destination) row per line. Applied via pgAdmin, no migration file (see 2026-09-21 #7).

### 4. New endpoint `GET /ic/projects/:projectCode/cost-transactions`
Project-scoped transaction history, parallel to the global warehouse-scoped Stock Transaction page,
but reading `ic_project_cost_item_transaction` instead of `stock_transaction`. The two systems stay
fully separate — **no UNION, do not conflate them.**

### 5. 🔴 Real bug found and fixed: PO/PR `order_type` mismatch was never validated
`purchase_order.order_type` and its linked `purchase_request.order_type` are stored independently,
with no cross-validation anywhere. Found a live case: **PO-202609-0003** has PR `order_type='cost'`
but PO `order_type='stock'`. The receive-lines handler is **not** buggy — it correctly branched on
the PO's own (wrong) value, so items went to `stock_item` instead of `ic_project_cost_item`.
Fix: `po.go` `Create`/`Update` now reject a PO/PR `order_type` mismatch when `pr_id` is set.
PO-202609-0003's already-received data was **left as-is** (genuinely in `stock_item` now), not
backfilled; a fresh PR/PO was used to test the cost/project flow.

### 6. 🔴 Known open item — end-to-end test NOT yet completed
Full flow (add line → Submit → verify source/destination `qty_on_hand` → verify cost-transactions
history shows the new rows) has **not** been completed successfully. Every attempt so far hit test
data that ended up in `stock_item` rather than `ic_project_cost_item`, due to the `order_type` bug
in #5. Retest with a fresh, consistent `cost`-type PR/PO before treating this feature as verified.

---

## 🧭 Session learnings (2026-09-26) — linked-warehouse projects (Stock ↔ Project transfers)

### 1. New concept: a project can *be* a warehouse (`project.linked_warehouse_code`)
Added `project.linked_warehouse_code varchar(20) NULL REFERENCES warehouse(warehouse_code)` —
`NULL` for a normal cost-tracked project, set to a real `warehouse_code` (e.g. `'FAC-S'`) for a
project that is actually a warehouse proxy (e.g. `2026-WH-002`). This lets the existing
`ic_project_movement` TRANSFER flow move stock between the general stock system (`stock_item`) and
a normal project's `ic_project_cost_item`, reusing the same UI/endpoints instead of building a
parallel one. **An earlier, now-abandoned attempt added `project.project_type`
(`WAREHOUSE`/`PROJECT` enum) — that column was dropped and all code referencing it removed. Do not
resurrect it**; `linked_warehouse_code` (NULL vs not-NULL) is the only field that matters now.
Also added `location.warehouse_code varchar(20) REFERENCES warehouse(warehouse_code)` so code can
resolve "which warehouse does this location belong to" without hardcoding (mapped: `SAL→FAC-S`,
`PRJ→FAC-P`, `HO→HO`, `OFF→HO`, `BO→BO`; NULL for non-warehouse locations
`DEP/DEPB/DEPU/DEPT/HUT/SOL/UEN/SELF`). See [location](database.md#location) and
[project](database.md#project).

### 2. Branch logic — all in `internal/handlers/ic_project_movement.go`
Keyed off `linked_warehouse_code IS NULL` (normal) or `NOT NULL` (linked) on the SOURCE and
DESTINATION project **independently**:

| Source | Destination | Deduct | Credit |
|--------|-------------|--------|--------|
| normal | normal | `ic_project_cost_item` | `ic_project_cost_item` (unchanged, existing TRANSFER) |
| linked | normal | `stock_item.qty` (locked UPDATE) + `stock_transaction` OUT | `ic_project_cost_item` + positive `MOVEMENT_TRANSFER` row |
| normal | linked | `ic_project_cost_item` + negative `MOVEMENT_TRANSFER` row | `stock_item.qty` (locked UPDATE, auto-create row if missing) + `stock_transaction` IN |
| linked | linked | rejected, 400 `"use Stock Transfer instead"` | — |

ISSUE is **not** supported for warehouse-linked source projects (rejected 400 at picker, line-add,
and submit) — a linked project has no receipt-pool concept. Only TRANSFER works for linked
projects. Reflected in schema: `ic_project_movement_line.cost_subgroup_id` and
`to_cost_subgroup_id` are now **nullable** (were `NOT NULL`) — `NULL` means "not applicable," only
when the source/destination (respectively) is warehouse-linked, since `stock_item` has no cost
subgroup concept.

### 3. Key design decision — why `stock_item.qty` directly, not `stock_inventory`
We originally built this against `stock_inventory` (per-warehouse, per-location balances) for a
"real" multi-warehouse breakdown, but abandoned it: there is no verified, ongoing sync between
`stock_item.qty` and `stock_inventory` — GRN receive's documented "write `stock_inventory` then
roll up to `stock_item`" behavior (see "Session learnings (2026-08-04)" #2) was never confirmed
live, and **`stock_inventory` was found empty (0 rows) system-wide this session**. Using
`stock_inventory` would have made "warehouse-linked" balances silently drift from `stock_item`'s
real numbers. We use `stock_item.qty` directly instead: simpler, always correct, but means **all**
warehouse-linked projects currently share **one global pool per `mat_code`** (no true
per-warehouse split) — acceptable for now since in practice all stock sits at one physical
location (WH01/SAL) anyway. If real multi-warehouse tracking is needed later, `stock_inventory` is
the right foundation, but building an actual sync mechanism (tied to GRN receive, borrow/return if
ever un-retired, and every stock-mutating flow) is a prerequisite, not optional.

### 4. `/stock/borrow/*` routes unregistered (404) — Borrow/Return retired
Removed from `routes.go`; all return 404. Reason: the Borrow/Return business process is retired
(only "เบิก"/issue is used now), and `stock_borrow.go`'s receive/return handlers roll up
`stock_item.qty` from `stock_inventory` — since that table is empty, any use would silently zero
real `stock_item.qty`. `stock_borrow.go` and the `borrow`/`borrow_line` tables are **not deleted**
(reversible), just unreachable via API.

### 5. Fixed: warehouse-linked rows showed blank cost_subgroup/cost_name/cost_code
`cost_subgroup_id`/`cost_name`/`cost_code` must be resolved via the
`material_code → cost_subgroup → cost_group → cost_job → cost_subject` join chain (same one
`/stock/items` uses) wherever a linked-warehouse row needs to display them — the "คงเหลือวัสดุ"
page and the available-materials picker both do this now. Hardcoding these blank for
warehouse-linked rows was a bug introduced and fixed this session.

### 6. Other fixes this session (brief changelog)
- Fixed: TRANSFER line-add/submit previously always checked `ic_project_receipt_pool` regardless
  of `doc_type` (a leftover from when only ISSUE existed) — now correctly branches ISSUE→pool,
  TRANSFER→`ic_project_cost_item` (or the linked-warehouse branch above).
- Removed: CostName column from the "คงเหลือวัสดุ" page (`GET /ic/projects/:code/stock`) — CostCode
  stays. Kept elsewhere (e.g. available-materials modal still shows CostName). (Frontend change,
  noted here for context only.)
- Frontend-only, noted for context: "เพิ่มรายการ" no longer saves each line to the backend
  immediately — lines accumulate in local state until Submit sends the whole batch; losing unsaved
  lines on refresh is accepted/expected behavior, not a bug.

### 7. 🔴 STILL UNRESOLVED — flag prominently for next session: timestamp display ~7h ahead
Recorded/displayed times run ~7 hours ahead of real Thailand local time (consistent with a raw UTC
value being shown without local conversion). Confirmed present at multiple points this session
(11:09→18:08, and a 22:49 save). Root cause (DB storage, Go serialization, or frontend display)
has been asked about twice but never actually investigated/answered. **Treat as a priority
investigation next session, not optional.**

### 8. Migration-file policy reconfirmed (again)
All schema changes this session (`location.warehouse_code`, `project.linked_warehouse_code`,
nullable `ic_project_movement_line.cost_subgroup_id`/`to_cost_subgroup_id`) were applied directly
against the live DB via pgAdmin, per the standing policy — no new file under `migrations/`.

---

## 🧭 Session learnings (2026-09-28) — PR/PO list filters, PR edit-guard, price-history, doc cleanup

No schema change this session — every item below is application code or documentation only.

### 1. `GET /pr` (`PRApprovalHandler.List`, `internal/handlers/pr_approval.go`) — new filters + field
New optional, AND-combinable query filters, all no-ops when their param is absent:
`search` (`pr.pr_no ILIKE` OR `pr.remarks ILIKE`), `date_from`/`date_to` (on
`pr.created_at::date`, i.e. "วันที่เปิดเอกสาร"), `job_code` (exact match on `pr.job_code`). The
`COUNT` query and the main `SELECT` use **different parameter offsets** for these filters
($2–$5 in `COUNT`, $4–$7 in `SELECT`, since the `SELECT` also takes `$2=limit`/`$3=offset`) —
`total` reflects the filtered set, not the full history.
New response field **`has_active_po_link`** (bool): true if any line of the PR is referenced by
a `purchase_order_line` whose PO is not `CANCELLED` (computed via a CTE `activepo`, no N+1).

### 2. `PRHandler.Update` (`internal/handlers/pr.go`) — root cause of the generic Thai error + new guards
- **Root cause of "ข้อมูลที่กรอกไม่ถูกต้อง กรุณาตรวจสอบอีกครั้ง" showing for real backend errors**:
  the frontend's shared axios interceptor (`src/services/api.ts` in `erp-frontend`,
  `GENERIC_ERROR_MESSAGE` + `looksLikeRawDbError`) rewrites **any** `data.message`/`data.error`
  string matching `/SQLSTATE|violates|foreign key constraint|duplicate key|null value in column|pq:/i`
  into that one generic message, as a catch-all safety net. **Rule for every handler going
  forward**: never let a raw Postgres error reach the client — validate and return a
  `fiber.NewError` with plain Thai/English wording *before* the SQL statement that would fail,
  so the real, specific message is what the user sees instead of the generic fallback.
- `models.UpdatePRRequest`'s `validate:"required"` struct tags were **never actually enforced** —
  nothing in the request path calls a validator against the parsed struct. Confirmed live:
  `requested_by=0` previously raised a raw `foreign key constraint "purchase_request_requested_by_fkey"`
  (SQLSTATE 23503), and empty `pr_date` raised `invalid input syntax for type date` (SQLSTATE
  22007) — both hit the sanitizer above and showed as the opaque generic message. Added explicit
  guards ahead of the SQL: `requested_by <= 0` → 400 `"requested_by is required"`; empty
  `pr_date` → 400 `"pr_date is required"`. `dept_code` is nullable with **no FK** in the live DB
  (confirmed: empty `dept_code` round-trips with zero error) — deliberately left optional, it was
  never part of this bug class. `PRHandler.Create` was intentionally **not** touched — the
  create form already enforces both fields client-side.
- New guard, same handler, runs **before** the line-clearing `DELETE`: if any of the PR's lines
  is referenced by a `purchase_order_line` of a non-`CANCELLED` PO, reject with 409
  `"ไม่สามารถแก้ไข PR นี้ได้ เนื่องจากมี PO ที่ยังไม่ยกเลิกผูกอยู่: PO-xxx, PO-yyy"` (comma-joined
  `po_no` list). Without this, the `DELETE` would fail on `purchase_order_line_pr_line_id_fkey`
  and, prior to fix #1 above, would have shown the generic error instead of something actionable.

### 3. `GET /po` (`POHandler.List`, `internal/handlers/po.go`) confirmed fields — see also #4 below
`pr_nos` (string array — `ARRAY_AGG(DISTINCT ...)` over **both** the header link (`po.pr_id`)
and the line link (`purchase_order_line.pr_line_id → purchase_request_line → purchase_request`),
since nothing in the schema enforces one PO = one PR), `approved_at` and `approved_by_name`
(`LEFT JOIN LATERAL` on `approval_log` — `doc_type='PO' AND action='APPROVE'`, latest
`action_at`, joined to `users.full_name`). `po_date`, `expected_date`, `status`,
`status_receive`, `job_code` are also already returned and used by the frontend.
**`job_names` is a dead field** — declared in the response struct (`json:"job_names,omitempty"`)
but never scanned/populated by any query in this handler; the frontend must read `job_code`
instead, not `job_names`.

### 4. `GET /master/materials/:code/price-history` (`MasterHandler.GetMaterialPriceHistory`)
Registered under the `/master` group, so the real path is
`/master/materials/:code/price-history`. Params: `page`, `limit` (capped at 100), `date_from`,
`date_to` (both optional, applied identically to the `COUNT` and data queries via
`AND ($n::date IS NULL OR po.po_date >= $n::date)` etc). Excludes `CANCELLED` PO and `CANCELLED`
line only (no other status filtering). Ordered by `po.po_date DESC`. Row fields: `mat_code`,
`mat_name`, `spec_name` (nullable, from `spec_size.spec_description` via
`material_code.spec_id` — same join `pr.go`/`po.go` use for line display), `supplier_name`
(nullable), `po_date`, `unit_price`, `po_no`. `mat_code` and `spec_name` were both added this
session and are confirmed present in the handler's `SELECT`/scan/struct with no `omitempty`
hiding `mat_code`.
🔴 **Separately noted, not fixed**: there is an older, unrelated price-history query inside
`pr.go` that filters PO rows on statuses that no longer exist on `purchase_order.status`
(`SENT`, `PARTIALLY_RECEIVED`, `RECEIVED` — these moved to `status_receive` back in the
2026-07-27 split, see that session's notes above). That query is stale and will silently return
nothing useful; not touched this session, flagged for whoever picks it up next.

### 5. PR status facts reconfirmed against live code
`purchase_request.status` values: `DRAFT, COMPLETED, STOCK_CHECK, PARTIALLY_FILLED, FULFILLED,
CANCELLED`. Submit goes `DRAFT → COMPLETED` directly — stock check and reservation both happen
inside the same transaction, in `PRHandler.deductStockOnSubmit` (`pr.go`). PR still has **no**
approval flow and **no** `approved_at` column/concept (unchanged from the 2026-07-22 note).
`PARTIALLY_FILLED`/`FULFILLED` **are** implemented, contrary to any impression they're vestigial:
`POHandler.Create`/`AddLines` (`po.go`, ~lines 2580–2619) and `POApprovalHandler`'s PO-cancel path
(`po_approval.go`, ~lines 607–657) both recompute the parent PR's status from
`qty_ordered` vs `qty_to_order` across all its lines and write `pr_status_log` on change.
`STOCK_CHECK` is confirmed **never set anywhere in the codebase** — it exists only as a listed
value in a Swagger param description string, nothing assigns it. This is an intentional, known
gap (implementing it would change Submit's transaction boundary), not an oversight to silently fix.

### 6. Memo facts
Statuses: `DRAFT, PENDING_APPROVAL, APPROVED, REJECTED, CANCELLED` (unchanged).
🔴 **Correction to a request assumption, not a backend fact**: Memo does **not** link to PO in
this backend — there is no PO-referencing column anywhere in `memo`/`memo_line`, and no such
field in `memo.go`'s queries. The actual FK direction is the opposite: `purchase_request.memo_id`
links a **PR** to its originating Memo (`internal/handlers/memo.go:191`,
`internal/models/models.go:793`). A field named `linkedPoIds` exists only in the **frontend's**
`erp-frontend/src/types/index.ts` and `mockData.ts` — it is mock/type-only, with no backend
support; don't build against it without a dedicated backend task first.
Memo's list-level `approved_at` (requested this session) **is now implemented**: `GET /memo`
(`MemoHandler.List`) returns it sourced from `memo_status_log.changed_at`, the latest row where
`to_status = 'APPROVED'`, via `LEFT JOIN LATERAL` — not from `approval_log`, because the actual
live approve path for Memo is the generic, config-driven `GenericApprovalHandler.decide`
(`generic_approval.go`, routed at `PUT /approval/MEMO/:id/approve`), which only writes
`memo.status` + `memo_status_log`, never `approval_log`. The older `MemoHandler.Approve`
(`POST /memo/:id/approve`) is explicitly commented as superseded/kept for rollback only — don't
source from it.

### 7. `database.md` corrections confirmed by reading the actual handler code
- `purchase_request.dept_code`: nullable, **no FK** — `database.md`'s `purchase_request` table
  entry doesn't even list `dept_code` or `job_code` at all (both are real, actively-queried
  columns per `pr.go`/`pr_approval.go`) — that table entry is stale/incomplete, needs a rewrite,
  not just a one-line fix. Folded the two missing columns into `database.md` this session (see
  below); a fuller pass over that entry is still owed.
- `purchase_request.requested_by`: `NOT NULL`, FK `purchase_request_requested_by_fkey → users.id`
  (already correctly documented in `database.md`).
- `purchase_request.pr_date`: `NOT NULL` (already correctly documented).
- `purchase_order_line.pr_line_id` has FK `purchase_order_line_pr_line_id_fkey →
  purchase_request_line` — this is exactly what blocks clearing/deleting PR lines once a PO line
  references them, i.e. the guard added in #2 above exists because of this FK. Example live rows
  hitting it: `PR202609-0041` ↔ `PO-202609-0015` (`APPROVED`, `RECEIVED`), `PR202609-0029` ↔
  `PO-202609-0003` and `PO-202609-0004`.

### 8. Reusable patterns (folded into `SKILL.md` too)
- **Optional combinable filters**: `AND ($n::type IS NULL OR col ...)` per filter; when the same
  filter set is reused between a `COUNT` query and a paginated `SELECT`, the `$` numbering is
  usually **not** the same between the two (the `SELECT` has extra positional params for
  `limit`/`offset`) — write and test them as two separate template strings, don't assume they
  line up.
- **Latest-approval-per-document**: `LEFT JOIN LATERAL` on `approval_log`
  (`WHERE doc_type=... AND doc_id=... AND action='APPROVE' ORDER BY action_at DESC LIMIT 1`),
  joined again to `users` for the display name — but first confirm the doc type's live approve
  path actually writes `approval_log` (see #6 — Memo's generic approval path does not; PO's
  older dedicated `Approve` handler does, but the generic path may be what's actually reachable
  depending on which routes the frontend calls).
- **Fail fast, plain-language errors**: return a `fiber.NewError` with wording that avoids
  `SQLSTATE`/`violates`/`foreign key constraint`/`duplicate key`/`pq:` *before* running SQL that
  would raise those — the frontend's generic-error sanitizer (#2 above) blindly replaces any
  matching text, discarding whatever specific information the backend tried to send.

### 9. Ops notes — dev machine (Air) vs production host (Docker)
- **Windows dev machine runs Air** (`air.exe`, live-reload watching `.go` files, building to
  `tmp/main.exe`). If port 8080 is already held by a stale process, Air's build succeeds but the
  new binary fails to bind (`bind: Only one usage of each socket address...`), and requests
  silently keep hitting the **old** binary with no obvious error. Fix: find the PID via
  `netstat -ano | findstr :8080`, kill that PID, let Air rebuild/restart. **Do not** kill
  `com.docker.backend.exe`/`wslrelay.exe` if either shows up holding the port — that means a
  Docker container has it, and the fix there is `docker stop <container>`, not killing the
  Windows-side process.
- **The production host runs Docker**, containers named `erp_api` and `erp-frontend` (list with
  `docker ps --format "table {{.ID}}\t{{.Names}}\t{{.Status}}"`). A code change verified working
  against the Windows dev machine (Air) says **nothing** about whether the host is running it —
  the host's `erp_api` container must be pulled and rebuilt there
  (`docker compose up -d --build erp_api`) before any change is actually live in production.

---

## 🧭 Session learnings (2026-09-30) — Memo `title` retired

`memo.title` is no longer collected. The column stays (now nullable; `DROP NOT NULL` was applied
manually in pgAdmin, no migration file) so old rows keep their value. `models.Memo.Title` is
`*string` with `omitempty`; `CreateMemoRequest`/`UpdateMemoRequest` no longer have a `Title` field
(a `title` key in a request body is simply ignored). `MemoHandler.Create`/`Update` no longer
validate or write it — new memos get `NULL`. `GET /memo?search=` now matches `memo_no` OR
`project_code` (previously `memo_no` OR `title`). Anything that needs a display label for a memo
should use `memo_no`, never `title`. `PurchaseRequest.MemoTitle` (`models.go`) is a dead field —
declared, never populated by any query; don't build on it.

---

## 🧭 Session learnings (2026-10-01) — new order_type values: asset_machine / asset_office_equipment / asset_tools

- `purchase_request.order_type` / `purchase_order.order_type` are `varchar(30)`, CHECK allows
  `stock, cost, asset_machine, asset_office_equipment, asset_tools` (applied via pgAdmin, no migration file).
  The 3 new types have **no goods-receiving** and **never appear in IC**.
- **Helpers** live in `internal/handlers/order_type.go`: `AllowedOrderTypes`, `IsValidOrderType`,
  `IsAssetOrOfficeType`, `validateOrderType`, `requireOHCostSubgroup`, `DefaultAssetJobCode`, and
  `ICHandler.RequireICPO` (route middleware). PR/PO Create/Update validate via these — don't re-hardcode `'stock'|'cost'`.
- **New-type rules (gated on `IsAssetOrOfficeType` only)**: project_code/warehouse_code optional; no
  `pr_id` needed; `job_code` defaults to `'G'` and is checked only against the 12 DB-CHECK values via `ValidateAssetJobCode` (not
  `project.job_codes[]`); every PR/PO line (create, update, PO add-lines, PO edit-approved) must have a
  `cost_subgroup_id` under `cost_subject.subject_code='OH'`; PR lines force `deduct_stock=false` (no stock reservation).
- 🔴 **job_code vs cost code**: the live DB CHECK on `purchase_request/purchase_order.job_code` allows exactly
  MP, ME, MS, MF, MG, MH, FS, FP, FB, DE, RE, **G**. Asset/office types default to `G` (`DefaultAssetJobCode`,
  validated by `ValidateAssetJobCode`). `OH` is ONLY the `cost_subject.subject_code` for the cost-code rule — never a job_code.
  `JobTypes` in `job_type.go` wrongly lists `OH` (012) instead of `G`; left untouched for stock/cost (so they still accept `OH`,
  which the DB rejects, and reject `G`) — fix that list as a separate task. `GET /pr` `job_name` joins via
  `LEFT(job_code,1)`/`SUBSTRING(job_code FROM 2)` with LEFT JOINs, so it is null for `G` (row is kept).
- **IC bypass**: `/ic/pos/:poId/*` routes run `RequireICPO` → 400 Thai error for non-stock/cost POs before any
  write. IC PO lists/search options, return list, and cost-transactions filter `order_type IN ('stock','cost')`.
  `GoodsReceiptHandler.Receive` and the GRN PO search / `GET /po/receivable` also exclude the 3 types.
- **status_receive** stays `NOT_SENT` for the new types (`POST /po/:id/send` rejects them). PO approval is unchanged.
- **OH picker**: `GET /master/cost-code/full?scope=oh` (existing `ListFull` extended; active OH subgroups only,
  ordered by 4-level `cost_code`; fields `subgroup_id`, `subgroup_code`, `subgroup_name`, `cost_code`).
- `GET /pr` and `GET /po` accept `order_type` filter (validated against the 5 values); `GET /pr` now also returns `order_type`.

---

## 🧭 Session learnings (2026-10-01, cont'd) — cost receive/return use the receipt pool

- ⚠️ The 2026-09-21 note above is stale on this point: since commit `5e95b9f` a **cost PO receive**
  (`SubmitReceiveLines` → `icReceiveToProjectCost`) posts to `ic_project_receipt_pool` (`qty_received += n`)
  + `ic_project_receipt_pool_transaction` (`RECEIVE`), **not** `ic_project_cost_item`. `ic_project_cost_item`
  is credited only by a movement ISSUE/TRANSFER (pool `qty_issued += n`, `ISSUE_OUT`) or PR submit.
  Pool available balance = `qty_received - qty_issued`; CHECK `qty_issued <= qty_received`.
- `ic_project_receipt_pool_transaction.txn_type` CHECK now allows `RECEIVE`, `ISSUE_OUT`, `RETURN`
  (extended in pgAdmin, no migration file). The table has no qty_before/qty_after columns.
- **Cost return rule** (`icReturnFromProjectCost`, `ic.go`): lock pool then cost item (`FOR UPDATE`); deduct
  `min(return, pool available)` from the pool by lowering `qty_received` (`RETURN` row, negative qty, po_id/po_line_id);
  remainder from `ic_project_cost_item.qty_on_hand` (`ic_project_cost_item_transaction`, ref_type `PO`); if the sum
  is short → Thai 400 with both available qtys, nothing written. Pool is per project+mat+cost code, shared across POs.
  Known gap: `ListReturnLines`/`ListReturnPOs` still show `qty_received` as max returnable, which can exceed pool+cost-item.
  Stock-type return and all receive code are unchanged.

---

## 🧭 Session learnings (2026-10-01, cont'd) — save-time numbering for PR / PO / Memo

- **Helper**: `internal/handlers/doc_number.go` — `nextMonthlyNumber(ctx, tx, counterTable, now)` (UPSERT on the
  create tx; `counterTable` must be in the `monthlyCounterTables` whitelist), 
  `bangkokNow()` (Asia/Bangkok, fixed +07:00 fallback), `formatPRNo` (`PRYYYYMM-NNNN`), `formatPONo`
  (`PO-YYYYMM-NNNN`), `formatMemoNo` (`MEM-YYMM-NNNN`). Counter key is always `YYYYMM` of Bangkok time.
- **Where**: `PRHandler.createPRTx` (allocates right before the header INSERT, returns `(prID, prNo, err)`),
  `POHandler.createPOTx` (keeps the 20-attempt exists-check safety net), `MemoHandler.Create`.
  The counter row stays locked until commit, so same-type creates in a month serialize — keep long work
  out of these transactions' early part.
- **Client numbers ignored**: `CreatePRRequest.PRNo` (no longer `validate:"required"`) and `CreatePORequest.PONo`
  still bind but are never used; Update/Reopen/Submit never write `pr_no`/`po_no`.
- **Create responses**: PR `data:{id, pr_no}`; PO `data:{po_id, po_no, status, total_amount, vat_amount, net_amount[, approval_request_id]}`;
  Memo `data:` full memo (includes `id`, `memo_no`).
- **Removed (2026-10-01)**: `GET /pr/reserve-number`, `GET /po/reserve-number`, `GET /pr/next-number`, `GET /po/next-number`  (`ReservePRNumber`, `ReservePONumber`, `NextNumber`, `NextPONumber`) and the `peekMonthlyNumber` helper, along with `ReserveMemoNumber`. Frontend must not call them (404).
- Not changed (separate follow-up): `ic.go` / `ic_project_movement.go` still use their own inline `por_number_counter` UPSERT.

---

## 🧭 Session learnings (2026-10-19) — Major cost codes, project job shares, Memo job, Work Order changes, dev-vs-UAT drift

Docs-only pass: every fact below was checked against the current code in this repo, or is marked as not verified.
Schema changes are applied by hand in pgAdmin (no files under `migrations/`, standing policy). Env tags: **dev** / **UAT**.

### 1. `cost_subgroup.is_major` (applied on dev and UAT)
- `is_major boolean NOT NULL DEFAULT false` + `chk_cost_subgroup_major_not_head CHECK (NOT (is_major AND is_head))`.
- Hierarchy Major → Head (`is_head`, one per group) → normal rows; 7 Major rows on dev (`group_code '00'`, `subgroup_code '000'`: MP00000 … MH00000
  and the OH job one — count not re-queried). No parent column; relations derived by job/group. Only normal rows are selectable.
- API (`cost_code_handler.go`): `/master/cost-code/subgroups` and `/full` return `is_major` (and `is_head`) on every row; Major + Head are hidden by default,
  `include_head=true` returns both; pickers (`scope=oh`, IC movement picker) exclude both; document-side validation (`head_cost_code.go`) rejects Major like Head.
  `ListFull` returns `[]` not `null`. `/cost-code/list` and the export do **not** return `is_major` (export headers confirmed in code).
  Also exists (not in the original brief): `PATCH /master/cost-code/subgroups/:id/major` (`SetSubgroupMajor`, 409 if the job already has a Major or the subgroup is in use).
- OH display rule (omit the subject prefix → `G00000`): **implemented** via `costCodeSQL`/`costCodeMainSQL` in `cost_code_sql.go`, used in ~14 handler files;
  legacy `OH…` input still matches searches (`costCodeLegacySQL`). Not every query was audited. Never use the displayed code in WHERE filters on subject/job.

### 2. Project job shares (applied on **dev only — NOT on UAT**)
- Table `project_job_share` + deferred trigger `trg_project_job_share_total` (total ≤ 100 per project) — see database.md.
- Handlers (`project_job_share.go`, `project_handler.go`): `job_shares` on POST/PUT/GET `/master/projects`; `JobNeedsShare` (codes starting with "F", plus "G" and "OH", need no share);
  `GET /master/job-types` → `[{job_code, job_name, needs_share}]`; `needs_share` also on the IC project job-codes endpoint (`ic_project_movement.go`);
  `loadJobShares` returns a 500 error instead of `[]` on failure. Create/Update without `job_shares` → 400 when a selected job needs a share.
- Caveats: `"G"` is **rejected** by `validateJobCodes` for `project.job_codes` (`JobTypes` lists `OH`, not `G`; the PR/PO job list uses `G`; the Swagger text on
  project create still says "MP/ME/MS/MF/MG/MH/G" — stale). The Excel project import skips job-code validation (`enableImportExistenceChecks` is off) and writes **no** `job_shares`.
- Verification status: `TestJobNeedsShare` and `TestValidateJobShares` (`project_job_share_test.go`) pass (`go test` run 2026-10-19). Whether the end-to-end checks (a)–(f)
  were ever run against real requests is **not recorded anywhere I can see** → treat the handlers as **written, unit-tested, not verified with real requests**.
  The files are still uncommitted (untracked/modified in git status).

### 3. Memo `job_code` (applied on **dev only**)
`memo.job_code varchar(20) NULL`, no FK, no CHECK. `memo.go` reads it (List/Get) and writes it (Create/Update, `validateMemoJobCode`): a memo with a project must carry a `job_code`
from that project's `job_codes` (re-applied on every save of an editable memo); no project → must be empty. Not verified with real requests.

### 4. Work Order changes (applied on **dev only**)
- `work_order.project_name_text varchar(200) NULL`; `chk_wo_contract_type` allows LABOR_MATERIAL, LABOR_ONLY, RENTAL, SERVICE; `chk_wo_work_system` allows an array within P,E,S,MP,ME,MS,MF,MG,MH.
- 🔴 **dev `work_order.work_system` is an ARRAY; the UAT one is a single varchar with CHECK (P, E or S). UAT needs a separate migration design** — the new `work_order.go` will not work on UAT as-is.
- `contract_description` is `text` (database.md said varchar(30) — wrong, fixed); `project_code` is `varchar(20)` NULL with an FK.
- Handler rules (`work_order.go`): exactly one of `project_code` / `project_name_text`; `contract_type` validated against `woContractTypes`; `work_system` for new/edited documents accepts only
  M-prefixed codes present in `JobTypes`; `subcontractor_signed_name` is now in the INSERT and UPDATE column lists (it was missing — the schema-drift bug class from 2026-07-22 #2);
  `GET /work-order/wht-defaults` returns defaults LABOR_MATERIAL 3, LABOR_ONLY 3, RENTAL 5, SERVICE 3, allowed per-line rates 1/3/5 (1 is never a default). **Defaults pending accounting confirmation.**
- Open issue: re-saving an old WO whose `work_system` is `{P}` is rejected until an M code is chosen.

### 5. Project / numbering corrections
- `project.location_code` is varchar(500) (was documented as 20). `project_kind` (NEW|VO), `job_codes` (array), `vo_amount` are read/written by the code; `contract_amount`/`cost_amount` on `project`
  are not referenced by any Go code here and are unverified.
- `project_code` = `{year}-{customer_code}-{3-digit no}` (e.g. 2026-LMT-001). The handler uses **`project_code_year_counter`** (one number per Bangkok year, shared by all customers);
  `project_code_counter (code_year, cus_id, last_no)` is not used by any Go code here. Other tables newly indexed in database.md (columns only where verified): `project_responsible_person`,
  `doc_number_counter`, `pc_number_counter`, `ret_number_counter`, `ic_po_return_document`, `ic_po_return_line`, `payment_installment`, `petty_cash_attachment`, `wht_income_type`.

### 6. Menus — UNCONFIRMED
A SQL that renamed `MENU_PR` to "Office Service System (OF)", moved the three petty cash children under it and deactivated `MENU_PETTY_CASH` was run once and reverted; the final state was never confirmed.
**Do not record it as done — verify with a `SELECT` on `menus` first.** Also: `GET /menus` does not return `is_active` (`repository.MenuRow` has no such field).

### 7. Lessons
- **dev and UAT schemas differ** (example: `work_order.work_system`). Run `SELECT current_database();` before running any SQL; never assume which DB a pgAdmin window is connected to; keep a UAT to-do list.
- **UAT to-do (not yet applied)**: `project_job_share` + trigger, `project_cost_budget` + trigger (see cont'd entry below), `memo.job_code`, `work_order` changes (needs a design for `work_system`), and committing/pushing the pending code (the UAT repo is behind).
- The frontend repo is named **`erp-frontend`** (not `erp-web`).
- An error shown by the frontend's generic sanitizer hides the real message (see 2026-09-28 #2) — check the Network response or the API log.
- Old CLAUDE.md claims can be wrong — verify against the code (and `information_schema`) before trusting them. This pass found, e.g., a stale `project.location_code` width,
  a wrong `work_order.contract_description` type, and a counter table (`project_code_counter`) that the code does not use.
---

## 🧭 Session learnings (2026-10-19, cont'd) — cost-budget modal endpoint + `project_cost_budget`

### 1. `GET /po/:projectCode/cost-budget-detail` (`POHandler.CostBudgetDetail`, `po_cost_budget_detail.go`)
- Returns a flat ordered `rows` list with **`row_type` = `MAJOR | HEAD | ITEM`** (new key; all other keys unchanged). Order per job: MAJOR, then each group's HEAD followed by its ITEMs.
- **ITEM** = `NOT is_head AND NOT is_major` subgroups that have a PO line in the project (POs not DRAFT/REJECTED/CANCELLED/deleted, line not CANCELLED) **or** a `project_cost_budget` row.
  `budget` = LEFT JOIN `project_cost_budget` on `(project_id, cost_subgroup_id)`, no row ⇒ 0. `pu_cost` = `SUM(qty_ordered * unit_price)` (unchanged).
  **`ac_cost` is still a 0 placeholder** (`// TODO: ac_cost definition not confirmed yet`), so `ac_bal = budget`.
- **HEAD** = sum of its group's ITEM rows; **MAJOR = sum of ALL ITEM rows in its job** (not literally the sum of HEAD rows); both computed in Go, never stored. A roll-up row appears only when it has ≥ 1 ITEM under it.
  **`totals` = sum of ITEM rows only.** Codes are displayed via `costCodeSQL`; filters/joins use ids only.
- Drill-down `/po/:projectCode/cost-budget-detail/:subgroupId/purchases` is unchanged — the frontend should offer it on ITEM rows only.
- The older `GET /po/cost-budget?project_code=` (`POHandler.CostBudget`, `po.go`) is a different, still-hardcoded `Budget = 0` endpoint (APPROVED POs only, real Ac.Cost) and was NOT changed.

### 2. Known gaps (found while verifying)
- **Head-less groups.** Query on dev (2026-10-19) found 10 `cost_group`s without an `is_head` row: seven are the Major groups (`group_code '00'`, 0 ITEMs — M/E, M/F, M/G, M/H, M/P, M/S, OH/G),
  and three are real groups with ITEMs: **M / job E / group 18 (4 ITEMs), M / job E / group 20 (2 ITEMs), OH / job G / group 600 (2 ITEMs)**. Their ITEMs show with **no HEAD row**, and MAJOR still counts them —
  so for those jobs `MAJOR ≠ SUM(HEAD)` once they carry budget/PO cost. Fix the master data (add a Head) or accept it; the endpoint deliberately defines MAJOR as the ITEM sum so it always matches the grand total.
- **PO lines on Head/Major subgroups drop out** of both the rows and the totals (ITEM-only). Dev had none at verification time (the only project with PO lines, `2026-XXX-004`, had `on_head = on_major = 0`).
- Only one job (MP) on one project was exercised end to end.

### 3. `rejectIfHasBudget` guards (`cost_code_handler.go`)
`SetSubgroupHead` (`PATCH .../subgroups/:id/head`) and `SetSubgroupMajor` (`.../major`) call `rejectIfHasBudget` **before** any UPDATE when turning Head / Major **on**; if the subgroup has any `project_cost_budget` row → 409
`Cost Code นี้มีงบประมาณที่กำหนดไว้แล้ว (N โครงการ) จึงไม่สามารถกำหนดเป็น Head/Major ได้ กรุณาลบงบประมาณก่อน`. A count failure → plain-Thai 500. Turning Head/Major **off** is not guarded.
The DB trigger `trg_project_cost_budget_item_only` guards the opposite direction (budget insert on a Head/Major subgroup). **No endpoint writes budgets yet.**

### 4. Verification note — the test wrote to the live dev DB
The check used a temporary Go test (since deleted) that inserted 6 rows into `project_cost_budget` on project `2026-XXX-004` (marker `created_by = 999999`) in the **live dev DB**, called the real handlers, and deleted them.
The first run's cleanup failed (pool closed before `t.Cleanup`), leaving the 6 rows; they were removed on the rerun and `SELECT count(*) FROM project_cost_budget` returned 0. Lesson: register `pool.Close` via `t.Cleanup` *first* so it runs last,
and prefer a rolled-back transaction or a throwaway DB over committed test rows. Swagger (`docs/`) has **not** been regenerated for the new `row_type` / description text — `swag init` still pending.

### 5. UAT to-do — `project_cost_budget` is **NOT applied on UAT**
Add to the UAT list in "Session learnings (2026-10-19) #7": `project_cost_budget` table + UNIQUE + index + trigger function + trigger `trg_project_cost_budget_item_only`, and the code above (`CostBudgetDetail`, `rejectIfHasBudget`).
Without the table, `CostBudgetDetail` and the Head/Major toggles would 500 on UAT (they query it).

---

## 🧭 Session learnings (2026-10-19, cont'd) — Work Order: lines optional on DRAFT, submit needs a line, `/lines` DRAFT-only

### 1. What changed (`internal/handlers/work_order.go`, no schema change)
- **Create** (`POST /work-order`): `lines` may be omitted or `[]` → DRAFT with all header totals 0. `contract_amount > 0` and the non-empty `cost_code` check on each present line are kept.
- **Update** (`PUT /:id`, DRAFT only): `woBodyHasLines` inspects the raw body. `lines` **omitted/null** → lines and header totals (and the flags `use_discount`/`discount_type`/`use_vat`/`use_wht`, kept via `COALESCE`) stay as stored; header fields still update.
  `lines` **present, even `[]`** → DELETE + INSERT and totals recomputed via `calcWorkOrderLines` (`[]` → 0 lines, totals 0).
- **Submit needs ≥ 1 line** in both paths — `POST /:id/submit` and `PUT /:id` with `status: PENDING_APPROVAL` — via `requireWOLinesForSubmit` (counts DB lines when the request omitted `lines`). Plain Thai 400
  `กรุณาเพิ่มรายการอย่างน้อย 1 รายการก่อนส่งขออนุมัติ`; a failing count query gives a plain Thai 500, never a raw DB error.
- **`PUT /:id/lines`** is now **DRAFT only** (`SELECT status … FOR UPDATE` in its tx; same message as `PUT /:id`, 404 if missing). It keeps its "at least 1 line" rule and already recomputed the header totals in the same transaction.
- Status rules per WO route: `PUT /:id` DRAFT; `PUT /:id/lines` DRAFT; `POST /:id/submit` DRAFT or REJECTED; approve/reject (`PUT /approval/WO/:id/…`) are driven by a PENDING `approval_request`, not `work_order.status`.
- Verified with real handler calls on dev (create w/o lines → DRAFT totals 0; omitted lines keep lines+totals; present lines replace+recompute; submit w/o lines → 400 on both paths; `/lines` on PENDING_APPROVAL → 400). The throwaway test rows were deleted; dev counts matched baseline (work_order 1, work_order_line 1, status_log 2, WO approval_request 0).
- Swagger `@Description` text for `Create`, `Update`, `UpdateLines`, `Submit` was updated to match; **`swag init` has not been run**, so `docs/` is stale.

### 2. Unchanged behavior worth knowing (not fixed)
- **`PUT /:id` overwrites omitted header fields with blanks/defaults.** The UPDATE writes every header column from the request (e.g. an omitted `remarks` becomes NULL/empty; the verification run showed `remarks` going back to `""`). Only the totals/flags are protected when `lines` is omitted. The frontend must always send the full header.
- **`POST /:woId/payment-conditions` has no status check** — it only verifies the work order exists, so installments/retentions/penalties can be rewritten on a PENDING_APPROVAL, APPROVED or other non-DRAFT work order. No sum check against `contract_amount` either, and `contract_amount` is never compared with the line totals anywhere.
- Submit does not validate payment-conditions totals.

### 3. Numbering gap from verification
The verification created two throwaway work orders on the dev DB, consuming `wo_seq` numbers **WO-2026-000006 and WO-2026-000007** (identity ids 11 and 12). The rows were deleted but sequences do not roll back — expect those numbers missing from dev. Same lesson as before: committed test rows on a shared DB leave sequence gaps.

### 4. UAT to-do
This change ships **together with the pending Work Order code** (the `work_order.go` changes from 2026-10-19 #4: `project_name_text`, contract types, M-prefixed `work_system`, `subcontractor_signed_name`, `wht-defaults`). It is **NOT applied on UAT**, and the UAT `work_order.work_system` is still a single varchar (CHECK P/E/S) while dev is an array — so the code must not be deployed to UAT before the `work_system` migration design is done.

---

## 🧭 Session learnings (2026-10-20) — project job-share validation relaxed + owner lock by usage

### 1. Job shares no longer block saving (`project_job_share.go`)
- `validateJobShares` no longer requires a percent for needs-share jobs and no longer caps the total. A missing / `null` / `""` / `0` / negative `share_percent` keeps the job in `job_codes` and writes **no** `project_job_share` row (table CHECK needs `share_percent > 0`). `ProjectJobShareInput.UnmarshalJSON` (models.go) makes `""`/`null` bind instead of failing as "invalid request body".
- Still enforced: `validateJobCodes`, job code in project's `job_codes`, no duplicates, no share on exempt jobs (F*, G, OH), max 2 decimals. Replace-on-save in the same tx is unchanged.
- DB guards are untouched (CHECK `share_percent > 0 AND <= 100`, deferred trigger `trg_project_job_share_total` = `RAISE EXCEPTION`, SQLSTATE P0001 at COMMIT). `jobShareDBError` maps both to a plain Thai 400 in Create/Update (`สัดส่วนรวมต้องไม่เกิน 100% (ขณะนี้รวม N%)` / `สัดส่วนของแต่ละงานต้องไม่เกิน 100%`) — before this, a total > 100 surfaced as the generic Thai 500.

### 2. Owner change is locked once the project_code is used (`project_usage.go`, `ProjectHandler.Update`)
- Owner fields = `customer_id`, `owner_id`, `project_owner_name` (`owner_name` column). Before: all three were written verbatim, so any change was accepted — and an **omitted** field was written as NULL (the frontend never sends `owner_id` and omits `customer_id` when locked, so edits were wiping them). Now: omitted = keep current; a sent value that differs (NULL == '') is an owner change.
- `projectUsage(ctx, q, codes)` (works on pool or tx): one `UNION` query over `projectUsageSources` (PR, PO, WO, Memo, Requisition, Borrow, Petty Cash header+line, IC movement + `ic_project_movement_line.to_project_code`, IC receipt pool + cost item, `project_stock`, `stock_transfer` from/to). Setup tables (`project_cost_budget`, `project_job_share`, `project_responsible_person`) are NOT counted. Any row counts, even a cancelled/draft document. Add new project-referencing tables to that list.
- `GET /master/projects` (one query per page) and `/:id` (and Create/Update responses) return `in_use` + `in_use_by` (Thai names). On a lookup error the read path logs and returns `in_use=false`; the Update guard fails closed (500).
- `PUT` with an owner change on an in-use project → 409 `ไม่สามารถเปลี่ยนเจ้าของโครงการได้ เนื่องจากรหัสโครงการนี้ถูกใช้งานแล้วใน: <list>`; the check runs after `SELECT … FOR UPDATE` on the project row, in the UPDATE's transaction (a document inserted concurrently by another tx is not blocked). Other fields are never blocked.
- Excel import only INSERTs and skips an existing `project_code` ("already exists"), so it cannot change an owner — no guard needed.
- Verified on dev with real requests (project created and deleted): unused → owner change 200; in use (memo) → 409; same owner + rename 200; omitted `customer_id` keeps it; needs-share job without shares 200 (was 400); shares 60+60 → 400 Thai; one share 150 → 400 Thai; `""`/`null`/`0` percent → 200, no row.
- Side effect: the test consumed `2026-WDT-012` (yearly counter is now 12, so that number is a permanent gap on dev).

### 3. (2026-10-20, cont'd) Owner change also re-codes the project_code (`ProjectHandler.Update`)
- When `customer_id` changes on an **unused** project, `project_code` becomes `{year}-{new customer_code}-{same NNN}` via `recodeProjectCode` (regex `^(\d{4})-(.*)-(\d+)$`, greedy middle). No new number is taken; `project_code_year_counter` is untouched. Runs in the UPDATE transaction after `SELECT … FOR UPDATE` on the project row and the `projectUsage` check (in use → the same 409 as the owner lock, code unchanged).
- Code already held by another project → 409 `รหัสโครงการ <code> ซ้ำกับโครงการอื่น`, nothing changed (the UNIQUE violation 23505 maps to the same message). A legacy code that does not match the pattern, or a new customer with an empty `customer_code`, keeps the code and still saves the owner (logged: `code … kept on owner change`) — report these to the user when seen. A `project_code` in the PUT body is always ignored; the response returns the saved code. `owner_id` / `project_owner_name` changes do not touch the code.
- Completeness (dev, 2026-10-20): every column named `*project_code*` in `public` is in `projectUsageSources` — nothing missing. FKs on `project(project_code)` all have `ON UPDATE NO ACTION` (`confupdtype='a'`): purchase_order, requisition, petty_cash_requisition(+_line), ic_project_movement, ic_project_movement_line.to_project_code, ic_project_receipt_pool. **No FK** (usage check is the only guard, and a concurrent insert is not serialised by the project row lock): memo, borrow, work_order, purchase_request, ic_project_cost_item, project_stock, stock_transfer (from/to). A 23503 from the UPDATE ("update or delete on table…") is mapped to a Thai 409 as a backstop. Any new table that stores `project_code` must be added to `projectUsageSources`.
- The old pre-check in `Update` (counts of PO/requisition/petty cash when `req.ProjectCode != current`) was dead code and was removed. Only `Update` changes an existing project's owner; Excel import only INSERTs (existing code → row skipped) and `SoftDelete` touches status only.
- Verified on dev with real requests (rows deleted): WDT→NFS gave `2026-WDT-013`→`2026-NFS-013`, counter unchanged; back to WDT restored the original; rename-only and `project_code` in the body left the code alone; collision → 409; in use (memo) → 409; legacy code kept. Dev now has a permanent gap at `2026-*-013` (counter = 13).


### 4. (2026-10-20, cont'd) Project Excel import + template aligned with Create (`project_import.go`, `ImportTemplate`)
- **Template columns** (sheet "Project"): `project_name | customer_code | Project location_code | start_date | end_date | budget_amount | job Code`. Removed: `project_code`, `consultant_name`, `consultant_phone`, `responsible_person_name`. Sample rows use the first two active customers' real `customer_code` (queried at download time); the hidden "Lookup" sheet comes from `JobTypes` (`projectJobTypeOptions` → `writeLookupSheet`, already so before); dropdown is on `G2:G1000`, comment on `G1`.
- **Import maps columns by header text** (`projectImportHeaderKeys`, case/space/`_`/`-`/`*`-insensitive); unknown/legacy columns (incl. `project_code`, consultant_*, responsible_person_name) are ignored and never written — before this pass the old code read by index, REQUIRED `project_code` and inserted the file's value, and was per-row partial-success with all existence checks switched off (`enableImportExistenceChecks=false`, removed). Missing `project_name`/`customer_code` header → 400 Thai.
- **Two passes, all-or-nothing.** Pass 1 (no writes, no counter): per-row checks (name required, dates `YYYY-MM-DD` or `DD/MM/YYYY`, budget numeric ≥ 0, each job code in `validJobCodes`), then ONE customer query `upper(btrim(customer_code)) = ANY($1)` (cell normalised: all whitespace/NBSP/zero-width removed, upper-cased — matching is case-insensitive; Create looks customers up by `cus_id`, so there was no precedent). Empty/unknown → `แถว N: ไม่พบรหัสลูกค้า XXX`; `is_active=false` → `แถว N: รหัสลูกค้า XXX ถูกปิดใช้งาน`; bad job code → `แถว N: ไม่พบประเภทงาน XX`. Any error → HTTP **400** `{success:false, error:"…first 10 messages…", data:{imported:0, failed:N, errors:[{row, reason:"แถว N: …"}]}}`, nothing created. Pass 2: one transaction, `nextProjectCode` (shared with `Create`, uses the customer's STORED code) + INSERT per row in a savepoint (retry on 23505); any failure rolls back everything including `project_code_year_counter`. Writes `job_codes` only (normalised: upper, trimmed, deduped, order kept; separators `, / ; space`) — no `job_shares`, no consultant/responsible fields. Success: `{success:true, count:N, data:{rows:[{row,id,project_code}]}}` (`count` is what the frontend toast reads).
- **JobTypes facts**: DE and RE exist; `OH` exists, **`G` does not** (so `G` in a project's job Code is rejected as `ไม่พบประเภทงาน G` — same as POST /master/projects, see the 2026-10-19 note).
- **Frontend (separate task)**: `ProjectListPage.tsx` also parses the xlsx client-side for its preview table (old 11-column layout/`project_code`) and shows only `data.error`/`data.message` on failure — it needs the new column set, and could render `data.errors[]`. api.ts's sanitizer only rewrites raw-DB-looking text, so the plain Thai messages reach the user.
- **Verified on dev** (rows deleted, counter 13 → 13 restored): template download; clean 2-row file → `2026-WDT-014/015`, `{MP,ME}` / `{MS}`, 0 `project_job_share` rows; unknown customer in row 3 of 3 → 400, nothing created, counter unchanged; inactive customer → "ถูกปิดใช้งาน" (restored); `" wdt "` and `"w dt"` match; invalid job code / blank name / bad date / bad budget / blank customer reported together; old 11-column file works, its `project_code` ignored.

### 5. (2026-10-20, cont'd) Project import: "job Code" is free text — supersedes the job-code parts of #4
- The **job Code** column has **no validation** (import no longer checks `validJobCodes`/`JobTypes`; `G`, `XX`, anything is accepted). `parseImportJobCodes`: split on `,` only, trim, drop empty values, upper-case, dedupe keeping order; empty cell → NULL `job_codes`. Verified `"xx, mp ,ME"` → `{XX,MP,ME}`. Never writes `project_job_share`.
- **Template** now has a single sheet "Project": no dropdown/data validation on `G`, and the hidden "Lookup" sheet was removed (it existed only to feed that dropdown in this workbook; other templates build their own Lookup). Header comment on `G1`: `พิมพ์ได้หลายค่า คั่นด้วยจุลภาค เช่น MP,ME,MS`.
- Consequence to remember: imported projects can carry job codes outside `JobTypes`, which `validateJobCodes` would reject if the project is later saved through `PUT /master/projects/:id` (the form re-validates `job_codes`). Everything else in #4 (header mapping, two passes, customer checks, shared `nextProjectCode`, all-or-nothing) is unchanged.
- Verified on dev: template has 0 data validations and no Lookup sheet; 2-row file → consecutive codes, `{MP,ME}`/`{MS}`, 0 share rows; unknown customer in row 3 of 3 → 400, counter unchanged; inactive customer → "ถูกปิดใช้งาน"; `" wdt "` matches (case-insensitive, NBSP stripped); old 11-column file works with `project_code` ignored. Counter restored (15 → 15).

### 6. (2026-10-20, cont'd) Project import: start_date / end_date accept real Excel dates + year-first text only
- **Before**: every cell came through `GetRows` (display-formatted text) and was parsed with layouts `YYYY-MM-DD`, `YYYY/MM/DD`, `DD/MM/YYYY`, `D/M/YYYY`, `DD-MM-YYYY`, `D-M-YYYY` — a real date cell arrived as e.g. `01-02-26` and was ambiguous/garbled. No `end >= start` rule existed (still none — an end before the start is accepted; only the project list/edit form could add one). There is no project export endpoint, so nothing to change there.
- **Now** (`project_import.go`, `importDateCell`): the two date cells are read raw with `GetCellValue(..., RawCellValue)`; the cell type decides — a numeric cell is an Excel serial (`GetWorkbookProps().Date1904` honoured; `ExcelDateToTime(floor(serial))`, calendar fields taken directly, no time zone → never off by a day); a string cell is text. Text accepted: `YYYY-MM-DD` / `YYYY/MM/DD` (one-digit month/day ok, spaces/NBSP/zero-width trimmed). Rejected: `01/02/2026`, `1-2-2026`, `20260101`, text with a time, impossible days (`2026-02-30`), years < 1900 or > 2400 (e.g. Buddhist `2569`). Empty cell = NULL. Error (collected with the other pass-1 errors): `แถว N: วันที่เริ่มต้นไม่ถูกต้อง (ใช้รูปแบบ 2026-01-01 หรือ 2026/01/01)` / `…วันที่สิ้นสุด…`. Stored as `YYYY-MM-DD` string into the `date` column, same as Create.
- **Template**: columns D:E have the Text number format (`@`) so Excel does not convert what is typed; header comments on `D1`/`E1` say `รูปแบบ 2026-01-01 หรือ 2026/01/01`; still no dropdown/data validation.
- **Verified on dev** (rows deleted, counter 17 → 17): real date cells in `yyyy-mm-dd`, `dd/mm/yyyy`, `mm-dd-yy` formats and in a 1904-system workbook all saved the displayed date exactly; text `2026-01-01`/`2026/01/01`/`2026/1/1`/padded+NBSP accepted; `01/02/2026`, `1-2-2026`, `2569-01-01`, `1899-12-31`, `2026-02-30` → Thai row errors, nothing created, counter unchanged; empty → NULL; end before start → accepted.

---

## 🧭 Session learnings (2026-10-20, cont'd) — project-first Stock page (`/stock/by-project`)

- New `stock_by_project.go` (`StockByProjectHandler`), routes under `/stock` (JWT only, like `/stock/items` and `/ic`; the menu-35 permission is enforced by the frontend): `GET /stock/by-project` (projects with stock: warehouse projects + projects with any `ic_project_cost_item` row; `search` on code/name/customer, `include_inactive`, `page`, `page_size`; fields `is_warehouse_project`, `warehouse_code/name`, `source`, `item_count`, `total_qty` — qty > 0 only), `GET /stock/by-project/:projectCode/balance` (`search`, `only_with_stock` default true, `job_code` for PROJECT, paging), `GET /stock/by-project/:projectCode/transactions`.
- Every body carries `source` = `WAREHOUSE` | `PROJECT` — the two systems are never UNIONed. WAREHOUSE reads `stock_item` WHERE `warehouse_code` = the project's warehouse (never the whole table; empty → `no_stock: true`) and `stock_transaction`; PROJECT reads `ic_project_cost_item` / `ic_project_cost_item_transaction`.
- **For this page only** a warehouse project = `COALESCE(linked_warehouse_code, warehouse_code)`; IC code still decides with `linked_warehouse_code` alone (`linkedWarehouseCode`) — untouched.
- The cost-transaction query was extracted to the shared `queryProjectCostTransactions` (used by `GET /ic/projects/:projectCode/cost-transactions` and the new endpoint).
- Data caveat on dev: all 7,134 `stock_item` rows have `warehouse_code='WH01'` (not a real `warehouse` row), so every warehouse project shows an empty stock until `stock_item.warehouse_code` is corrected in pgAdmin to HO/FAC-S/FAC-P/BO. `ic_project_cost_item`, its transactions and `stock_transaction` are empty on dev.

---

## 🧭 Session learnings (2026-10-25) — WO 8.1/8.2, contractor work log (บันทึกงานของผู้รับเหมาตามใบสั่งจ้าง) tab 1 + tab 2 [Backend/SQL]

> Verified: `go build ./...` ผ่าน; SQL ของ create/get ทุกตัวรันใน transaction ที่ rollback บน dev DB; migrations 017–021 รันบน dev (localhost) แล้ว.
> **ยังไม่ได้เรียก HTTP endpoint จริง** (ต้อง restart backend ก่อน) — dev เครื่องอื่น / UAT ต้องรัน 017–021 เอง.

1. **WO 8.1 / 8.2** (`017_wo_penalty_warranty_note.sql`): `work_order.has_penalty boolean NOT NULL DEFAULT false` (เบี้ยปรับ มี/ไม่มี,
   อัตรา 1.00%/วัน เป็นข้อความคงที่ ไม่เก็บ) + `warranty_note text` (ประกันผลงาน 1 ปี). `penalty_pct_per_day` / `warranty_years` ยังอยู่ ไม่ได้ลบ.
   `work_order.go`: Create/Update (`has_penalty` = `COALESCE($,false)` ตอน create / `COALESCE($,has_penalty)` ตอน update, `warranty_note` ตรง ๆ),
   `workOrderSelectCols` + `scanWorkOrder` (ต่อท้ายสุด), `models.WorkOrder` / `CreateWorkOrderRequest` (`HasPenalty`, `WarrantyNote`).
   `work_order.go` เป็น CRLF — ตอนแก้ด้วยสคริปต์ให้ normalize `\r\n` ก่อนแล้วค่อยแปลงกลับ.
2. **เมนู** (`018`, `019`): `MENU_WO_CONTRACTOR_LOG` ใต้ `MENU_PO` ลำดับ 9 ก่อน Budget Cost. ไม่มี grant ใน SQL — ให้สิทธิ์ผ่าน permission matrix
   (สิทธิ์จริงของ MENU_PO_* อยู่ใน `dept_menu_permissions` + `user_menu_permissions`; `role_menu_permissions` ของเมนู PO ว่าง). `MENU_WO` (id 51) ปิดอยู่.
3. **Tab 1 ข้อมูลเอกสาร** (`020`, `wo_contractor_log.go`, route group `/wo-contractor-log` ใน `routes.go` หลัง `/work-order`): `POST /`, `GET /:id`, `PUT /:id`.
   ตาราง `wo_contractor_log` (wo_id, project_code=PJ) + `wo_contractor_log_term` (CONTRACT/ADVANCE/RETENTION: percent/amount/accumulate/balance กรอกเอง, replace-all ตอน PUT).
   `GET /:id` live-join `work_order` + `project` + `supplier` (ผู้รับจ้าง, โครงการ, ลักษณะสัญญา, `credit_term_days` = เลขตัวแรกของ `supplier.payment_terms` เช่น "30  วัน").
4. **Tab 2 ประเภทรับวางบิล** (`021`, `wo_contractor_log_bill.go`): `GET /:id/bills`, `POST /:id/bills`, `GET /bills/:billId`, `PUT /bills/:billId` (แทนที่ lines + invoices ทั้งหมด).
   `bill_type` ADV|PROGRESS|RETENTION, `status` DRAFT|SAVED (ปุ่ม DRAFT/SAVE ในสเก็ตช์). ตาราง `_bill`, `_bill_line` (7 บรรทัด), `_bill_invoice`.
   **`subtotal` และ `net_amount` คำนวณใหม่ฝั่ง backend เสมอ** (`calcWOBillTotals`): subtotal = ADV + PROGRESS − ADV_DEDUCT + VAT; net = subtotal − RETENTION − WHT − OTHER —
   ค่าที่ client ส่งมาสำหรับสองตัวนี้ถูกเมิน. ตรวจกับตัวอย่างสเก็ตช์: 5,000,000 −500,000 +315,000 = 4,815,000; −250,000 −135,000 = 4,430,000 ✓.
   ฐานคำนวณฝั่ง frontend: VAT/WHT = (ADV+PROGRESS − ADV_DEDUCT) × %, ADV_DEDUCT/RETENTION = (ADV+PROGRESS) × % (เดาจากตัวเลขในสเก็ตช์ ไม่ได้ยืนยันกับผู้ใช้).
5. **Gotchas**: `round2` / `derefStr` มีอยู่แล้วใน package `handlers` (`finance_installments.go`, `user_signature.go`) — ใช้ซ้ำ ห้ามประกาศใหม่ (build จะ fail "redeclared").
   Static route `/bills/:billId` ลงทะเบียนก่อน `/:id/bills`/`/:id`. ยังไม่มี list endpoint ของ `wo_contractor_log` เอง (หน้ารายการยังไม่ได้ทำ).
6. **ยังไม่ทำ / เปิดอยู่**: Accumulate/Balance ใน tab 1 ยังกรอกเอง ไม่ได้รวมจาก bill; PRINT ยังไม่มี; AP Voucher No. ยังไม่จำกัดสิทธิ์เฉพาะบัญชี;
   ไม่ล็อกการแก้ bill เมื่อ SAVED; ความหมายของ RETENTION bill ยังไม่ได้ออกแบบ (ใช้ฟอร์มเดียวกับ PROGRESS โดยกรอกยอดเอง).
7. **`migrations/` ไม่ได้สร้าง DB dev ได้ครบ (ตรวจ 2026-10-25)**: dev มี 117 ตาราง แต่ `migrations/` + `scratch_sql/` มี `CREATE TABLE` แค่ 53 —
   อีก 65 ตาราง (เช่น `work_order*`, `menus`, `stock_item`, `requisition*`, `ic_project_*`, `*_number_counter`, `role/user/dept_menu_permissions`) ถูกสร้างด้วยมือ/จาก dump
   และไม่มีไฟล์ migration; ไม่มีตารางติดตามเวอร์ชัน (`schema_migrations`) และ `make migrate` รันแค่ `001_master_ddl.sql`. ห้ามถือว่าการรัน `migrations/*.sql` ตามลำดับจะได้ schema เท่า dev.
   Snapshot schema (ไม่มีข้อมูล) ของ dev: `schema_snapshots/dev_schema_2026-10-25.sql` (`pg_dump --schema-only --no-owner --no-privileges`, PG 18 ที่ `C:\Program Files\PostgreSQL\18\bin`;
   เครื่องนี้ไม่มี `psql` ใน PATH). Snapshot **ไม่รวม data** — ข้อมูลอ้างอิงที่ต้องย้ายแยก เช่น `menus`, `*_menu_permissions`, `approval_config`/`approval_doc_types`, `job_types`.
8. **Migration runner + ประวัติ (2026-10-25)**: `cmd/migrate/main.go` รันไฟล์ใน `migrations/` ตามชื่อ และบันทึกลงตาราง `schema_migrations(version, applied_at, baseline)` — ไฟล์เดิมไม่รันซ้ำ.
   Dry run เป็นค่าเริ่มต้น (แสดง DB ปลายทางแบบไม่มี credential + ไฟล์ที่ค้างอยู่); เขียนจริงต้องใส่ `-yes`; DB ที่มีตารางแล้วแต่ยังไม่มีประวัติต้องใช้ `-baseline N` (บันทึกว่าไฟล์ ≤ N มีอยู่แล้วโดยไม่รัน)
   — กันการรัน `000_base_schema.sql` ซ้ำ. dev (localhost) ทำ `-baseline 21 -yes` แล้ว: บันทึก 000–021 (22 ไฟล์, `baseline=true`). ไฟล์ใหม่ต้องตั้งชื่อ `NNN_name.sql` ต่อจาก 021 และเขียนให้รันซ้ำได้ (`IF NOT EXISTS`).
   `make migrate` = dry run, `make migrate ARGS=-yes` = apply. **UAT/prod ยังไม่มีตาราง `schema_migrations`** — ก่อนใช้ต้องรู้ว่าไฟล์ไหนอยู่ใน DB นั้นแล้ว แล้วเลือก `-baseline N` ให้ตรง (อย่าเดา).
9. **Rehearsal diff dev ↔ UAT (2026-10-25)** — วิธีเช็คว่า schema เท่ากันจริง: สร้าง DB ชั่วคราว 2 ตัวบน dev machine (`rehearsal_uat` = โหลด `uat_schema_2026-10-25.sql` แล้วรัน `go run ./cmd/migrate -baseline 16 -yes`;
   `rehearsal_dev22` = โหลด `dev_schema_2026-10-25.sql` + 022), `pg_dump --schema-only --no-owner --no-privileges` ด้วย pg_dump ตัวเดียวกัน, ตัดบรรทัดคอมเมนต์/`\restrict`, แล้ว `diff` ข้อความ.
   **การเทียบด้วย regex (ข้อ 7 / `diff_dev_vs_uat_2026-10-25.txt`) พลาด CHECK constraint** — diff ข้อความเต็มเจอเพิ่ม 3 จุดจริงที่ UAT นำ dev: `purchase_order_order_type_check` / `purchase_request_order_type_check`
   (UAT รับ `office_equipment`, `asset_equipment`, `asset_tool` เพิ่ม) และ `chk_wol_wht_rate` → `023_align_dev_checks_with_uat.sql`. **ยังเปิดอยู่**: `chk_ic_po_receive_scores` (score 1–5) มีใน dev แต่ UAT ไม่มี — ยังไม่ตัดสินว่าเอาไว้ที่ไหน.
   ความต่างที่ไม่ต้องแก้ (noise): ลำดับคอลัมน์ใน `purchase_order`/`work_order*`, FK `cost_*` เป็น `NOT VALID` บน dev, ชื่อ NOT NULL constraint, รูปแบบข้อความ CHECK (PG16 vs 18 deparse), `stock_transfer*.id` identity (UAT) vs sequence default (dev), `COMMENT ON work_order_cost_code`, ตาราง `schema_migrations`.
   `-baseline N -yes` **รันไฟล์ที่เลขมากกว่า N ต่อให้ในคำสั่งเดียวกัน** (ไม่ต้องรันแยก 2 รอบ).
10. **dev อัปเดตแล้ว (2026-10-25)**: รัน `022` + `023` บน dev (localhost) แล้ว — `schema_migrations` มี 24 ไฟล์ (000–016 baseline, 017–023 applied). Snapshot ใหม่: `schema_snapshots/dev_schema_2026-10-25_post023.sql`.
    ซ้อมซ้ำ: `rehearsal_uat2` (โหลด UAT dump + `-baseline 16 -yes` → รัน 017–023) เทียบกับ dev จริงด้วย text diff + ตัวช่วย normalize ชนิด cast/วงเล็บ/ลำดับ: **CHECK `order_type` ×2 และ `chk_wol_wht_rate` ตรงกันแล้ว**;
    ที่ยังต่างจริงเหลือ **`chk_ic_po_receive_scores`** (dev มี / UAT ไม่มี — รอตัดสินใจ); ที่เหลือเป็น noise (ลำดับคอลัมน์ `purchase_order`/`work_order*`, `stock_transfer*.id` identity vs sequence, FK `cost_*` `NOT VALID` บน dev, ตัวคั่น `\restrict`).
    DB ซ้อมบนเครื่อง dev: `rehearsal_uat`, `rehearsal_dev22`, `rehearsal_uat2` (ลบได้). ยังไม่ได้ซ้อมกับ **ข้อมูลจริง** ของ UAT (018/019 แตะข้อมูลเมนู) — ต้องมี `pg_dump -Fc` ของ UAT.
11. **Scope ที่ผู้ใช้กำหนด (2026-10-25)**: UAT กับ dev ต้องเหมือนกันเฉพาะ (ก) **schema/constraint/index/อื่น ๆ ทุกอย่าง** และ (ข) **ข้อมูลตาราง `menus`** — ข้อมูลอื่น (ผู้ใช้, โปรเจกต์, เอกสาร, สิทธิ์) ไม่ต้องเหมือน.
    ข้อมูล dev ↔ UAT **ไม่ตรงกันที่ระดับ id** (เช่น `menus.id` เดียวกันเป็นคนละเมนู, `cost_group`/`material_code` อ้าง id คนละชุด) → เทียบ/ซิงก์ **ด้วยรหัสธุรกิจเสมอ** (`menu_code`, `role_code`, `username`, `mat_code`) ไม่ใช้ id.
    ปิดช่องว่างทั้งหมดด้วย `024_schema_consistency_dev_uat.sql` (เพิ่ม `chk_ic_po_receive_scores` ให้ UAT — API เช็ค 1–5 อยู่แล้ว UAT ไม่มีแถวที่ผิด; VALIDATE FK `cost_*` บน dev; แปลง `stock_transfer*.id` เป็น identity บน dev; COMMENT บน `work_order_cost_code`)
    และ `025_sync_menus_dev_uat.sql` (MENU_FINANCE sort 7, MENU_WO ปิดใช้งาน + ชื่อ "(WO)", เพิ่ม `MENU_WH_REQUISITION_APPROVAL` ใต้ `MENU_STOCK`; ร่วมกับ 018/019 ที่เพิ่ม `MENU_WO_CONTRACTOR_LOG` และสลับลำดับ Budget Cost). ทั้งสองไฟล์ idempotent รันได้ทั้ง dev และ UAT (no-op ในที่ที่ตรงแล้ว); **ไม่สร้าง permission rows** ของเมนูใหม่ — ให้สิทธิ์ใน permission matrix.
    ซ้อมแล้วบนสำเนา UAT **ที่มีข้อมูลจริง** (`cmp_uat_full` = ERP_UAT_25_10 data + schema → `-baseline 16 -yes` รัน 017–025 ผ่านหมด): เทียบกับ dev หลังรัน — `menus` 61 = 61 แถว 0 ความต่าง (เทียบด้วย menu_code: ชื่อ/path/icon/parent/sort/active),
    schema ต่างเหลือเฉพาะ **ลำดับคอลัมน์** ใน `petty_cash_requisition_line` และ `stock_transfer` (ไม่มีผลต่อการทำงาน; แก้ต้อง rebuild ตาราง จึงไม่ทำ). dev รัน 024–025 แล้ว (`schema_migrations` = 26 ไฟล์).
12. **`/master/stock` ว่างสำหรับโครงการคลัง — แก้ข้อมูลบน dev แล้ว (2026-10-25)**: `stock_item` มี 1 แถวต่อ 1 `mat_code` (`UNIQUE (mat_code)`, 7,134 แถว = ทะเบียนวัสดุ) และ `warehouse_code` เดิมเป็น `'WH01'` ทุกแถว
    ซึ่งไม่ใช่คลังจริง (HO, BO, FAC-P, FAC-S; `stock_item.warehouse_code` ไม่มี FK) → หน้า stock ของโครงการคลัง (`2026-WH-001..004` จับด้วย `COALESCE(linked_warehouse_code, warehouse_code)`) ขึ้นว่างหมด.
    เจ้าของระบบยืนยัน: **917 แถวที่ qty > 0 คือคลังศาลายา (`FAC-S` = `2026-WH-002`)**, แถวที่เหลือเป็น placeholder ของ material code (qty 0) — สคริปต์ `scratch_sql/fix_stock_item_wh01_to_fac_s_dev.sql`
    (ตั้งใจ **ไม่ใส่ใน `migrations/`** เพื่อไม่ให้ตัวรัน migration ไปรันบน UAT/prod เอง; ไม่แตะ `updated_at`). ผลบน dev: `2026-WH-002` = 917 รายการ / 283,749 หน่วย, โครงการคลังอื่นว่าง (ถูกต้อง).
    **UAT/prod ยังไม่ได้แก้** — UAT ก็เป็น `WH01` (918 แถวที่ qty > 0 ในไฟล์ backup 25/10 ต่างจาก dev 1 แถว ต้องตรวจก่อนรัน). โครงการปกติ (ไม่ใช่คลัง) แสดงจาก `ic_project_cost_item` เท่านั้น (เกิดจากรับของเข้าโครงการผ่าน IC) — dev ไม่มีข้อมูลตารางนี้ จึงว่างเป็นปกติ ไม่ใช่บั๊ก.
13. **เมนู `MENU_WO_CONTRACTOR_LOG` ถูกลบ (2026-10-26)** — บันทึกงานผู้รับเหมาย้ายไปอยู่ในหน้าการเงิน > ติดตามการจ่ายเงิน > แท็บ WO > เข้ารายละเอียด (`/finance/payments/WO/:id`).
    `026_remove_menu_contractor_log.sql`: `DELETE FROM menus WHERE menu_code='MENU_WO_CONTRACTOR_LOG'` (ตารางสิทธิ์ทั้งหมด `ON DELETE CASCADE` จึงลบแถวสิทธิ์ตามไปเอง) + คืน `MENU_PO_COST_BUDGET` เป็นลำดับ 9.
    018/019 ยังอยู่เป็นประวัติ (สร้างแล้ว 026 ลบ — DB เปล่าที่รันครบก็ได้ผลสุดท้ายเหมือนกัน). **ผลซ้อมบนสำเนา UAT ที่มีข้อมูล: เมนู 60 = 60 ต่างกัน 0 กับ dev.** dev รัน 026 แล้ว (`schema_migrations` 27 ไฟล์); **UAT ยังไม่ได้รัน 026**.
    API ใหม่: `GET /wo-contractor-log/by-wo/:woId` → `data = {id}` ของบันทึกล่าสุดของ WO นั้น หรือ `data = null`; `POST /wo-contractor-log` คืน **409** ถ้า WO นั้นมีบันทึกอยู่แล้ว (1 WO = 1 บันทึก บังคับในโค้ด ไม่มี UNIQUE ใน DB เพราะไม่อยากเปลี่ยน schema ให้ต่างจาก UAT).
14. **`GET /stock/by-project/:projectCode/balance` (WAREHOUSE source) คืน `store_description` เพิ่ม (2026-10-26)** = `stock_item.description_store` (คำเรียกของคลัง เช่น "เหล็กวายแฟรงค์ 100x50"; ว่าง → ไม่ส่งคีย์ `omitempty`);
    ค้นหา `search` ครอบคลุม `description_store` ด้วย. คีย์รายการอยู่ใน `data.data` และราคาต่อหน่วยคือ `unit_cost` (ไม่ใช่ `rows` / `last_unit_cost`). ต้อง restart backend ก่อนฟิลด์ใหม่จะมา. SOURCE=PROJECT ไม่เปลี่ยน.
15. **ใบเบิกเงินสดย่อย: รายการมี `unit` (หน่วย) (2026-10-26)** — migration `027_petty_cash_line_unit.sql` เพิ่ม `petty_cash_requisition_line.unit varchar(50)` (nullable). `CreatePettyCashLineItem.Unit` (`json:"unit"`),
    `resolveLines` ตัดช่องว่าง/เกิน 50 ตัวอักษรตอบ 400 ภาษาไทย, `insertPCLines` เขียนคอลัมน์ `unit` ($27), `getByID` อ่าน `COALESCE(NULLIF(pcl.unit,''), u.unit_name)` (แถวเก่าที่ยังไม่มีค่าจะได้หน่วยจาก master ของวัสดุเหมือนเดิม).
    ทดสอบ INSERT/SELECT บน dev ในทรานแซกชันที่ rollback แล้ว; dev รัน 027 แล้ว (`schema_migrations` 28 ไฟล์); **UAT ยังไม่ได้รัน 027** (รัน 026 + 027 พร้อมกัน).
16. **`unit` ของรายการเงินสดย่อย เป็นฟิลด์บังคับ (2026-10-26)** — `resolveLines` ตอบ 400 "รายการที่ N: กรุณาระบุหน่วย" ถ้าว่าง (ทั้งบันทึกร่างและส่งอนุมัติ; ผู้เรียกอื่นที่ไม่ส่ง `unit` จะโดนปฏิเสธ).
    คอลัมน์ DB ยัง nullable (แถวเก่าเป็น NULL — ไม่ได้ backfill) ดังนั้นเอกสารเก่าที่เปิดแก้ไขและบันทึกใหม่ ต้องกรอกหน่วยทุกรายการก่อน (แถวที่มี `mat_code` จะได้ค่าหน่วยจาก master ตอนโหลดอยู่แล้ว).
17. **ผู้อนุมัติ WO ไม่เคยถูกตั้งค่าบน dev/UAT — แก้แล้ว (2026-10-26)** — ก่อนหน้านี้ไม่มีแถว `WO` ใน `approval_doc_types` และไม่มี role ของ WO ใน `approval_config` →
    `GET /master/eligible-approvers?doc_type=WO` ว่าง (หน้า WO เลือกผู้อนุมัติไม่ได้), `requireApprovalReady("WO")` ตอบ "ยังไม่ได้ตั้งค่าขั้นตอนการอนุมัติ", และเส้นทาง generic `PUT /approval/WO/:id/approve|reject` รันไม่ได้
    (comment ใน `approval_scope_test.go` ก็ระบุว่า WO ไม่มี doc type บน dev; id=4 ของ `approval_doc_types` หายไปจากลำดับ — น่าจะเคยมีแล้วถูกลบ).
    `028_wo_approval_config.sql` (idempotent): เพิ่ม doc type `WO` (`work_order` / `work_order_status_log` / `wo_id`, รูปทรงเดียวกับ `po_status_log`) และ **คัดลอก role ผู้อนุมัติจาก `PO` ใน DB เดียวกัน** (เจ้าของระบบสั่ง "เหมือน PO") —
    dev ได้ 5 role (เท่า PO ของ dev), สำเนา UAT ได้ 9 role (เท่า PO ของ UAT); ผู้อนุมัติที่เลือกได้ = ผู้ใช้ที่ถือ role เหล่านั้น + `approval_delegation`. ผลซ้อม: WO กับ PO ได้ผู้อนุมัติจำนวนเท่ากันทั้ง dev (1) และสำเนา UAT (4).
    dev รัน 028 แล้ว (`schema_migrations` 29 ไฟล์); **UAT ยังไม่ได้รัน** (ต้องรัน 026 + 027 + 028). prod: ตั้งค่าเองตามที่ PO ของ prod ใช้ ห้ามเดา role.
18. **`PUT /users/:id` เปลี่ยนชื่อผู้ใช้ (`username`) ได้แล้ว (2026-10-26)** — เดิม `UpdateUserRequest` ไม่มีฟิลด์ `username` และ UPDATE ไม่เขียนคอลัมน์นี้ ทั้งที่หน้า `/system/users` ส่งมาตลอด → ถูกเมินเงียบ ๆ.
    ตอนนี้: `username` ว่าง/ไม่ส่ง = คงค่าเดิม; มีค่า = trim, ยาวสุด 100 ตัวอักษร (ตรงกับคอลัมน์ `varchar(100)`), ซ้ำกับคนอื่นตอบ **409 "ชื่อผู้ใช้นี้ถูกใช้แล้ว"** (เช็คก่อนเขียน + `users_username_key` เป็นตัวกันสุดท้าย).
    **ผลข้างเคียง:** refresh token เก็บ `username` เดิม (`auth.go` ค้น `WHERE username=$1`) → ผู้ใช้ที่ถูกเปลี่ยนชื่อจะถูกเด้งออกตอน token หมดอายุและต้องล็อกอินใหม่ด้วยชื่อใหม่; ตารางที่ผูกด้วย `user_id` ไม่กระทบ ส่วนข้อความที่เก็บชื่อไว้ตรง ๆ (ถ้ามี) จะยังเป็นชื่อเก่า.
    ไม่มี migration; ต้อง restart backend. ทดสอบ SQL ใน transaction ที่ rollback บน dev แล้ว; ไม่ได้ทดสอบ HTTP จริง.
19. **PR approval is back — business rule changed on purpose (2026-10-26); supersedes every older "PR needs no approval" note.** Flow: `DRAFT → PENDING_APPROVAL → COMPLETED` (approved) `| REJECTED`.
    **COMPLETED keeps its meaning** (approved + stock reserved), so PO-from-PR, lists, history and all existing PRs work unchanged; only `PENDING_APPROVAL` and `REJECTED` are new (owner's choice).
    **Stock is reserved when the approver approves, not on submit** (`deductStockOnSubmit` moved into `PRHandler.PostApprove`, a post-approve hook the generic approval route runs in the SAME transaction — a failure rolls the approval back).
    `029_pr_approval.sql`: `pr_status_check` + the two statuses, `purchase_request.approver_id`, `approval_doc_types` row `PR` (`purchase_request` / `pr_status_log` / `pr_id`, **approved_value = COMPLETED**), PR approver roles = copy of PO's roles in that DB (so PR appears in the Approval Matrix page automatically), menu `MENU_PR_APPROVAL` ("อนุมัติใบขอซื้อ", `/pr/approval`, under MENU_PR, sort 4; no permission rows).
    Code: `pr.go` — `requestApprovalTx` (Submit / Create / Update when status is a submit status: validates the approver via `requireApprovalReady` + `isEligibleApproverPick("PR")`, sets `PENDING_APPROVAL` + `approver_id`, cancels an older pending request, opens `approval_request`, logs); `isPRSubmitStatus` accepts `PENDING_APPROVAL` and (legacy) `COMPLETED` as "send for approval";
    `POST /pr/:id/submit` now needs `{approver_id}` and works from DRAFT or REJECTED; `prEditableStatuses` + `PENDING_APPROVAL`/`REJECTED`, so edit/reopen withdraws a pending request (`reopenPRTx` cancels it). `generic_approval.go`: `SetPostApprove(docType, fn)` hook (wired in `routes.go` for PR).
    Approver scope: `approvalScopeDocs["PR"]` (+ `docTypeTable["PR"]`, `my-pending-counts` returns `pr`). `GET /pr?my_approvals=true` (assigned or already decided by the caller; scope from the JWT), list/detail carry `approver_id`, `approver_name`, `reject_reason`; `GET /pr/:id?for_approval=true` is guarded like PO/Memo/WO. Approve/reject: `PUT /approval/PR/:id/approve|reject` (`comments` = reject reason, stored in `pr_status_log.remarks`).
    Tests: `pr_approval_flow_test.go` (dev DB, one rolled-back tx: approver gates, PENDING_APPROVAL + approval_request, scope, `PostApprove`, resubmit/withdraw) passes on dev and on a UAT copy with real data. **Not tested over HTTP / UI.**
    dev: 029 applied (`schema_migrations` 30). **UAT/prod not run yet** (UAT needs 026–029). After 029 a UAT copy had menus 61 = dev 61, PR roles 9 (= PO), existing 5 PRs untouched.

## 🔴 WO 7.1 vs 7.4 — separate values (2026-11-23, owner's rule)

- `work_order.advance_deduct_pct` / `advance_deduct_amount` = **7.1 เงินล่วงหน้า** (the advance paid). Also the base of the contractor-bill ADVANCE deduction.
- `work_order.advance_return_pct` (migration `063_wo_advance_return_pct.sql`, `numeric(5,2) NOT NULL DEFAULT 0`, CHECK 0..100) = **7.4 หักเงินคืนล่วงหน้า**:
  ONLY the advance taken back because the contract value was reduced. Typed by the user; 0 = "ไม่มี". **7.1 has nothing to do with 7.4** —
  never derive 7.4 from 7.1, `revision_round` or any remaining-advance figure.
- Create: `advance_return_pct = COALESCE($50,0)`; Update: `advance_return_pct = COALESCE($51, advance_return_pct)` (omitted on PUT keeps the stored value);
  it is the last column of `workOrderSelectCols` / `scanWorkOrder`. If you add another WO column, append it at the end of all three places (placeholder numbers are positional).
- Deploy order: SQL 063 on UAT/prod (manual) → this backend → frontend.
