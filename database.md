# Database Reference — ERP V10

> Generated from DB dump. ใช้เป็น reference สำหรับเขียน prompt ให้ AI — ไม่ต้องแนบไฟล์ dump อีก
> อัปเดตไฟล์นี้ทุกครั้งที่มี migration หรือ ALTER TABLE

---

## Table Index

| Table | กลุ่ม | หมายเหตุ |
|-------|--------|----------|
| [approval_config](#approval_config) | Approval | config ขั้นตอนอนุมัติต่อ doc_type |
| [approval_delegation](#approval_delegation) | Approval | มอบหมายสิทธิ์อนุมัติ |
| [approval_doc_types](#approval_doc_types) | Approval | ทะเบียน doc_type ที่ใช้ approval engine |
| [approval_log](#approval_log) | Approval | log ทุก action ของ approval |
| [approval_request](#approval_request) | Approval | คำขออนุมัติ pending |
| [borrow](#borrow) | Stock | ใบขอยืม/เบิกวัสดุ |
| [borrow_line](#borrow_line) | Stock | รายการใน borrow |
| [borrow_status_log](#borrow_status_log) | Stock | log สถานะ borrow |
| [brand](#brand) | Master | แบรนด์สินค้า |
| [cost_group](#cost_group) | Cost | กลุ่มต้นทุน |
| [cost_job](#cost_job) | Cost | งานต้นทุน |
| [cost_subgroup](#cost_subgroup) | Cost | กลุ่มย่อยต้นทุน |
| [cost_subject](#cost_subject) | Cost | หัวข้อต้นทุน |
| [customer](#customer) | Master | ลูกค้า |
| [departments](#departments) | Org | แผนก |
| [dept_menu_permissions](#dept_menu_permissions) | Permission | สิทธิ์เมนูตามแผนก |
| [erp_audit_log](#erp_audit_log) | Audit | audit log ทั้งระบบ |
| [grn](#grn) | GRN | ใบรับเข้าสินค้า |
| [grn_line](#grn_line) | GRN | รายการใน GRN |
| [ic_po_receive_document](#ic_po_receive_document) | IC | หัวเอกสารรับเข้า (Tab 1) ของ IC PO Receive, 1 แถวต่อ PO |
| [ic_project_cost_item](#ic_project_cost_item) | IC | ยอดคงเหลือของ order_type='cost' ต่อ project+mat_code+cost_subgroup |
| [ic_project_cost_item_transaction](#ic_project_cost_item_transaction) | IC | log การรับ/คืนของ ic_project_cost_item |
| [ic_project_movement](#ic_project_movement) | IC | หัวเอกสารตัดเบิก/โอน (ISSUE/TRANSFER) ของ project cost |
| [ic_project_movement_line](#ic_project_movement_line) | IC | รายการใน ic_project_movement |
| [inventory](#inventory) | Stock | stock PR/PO (mat_code based) |
| [inventory_transaction](#inventory_transaction) | Stock | transaction inventory |
| [location](#location) | Master | สถานที่/ที่ตั้ง |
| [mat_group](#mat_group) | Material | กลุ่มวัสดุ |
| [mat_name](#mat_name) | Material | ชื่อวัสดุ |
| [material_code](#material_code) | Material | รหัสวัสดุ master |
| [memo](#memo) | Memo | บันทึกข้อความ |
| [memo_attachment](#memo_attachment) | Memo | ไฟล์แนบ memo |
| [memo_line](#memo_line) | Memo | รายการใน memo |
| [memo_status_log](#memo_status_log) | Memo | log สถานะ memo |
| [menus](#menus) | System | เมนูระบบ |
| [modules](#modules) | System | โมดูลระบบ |
| [payment_log](#payment_log) | Payment | ประวัติการจ่ายเงินของ PO/WO |
| [permission_audit_logs](#permission_audit_logs) | Permission | audit log สิทธิ์ |
| [permissions](#permissions) | Permission | permission key |
| [petty_cash_requisition](#petty_cash_requisition) | PettyCash | ใบเบิกเงินสดย่อย |
| [petty_cash_requisition_line](#petty_cash_requisition_line) | PettyCash | รายการใน petty_cash_requisition |
| [petty_cash_status_log](#petty_cash_status_log) | PettyCash | log สถานะ petty_cash_requisition |
| [po_attachment](#po_attachment) | PO | ไฟล์แนบ PO |
| [po_edit_log](#po_edit_log) | PO | log การแก้ไข PO |
| [po_number_counter](#po_number_counter) | PO | ตัว generate po_no แบบ monthly-reset (แทน po_seq) |
| [po_status_log](#po_status_log) | PO | log สถานะ PO |
| [por_number_counter](#por_number_counter) | IC | ตัว generate receive_no (IC-YYYYMM-NNNN) ของ IC |
| [pr_attachment](#pr_attachment) | PR | ไฟล์แนบ PR |
| [pr_status_log](#pr_status_log) | PR | log สถานะ PR |
| [project](#project) | Master | โครงการ |
| [project_stock](#project_stock) | Stock | ยอดวัสดุคงเหลือที่โครงการ (จาก requisition/stock_transfer) |
| [purchase_order](#purchase_order) | PO | ใบสั่งซื้อ |
| [purchase_order_line](#purchase_order_line) | PO | รายการใน PO |
| [purchase_request](#purchase_request) | PR | ใบขอซื้อ |
| [purchase_request_line](#purchase_request_line) | PR | รายการใน PR |
| [rfq](#rfq) | RFQ | ใบขอเสนอราคา |
| [rfq_line](#rfq_line) | RFQ | รายการใน RFQ |
| [role_menu_permissions](#role_menu_permissions) | Permission | สิทธิ์เมนูตาม role |
| [role_menus](#role_menus) | Permission | เมนูที่ role เข้าถึงได้ |
| [role_permissions](#role_permissions) | Permission | permission ของ role |
| [roles](#roles) | Org | บทบาทผู้ใช้ |
| [spec_size](#spec_size) | Material | spec/ขนาดวัสดุ |
| [stock_category](#stock_category) | Stock | หมวดหมู่ stock |
| [stock_count](#stock_count) | Stock | ใบนับสต็อก |
| [stock_count_line](#stock_count_line) | Stock | รายการนับสต็อก |
| [stock_inventory](#stock_inventory) | Stock | inventory ต่อ location (stock_item based) |
| [stock_item](#stock_item) | Stock | รายการวัสดุในคลัง (qty จริง) |
| [stock_item_image](#stock_item_image) | Stock | รูปภาพของ stock_item |
| [stock_reservation](#stock_reservation) | Stock | การจองวัสดุ |
| [stock_transaction](#stock_transaction) | Stock | transaction stock_item |
| [stock_transfer](#stock_transfer) | Stock | 🔴 ใบย้ายคลัง — **ไม่พบใน live DB ที่ตรวจสอบล่าสุด (2026-09-09)**, ดูหมายเหตุ |
| [stock_transfer_line](#stock_transfer_line) | Stock | 🔴 ไม่พบใน live DB ที่ตรวจสอบล่าสุด (2026-09-09) |
| [stock_transfer_status_log](#stock_transfer_status_log) | Stock | 🔴 ไม่พบใน live DB ที่ตรวจสอบล่าสุด (2026-09-09) |
| [requisition](#requisition) | Stock | ใบเบิกของ (คลัง → โครงการ) |
| [requisition_line](#requisition_line) | Stock | รายการใน requisition |
| [requisition_status_log](#requisition_status_log) | Stock | log สถานะ requisition |
| [storage_zone](#storage_zone) | Master | โซนคลัง |
| [subgroup](#subgroup) | Material | กลุ่มย่อยวัสดุ |
| [supplier](#supplier) | Master | ซัพพลายเออร์ |
| [unit](#unit) | Master | หน่วยนับ |
| [user_menu_permissions](#user_menu_permissions) | Permission | สิทธิ์เมนูรายบุคคล |
| [user_permissions](#user_permissions) | Permission | permission รายบุคคล |
| [user_roles](#user_roles) | Org | role ของแต่ละ user |
| [users](#users) | Org | ผู้ใช้งาน |
| [warehouse](#warehouse) | Master | คลังสินค้า |
| [work_order](#work_order) | WO | หนังสือสั่งจ้าง (subcontractor hiring) |
| [work_order_cost_code](#work_order_cost_code) | WO | 🔴 deprecated — multi-select cost_code แบบเก่า ก่อนเปลี่ยนเป็น work_order_line |
| [work_order_line](#work_order_line) | WO | รายการต่อบรรทัด (cost_code แทน item) |
| [work_order_status_log](#work_order_status_log) | WO | log สถานะ work_order |
| [work_order_attachment](#work_order_attachment) | WO | ไฟล์แนบ work_order |
| [work_order_payment_installment](#work_order_payment_installment) | WO | งวดชำระเงินของ WO (แทน advance_pct/advance_amount) |
| [work_order_retention](#work_order_retention) | WO | เงินประกันผลงานของ WO (แทน retention_pct) |
| [work_order_penalty](#work_order_penalty) | WO | ค่าปรับของ WO (แทน penalty_pct_per_day) |
| [wo_contractor_log](#wo_contractor_log) | WO | บันทึกงานของผู้รับเหมาตามใบสั่งจ้าง (tab ข้อมูลเอกสาร) |
| [wo_contractor_log_term](#wo_contractor_log_term) | WO | แถว Contract/Advance/Retention ของ wo_contractor_log |
| [wo_contractor_log_bill](#wo_contractor_log_bill) | WO | รายการรับวางบิล (tab ประเภทรับวางบิล) |
| [wo_contractor_log_bill_line](#wo_contractor_log_bill_line) | WO | 7 บรรทัดสรุปรายการเบิกของ bill |
| [wo_contractor_log_bill_invoice](#wo_contractor_log_bill_invoice) | WO | ใบกำกับภาษี/invoice ของ bill |

---

## ⚠️ Important Notes

- `stock_item.qty` — qty จริงของวัสดุในคลัง ใช้ตัดเมื่อ borrow/requisition อนุมัติ
- `inventory.qty_on_hand` — ใช้กับ PR/PO flow (mat_code based) คนละตัวกับ stock_item
- `material_code.mat_code` ≠ `stock_item.mat_code` — ใช้ค่าเดียวกันแต่คนละตาราง ไม่มี FK ข้าม
- 🔴 **`stock_item.mat_code` เป็น `UNIQUE(mat_code)` เดี่ยวๆ (ยืนยันจาก live DB, 2026-09-09)** —
  หมายเหตุก่อนหน้านี้ที่อ้างว่าเปลี่ยนเป็น `UNIQUE(mat_code, warehouse_code)` (2026-08-16) เป็นข้อมูล
  ที่ล้าสมัย/ไม่เคย apply จริงกับ instance ที่ตรวจสอบ — constraint จริงคือ `stock_item_code_uq
  UNIQUE (mat_code)` คอลัมน์เดียว ดังนั้น 1 mat_code = 1 แถวเท่านั้นทั่วทั้งระบบ (สอดคล้องกับ
  CLAUDE.md session note 2026-08-27 "corrected")
- `borrow_type` — `'BORROW'` = ขอยืม/เบิก, `'RETURN'` = คืน
- `borrow_line.mat_type` — `'RETURNABLE'` = ต้องคืน, `'CONSUMABLE'` = ไม่ต้องคืน
- `grn` มี `quality_status`, `confirmed_by`, `delivery_note` — ใช้ schema นี้ ไม่ใช่ inventory table
- `purchase_request.order_type` — varchar(30), CHECK `'stock'|'cost'|'asset_machine'|'asset_office_equipment'|'asset_tools'`. `'stock'` = ซื้อเข้าคลัง, `'cost'` = ซื้อเข้าโครงการ; อีก 3 ค่า (asset_machine/asset_office_equipment/asset_tools) = ซื้อทรัพย์สิน/อุปกรณ์สำนักงาน/เครื่องมือ — ไม่มีขั้นตอนรับของ ไม่เข้า IC, cost code ผูกกับ OH/General เท่านั้น — คนละความหมายกับ `pr_type`
- `work_order` (WO) เป็นเอกสารแยกจาก `purchase_order` (PO) — ใช้จ้างผู้รับเหมาช่วง
  ไม่มี FK เชื่อมกับ `purchase_request`/`purchase_order`
- 🔴 work_order line items mirror โครงสร้างของ `purchase_order_line` เกือบทั้งหมด (ยกเว้น
  item reference → เปลี่ยนเป็น `cost_code`) — ดู field list เต็มที่ [work_order_line](#work_order_line)
- 🔴 `discount_type`/`disc_type` เป็น varchar + CHECK ('PERCENT'|'AMOUNT') ไม่ใช่ Postgres enum —
  ยืนยันค่าจริงกับทีมก่อนใช้งาน เพราะไม่มีต้นแบบตรงจาก PO (PO เก็บ discount คนละแบบ)
- 🔴 `work_order_line.vat_rate` เป็นของใหม่ที่ WO เพิ่มเอง — PO เก็บ VAT ต่อบรรทัดแบบ hardcode
  7% ในโค้ด ไม่มีคอลัมน์ rate ดังนั้น WO ไม่ได้ mirror ตรงๆ จาก PO ในจุดนี้
- `work_order_line.wht_rate` มี CHECK (1,3,5) mirror มาจาก PO ตรงๆ
- `work_order.employer_name` **ไม่ใช่ free text อิสระอีกต่อไป** — ผูกกับ dropdown
  "สำนักงาน/สาขา" (`employer_branch`, frontend-only field ไม่มีคอลัมน์ DB) ที่ compose ข้อความ
  อัตโนมัติ เช่น เลือก HO → "บริษัท จีเนียส เอนจิเนียริง (สำนักงานใหญ่) จำกัด" — ตัวเลือกปัจจุบัน
  คือ HO/FAC-S/FAC-P/BO อาจมีเพิ่มทีหลัง
- `work_order.contract_description` (ลักษณะของสัญญา) เปลี่ยนจาก free text เป็น dropdown
  ตัวเลือกคงที่ (RENOVATION/NEW_CONSTRUCTION/REPAIR/MAINTENANCE/INSTALLATION/DEMOLITION) —
  ยังไม่ confirm ว่าครบกับธุรกิจจริงหรือไม่
- สิทธิ์เห็นเมนู/สร้าง/แก้ไข/อนุมัติ WO **ไม่ hardcode role ใดๆ ในโค้ดหรือ SQL เด็ดขาด** —
  ตั้งค่าทั้งหมดผ่านหน้า Permission Matrix / Approval Matrix ที่มีอยู่แล้วในระบบ
- ⚠️ `work_order_cost_code` (multi-select แบบแรก ก่อนเปลี่ยนเป็น line items) — **deprecated**
  ไม่ใช้แล้ว เก็บไว้เฉยๆ อย่าเพิ่ม routing ใหม่ในนี้
- 🔴 **`po_seq` (sequence เดิมของ po_no) ถูกยกเลิกแล้ว — แทนที่ด้วย [po_number_counter](#po_number_counter)**
  (monthly-reset counter, pattern เดียวกับ pr_no/memo_no) ยืนยันจากโค้ด `internal/handlers/po.go`
  (`createPOTx` เขียนลง `po_number_counter` โดยตรง ไม่มีการเรียก `nextval('po_seq')`
  เหลืออยู่ในโค้ดปัจจุบันแล้ว) — **ยังไม่ได้ยืนยันด้วย query `information_schema` ตรงๆ ว่า sequence
  object `po_seq` เองถูก DROP ออกจาก DB จริงหรือแค่เลิกใช้งาน** เช็ค `information_schema.sequences`
  ก่อนอ้างว่า object นี้หายไปจริง
- 🔴 `purchase_order_line.cost_subgroup_id` (nullable, FK → cost_subgroup.id) มีอยู่แล้วในโค้ด
  (`po.go` select/insert) แต่ตกหล่นจาก field list เดิมของ [purchase_order_line](#purchase_order_line)
  ด้านล่าง — เพิ่มเข้าไปแล้ว ใช้เป็น Cost Code ต่อบรรทัด mirror จาก `purchase_request_line.cost_subgroup_id`
- 🔴 `purchase_order.job_code` และ `purchase_order.order_type` (`'stock'|'cost'`, ความหมายเดียวกับ
  `purchase_request.order_type`) มีอยู่แล้วในโค้ดเช่นกัน แต่ตกหล่นจาก field list ของ
  [purchase_order](#purchase_order) — เพิ่มเข้าไปแล้ว `job_code` เป็น required เสมอ (auto-fill จาก
  PR ถ้าไม่ส่งมาและมี pr_id), `order_type` บังคับ 'stock' หรือ 'cost' — 'cost' บังคับต้องมี pr_id ด้วย

---

## Approval Engine

```
approval_doc_types  ← ลงทะเบียน doc_type (BORROW, PO, PR, ฯลฯ)
approval_config     ← กำหนด step + approver_role_id ต่อ doc_type
approval_request    ← คำขอ pending รอ action
approval_log        ← log ทุก action (SUBMIT/APPROVE/REJECT/CANCEL)
```

**Status flow (ทั่วไป):** `DRAFT → PENDING_APPROVAL → APPROVED / REJECTED`
- REJECTED → สามารถแก้ไขแล้ว re-submit ได้
- APPROVED → lock ห้ามแก้ไข

---

## Schema Detail

---

### approval_config
```
id               bigint        NOT NULL  PK
doc_type         varchar(30)   NOT NULL  — 'PO','PR','BORROW', etc.
step_no          integer       NOT NULL
step_name        varchar(200)  NOT NULL
approver_role_id bigint        nullable  — FK → roles.id
min_amount       numeric(18,4) nullable
max_amount       numeric(18,4) nullable
is_active        boolean       NOT NULL  DEFAULT true
created_at       timestamp     NOT NULL  DEFAULT now()
updated_at       timestamp     NOT NULL  DEFAULT now()
created_by       bigint        nullable
updated_by       bigint        nullable
```

---

### approval_delegation
```
id         bigint      NOT NULL  PK
doc_type   varchar(30) nullable
user_id    bigint      NOT NULL
reason     text        nullable
created_at timestamp   NOT NULL  DEFAULT now()
created_by bigint      nullable
```

---

### approval_doc_types
```
id                 bigint      NOT NULL  PK
doc_type           varchar(30) NOT NULL  UNIQUE
doc_label          varchar(200)NOT NULL
is_active          boolean     NOT NULL  DEFAULT true
table_name         varchar(50) nullable  — ชื่อตารางที่ update status
id_column          varchar(50) nullable  DEFAULT 'id'
status_column      varchar(50) nullable  DEFAULT 'status'
approved_value     varchar(30) nullable  DEFAULT 'APPROVED'
rejected_value     varchar(30) nullable  DEFAULT 'REJECTED'
status_log_table   varchar(50) nullable  — ตาราง log สถานะ
status_log_fk_column varchar(50) nullable
created_at         timestamp   NOT NULL  DEFAULT now()
updated_at         timestamp   NOT NULL  DEFAULT now()
created_by         bigint      nullable
updated_by         bigint      nullable
```

---

### approval_log
```
id          bigint      NOT NULL  PK
approval_id bigint      NOT NULL  — FK → approval_request.id
doc_type    varchar(30) NOT NULL
doc_id      bigint      NOT NULL
doc_no      varchar(30) NOT NULL
step_no     integer     NOT NULL
action      varchar(20) NOT NULL  — SUBMIT|APPROVE|REJECT|RETURN|CANCEL|ESCALATE|COMMENT
action_by   bigint      NOT NULL  — FK → users.id
action_at   timestamp   NOT NULL  DEFAULT now()
comments    text        nullable
old_status  varchar(20) nullable
new_status  varchar(20) nullable
ip_address  inet        nullable
user_agent  text        nullable
```

---

### approval_request
```
id           bigint      NOT NULL  PK
doc_type     varchar(30) NOT NULL
doc_id       bigint      NOT NULL
doc_no       varchar(30) NOT NULL
step_no      integer     NOT NULL
requested_by bigint      NOT NULL  — FK → users.id
assigned_to  bigint      nullable  — FK → users.id (ผู้อนุมัติ)
status       varchar(20) NOT NULL  DEFAULT 'PENDING'
             — PENDING|APPROVED|REJECTED|CANCELLED|ESCALATED
due_date     date        nullable
amount       numeric(18,4) nullable
created_at   timestamp   NOT NULL  DEFAULT now()
updated_at   timestamp   NOT NULL  DEFAULT now()
created_by   bigint      nullable
updated_by   bigint      nullable
```

---

### borrow
```
id             bigint      NOT NULL  PK
borrow_no      varchar(30) NOT NULL
borrow_type    varchar(20) NOT NULL  DEFAULT 'BORROW'  — BORROW|RETURN
warehouse_code varchar(20) NOT NULL
borrower_id    bigint      NOT NULL  — FK → users.id
location_code  varchar(20) nullable
borrow_date    date        NOT NULL  DEFAULT CURRENT_DATE
expected_return date       nullable
actual_return  date        nullable
status         varchar(20) NOT NULL  DEFAULT 'OPEN'
               — DRAFT|PENDING_APPROVAL|APPROVED|REJECTED|BORROWED|RETURNED|PARTIALLY_RETURNED|CANCELLED
purpose        text        nullable  — วัตถุประสงค์การยืม
approved_by    bigint      nullable  — FK → users.id
approved_at    timestamp   nullable
remarks        text        nullable
created_at     timestamp   NOT NULL  DEFAULT now()
updated_at     timestamp   NOT NULL  DEFAULT now()
created_by     bigint      NOT NULL
updated_by     bigint      nullable
```

---

### borrow_line
```
id            bigint        NOT NULL  PK
borrow_id     bigint        NOT NULL  — FK → borrow.id
line_no       integer       nullable
stock_item_id bigint        nullable  — FK → stock_item.id
mat_code      varchar(20)   NOT NULL
mat_type      varchar(20)   NOT NULL  DEFAULT 'RETURNABLE'  — RETURNABLE|CONSUMABLE
unit          varchar(50)   nullable
qty_requested numeric(18,4) nullable  — จำนวนที่ขอ
qty_approved  numeric(18,4) nullable  — จำนวนที่อนุมัติ (อาจน้อยกว่า)
qty_borrowed  numeric(18,4) NOT NULL  DEFAULT 0
qty_returned  numeric(18,4) NOT NULL  DEFAULT 0
condition_out varchar(50)   nullable  — GOOD|FAIR|DAMAGED
condition_in  varchar(50)   nullable  — GOOD|FAIR|DAMAGED
remarks       text          nullable
location_code varchar(20)   nullable
```

---

### borrow_status_log
```
id          bigint      NOT NULL  PK
borrow_id   bigint      NOT NULL  — FK → borrow.id
from_status varchar(30) nullable
to_status   varchar(30) NOT NULL
changed_by  bigint      NOT NULL  — FK → users.id
changed_at  timestamp   NOT NULL  DEFAULT now()
remarks     text        nullable
```

---

### brand
```
id         integer     NOT NULL  PK
brand_code varchar(20) NOT NULL
spec_id    integer     NOT NULL  — FK → spec_size.id
brand_name varchar(100)NOT NULL
is_active  boolean     NOT NULL  DEFAULT true
created_at timestamp   NOT NULL  DEFAULT now()
updated_at timestamp   NOT NULL  DEFAULT now()
created_by bigint      nullable
updated_by bigint      nullable
```

---

### cost_group / cost_job / cost_subgroup / cost_subject
```
-- cost_subject
id, subject_code, subject_name, is_active, created_at, updated_at, created_by, updated_by

-- cost_job (FK → cost_subject)
id, subject_id, job_code, job_name, is_active, created_at, updated_at, created_by, updated_by

-- cost_group (FK → cost_job)
id, job_id, group_code, group_name, is_active, created_at, updated_at, created_by, updated_by

-- cost_subgroup (FK → cost_group)
id, group_id, subgroup_code, subgroup_name, is_active, created_at, updated_at, created_by, updated_by,
is_head, is_major
```
> 🆕 2026-10 — `is_major boolean NOT NULL DEFAULT false` + `CONSTRAINT chk_cost_subgroup_major_not_head CHECK (NOT (is_major AND is_head))`.
> **Applied on dev and UAT** (by hand in pgAdmin — no migration file, per project policy).
> `is_head` is read/written by the code (`cost_code_handler.go`, `head_cost_code.go`) but was missing from this listing; its
> column definition (type/default) is not verified here.
> Hierarchy: **Major** (one per job, `group_code '00'`, `subgroup_code '000'`: MP00000, ME00000, MS00000, MF00000, MG00000,
> MH00000 and the OH job one = 7 rows on dev) → **Head** (`is_head`, one per group) → normal rows. Only normal rows are
> selectable on documents. There is no parent column — the relation is derived from job/group. (The "7 Major rows" count is
> from the dev DB, not re-queried when this note was written.)
> Display: for `cost_subject.subject_code='OH'` the subject prefix is omitted (e.g. `G00000`) — implemented by `costCodeSQL`
> in `internal/handlers/cost_code_sql.go` and used across ~14 handler files; the DB value stays `OH`. Not every query was audited.

---

### customer
```
cus_id        integer      NOT NULL  PK  (nextval customer_cus_id_seq)
customer_code varchar(20)  NOT NULL  UNIQUE
customer_name varchar(255) NOT NULL
address       text         nullable
contact       text         nullable
credit_term   varchar(50)  nullable
remarks       text         nullable
is_active     boolean      NOT NULL  DEFAULT true
created_at    timestamptz  NOT NULL  DEFAULT now()
created_by    bigint       nullable
updated_at    timestamptz  NOT NULL  DEFAULT now()
```
⚠️ PK คือ `cus_id` (ไม่ใช่ `id` เหมือน table อื่นส่วนใหญ่) — ระวังเวลาเขียน SQL join/handler ใหม่

---

### departments
```
id        bigint      NOT NULL  PK
dept_code varchar(20) NOT NULL  UNIQUE
dept_name varchar(200)NOT NULL
is_active boolean     NOT NULL  DEFAULT true
sort_order integer    NOT NULL  DEFAULT 0
created_at timestamp  NOT NULL  DEFAULT now()
updated_at timestamp  NOT NULL  DEFAULT now()
```

---

### dept_menu_permissions
```
id         bigint   NOT NULL  PK
dept_code  varchar  NOT NULL
menu_id    bigint   NOT NULL  — FK → menus.id
can_read   boolean  NOT NULL  DEFAULT false
can_write  boolean  NOT NULL  DEFAULT false
can_update boolean  NOT NULL  DEFAULT false
can_delete boolean  NOT NULL  DEFAULT false
created_at timestamp NOT NULL DEFAULT now()
updated_at timestamp NOT NULL DEFAULT now()
created_by bigint   nullable
updated_by bigint   nullable
```

---

### erp_audit_log
```
id           bigint    NOT NULL  PK
table_name   varchar   NOT NULL
record_id    bigint    NOT NULL
action       varchar   NOT NULL  — INSERT|UPDATE|DELETE
changed_by   bigint    nullable  — FK → users.id
changed_at   timestamp NOT NULL  DEFAULT now()
old_data     jsonb     nullable
new_data     jsonb     nullable
session_info jsonb     nullable
```

---

### grn
```
id             bigint      NOT NULL  PK
grn_no         varchar(30) NOT NULL
grn_date       date        NOT NULL  DEFAULT CURRENT_DATE
po_id          bigint      NOT NULL  — FK → purchase_order.id
warehouse_code varchar(20) NOT NULL
supplier_id    integer     nullable  — FK → supplier.id (clean-break migration off supplier_code,
                                       2026-08-24 — no backfill, pre-migration rows are NULL here)
delivery_note  varchar(50) nullable  — เลขใบส่งของ
status         varchar(20) NOT NULL  DEFAULT 'DRAFT'  — DRAFT|CONFIRMED|POSTED
quality_status varchar(20) NOT NULL  DEFAULT 'PENDING' — PENDING|PASSED|FAILED|PARTIAL
received_by    bigint      NOT NULL  — FK → users.id
confirmed_by   bigint      nullable  — FK → users.id
confirmed_at   timestamp   nullable
remarks        text        nullable
score_quality  smallint    nullable  — 1-5
score_quantity smallint    nullable  — 1-5
score_ontime   smallint    nullable  — 1-5
score_notes    text        nullable
created_at     timestamp   NOT NULL  DEFAULT now()
updated_at     timestamp   NOT NULL  DEFAULT now()
created_by     bigint      nullable
updated_by     bigint      nullable
```

---

### grn_line
```
id              bigint        NOT NULL  PK
grn_id          bigint        NOT NULL  — FK → grn.id
line_no         integer       NOT NULL
po_line_id      bigint        NOT NULL  — FK → purchase_order_line.id
mat_code        varchar(20)   NOT NULL
zone_id         integer       nullable  — FK → storage_zone.id
qty_received    numeric(18,4) NOT NULL
qty_accepted    numeric(18,4) NOT NULL  DEFAULT 0
qty_rejected    numeric(18,4) NOT NULL  DEFAULT 0
quality_remarks text          nullable
```

---

### ic_po_receive_document
> 🆕 2026-09-21 — หัวเอกสาร Tab 1 ของหน้า IC PO Receive (Inventory Control module) 1 แถวต่อ 1 PO
> เท่านั้น (`UNIQUE(po_id)`, 409 ถ้า submit ซ้ำ) สร้างตอน submit Tab 1
> (`POST /ic/pos/{poId}/receive-document`) `receive_no` เป็น `nullable` ตอนสร้างแถวนี้ ยังไม่ generate
> — ถูกเติมทีเดียวตอน submit line-item รอบแรกที่สำเร็จ (`POST /ic/pos/{poId}/receive-lines`) ผ่าน
> [por_number_counter](#por_number_counter) แล้วไม่ regenerate อีกในรอบ partial-receive ถัดไป
> (idempotent) `due_date` คำนวณ = `tax_invoice_date + credit_days`, `credit_days` parse มาจาก
> supplier.payment_terms ของ PO นั้น (ผ่าน `parsePaymentTermsDays`)
```
id                bigint        NOT NULL  PK  GENERATED ALWAYS AS IDENTITY
po_id             bigint        NOT NULL  UNIQUE  — FK → purchase_order.id
tax_invoice_no    varchar       nullable
tax_invoice_date  date          NOT NULL
temp_delivery_no  varchar       nullable
temp_delivery_date date         nullable
receive_no        varchar(30)   nullable  — เติมครั้งเดียวตอน submit line-item รอบแรกสำเร็จ, รูปแบบ IC-YYYYMM-NNNN
credit_days       integer       nullable  — parse จาก supplier.payment_terms
due_date          date          nullable  — = tax_invoice_date + credit_days
exchange_rate     numeric       nullable
remarks           text          nullable
created_at        timestamp     NOT NULL  DEFAULT now()
updated_at        timestamp     NOT NULL  DEFAULT now()
created_by        bigint        nullable
updated_by        bigint        nullable
```

---

### ic_project_cost_item
> 🆕 2026-09-21 — ยอดคงเหลือของ order_type='cost' (ซื้อเข้าโครงการแบบ cost ไม่ใช่ stock) คู่ขนานกับ
> `stock_item` (ที่ใช้กับ order_type='stock') ผูกกับ `project_code + mat_code + cost_subgroup_id`
> (`UNIQUE(project_code, mat_code, cost_subgroup_id)`) — auto-create แถวใหม่ (`qty_on_hand=0`,
> `last_unit_cost=0`) ตอน receive ถ้ายังไม่มีแถวสำหรับ combination นั้น โดยดึง `item_name`/`unit`
> จาก `material_code` (join mat_name/spec_size/unit) ตอน return **ไม่** auto-create — คืนของที่ไม่เคย
> รับมาก่อนจะ error
```
id               bigint        NOT NULL  PK  GENERATED ALWAYS AS IDENTITY
project_code     varchar(20)   NOT NULL
mat_code         varchar(30)   NOT NULL
cost_subgroup_id bigint        NOT NULL  — FK → cost_subgroup.id
item_name        varchar       nullable
unit             varchar       nullable
qty_on_hand      numeric(18,4) NOT NULL  DEFAULT 0
last_unit_cost   numeric(18,4) NOT NULL  DEFAULT 0
updated_at       timestamp     NOT NULL  DEFAULT now()
-- UNIQUE (project_code, mat_code, cost_subgroup_id)
```

---

### ic_project_cost_item_transaction
> 🆕 2026-09-21 — log การรับ (`qty` บวก) / คืน (`qty` ลบ) เข้า `ic_project_cost_item` แต่ละครั้ง
> mirror บทบาทเดียวกับ `stock_transaction` ฝั่ง stock
> 🆕 2026-09-24 — po_id/po_line_id เปลี่ยนเป็น nullable, เพิ่ม `movement_id`, `movement_line_id`,
> `ref_type` เพื่อรองรับ log จาก [ic_project_movement](#ic_project_movement) (ตัดเบิก/โอน) ไม่ใช่แค่
> PO receive/return — CHECK constraint บังคับว่าต้องมีอย่างใดอย่างหนึ่งเท่านั้น (PO ref หรือ movement
> ref) ไม่ปนกัน: `ref_type='PO'` ต้องมี po_id+po_line_id (movement_id/movement_line_id เป็น NULL),
> `ref_type IN ('MOVEMENT_ISSUE','MOVEMENT_TRANSFER')` ต้องมี movement_id+movement_line_id
> (po_id/po_line_id เป็น NULL) — submit ลง 2 แถวต่อ line (ต้นทาง `qty` ลบ, ปลายทาง `qty` บวก)
```
id                   bigint        NOT NULL  PK  DEFAULT nextval('ic_project_cost_item_transaction_id_seq')
project_cost_item_id bigint        NOT NULL  — FK → ic_project_cost_item.id
po_id                bigint        nullable  — FK → purchase_order.id (เฉพาะ ref_type='PO')
po_line_id           bigint        nullable  — FK → purchase_order_line.id (เฉพาะ ref_type='PO')
qty                  numeric(18,4) NOT NULL  — บวก=รับ/เข้า, ลบ=คืน/ออก
qty_before           numeric(18,4) NOT NULL
qty_after            numeric(18,4) NOT NULL
unit_cost            numeric(18,4) NOT NULL
txn_date             date          NOT NULL  DEFAULT CURRENT_DATE
created_at           timestamp     NOT NULL  DEFAULT now()
created_by           bigint        nullable
remarks              text          nullable
receive_document_id  bigint        nullable  — FK → ic_po_receive_document.id
movement_id          bigint        nullable  — FK → ic_project_movement.id (เฉพาะ ref_type='MOVEMENT_*')
movement_line_id     bigint        nullable  — FK → ic_project_movement_line.id (เฉพาะ ref_type='MOVEMENT_*')
ref_type             varchar(20)   NOT NULL  DEFAULT 'PO'  — 'PO' | 'MOVEMENT_ISSUE' | 'MOVEMENT_TRANSFER'
-- CHECK chk_ic_project_cost_item_txn_ref_consistency:
--   ref_type='PO' → po_id+po_line_id NOT NULL, movement_* NULL
--   ref_type IN ('MOVEMENT_ISSUE','MOVEMENT_TRANSFER') → movement_id+movement_line_id NOT NULL, po_* NULL
```

---

### ic_project_movement
> 🆕 2026-09-24 — หัวเอกสารตัดเบิก (ISSUE) / โอน (TRANSFER) ของ project cost item ผูกกับ
> `project_code` + `job_code` (`job_code` ต้องเป็นหนึ่งใน `project.job_codes`) — status: `DRAFT` ตอน
> สร้าง, เปลี่ยนเป็น `POSTED` ตอน submit (ดู CLAUDE.md session เดียวกันนี้สำหรับ submit logic:
> lock+validate+หักต้นทาง/เครดิตปลายทาง แบบ all-or-nothing) submit แล้วห้ามเพิ่ม line หรือ submit
> ซ้ำอีก
```
id           bigint        NOT NULL  PK  GENERATED ALWAYS AS IDENTITY
doc_no       varchar       NOT NULL
doc_type     varchar       NOT NULL  — 'ISSUE' | 'TRANSFER'
doc_date     date          nullable
project_code varchar(20)   NOT NULL  — FK → project.project_code
job_code     varchar       NOT NULL
requested_by bigint        NOT NULL  — FK → users.id
remarks      text          nullable
status       varchar       NOT NULL  DEFAULT 'DRAFT'  — 'DRAFT' | 'POSTED'
created_by   bigint        nullable
created_at   timestamp     NOT NULL  DEFAULT now()
updated_at   timestamp     NOT NULL  DEFAULT now()
```

---

### ic_project_movement_line
> 🆕 2026-09-24 — รายการใน ic_project_movement 1 แถว = 1 mat_code ที่จะตัด/โอน จาก
> (`movement.project_code`, `mat_code`, `cost_subgroup_id`) ไปยัง (`to_project_code`, `mat_code`,
> `to_cost_subgroup_id`) — ตอน add line จะ validate `qty <= qty_on_hand` ของต้นทางแล้ว (แต่ submit
> จะ re-validate อีกรอบ เผื่อยอดเปลี่ยนไปหลัง add) ยังไม่หัก `qty_on_hand` จริงตอน insert แถวนี้
> — หักจริงตอน submit เอกสารทั้งใบเท่านั้น (ดู [ic_project_movement](#ic_project_movement))
> แถวปลายทางใน `ic_project_cost_item` ต้องมีอยู่แล้ว (ไม่ auto-create) `line_no` running ต่อ `movement_id`
```
id                  bigint        NOT NULL  PK  GENERATED ALWAYS AS IDENTITY
movement_id         bigint        NOT NULL  — FK → ic_project_movement.id
line_no             int           NOT NULL
mat_code            varchar(30)   NOT NULL
cost_subgroup_id    bigint        nullable  — FK → cost_subgroup.id
qty                 numeric(18,4) NOT NULL  — > 0
to_project_code     varchar(20)   NOT NULL
to_cost_subgroup_id bigint        nullable  — FK → cost_subgroup.id
remarks             text          nullable
created_at          timestamp     NOT NULL  DEFAULT now()
created_by          bigint        nullable
```
> 🔴 2026-09-26 — `cost_subgroup_id`/`to_cost_subgroup_id` changed from `NOT NULL` to nullable to
> support linked-warehouse projects (see [project](#project) and CLAUDE.md "Session learnings
> (2026-09-26)"). `NULL` means "not applicable" — only when the source or destination project
> (respectively) is warehouse-linked (`project.linked_warehouse_code IS NOT NULL`), since
> `stock_item` has no cost subgroup concept.

---

### inventory
> 🔴 **ไม่ได้ใช้งานจริง (ตัดสินใจ 2026-07-27)** — table นี้กับ `inventory_transaction` มีอยู่ใน DB
> แต่ handler ไหน ๆ ก็ไม่ควรอ่าน/เขียนที่นี่ รวมถึง GRN confirm ด้วย ระบบ stock ที่ใช้จริงคือ
> `stock_item`/`stock_inventory` (ดูด้านล่าง) — อย่าสับสนสองระบบนี้เข้าด้วยกัน
```
id             bigint        NOT NULL  PK
mat_code       varchar(20)   NOT NULL  — ใช้กับ PR/PO flow
warehouse_code varchar(20)   NOT NULL
zone_id        integer       nullable
qty_on_hand    numeric(18,4) NOT NULL  DEFAULT 0
qty_reserved   numeric(18,4) NOT NULL  DEFAULT 0
qty_on_order   numeric(18,4) NOT NULL  DEFAULT 0
reorder_point  numeric(18,4) nullable
reorder_qty    numeric(18,4) nullable
min_stock      numeric(18,4) nullable
max_stock      numeric(18,4) nullable
last_counted_at timestamp    nullable
created_at     timestamp     NOT NULL  DEFAULT now()
updated_at     timestamp     NOT NULL  DEFAULT now()
created_by     bigint        nullable
updated_by     bigint        nullable
```

---

### inventory_transaction
> 🔴 **ไม่ได้ใช้งานจริง เช่นเดียวกับ `inventory`** — ดูหมายเหตุด้านบน
```
id             bigint        NOT NULL  PK
txn_no         varchar(30)   NOT NULL
txn_type       varchar(20)   NOT NULL
mat_code       varchar(20)   NOT NULL
from_warehouse varchar(20)   nullable
to_warehouse   varchar(20)   nullable
from_zone_id   integer       nullable
to_zone_id     integer       nullable
qty            numeric(18,4) NOT NULL
ref_doc_type   varchar(20)   nullable
ref_doc_no     varchar(30)   nullable
location_code  varchar(20)   nullable
reason         text          nullable
txn_date       date          NOT NULL  DEFAULT CURRENT_DATE
created_at     timestamp     NOT NULL  DEFAULT now()
updated_at     timestamp     NOT NULL  DEFAULT now()
created_by     bigint        NOT NULL
updated_by     bigint        nullable
```

---

### location
> 🆕 2026-09-26 — added `warehouse_code`, see below.
```
id             integer     NOT NULL  PK
location_code  varchar(20) NOT NULL  UNIQUE
location_name  varchar(100)NOT NULL
location_type  varchar(20) NOT NULL
parent_id      integer     nullable  — self-ref
warehouse_code varchar(20) nullable  — FK → warehouse.warehouse_code, 🆕 2026-09-26
is_active      boolean     NOT NULL  DEFAULT true
created_at     timestamp   NOT NULL  DEFAULT now()
updated_at     timestamp   NOT NULL  DEFAULT now()
created_by     bigint      nullable
updated_by     bigint      nullable
```
`warehouse_code` lets code resolve "which warehouse does this location belong to" without
hardcoding. Mapped rows: `SAL→FAC-S`, `PRJ→FAC-P`, `HO→HO`, `OFF→HO`, `BO→BO`. `NULL` for
non-warehouse locations (`DEP, DEPB, DEPU, DEPT, HUT, SOL, UEN, SELF`). See CLAUDE.md "Session
learnings (2026-09-26)" for the linked-warehouse-projects feature this supports.

---

### mat_group / subgroup / mat_name / spec_size / brand / material_code
```
-- mat_group
id, group_code, group_name, is_active, created_at, updated_at, created_by, updated_by

-- subgroup (FK → mat_group)
id, group_id, subgroup_code, subgroup_name, is_active, ...

-- mat_name (FK → subgroup)
id, mat_name_code, subgroup_id, mat_name, is_active, ...

-- spec_size (FK → mat_name)
id, spec_code, mat_name_id, spec_description, is_active, ...

-- brand (FK → spec_size)
id, brand_code, spec_id, brand_name, is_active, ...

-- material_code (FK → group, subgroup, mat_name, spec_size, brand, unit)
id, mat_code, group_id, subgroup_id, mat_name_id, spec_id, brand_id,
unit_id, cost_subgroup_id, is_active, created_at, updated_at, created_by, updated_by
```

---

### memo
```
id           bigint      NOT NULL  PK
memo_no      varchar(30) NOT NULL
title        varchar(200)nullable  — legacy: ยกเลิกการใช้งาน (2026-09-30) UI ไม่เก็บแล้ว, memo ใหม่ = NULL, แถวเก่ายังมีค่าเดิม
project_code varchar(20) nullable
job_code     varchar(20) nullable  — 🆕 2026-10, no FK, no CHECK. **Applied on dev only (NOT on UAT).** Rule (code: `validateMemoJobCode`, memo.go):
                                    memo has a project → job_code must be one of that project's `job_codes`
                                    (required when the project has job_codes); no project → job_code must be empty. Read + written by memo.go; not verified with real requests.
requested_by bigint      NOT NULL  — FK → users.id
department   varchar(100)nullable
delivery_location varchar(255) nullable
note         text        nullable
status       varchar(20) NOT NULL  DEFAULT 'DRAFT'
approver_id  bigint      nullable
created_at   timestamp   NOT NULL  DEFAULT now()
updated_at   timestamp   NOT NULL  DEFAULT now()
created_by   bigint      nullable
updated_by   bigint      nullable
```

---

### menus
```
id          bigint      NOT NULL  PK
parent_id   bigint      nullable  — self-ref (FK → menus.id)
menu_code   varchar(50) NOT NULL  UNIQUE
menu_name   varchar(100)NOT NULL
menu_path   varchar(200)nullable
icon_name   varchar(50) nullable
sort_order  integer     DEFAULT 0
is_active   boolean     DEFAULT true
created_at  timestamp   NOT NULL  DEFAULT now()
updated_at  timestamp   NOT NULL  DEFAULT now()
created_by  bigint      nullable
updated_by  bigint      nullable
```

> ⚠️ menu_code ต้องใช้รูปแบบ MENU_XXX_YYY (UPPER_SNAKE) ให้ consistent
> ปัจจุบัน id=43 ('stock-receiving') และ id=44 ('stock-receiving-history') ยังเป็น kebab-case อยู่
>
> 🆕 2026-10 — `GET /menus` (`RoleMenuPermissionHandler.ListMenus`, tree) does **not** return `is_active`
> (`repository.MenuRow` has no such field); the effective-permission query filters `m.is_active = true`.
> ⚠️ **UNCONFIRMED menu rename**: a SQL that renamed `MENU_PR` to "Office Service System (OF)", moved the three petty cash
> children under it and deactivated `MENU_PETTY_CASH` was run at one point and then reverted; its final state was never
> confirmed. Do NOT treat it as done — verify with `SELECT id, parent_id, menu_code, menu_name, is_active FROM menus ...` first.

> ⚠️ Memo menu ถูก rename + reorder แล้ว (ค่าปัจจุบันจริงจาก DB):
> - `MENU_MEMO` → menu_name = "ใบบันทึกขอซื้อ (Memo)", sort_order = 1
> - `MENU_MEMO_LIST` → menu_name = "รายการใบบันทึกขอซื้อ", sort_order = 1
> - `MENU_MEMO_CREATE` → menu_name = "สร้างใบบันทึกขอซื้อ", sort_order = 2
> - `MENU_MEMO_APPROVAL` → menu_name = "อนุมัติใบบันทึกขอซื้อ", sort_order = 3
> - `MENU_PR` → sort_order = 2
> - `MENU_PO` → sort_order = 3

---

### modules
```
id          bigint      NOT NULL  PK
module_code varchar(30) NOT NULL  UNIQUE
module_name varchar(100)NOT NULL
sort_order  integer     DEFAULT 0
is_active   boolean     DEFAULT true
created_at  timestamp   NOT NULL  DEFAULT now()
updated_at  timestamp   NOT NULL  DEFAULT now()
created_by  bigint      nullable
updated_by  bigint      nullable
```

---

### permissions / role_permissions / user_permissions
```
-- permissions
id, permission_key, permission_name, module_id, created_at, updated_at, created_by, updated_by

-- role_permissions
role_id, permission_id, created_at, created_by

-- user_permissions
user_id, permission_id, is_allow, created_at, updated_at, created_by, updated_by
```

---

### payment_log
```
id           bigint        NOT NULL  PK
doc_type     varchar(30)   NOT NULL  — CHECK IN ('PO','WO')
doc_id       bigint        NOT NULL
doc_no       varchar(30)   NOT NULL
amount_paid  numeric(18,2) NOT NULL  — CHECK <> 0 (ติดลบได้ = reverse)
paid_date    date          NOT NULL  DEFAULT CURRENT_DATE
paid_by      bigint        NOT NULL  — FK → users.id
remark       text          nullable
reverses_id  bigint        nullable  — FK → payment_log.id (self-ref, ใช้ mark ว่า row นี้ reverse row ไหน)
created_at   timestamp     NOT NULL  DEFAULT now()
created_by   bigint        NOT NULL  — FK → users.id
```

---

### petty_cash_requisition
```
id              bigint        NOT NULL  PK
pc_no           varchar(30)   NOT NULL  UNIQUE
pc_date         date          NOT NULL  DEFAULT CURRENT_DATE
requested_by    bigint        NOT NULL  — FK → users.id
purpose         text          nullable
currency        varchar(10)   NOT NULL  DEFAULT 'THB'
total_amount    numeric(18,4) NOT NULL  DEFAULT 0
use_discount    boolean       NOT NULL  DEFAULT false
discount_type   varchar(10)   NOT NULL  DEFAULT 'pct'  — CHECK ('pct'|'amt')
discount_amount numeric(18,4) NOT NULL  DEFAULT 0
use_vat         boolean       NOT NULL  DEFAULT false
vat_amount      numeric(18,4) NOT NULL  DEFAULT 0
use_wht         boolean       NOT NULL  DEFAULT false
wht_amount      numeric(18,4) NOT NULL  DEFAULT 0
net_amount      numeric(18,4) NOT NULL  DEFAULT 0
status          varchar(20)   NOT NULL  DEFAULT 'DRAFT'
                — CHECK: DRAFT|PENDING_APPROVAL|APPROVED|REJECTED|CANCELLED
approver_id     bigint        nullable  — FK → users.id
remarks         text          nullable
created_at      timestamp     NOT NULL  DEFAULT now()
updated_at      timestamp     NOT NULL  DEFAULT now()
created_by      bigint        NOT NULL
updated_by      bigint        nullable
```

### petty_cash_requisition_line
```
id               bigint        NOT NULL  PK
pc_id            bigint        NOT NULL  — FK → petty_cash_requisition.id
line_no          integer       NOT NULL
mat_code         varchar(20)   NOT NULL  — FK → material_code.mat_code
cost_subgroup_id bigint        nullable  — FK → cost_subgroup.id
description      text          nullable
qty              numeric(18,4) NOT NULL
unit_price       numeric(18,4) NOT NULL
amount           numeric(18,4) nullable
discount         numeric(18,4) NOT NULL  DEFAULT 0
disc_type        varchar(10)   NOT NULL  DEFAULT 'pct'  — CHECK ('pct'|'amt')
line_discount    numeric(18,4) NOT NULL  DEFAULT 0
line_vat         numeric(18,4) NOT NULL  DEFAULT 0
line_wht         numeric(18,4) NOT NULL  DEFAULT 0
line_net         numeric(18,4) NOT NULL  DEFAULT 0
wht_rate         numeric(5,2)  nullable
remarks          text          nullable
project_code     varchar(20)   NOT NULL  — FK → project.project_code
unit             varchar(50)   nullable  — 🆕 2026-10-26 (migration 027): หน่วย พิมพ์เอง/เติมจาก master ตอนเลือกวัสดุ; แถวเก่า NULL → อ่านกลับเป็นหน่วยของวัสดุ (COALESCE)
```

### petty_cash_status_log
```
id          bigint      NOT NULL  PK
pc_id       bigint      NOT NULL  — FK → petty_cash_requisition.id
from_status varchar(30) nullable
to_status   varchar(30) NOT NULL
changed_by  bigint      NOT NULL  — FK → users.id
changed_at  timestamp   NOT NULL  DEFAULT now()
remarks     text        nullable
```

---

### po_attachment / pr_attachment
```
id, [po_id|pr_id], file_name, file_path, file_size, file_type, uploaded_at, uploaded_by
```

---

### po_edit_log
```
id, po_id, edited_by, reason (NOT NULL), edited_at
```

---

### po_number_counter
> 🔄 2026-10-01 — `po_no` (และ `pr_no` → `pr_number_counter`, `memo_no` → `memo_number_counter`, โครงสร้างเหมือนกัน) generate
> **ตอนบันทึกเท่านั้น** ภายใน transaction เดียวกับ INSERT header ผ่าน `nextMonthlyNumber` (`internal/handlers/doc_number.go`,
> UPSERT ... RETURNING `last_seq`, เวลา Asia/Bangkok) บันทึกไม่สำเร็จ = rollback counter ไม่เกิดช่องเลขใหม่ ไม่มี reserve ฝั่ง client แล้ว
> (endpoint `reserve-number` / `next-number` ของ PR, PO และ memo ถูกลบแล้วทั้งหมด) รูปแบบ: `PRYYYYMM-NNNN`, `PO-YYYYMM-NNNN`, `MEM-YYMM-NNNN`.
```
year_month varchar(6) NOT NULL  PK  — 'YYYYMM'
last_seq   integer    NOT NULL  DEFAULT 0
```

---

### por_number_counter
> 🆕 2026-09-21 — pattern เดียวกับ `po_number_counter` generate `receive_no` ของ IC module รูปแบบ
> `IC-YYYYMM-NNNN` consume ตอน submit line-item รอบแรกที่สำเร็จของ IC PO Receive แล้วเก็บผลไว้ที่
> `ic_po_receive_document.receive_no` ดู [ic_po_receive_document](#ic_po_receive_document)
```
year_month varchar(6) NOT NULL  PK  — 'YYYYMM'
last_seq   integer    NOT NULL  DEFAULT 0
```

---

### po_status_log / pr_status_log
```
id, [po_id|pr_id], from_status, to_status (NOT NULL), changed_by, changed_at, remarks
```

---

### project
> 🆕 2026-09-26 — added `linked_warehouse_code`, see below. An earlier, now-abandoned attempt
> added `project_type` (`WAREHOUSE`/`PROJECT` enum) instead — that column was **dropped** and all
> code referencing it removed. Do not resurrect it; `linked_warehouse_code` is the only field that
> matters for this behavior.
```
id                    integer     NOT NULL  PK
project_code          varchar(20) NOT NULL  UNIQUE
project_name          varchar(200)NOT NULL
location_code         varchar(500)nullable  — 🔴 corrected 2026-10: was documented as varchar(20); live type is varchar(500) (free-text address, no FK)
start_date            date        nullable
end_date              date        nullable
status                varchar(20) NOT NULL  DEFAULT 'ACTIVE'
is_active             boolean     NOT NULL  DEFAULT true
owner_id              bigint      nullable  — FK → users.id, legacy "เจ้าของโครงการ" dropdown, ยัง accept ได้แต่ไม่ required/ไม่ขับเคลื่อนอะไรแล้ว
customer_id           bigint      nullable  — FK → customer.cus_id, dropdown "เจ้าของโครงการ" ตัวใหม่, ใช้คู่กับ owner_id ได้อิสระต่อกัน
budget_amount         numeric(18,4) NOT NULL DEFAULT 0
consultant_name       varchar(200)nullable
linked_warehouse_code varchar(20) nullable  — FK → warehouse.warehouse_code, 🆕 2026-09-26
project_kind          varchar     NOT NULL? — 'NEW' | 'VO' (CHECK). Read/written by project_handler.go; nullability/default not verified here.
job_codes             varchar[]   nullable  — array of job codes (validated against JobTypes by validateJobCodes)
vo_amount             numeric     — "มูลค่า VO" (separate from budget_amount); NEW needs budget_amount (vo_amount saved 0), VO needs vo_amount (budget saved 0). Exact type/default not verified here.
contract_amount, cost_amount — reported as existing project columns but NOT referenced by any Go code in this repo; columns NOT verified.
(other owner/customer-text columns used by the code and not listed above: project_owner_name, responsible_person_name,
 consultant_phone, dept_code — types not verified here)
created_at            timestamp   NOT NULL  DEFAULT now()
updated_at            timestamp   NOT NULL  DEFAULT now()
created_by            bigint      nullable
updated_by            bigint      nullable
```
> 🆕 2026-10 — `project_code` format `{year}-{customer_code}-{3-digit running no}` (e.g. `2026-LMT-001`). The handler
> (`project_handler.go` Create) allocates the running number from **`project_code_year_counter`** (one number per Asia/Bangkok
> year, shared by all customers). The `project_code_counter (code_year, cus_id, last_no)` table is NOT referenced by any Go code
> in this repo (apparently superseded) — do not use it.
`linked_warehouse_code`: `NULL` for a normal cost-tracked project. Set to a real `warehouse_code`
(e.g. `'FAC-S'`) for a project that is actually a warehouse proxy (e.g. `2026-WH-002`) — lets
`ic_project_movement` TRANSFER move stock between `stock_item` and this project's
`ic_project_cost_item`. See CLAUDE.md "Session learnings (2026-09-26)" for the full branch logic.

---

### purchase_order
> 🔴 **2026-07-27 — แยก status ออกเป็น 2 field แล้ว** (ก่อนหน้านี้ `status` เดียวรวมทั้ง
> approval flow และ receiving flow ปนกัน ทำให้ `PENDING_REAPPROVAL` กับ `PARTIALLY_RECEIVED`
> เก็บพร้อมกันไม่ได้) รัน migration `003_po_split_receive_status.sql` แล้วต้องใช้ตามนี้:
> - `status` = **สถานะอนุมัติเท่านั้น**: `DRAFT|PENDING_APPROVAL|APPROVED|REJECTED|PENDING_REAPPROVAL|CANCELLED`
> - `status_receive` = **สถานะรับของเท่านั้น**: `NOT_SENT|SENT|PARTIALLY_RECEIVED|RECEIVED`
> - ทั้งสอง field เป็นอิสระต่อกัน เช่น PO ที่กำลัง `PENDING_REAPPROVAL` แต่รับของไปแล้วบางส่วน
>   จะเป็น `status='PENDING_REAPPROVAL', status_receive='PARTIALLY_RECEIVED'` พร้อมกันได้ปกติ
```
id               bigint        NOT NULL  PK
po_no            varchar(30)   NOT NULL
po_date          date          NOT NULL  DEFAULT CURRENT_DATE
supplier_id      integer       nullable  — FK → supplier.id (clean-break migration off
                                            supplier_code, 2026-08-24 — no backfill,
                                            pre-migration rows are NULL here)
pr_id            bigint        nullable  — FK → purchase_request.id
rfq_id           bigint        nullable  — FK → rfq.id
currency         varchar(10)   NOT NULL  DEFAULT 'THB'
total_amount     numeric(18,4) NOT NULL  DEFAULT 0
vat_amount       numeric(18,4) NOT NULL  DEFAULT 0
net_amount       numeric(18,4) NOT NULL  DEFAULT 0
expected_date    date          nullable  — วันที่ส่งของที่คาดหวัง
status           varchar(30)   NOT NULL  DEFAULT 'DRAFT'
                 — สถานะอนุมัติเท่านั้น: DRAFT|PENDING_APPROVAL|APPROVED|REJECTED|PENDING_REAPPROVAL|CANCELLED
status_receive   varchar(20)   NOT NULL  DEFAULT 'NOT_SENT'
                 — สถานะรับของ แยกจาก status: NOT_SENT|SENT|PARTIALLY_RECEIVED|RECEIVED
order_type       varchar(30)   NOT NULL  DEFAULT 'stock'  — CHECK ('stock'|'cost'|'asset_machine'|'asset_office_equipment'|'asset_tools'), เหมือน purchase_request.order_type
job_code         varchar(20)   NOT NULL  — required เสมอ, auto-fill จาก pr.job_code ถ้าไม่ส่งมาและมี pr_id
payment_terms    varchar(100)  nullable
delivery_address text          nullable
remarks          text          nullable
use_discount     boolean       NOT NULL  DEFAULT false
discount_type    varchar(10)   NOT NULL  DEFAULT 'pct'
discount_amount  numeric(18,4) NOT NULL  DEFAULT 0
use_vat          boolean       NOT NULL  DEFAULT false
use_wht          boolean       NOT NULL  DEFAULT false
wht_amount       numeric(18,4) NOT NULL  DEFAULT 0
location_code    varchar(20)   nullable
location_text    varchar(200)  nullable
warehouse_code   varchar(20)   nullable
project_code     varchar(20)   nullable
requested_by     bigint        nullable  — FK → users.id
approver_id      bigint        nullable  — FK → users.id
ref              varchar(50)   nullable
created_at       timestamp     NOT NULL  DEFAULT now()
updated_at       timestamp     NOT NULL  DEFAULT now()
created_by       bigint        NOT NULL
updated_by       bigint        nullable
```

---

### purchase_order_line
> 💡 **หน้ารับเข้า (GRN) ใช้ field นี้ระบุ "PO ที่ยังรับไม่ครบ"**: filter
> `purchase_order.status IN ('APPROVED','SENT','PARTIALLY_RECEIVED')` ร่วมกับมี line ที่
> `status IN ('OPEN','PARTIAL')` — ดูรายละเอียด query ใน `CLAUDE.md` (backend) หัวข้อ
> "Session learnings (2026-07-27)"
```
id           bigint        NOT NULL  PK
po_id        bigint        NOT NULL  — FK → purchase_order.id
line_no      integer       NOT NULL
mat_code     varchar(20)   NOT NULL
pr_line_id   bigint        nullable  — FK → purchase_request_line.id (purchase_order_line_pr_line_id_fkey)
                 — 🔴 this FK is what blocks clearing/deleting purchase_request_line rows once a
                   non-CANCELLED PO line references them; confirmed live 2026-09-28 with
                   PR202609-0041 ↔ PO-202609-0015 and PR202609-0029 ↔ PO-202609-0003/0004 — see
                   CLAUDE.md's "Session learnings (2026-09-28)" #2/#7
qty_ordered  numeric(18,4) NOT NULL
qty_received numeric(18,4) NOT NULL  DEFAULT 0
unit_price   numeric(18,4) NOT NULL
amount       numeric(18,4) nullable
discount     numeric(18,4) NOT NULL  DEFAULT 0
disc_type    varchar(10)   NOT NULL  DEFAULT 'pct'
line_discount numeric(18,4) NOT NULL DEFAULT 0
line_vat     numeric(18,4) NOT NULL  DEFAULT 0
line_wht     numeric(18,4) NOT NULL  DEFAULT 0
line_net     numeric(18,4) NOT NULL  DEFAULT 0
wht_rate     numeric(5,2)  nullable
status       varchar(20)   NOT NULL  DEFAULT 'OPEN'  — OPEN|PARTIAL|RECEIVED|CANCELLED
cost_subgroup_id bigint    nullable  — FK → cost_subgroup.id, Cost Code ต่อบรรทัด
                 — explicit value ชนะเสมอ, ถ้าไม่ส่งและมี pr_line_id จะ auto-fill จาก
                   purchase_request_line.cost_subgroup_id
description  text          nullable
remarks      text          nullable
```

---

### purchase_request
```
id             bigint      NOT NULL  PK
pr_no          varchar(30) NOT NULL
pr_date        date        NOT NULL  DEFAULT CURRENT_DATE
requested_by   bigint      NOT NULL  — FK → users.id (purchase_request_requested_by_fkey)
warehouse_code varchar(20) nullable
required_date  date        nullable
status         varchar(20) NOT NULL  DEFAULT 'DRAFT'
priority       varchar(20) DEFAULT 'NORMAL'  — LOW|NORMAL|HIGH|URGENT
order_type     varchar(30) NOT NULL  DEFAULT 'stock'  — CHECK IN ('stock','cost','asset_machine','asset_office_equipment','asset_tools') — 'stock' = ซื้อเข้าคลัง, 'cost' = ซื้อเข้าโครงการ (cost)
pr_type        varchar(10) NOT NULL  DEFAULT 'PO_WO'  — CHECK IN ('PO_WO','PO_ONLY','WO_ONLY') — เก็บไว้เฉยๆ ยังไม่มีโมดูล WO จริง ไม่มี logic ต่อ
job_code       varchar    nullable  — 🔴 added 2026-09-28, was missing from this doc entirely though it's a real, actively-queried column (pr.go/pr_approval.go); one of the 12 fixed job type codes (MP/ME/MS/MF/MG/MH/FS/FP/FB/DE/RE/G)
dept_code      varchar(20) nullable  — 🔴 added 2026-09-28, was missing from this doc entirely; NO FK enforced live (confirmed: empty dept_code round-trips with zero DB error)
remarks        text        nullable
project_code   varchar(20) nullable
memo_id        bigint      nullable  — FK → memo.id
location_text  varchar(200)nullable
created_at     timestamp   NOT NULL  DEFAULT now()
updated_at     timestamp   NOT NULL  DEFAULT now()
created_by     bigint      nullable
updated_by     bigint      nullable
```
⚠️ This entry was reconstructed handler-side (grep on `pr.go`/`pr_approval.go`), not re-verified
column-by-column against `information_schema` — treat `job_code`'s exact varchar length as
unconfirmed until checked live.

---

### purchase_request_line
```
id              bigint        NOT NULL  PK
pr_id           bigint        NOT NULL  — FK → purchase_request.id
line_no         integer       NOT NULL
mat_code        varchar(20)   NOT NULL
qty_requested   numeric(18,4) NOT NULL
qty_reserved    numeric(18,4) NOT NULL  DEFAULT 0
qty_to_order    numeric(18,4) NOT NULL  DEFAULT 0
qty_ordered     numeric(18,4) NOT NULL  DEFAULT 0
status          varchar(20)   NOT NULL  DEFAULT 'OPEN'
cost_subgroup_id bigint       nullable
remarks         text          nullable
```

---

### rfq / rfq_line
```
-- rfq
id, rfq_no, rfq_date, supplier_id (FK → supplier.id — clean-break migration off
supplier_code, 2026-08-24, nullable, no backfill), pr_id, status (DEFAULT 'SENT'),
remarks, created_at, updated_at, created_by, updated_by

-- rfq_line
id, rfq_id, line_no, mat_code, qty, unit_price, currency (DEFAULT 'THB'),
lead_time_days, remarks
```

---

### roles
```
id          bigint      NOT NULL  PK
role_code   varchar(30) NOT NULL  UNIQUE
role_name   varchar(100)NOT NULL
description text        nullable
is_active   boolean     NOT NULL  DEFAULT true
level       integer     NOT NULL  DEFAULT 0
department  varchar(100)nullable
dept_code   varchar(20) nullable
created_at  timestamp   NOT NULL  DEFAULT now()
updated_at  timestamp   NOT NULL  DEFAULT now()
created_by  bigint      nullable
updated_by  bigint      nullable
```

---

### role_menu_permissions / role_menus
```
-- role_menu_permissions
id, role_id, menu_id, can_read, can_write, can_update, can_delete,
created_at, updated_at, created_by, updated_by

-- role_menus
role_id, menu_id, created_at, created_by
```

---

### stock_category
```
id          bigint      NOT NULL  PK
code        varchar(20) NOT NULL  UNIQUE
name        varchar(100)NOT NULL
description text        nullable
is_active   boolean     NOT NULL  DEFAULT true
created_at  timestamp   NOT NULL  DEFAULT now()
```

---

### stock_count / stock_count_line
```
-- stock_count
id, count_no, warehouse_code, count_date, status (DEFAULT 'DRAFT'),
remarks, approved_by, approved_at, created_at, updated_at, created_by, updated_by

-- stock_count_line
id, count_id, mat_code, zone_id, qty_system, qty_counted, qty_diff, remarks
```

---

### stock_inventory
> 🔴 2026-09-26 — confirmed **empty system-wide (0 rows)** as of this session. Not used by the
> linked-warehouse-projects feature (see [project](#project),
> CLAUDE.md "Session learnings (2026-09-26)") or any other live code path except the disabled
> Borrow/Return flow (`/stock/borrow/*` routes are unregistered — see the same session note). Do
> not build new features assuming this table is populated without checking `SELECT COUNT(*)` first.
```
id             bigint        NOT NULL  PK
item_id        bigint        NOT NULL  — FK → stock_item.id
location_code  varchar(20)   NOT NULL
warehouse_code varchar(20)   NOT NULL
qty_on_hand    numeric(18,4) NOT NULL  DEFAULT 0
qty_reserved   numeric(18,4) NOT NULL  DEFAULT 0
qty_available  numeric(18,4) nullable  — computed
updated_at     timestamp     NOT NULL  DEFAULT now()
```

---

### stock_item
> ✅ **ระบบ stock ที่ใช้งานจริง (2026-07-27)** — คู่กับ Borrow/Return module, `qty` ตัดตรงนี้ตอน
> borrow/requisition ได้รับอนุมัติ ผูกกับ `item_id` คนละตัวกับ `mat_code` (ไม่มี FK เชื่อมกัน แม้ค่า
> จะซ้ำได้) อย่าสับสนกับ `inventory`/`inventory_transaction` ด้านบนซึ่งไม่ได้ใช้งาน
```
id             bigint        NOT NULL  PK
mat_code       varchar(30)   NOT NULL  — ใช้ค่าเดียวกับ material_code แต่ไม่มี FK
item_name      varchar(255)  NOT NULL
description    text          nullable
category_id    bigint        nullable  — FK → stock_category.id
item_type      varchar(20)   NOT NULL  DEFAULT 'RETURNABLE'  — RETURNABLE|CONSUMABLE
tracking_type  varchar(10)   NOT NULL  DEFAULT 'sku'  — sku|serial
unit           varchar(50)   NOT NULL
qty            numeric(18,4) NOT NULL  DEFAULT 0  ← ตัดที่นี่เมื่อ borrow/requisition อนุมัติ
unit_cost      numeric(18,4) NOT NULL  DEFAULT 0
warehouse_code varchar(20)   NOT NULL  DEFAULT 'WH01'
location_code  varchar(20)   NOT NULL  DEFAULT 'SAL'
qr_code        text          nullable
is_active      boolean       NOT NULL  DEFAULT true
created_at     timestamp     NOT NULL  DEFAULT now()
updated_at     timestamp     NOT NULL  DEFAULT now()
created_by     bigint        nullable
updated_by     bigint        nullable
```

---

### stock_item_image
```
id         bigint      NOT NULL  PK  (nextval stock_item_image_id_seq)
item_id    bigint      NOT NULL  — FK → stock_item.id
file_path  text        NOT NULL
file_name  varchar(255)nullable
is_primary boolean     NOT NULL  DEFAULT false
sort_order integer     NOT NULL  DEFAULT 0
created_at timestamp   NOT NULL  DEFAULT now()
created_by bigint      nullable
```

---

### stock_reservation
```
id              bigint        NOT NULL  PK
reservation_no  varchar(30)   NOT NULL
item_id         bigint        NOT NULL  — FK → stock_item.id
location_code   varchar(20)   NOT NULL
qty_reserved    numeric(18,4) NOT NULL
qty_fulfilled   numeric(18,4) NOT NULL  DEFAULT 0
status          varchar(20)   NOT NULL  DEFAULT 'PENDING'
requested_by    bigint        NOT NULL  — FK → users.id
needed_by       date          nullable
purpose         text          nullable
ref_doc_type    varchar(20)   nullable
ref_doc_id      bigint        nullable
created_at      timestamp     NOT NULL  DEFAULT now()
updated_at      timestamp     NOT NULL  DEFAULT now()
cancelled_at    timestamp     nullable
```

---

### stock_transaction
```
id            bigint        NOT NULL  PK
txn_no        varchar(30)   NOT NULL
txn_type      varchar(20)   NOT NULL
item_id       bigint        NOT NULL  — FK → stock_item.id
from_location varchar(20)   nullable
to_location   varchar(20)   nullable
qty           numeric(18,4) NOT NULL
qty_before    numeric(18,4) nullable
qty_after     numeric(18,4) nullable
ref_doc_type  varchar(20)   nullable
ref_doc_id    bigint        nullable
remarks       text          nullable
txn_date      date          NOT NULL  DEFAULT CURRENT_DATE
created_at    timestamp     NOT NULL  DEFAULT now()
created_by    bigint        NOT NULL
```

---

### stock_transfer
> 🔴 **ตรวจสอบ live DB (2026-09-09): ไม่พบ table `stock_transfer` / `stock_transfer_line` /
> `stock_transfer_status_log` ใน `information_schema.tables` ของ instance ที่เชื่อมต่ออยู่** แม้ว่า
> CLAUDE.md session note (2026-08-16) จะบรรยายฟีเจอร์นี้ว่า "มีตารางจริงแล้ว" และ handler
> `internal/handlers/stock_transfer.go` ในโค้ดก็ยังอ้างถึงตารางเหล่านี้อยู่ — **ยังไม่ยืนยันสาเหตุ**
> (อาจเป็น dev DB คนละตัวกับที่ session นั้น apply migration, หรือ table ถูก DROP ภายหลัง) ก่อนแก้/รัน
> โค้ดที่พึ่งพา 3 table นี้ ต้องเช็ค `information_schema.tables` ของ instance ที่จะ deploy จริงก่อน
> เสมอ — schema ด้านล่างคงไว้ตามที่เคยบันทึกไว้เป็น reference เผื่อยังใช้ได้กับ instance อื่น
ใบย้ายคลัง (ย้ายคลัง). `transfer_type` กำหนดว่า field ไหนของ from_*/to_* ต้องมีค่า:
`WH_TO_WH` → from_warehouse_code + to_warehouse_code, `WH_TO_PROJECT` → from_warehouse_code +
to_project_code, `PROJECT_TO_WH` → from_project_code + to_warehouse_code.
```
id                   bigint        NOT NULL  PK  GENERATED ALWAYS AS IDENTITY
transfer_no          varchar(30)   NOT NULL
transfer_type        varchar(20)   NOT NULL  — WH_TO_WH | WH_TO_PROJECT | PROJECT_TO_WH
transfer_date        date          NOT NULL  DEFAULT CURRENT_DATE
from_warehouse_code  varchar(20)   nullable
from_project_code    varchar(20)   nullable
to_warehouse_code    varchar(20)   nullable
to_project_code      varchar(20)   nullable
requested_by         bigint        NOT NULL
purpose              text          nullable
remarks              text          nullable
status               varchar(20)   NOT NULL  DEFAULT 'DRAFT' — DRAFT | CONFIRMED | CANCELLED
checked_by           bigint        nullable
checked_at           timestamp     nullable
created_at           timestamp     NOT NULL  DEFAULT now()
updated_at           timestamp     NOT NULL  DEFAULT now()
created_by           bigint        NOT NULL
updated_by           bigint        nullable
```

### stock_transfer_line
```
id             bigint        NOT NULL  PK  GENERATED ALWAYS AS IDENTITY
transfer_id    bigint        NOT NULL  — FK → stock_transfer.id
line_no        integer       NOT NULL
item_id        bigint        NOT NULL  — FK → stock_item.id (source item for WH_TO_WH/WH_TO_PROJECT,
                                          destination item for PROJECT_TO_WH — see StockTransferHandler.Create)
mat_code       varchar(30)   NOT NULL
unit           varchar(50)   nullable
qty_requested  numeric(18,4) NOT NULL
qty_confirmed  numeric(18,4) nullable
remarks        text          nullable
```

### stock_transfer_status_log
```
id           bigint      NOT NULL  PK  GENERATED ALWAYS AS IDENTITY
transfer_id  bigint      NOT NULL  — FK → stock_transfer.id
from_status  varchar(20) nullable
to_status    varchar(20) NOT NULL
changed_by   bigint      NOT NULL
changed_at   timestamp   NOT NULL  DEFAULT now()
remarks      text        nullable
```

---

### requisition
ใบเบิกของ (คลัง → โครงการ). ตารางนี้มีอยู่ใน DB ก่อนหน้านี้แล้ว (ไม่ใช่ table ใหม่จาก session นี้)
แยกออกจาก `stock_transfer` โดยเจตนา — คนละ status flow, header ผูก project_code+warehouse_code
ตรงๆ ไม่มี transfer_type.
```
id             bigint        NOT NULL  PK  (nextval requisition_id_seq)
req_no         varchar(30)   NOT NULL  UNIQUE
project_code   varchar(20)   NOT NULL  — FK → project.project_code
warehouse_code varchar(20)   NOT NULL
requester_id   bigint        NOT NULL  — FK → users.id
req_date       date          NOT NULL  DEFAULT CURRENT_DATE
purpose        text          nullable
status         varchar(20)   NOT NULL  DEFAULT 'DRAFT' — DRAFT | SUBMITTED | ISSUED | CANCELLED
checked_by     bigint        nullable  — FK → users.id
checked_at     timestamp     nullable
remarks        text          nullable
created_at     timestamp     NOT NULL  DEFAULT now()
updated_at     timestamp     NOT NULL  DEFAULT now()
created_by     bigint        NOT NULL
updated_by     bigint        nullable
```

### requisition_line
```
id             bigint        NOT NULL  PK  (nextval requisition_line_id_seq)
req_id         bigint        NOT NULL  — FK → requisition.id
line_no        integer       nullable
stock_item_id  bigint        nullable  — FK → stock_item.id
mat_code       varchar(20)   NOT NULL
unit           varchar(50)   nullable
qty_requested  numeric(18,4) NOT NULL
qty_issued     numeric(18,4) NOT NULL  DEFAULT 0
unit_cost      numeric(18,4) nullable
total_cost     numeric(18,4) nullable
remarks        text          nullable
```

### requisition_status_log
```
id           bigint      NOT NULL  PK  (nextval requisition_status_log_id_seq)
req_id       bigint      NOT NULL  — FK → requisition.id
from_status  varchar(30) nullable
to_status    varchar(30) NOT NULL
changed_by   bigint      NOT NULL  — FK → users.id
changed_at   timestamp   NOT NULL  DEFAULT now()
remarks      text        nullable
```

---

### project_stock
ยอดวัสดุคงเหลือที่โครงการ อัปเดตโดย `RequisitionHandler.Issue` และ
`StockTransferHandler.Confirm` (WH_TO_PROJECT เพิ่ม, PROJECT_TO_WH ลด) — ไม่มี handler CRUD ตรงๆ
ของตัวเอง เขียนผ่าน helper `addToProjectStock`/`deductProjectStock` เท่านั้น.
```
id           bigint        NOT NULL  PK  GENERATED ALWAYS AS IDENTITY
project_code varchar(20)   NOT NULL
mat_code     varchar(30)   NOT NULL
unit         varchar(50)   nullable
qty_on_hand  numeric(18,4) NOT NULL  DEFAULT 0
updated_at   timestamp     NOT NULL  DEFAULT now()
-- UNIQUE (project_code, mat_code)
```

---

### storage_zone
```
id            integer     NOT NULL  PK
warehouse_id  integer     NOT NULL  — FK → warehouse.id
zone_code     varchar(20) NOT NULL
zone_name     varchar(100)NOT NULL
zone_type     varchar(20) nullable
created_at    timestamp   NOT NULL  DEFAULT now()
updated_at    timestamp   NOT NULL  DEFAULT now()
created_by    bigint      nullable
updated_by    bigint      nullable
```

---

### supplier
> 🔴 **2026-08-24 — `supplier_code` dropped entirely (clean-break migration, no backward
> compat).** `supplier.id` (the existing integer PK) is now the only identifier. Every
> table that used to reference suppliers via `supplier_code` (`purchase_order`, `grn`,
> `rfq`) was switched to a nullable `supplier_id` FK → `supplier.id` in the same migration
> — no backfill, so pre-migration rows have `supplier_id = NULL`. `work_order` is the one
> exception: it never had a real FK to `supplier` (its `supplier_code`/`supplier_name`/
> `supplier_address`/`supplier_phone` are free text, `supplier_name` still `NOT NULL`) and
> keeps that shape unchanged — it only gained an additional, decoupled, nullable
> `supplier_id` column for optional reporting linkage, not a hard requirement.
```
id                   integer     NOT NULL  PK
supplier_name        varchar(200)NOT NULL
supplier_short_name  varchar(50) nullable
tax_id               varchar(20) nullable
address              text        nullable
contact_name         varchar(100)nullable
contact_phone        varchar(20) nullable
contact_email        varchar(100)nullable
office_phone         varchar(20) nullable
fax                  varchar(20) nullable
payment_terms        varchar(50) nullable
currency             varchar(10) DEFAULT 'THB'
sales_person         varchar(100)nullable
is_active            boolean     NOT NULL  DEFAULT true
created_at           timestamp   NOT NULL  DEFAULT now()
updated_at           timestamp   NOT NULL  DEFAULT now()
created_by           bigint      nullable
updated_by           bigint      nullable
```

---

### unit
```
id        integer     NOT NULL  PK
unit_code varchar(20) NOT NULL  UNIQUE
unit_name varchar(50) NOT NULL
is_active boolean     NOT NULL  DEFAULT true
created_at timestamp  NOT NULL  DEFAULT now()
updated_at timestamp  NOT NULL  DEFAULT now()
created_by bigint     nullable
updated_by bigint     nullable
```

---

### user_menu_permissions
```
id         bigint   NOT NULL  PK
user_id    bigint   NOT NULL  — FK → users.id
menu_id    bigint   NOT NULL  — FK → menus.id
can_read   boolean  NOT NULL  DEFAULT false
can_write  boolean  NOT NULL  DEFAULT false
can_update boolean  NOT NULL  DEFAULT false
can_delete boolean  NOT NULL  DEFAULT false
created_at timestamp NOT NULL DEFAULT now()
updated_at timestamp NOT NULL DEFAULT now()
created_by bigint   nullable
updated_by bigint   nullable
```

---

### users
```
id            bigint      NOT NULL  PK
username      varchar(50) NOT NULL  UNIQUE
full_name     varchar(200)NOT NULL
email         varchar(100)nullable
password_hash text        nullable
is_active     boolean     NOT NULL  DEFAULT true
employee_code varchar(30) nullable
department    varchar(100)nullable
dept_code     varchar(20) nullable
location_code varchar(20) nullable
created_at    timestamp   NOT NULL  DEFAULT now()
updated_at    timestamp   NOT NULL  DEFAULT now()
created_by    bigint      nullable
updated_by    bigint      nullable
```

---

### user_roles
```
user_id    bigint    NOT NULL  — FK → users.id
role_id    bigint    NOT NULL  — FK → roles.id
created_at timestamp NOT NULL  DEFAULT now()
created_by bigint    nullable
```

---

### warehouse
```
id             integer     NOT NULL  PK
warehouse_code varchar(20) NOT NULL  UNIQUE
warehouse_name varchar(100)NOT NULL
address        text        nullable
is_active      boolean     NOT NULL  DEFAULT true
created_at     timestamp   NOT NULL  DEFAULT now()
updated_at     timestamp   NOT NULL  DEFAULT now()
created_by     bigint      nullable
updated_by     bigint      nullable
```

---

### work_order
> หนังสือสั่งจ้าง (subcontractor hiring document) — คนละเอกสารกับ purchase_order
```
id                       bigint        NOT NULL  PK
wo_no                    varchar(30)   NOT NULL  UNIQUE
wo_date                  date          NOT NULL  DEFAULT CURRENT_DATE
employer_name            varchar(200)  NOT NULL  — compose จาก branch dropdown ฝั่ง frontend
project_code             varchar(20)   nullable  — FK → project.project_code (ถ้าผูก)
project_scope_text       text          nullable
supplier_code            varchar(20)   nullable  — free text, NO FK to supplier (never had one,
                                                    confirmed live 2026-08-24). Untouched by the
                                                    supplier_code→supplier_id migration below.
supplier_id              integer       nullable  — 🆕 2026-08-24, FK → supplier.id, optional/
                                                    decoupled — purely additive for reporting,
                                                    not authoritative; supplier_code/name/address/
                                                    phone stay the source of truth for this doc.
supplier_name            varchar(200)  NOT NULL
contact_person           varchar(100)  nullable
supplier_address         text          nullable
supplier_phone           varchar(50)   nullable
contract_type            varchar(20)   NOT NULL  DEFAULT 'LABOR_MATERIAL'
                         — 🆕 2026-10 (dev only): chk_wo_contract_type now allows LABOR_MATERIAL | LABOR_ONLY | RENTAL | SERVICE
work_system              varchar(5)    NOT NULL  — P | E | S   — 🔴 DIFFERS BY ENVIRONMENT:
                         **dev**: text[] ARRAY, chk_wo_work_system allows an array within P,E,S,MP,ME,MS,MF,MG,MH (applied on dev only).
                         **UAT**: still a single varchar with CHECK (P, E or S) — UAT needs a SEPARATE migration design before
                         the new code can run there. The line above is the old/UAT shape.
contract_description     text          nullable  — 🔴 corrected 2026-10: documented as varchar(30) but is text (handler caps at 2000 chars). "dropdown code" note is old.
project_name_text        varchar(200)  nullable  — 🆕 2026-10 (dev only). Exactly one of project_code / project_name_text is set (handler rule).
                         project_code is varchar(20) nullable with an FK → project.project_code.
contract_amount          numeric(18,2) NOT NULL  DEFAULT 0
vat_rate                 numeric(5,2)  NOT NULL  DEFAULT 7.00   -- 🔴 legacy, ดูหมายเหตุ
wht_rate                 numeric(5,2)  NOT NULL  DEFAULT 3.00   -- 🔴 legacy, ดูหมายเหตุ
advance_pct              numeric(5,2)  NOT NULL  DEFAULT 0
advance_amount           numeric(18,2) NOT NULL  DEFAULT 0     -- label ใน UI: "เงินงวดสัญญา"
progress_payment_note    text          nullable
retention_pct            numeric(5,2)  NOT NULL  DEFAULT 5.00
advance_deduct_pct       numeric(5,2)  NOT NULL  DEFAULT 0
other_deduction_note     text          nullable
start_date               date          nullable
duration_days            integer       nullable
end_date                 date          nullable
penalty_pct_per_day      numeric(5,2)  NOT NULL  DEFAULT 0
warranty_years           integer       NOT NULL  DEFAULT 1
has_penalty              boolean       NOT NULL  DEFAULT false  -- 🆕 2026-10-25: 8.1 เบี้ยปรับ มี/ไม่มี (อัตราคงที่ 1.00% ของมูลค่างาน/วัน แสดงเป็นข้อความ ไม่ได้เก็บ)
warranty_note            text          nullable                 -- 🆕 2026-10-25: 8.2 ประกันผลงาน 1 ปี (free text); แทน warranty_years ในฟอร์ม (คอลัมน์เดิมยังอยู่)
ref_no                   varchar(50)   nullable
other_terms              text          nullable
cost_code                varchar(50)   nullable   -- 🔴 DEPRECATED, ดูหมายเหตุ
status                   varchar(20)   NOT NULL  DEFAULT 'DRAFT'
                         — DRAFT|PENDING_APPROVAL|APPROVED|REJECTED|CANCELLED
use_discount             boolean       NOT NULL  DEFAULT false
discount_type            varchar(20)   nullable  — 'PERCENT'|'AMOUNT'
use_vat                  boolean       NOT NULL  DEFAULT true
use_wht                  boolean       NOT NULL  DEFAULT true
total_amount             numeric(18,2) NOT NULL  DEFAULT 0   -- subtotal ก่อนหักส่วนลด
discount_amount          numeric(18,2) NOT NULL  DEFAULT 0
vat_amount               numeric(18,2) NOT NULL  DEFAULT 0
wht_amount               numeric(18,2) NOT NULL  DEFAULT 0
net_amount               numeric(18,2) NOT NULL  DEFAULT 0
entered_by / entered_at / section_head_id / section_head_signed_at /
authorized_by / authorized_at / subcontractor_signed_name / subcontractor_signed_at
remarks, created_at, updated_at, created_by, updated_by  — เหมือนเดิม ไม่เปลี่ยน
```
> 🔴 `work_order.vat_rate`/`wht_rate` (คอลัมน์เดิมจาก schema แรกสุด) ไม่ได้ใช้จากโค้ดใหม่แล้ว —
> ถูกแทนที่ด้วย `work_order_line.vat_rate`/`wht_rate` ต่อบรรทัด บวก `use_vat`/`use_wht` ระดับ
> header ยังไม่ลบคอลัมน์เดิม รอ confirm กับทีมก่อน
>
> 🔴 `work_order.cost_code` (คอลัมน์เดิม) ก็ deprecated เช่นกัน แทนที่ด้วยตาราง
> `work_order_line` ทั้งหมด
>
> 🔴 **2026-09-21 — `advance_pct`, `advance_amount`, `retention_pct`, `penalty_pct_per_day`,
> `progress_payment_note` deprecated สำหรับข้อมูลใหม่แล้ว** หน้า create/edit WO ไม่อ่าน/เขียน 5
> คอลัมน์นี้อีกต่อไป แทนที่ด้วย 3 ตารางใหม่ [work_order_payment_installment](#work_order_payment_installment),
> [work_order_retention](#work_order_retention), [work_order_penalty](#work_order_penalty) — ยังไม่ลบ
> คอลัมน์เดิมออกจาก DB เพราะ `WorkOrderPrintStandard.tsx`/`WorkOrderDetailPage.tsx` (frontend) ยังอ่าน
> ค่าเดิมอยู่ — WO เก่าจะยังเห็นค่าเดิมได้ปกติ แต่ WO ที่ถูกแก้ไขหลังจุดนี้ 5 คอลัมน์นี้จะเริ่ม stale
> (ไม่มีใครเขียนอัปเดตอีก) ยังไม่ได้แก้ไข รอ task แยก

---

### work_order_cost_code
> 🔴 **deprecated** (ดู Important Notes ด้านบน) — multi-select cost_code แบบแรกก่อนเปลี่ยนเป็น
> `work_order_line` เต็มรูปแบบ ยังอยู่ใน DB จริง แต่โค้ดปัจจุบันไม่เขียน/อ่านตารางนี้แล้ว
```
id         bigint      NOT NULL  PK
wo_id      bigint      NOT NULL  — FK → work_order.id
cost_code  varchar(50) NOT NULL
remarks    varchar(255)nullable
created_at timestamp   NOT NULL  DEFAULT now()
created_by bigint      NOT NULL
-- UNIQUE (wo_id, cost_code)
```

---

### work_order_line
```
id          bigint        NOT NULL  PK
wo_id       bigint        NOT NULL  — FK → work_order.id
sort_order  integer       NOT NULL  DEFAULT 0
cost_code   varchar(50)   NOT NULL  — แทนที่ item/material reference ของ PO
description text          nullable
qty         numeric(18,4) NOT NULL  DEFAULT 0
unit_price  numeric(18,4) NOT NULL  DEFAULT 0
amount      numeric(18,2) GENERATED ALWAYS AS (qty * unit_price) STORED  -- mirror PO
disc        numeric(18,2) NOT NULL  DEFAULT 0
disc_type   varchar(20)   nullable  — 'PERCENT'|'AMOUNT'
vat_rate    numeric(5,2)  NOT NULL  DEFAULT 7.00   -- ของใหม่ ไม่ mirror จาก PO
wht_rate    numeric(5,2)  nullable  — CHECK (1,3,5) mirror จาก PO
created_at  timestamp     NOT NULL  DEFAULT now()
created_by  bigint        NOT NULL
```

---

### work_order_status_log / work_order_attachment
> mirror `po_status_log` / `po_attachment` — ไม่มีอะไรเปลี่ยนจากฉบับ schema แรกสุด

---

### work_order_payment_installment
> 🆕 2026-09-21 — งวดชำระเงินของ WO แทนที่ `advance_pct`/`advance_amount` (ดูหมายเหตุ deprecated
> ใน [work_order](#work_order)) หลายแถวต่อ 1 WO, save แบบ full-replace (`DELETE ... WHERE NOT (id =
> ANY(keepIDs))` ตามด้วย upsert ทีละแถว) ทุกครั้งที่บันทึกเงื่อนไขการชำระ
```
id                  bigint        NOT NULL  PK  GENERATED ALWAYS AS IDENTITY
wo_id               bigint        NOT NULL  — FK → work_order.id
installment_no      integer       nullable
description         text          nullable
percent_of_contract numeric(5,2)  nullable
amount              numeric(18,2) nullable
due_date            date          nullable
payment_status      varchar(20)   NOT NULL  DEFAULT 'UNPAID'  — UNPAID|PAID
paid_date           date          nullable  — auto-set = today ถ้า payment_status='PAID' และไม่ส่งมา
remarks             text          nullable
created_at          timestamp     NOT NULL  DEFAULT now()
updated_at          timestamp     NOT NULL  DEFAULT now()
created_by          bigint        nullable
updated_by          bigint        nullable
```

---

### work_order_retention
> 🆕 2026-09-21 — เงินประกันผลงานของ WO แทนที่ `retention_pct` (ดูหมายเหตุ deprecated ใน
> [work_order](#work_order)) save แบบ full-replace เหมือน work_order_payment_installment
```
id                  bigint        NOT NULL  PK  GENERATED ALWAYS AS IDENTITY
wo_id               bigint        NOT NULL  — FK → work_order.id
description         text          nullable
percent_of_contract numeric(5,2)  nullable
amount              numeric(18,2) nullable
remarks             text          nullable
created_at          timestamp     NOT NULL  DEFAULT now()
updated_at          timestamp     NOT NULL  DEFAULT now()
created_by          bigint        nullable
updated_by          bigint        nullable
```

---

### work_order_penalty
> 🆕 2026-09-21 — ค่าปรับของ WO แทนที่ `penalty_pct_per_day` (ดูหมายเหตุ deprecated ใน
> [work_order](#work_order)) save แบบ full-replace เหมือน 2 ตารางข้างบน
```
id                   bigint        NOT NULL  PK  GENERATED ALWAYS AS IDENTITY
wo_id                bigint        NOT NULL  — FK → work_order.id
description          text          nullable
percent_per_day      numeric(5,2)  nullable
contract_start_date  date          nullable
contract_end_date    date          nullable
remarks              text          nullable
created_at           timestamp     NOT NULL  DEFAULT now()
updated_at           timestamp     NOT NULL  DEFAULT now()
created_by           bigint        nullable
updated_by           bigint        nullable
```

---

### wo_contractor_log
> 🆕 2026-10-25 (migration `020_wo_contractor_log.sql`) — หน้า "บันทึกงานของผู้รับเหมาตามใบสั่งจ้าง" tab ข้อมูลเอกสาร.
> ผู้รับจ้าง / โครงการของ WO / ลักษณะสัญญา **ไม่เก็บซ้ำ** อ่านสดจาก `work_order` (+ `supplier`) ทุกครั้ง
```
id            bigint       NOT NULL  PK  GENERATED ALWAYS AS IDENTITY
wo_id         bigint       NOT NULL  — FK → work_order.id
project_code  varchar(20)  nullable  — FK → project.project_code  (ช่อง "PJ" แยกจากโครงการของ WO)
created_at / updated_at timestamp NOT NULL DEFAULT now(); created_by / updated_by bigint nullable
```

### wo_contractor_log_term
```
id          bigint        NOT NULL  PK  GENERATED ALWAYS AS IDENTITY
log_id      bigint        NOT NULL  — FK → wo_contractor_log.id  ON DELETE CASCADE
item_type   varchar(20)   NOT NULL  — CHECK IN ('CONTRACT','ADVANCE','RETENTION');  UNIQUE (log_id, item_type)
percent     numeric(7,2)  nullable
amount      numeric(18,2) nullable
accumulate  numeric(18,2) nullable   — กรอกเอง (ยังไม่ได้คำนวณจากบิล)
balance     numeric(18,2) nullable   — กรอกเอง
created_at / updated_at timestamp NOT NULL DEFAULT now()
```

### wo_contractor_log_bill
> 🆕 2026-10-25 (migration `021_wo_contractor_log_bill.sql`) — tab ประเภทรับวางบิล. `subtotal` (รวมเป็นเงิน (1)) และ
> `net_amount` (จ่ายสุทธิ) **คำนวณใหม่ฝั่ง backend ทุกครั้งที่บันทึก** จากตาราง `_line`:
> subtotal = ADV + PROGRESS − ADV_DEDUCT + VAT ; net = subtotal − RETENTION − WHT − OTHER
```
id                      bigint        NOT NULL  PK  GENERATED ALWAYS AS IDENTITY
log_id                  bigint        NOT NULL  — FK → wo_contractor_log.id  ON DELETE CASCADE
bill_type               varchar(20)   NOT NULL  — CHECK IN ('ADV','PROGRESS','RETENTION')
installment_no          integer       nullable  — "งวดที่"
ap_voucher_no           varchar(50)   nullable  — ฝ่ายบัญชีกรอก (ยังไม่ได้จำกัดสิทธิ์)
pay_to                  varchar(200)  nullable  — default = ชื่อผู้รับจ้างของ WO, แก้ได้
credit_term_days        integer       nullable  — default จาก supplier.payment_terms (เลขตัวแรกในข้อความ เช่น "30  วัน")
description             text          nullable
progress_installment_no integer       nullable  — งวดงานของ WO (work_order_payment_installment.installment_no) ที่เลือกใน "เงินงวดนี้"
wht_type                varchar(50)   nullable  — ค่าจ้างรับเหมา / ค่าบริการ / ค่าเช่า / ค่าขนส่ง (ข้อความอิสระ)
subtotal                numeric(18,2) NOT NULL  DEFAULT 0
net_amount              numeric(18,2) NOT NULL  DEFAULT 0
status                  varchar(20)   NOT NULL  DEFAULT 'DRAFT'  — CHECK IN ('DRAFT','SAVED')
created_at / updated_at timestamp NOT NULL DEFAULT now(); created_by / updated_by bigint nullable
```

### wo_contractor_log_bill_line
```
id         bigint        NOT NULL  PK  GENERATED ALWAYS AS IDENTITY
bill_id    bigint        NOT NULL  — FK → wo_contractor_log_bill.id  ON DELETE CASCADE
line_code  varchar(20)   NOT NULL  — CHECK IN ('ADV','PROGRESS','ADV_DEDUCT','VAT','RETENTION','WHT','OTHER');  UNIQUE (bill_id, line_code)
percent    numeric(7,2)  nullable
amount     numeric(18,2) NOT NULL  DEFAULT 0
```
บรรทัดตามสเก็ตช์: 1 ADV=เงินเบิกล่วงหน้า, 2 PROGRESS=เงินงวดนี้, 3 ADV_DEDUCT=หักเงินจ่ายล่วงหน้า, 4 VAT, 5 RETENTION=หักเงินประกันผลงาน,
6 WHT=หัก ณ ที่จ่าย, 7 OTHER=หักอื่นๆ

### wo_contractor_log_bill_invoice
```
id             bigint       NOT NULL  PK  GENERATED ALWAYS AS IDENTITY
bill_id        bigint       NOT NULL  — FK → wo_contractor_log_bill.id  ON DELETE CASCADE
line_no        integer      NOT NULL
invoice_no     varchar(50)  nullable
invoice_date   date         nullable
delivery_date  date         nullable   -- ป้าย "วันที่ส่งมอบงาน" (ลายมือในสเก็ตช์อ่านยาก — ยืนยันชื่อคอลัมน์อีกครั้ง)
bill_date      date         nullable   -- วันที่วางบิล
pay_date       date         nullable   -- วันที่จ่าย
```

---

### work_order menus
```
MENU_WO           — หนังสือสั่งจ้าง (WO)     sort_order=4  (หลัง PO=3, ก่อน STOCK=5)
MENU_WO_LIST      — รายการหนังสือสั่งจ้าง      sort_order=1 (child)
MENU_WO_CREATE    — สร้างหนังสือสั่งจ้าง       sort_order=2 (child)
MENU_WO_APPROVAL  — อนุมัติหนังสือสั่งจ้าง      sort_order=3 (child)
```
ชื่อเมนู parent ปัจจุบัน: **"หนังสือสั่งจ้าง (WO)"** (เปลี่ยนจาก "(Work Order)" ตามที่ขอทีหลัง)

> 🆕 2026-10-26 — `MENU_WO_CONTRACTOR_LOG` (เพิ่มโดย 018) **ถูกลบแล้วด้วย `026_remove_menu_contractor_log.sql`**: บันทึกงานผู้รับเหมาเปิดจากหน้าการเงิน > ติดตามการจ่ายเงิน > WO แทนการมีเมนูของตัวเอง
> (ข้อความ 2026-10-25 ด้านบนที่ว่าเพิ่มเมนูนี้ถือว่าล้าสมัย). `MENU_PO_COST_BUDGET` กลับเป็น sort_order 9.

> 🆕 2026-10-25 — สถานะจริงใน DB (dev): `MENU_WO` (id 51) **is_active=false** และไม่มีลูกเหลือ; เมนูย่อย WO (`MENU_WO_CREATE`/`MENU_WO_LIST`/`MENU_WO_APPROVAL`)
> อยู่ใต้ `MENU_PO` ("PO/WO Procurement ระบบจัดซื้อจัดจ้าง", id 5) แล้ว. เพิ่ม `MENU_WO_CONTRACTOR_LOG` (id 71,
> "บันทึกงานของผู้รับเหมาตามใบสั่งจ้าง", path `/work-order/contractor-log`) ใต้ `MENU_PO`, sort_order=9 (ก่อน `MENU_PO_COST_BUDGET`=10)
> — migrations `018_menu_contractor_work_log.sql` + `019_menu_contractor_log_reorder.sql`. สิทธิ์ของเมนูใหม่ต้องให้ผ่าน permission matrix เอง (ไม่มี grant ใน SQL).

---

## Tables ที่อาจไม่ได้ใช้ (ตรวจสอบ row_count ก่อน DROP)

```sql
SELECT
    t.table_name,
    (xpath('/row/cnt/text()',
        query_to_xml('SELECT COUNT(*) AS cnt FROM public.' || t.table_name, false, false, ''))
    )[1]::text::int AS row_count
FROM information_schema.tables t
WHERE t.table_schema = 'public'
  AND t.table_type = 'BASE TABLE'
ORDER BY row_count ASC, t.table_name;
```

ผลที่ได้ row_count = 0 ให้พิจารณา DROP ทีละตัว ระวัง FK constraint ก่อน DROP ทุกครั้ง
---

### 🆕 2026-10-01 — ic_project_receipt_pool (cost receive target) and the cost return rule
- `ic_project_receipt_pool` (`project_code`, `mat_code`, `cost_subgroup_id`, `qty_received`, `qty_issued`, `last_unit_cost`, …):
  where an **order_type='cost' PO receive** posts. Available = `qty_received - qty_issued`; CHECK `qty_issued <= qty_received`.
  Not `ic_project_cost_item` — that is credited later by movement ISSUE/TRANSFER (or PR submit).
- `ic_project_receipt_pool_transaction.txn_type` CHECK: `'RECEIVE' | 'ISSUE_OUT' | 'RETURN'` (RETURN = supplier return, negative qty,
  `ref_type='PO'`, `po_id`/`po_line_id` set). No qty_before/qty_after columns.
- Cost return deducts from the pool's available balance first (lowers `qty_received`), then the remainder from
  `ic_project_cost_item.qty_on_hand` (logged in `ic_project_cost_item_transaction` with `ref_type='PO'`).

---

### 🆕 2026-10 — tables missing from the index above (columns verified only where stated)
> All schema changes in this project are applied by hand in pgAdmin — no new files under `migrations/` (standing policy).
> Which environment has each table is not verified unless stated.

- **project_job_share** — **applied on dev only (NOT on UAT)**. Columns: `project_id` (FK → project(id) ON DELETE CASCADE),
  `job_code varchar(10)`, `share_percent numeric(5,2)` CHECK `>0 AND <=100`, `created_at`, `created_by`; PK `(project_id, job_code)`.
  Deferred constraint trigger `trg_project_job_share_total` rejects a total above 100 per project. Used by
  `internal/handlers/project_job_share.go` (replace-on-save: DELETE then INSERT in the project tx). `share_amount` is derived, never stored.
- **project_responsible_person** — PK `(project_id, user_id)`, FK ON DELETE CASCADE; code also writes `created_by`
  (`project_handler.go`). Other columns not verified.
- **project_code_year_counter** — `(code_year, last_no)`; used for project_code (see `project` above).
- **project_code_counter** — `(code_year, cus_id, last_no)`; not referenced by Go code in this repo. Columns not verified.
- **doc_number_counter** — `(prefix, year_month, last_seq)`, PK/unique on `(prefix, year_month)`; used by `doc_number.go` for IS-/TF- movement numbers.
- **pc_number_counter**, **ret_number_counter** — monthly counters `(year_month, last_seq)` via `nextMonthlyNumber`
  (petty cash number; PO return `RT-YYYYMM-NNNN`). Other columns not verified.
- **ic_po_return_document** — `po_id, return_no, return_date, remarks, created_by` (+ `id`; others not verified) — written by `ic.go` return-lines.
- **ic_po_return_line** — `return_id, line_no, po_line_id, mat_code, cost_subgroup_id, return_qty, remarks` (+ `id`; others not verified).
- **payment_installment** — generic installments: `doc_type, doc_id, installment_no, percent, amount, description, is_paid, paid_at, paid_by, created_by, updated_by`
  (+ `id`; others not verified) — `finance_installments.go`, `finance.go`.
- **petty_cash_attachment** — `pc_id, file_name, file_path, file_size, file_type, uploaded_by` (+ `id`; others not verified).
- **wht_income_type** — `id, code, label_th, rate, is_active, sort_order` as read by `petty_cash.go`; other columns not verified.

---

### 🆕 2026-10-19 — project_cost_budget (per-project, per-cost-code budget)
> **Applied on dev only (NOT on UAT)** — by hand in pgAdmin, no migration file (project policy). Columns confirmed via
> `information_schema.columns` on the dev DB (`current_database()` = `postgres`) on 2026-10-19; table had 0 rows when verified.
```
id                bigint        NOT NULL  PK  GENERATED ALWAYS AS IDENTITY
project_id        integer       NOT NULL  FK → project(id) ON DELETE CASCADE
cost_subgroup_id  integer       NOT NULL  FK → cost_subgroup(id)   -- integer, same as cost_subgroup.id
budget_amount     numeric(18,2) NOT NULL  DEFAULT 0   CHECK (budget_amount >= 0)
created_at        timestamp     NOT NULL  DEFAULT now()
updated_at        timestamp     NOT NULL  DEFAULT now()   -- not auto-maintained; the handler must set it
created_by        bigint        nullable
updated_by        bigint        nullable
UNIQUE (project_id, cost_subgroup_id)
index on project_id
```
- **Trigger `trg_project_cost_budget_item_only`** (BEFORE INSERT OR UPDATE OF cost_subgroup_id, function
  `trg_project_cost_budget_item_only()`): rejects a `cost_subgroup_id` whose `is_head` OR `is_major` is true. Only ITEM subgroups
  (`NOT is_head AND NOT is_major`) may hold budget; Head / Major budgets are never stored, they are rolled up in the backend.
- The trigger fires only on writes to this table. The Head / Major toggles guard the other direction in code (`rejectIfHasBudget`,
  `cost_code_handler.go`) — nothing at DB level stops flipping a subgroup that already has a budget row.
- Read by `CostBudgetDetail` (`po_cost_budget_detail.go`) via LEFT JOIN. **No endpoint writes it yet.**
- Constraint names, trigger function body and index name were taken from the DDL proposed in the session, not re-read from `pg_constraint`/`pg_trigger`.

### 🆕 2026-12 — push_subscription, admin push menu, memo number prefixes, PR one-use rule

**`push_subscription`** (057) — Web Push devices, one row per browser / device.
`id, user_id → users (ON DELETE CASCADE), endpoint (UNIQUE), p256dh, auth, user_agent varchar(300), created_at timestamp`.
The endpoint moves to whoever signs in on that browser; a row is deleted when the push service answers 404/410.
Logout does not delete it.

**Menu `MENU_ADMIN_PUSH_DEVICES`** (118) — child of `MENU_ADMIN`, path `/admin/push-devices`. read = list, write = send a test.
Granted to role `ADMIN_CENTER`. Test acknowledgements are kept in API memory only (no table).

**`purchase_request_line.memo_pd_item_id`** (117) — `→ memo_pd_item(id) ON DELETE SET NULL`: which Memo PD item the PR line took.

**Memo numbers** (116) — project Memo `MPJyymm-NNNN` (was `MEMPJ`), Memo PD `MPDyyyymm-NNNN` (was `MEMPD`); digits unchanged.
Copies of the number: `approval_request.doc_no`, `payment_log.doc_no`, `notification.doc_no` / `message`,
`memo_line_reduction.reason`. `erp_audit_log` keeps the old text.

**PR is used by a PO or a work order, never both** (no schema change) — `work_order.pr_id` (WO not CANCELLED / REJECTED)
blocks a PO; `purchase_order.pr_id` / `pr_line_id` (active PO) blocks a WO. A WO shows the linked PR's `pr_attachment`
files read-only (not copied into `work_order_attachment`).


---

<!-- SCHEMA:BEGIN (generated from the dev database, do not edit by hand) -->
## Schema reference — all 151 tables

Generated 2026-12-22 from the dev database (information only; UAT/PROD may lag behind). Where this section and the notes above disagree, this section is the newer one for columns and constraints.

### ap_override_log (schema)

| column | type | null | default |
|---|---|---|---|
| id | bigint | NO | nextval('ap_override_log_id_seq'::regclass) |
| doc_type | character varying(10) | NO |  |
| doc_id | bigint | NO |  |
| bill_id | bigint | YES |  |
| action | character varying(30) | NO |  |
| reason | text | NO |  |
| created_by | bigint | YES |  |
| created_at | timestamp with time zone | NO | now() |

- PRIMARY KEY (id)
- FOREIGN KEY (created_by) REFERENCES users(id)
- CHECK (((doc_type)::text = ANY ((ARRAY['PO'::character varying, 'WO'::character varying, 'PC'::character varying])::text[])))

### approval_config (schema)

| column | type | null | default |
|---|---|---|---|
| id | bigint | NO |  |
| doc_type | character varying(30) | NO |  |
| step_no | integer | NO |  |
| step_name | character varying(200) | NO |  |
| approver_role_id | bigint | YES |  |
| min_amount | numeric(18,4) | YES |  |
| max_amount | numeric(18,4) | YES |  |
| is_active | boolean | NO | true |
| created_at | timestamp without time zone | NO | now() |
| updated_at | timestamp without time zone | NO | now() |
| created_by | bigint | YES |  |
| updated_by | bigint | YES |  |

- PRIMARY KEY (id)
- UNIQUE (doc_type, step_no)
- FOREIGN KEY (approver_role_id) REFERENCES roles(id)
- FOREIGN KEY (created_by) REFERENCES users(id)
- FOREIGN KEY (updated_by) REFERENCES users(id)

### approval_delegation (schema)

| column | type | null | default |
|---|---|---|---|
| id | bigint | NO |  |
| doc_type | character varying(30) | YES |  |
| user_id | bigint | NO |  |
| reason | text | YES |  |
| created_at | timestamp without time zone | NO | now() |
| created_by | bigint | YES |  |

- PRIMARY KEY (id)
- FOREIGN KEY (created_by) REFERENCES users(id)
- FOREIGN KEY (user_id) REFERENCES users(id)

### approval_doc_types (schema)

| column | type | null | default |
|---|---|---|---|
| id | bigint | NO |  |
| doc_type | character varying(30) | NO |  |
| doc_label | character varying(200) | NO |  |
| is_active | boolean | NO | true |
| created_at | timestamp without time zone | NO | now() |
| updated_at | timestamp without time zone | NO | now() |
| created_by | bigint | YES |  |
| updated_by | bigint | YES |  |
| table_name | character varying(50) | YES |  |
| id_column | character varying(50) | YES | 'id'::character varying |
| status_column | character varying(50) | YES | 'status'::character varying |
| approved_value | character varying(30) | YES | 'APPROVED'::character varying |
| rejected_value | character varying(30) | YES | 'REJECTED'::character varying |
| status_log_table | character varying(50) | YES |  |
| status_log_fk_column | character varying(50) | YES |  |

- PRIMARY KEY (id)
- UNIQUE (doc_type)
- FOREIGN KEY (created_by) REFERENCES users(id)
- FOREIGN KEY (updated_by) REFERENCES users(id)

### approval_limit (schema)

| column | type | null | default |
|---|---|---|---|
| id | bigint | NO |  |
| user_id | bigint | NO |  |
| doc_type | character varying(30) | NO |  |
| max_amount | numeric(18,2) | YES | 0 |
| created_at | timestamp without time zone | NO | now() |
| created_by | bigint | YES |  |

- PRIMARY KEY (id)
- UNIQUE (user_id, doc_type)
- FOREIGN KEY (created_by) REFERENCES users(id)
- FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
- CHECK (((doc_type)::text = ANY ((ARRAY['PO'::character varying, 'PETTY_CASH'::character varying, 'WO'::character varying])::text[])))
- CHECK ((max_amount >= (0)::numeric))

### approval_log (schema)

| column | type | null | default |
|---|---|---|---|
| id | bigint | NO |  |
| approval_id | bigint | NO |  |
| doc_type | character varying(30) | NO |  |
| doc_id | bigint | NO |  |
| doc_no | character varying(30) | NO |  |
| step_no | integer | NO |  |
| action | character varying(20) | NO |  |
| action_by | bigint | NO |  |
| action_at | timestamp without time zone | NO | now() |
| comments | text | YES |  |
| old_status | character varying(20) | YES |  |
| new_status | character varying(20) | YES |  |
| ip_address | inet | YES |  |
| user_agent | text | YES |  |

- PRIMARY KEY (id)
- FOREIGN KEY (action_by) REFERENCES users(id)
- FOREIGN KEY (approval_id) REFERENCES approval_request(id)
- CHECK (((action)::text = ANY (ARRAY['SUBMIT'::text, 'APPROVE'::text, 'REJECT'::text, 'RETURN'::text, 'CANCEL'::text, 'ESCALATE'::text, 'COMMENT'::text])))

### approval_request (schema)

| column | type | null | default |
|---|---|---|---|
| id | bigint | NO |  |
| doc_type | character varying(30) | NO |  |
| doc_id | bigint | NO |  |
| doc_no | character varying(30) | NO |  |
| step_no | integer | NO |  |
| requested_by | bigint | NO |  |
| assigned_to | bigint | YES |  |
| status | character varying(20) | NO | 'PENDING'::character varying |
| due_date | date | YES |  |
| amount | numeric(18,4) | YES |  |
| created_at | timestamp without time zone | NO | now() |
| updated_at | timestamp without time zone | NO | now() |
| created_by | bigint | YES |  |
| updated_by | bigint | YES |  |

- PRIMARY KEY (id)
- FOREIGN KEY (assigned_to) REFERENCES users(id)
- FOREIGN KEY (created_by) REFERENCES users(id)
- FOREIGN KEY (requested_by) REFERENCES users(id)
- FOREIGN KEY (updated_by) REFERENCES users(id)
- CHECK (((status)::text = ANY (ARRAY['PENDING'::text, 'APPROVED'::text, 'REJECTED'::text, 'CANCELLED'::text, 'ESCALATED'::text])))

### asset (schema)

| column | type | null | default |
|---|---|---|---|
| id | bigint | NO |  |
| asset_no | character varying(40) | NO |  |
| mat_code | character varying(20) | NO |  |
| category_id | smallint | NO |  |
| serial_no | character varying(100) | YES |  |
| brand_model | character varying(200) | YES |  |
| warehouse_code | character varying(20) | YES |  |
| location_code | character varying(20) | YES |  |
| project_code | character varying(20) | YES |  |
| custodian_user_id | bigint | YES |  |
| status | character varying(20) | NO | 'IN_STOCK'::character varying |
| po_id | bigint | YES |  |
| po_line_id | bigint | YES |  |
| acquired_date | date | YES |  |
| cost | numeric(18,2) | YES |  |
| remark | text | YES |  |
| created_at | timestamp without time zone | NO | now() |
| created_by | bigint | YES |  |
| updated_at | timestamp without time zone | NO | now() |
| updated_by | bigint | YES |  |

- PRIMARY KEY (id)
- UNIQUE (asset_no)
- FOREIGN KEY (category_id) REFERENCES asset_category(id)
- FOREIGN KEY (created_by) REFERENCES users(id)
- FOREIGN KEY (custodian_user_id) REFERENCES users(id)
- FOREIGN KEY (location_code) REFERENCES location(location_code)
- FOREIGN KEY (mat_code) REFERENCES material_code(mat_code)
- FOREIGN KEY (po_id) REFERENCES purchase_order(id)
- FOREIGN KEY (po_line_id) REFERENCES purchase_order_line(id)
- FOREIGN KEY (project_code) REFERENCES project(project_code)
- FOREIGN KEY (updated_by) REFERENCES users(id)
- FOREIGN KEY (warehouse_code) REFERENCES warehouse(warehouse_code)
- CHECK (((cost IS NULL) OR (cost >= (0)::numeric)))
- CHECK (((warehouse_code IS NULL) <> (project_code IS NULL)))
- CHECK (((status)::text = ANY ((ARRAY['IN_STOCK'::character varying, 'IN_USE'::character varying, 'REPAIR'::character varying, 'LOST'::character varying, 'DISPOSED'::character varying])::text[])))

### asset_category (schema)

| column | type | null | default |
|---|---|---|---|
| id | smallint | NO |  |
| code | character varying(30) | NO |  |
| name | character varying(100) | NO |  |
| order_type | character varying(30) | YES |  |
| sort_order | smallint | NO | 0 |
| is_active | boolean | NO | true |

- PRIMARY KEY (id)
- UNIQUE (code)
- UNIQUE (order_type)

### asset_movement (schema)

| column | type | null | default |
|---|---|---|---|
| id | bigint | NO |  |
| asset_id | bigint | NO |  |
| action | character varying(20) | NO |  |
| from_warehouse_code | character varying(20) | YES |  |
| to_warehouse_code | character varying(20) | YES |  |
| from_location_code | character varying(20) | YES |  |
| to_location_code | character varying(20) | YES |  |
| from_project_code | character varying(20) | YES |  |
| to_project_code | character varying(20) | YES |  |
| from_custodian_id | bigint | YES |  |
| to_custodian_id | bigint | YES |  |
| from_status | character varying(20) | YES |  |
| to_status | character varying(20) | YES |  |
| remark | text | YES |  |
| moved_at | timestamp without time zone | NO | now() |
| moved_by | bigint | YES |  |

- PRIMARY KEY (id)
- FOREIGN KEY (asset_id) REFERENCES asset(id) ON DELETE CASCADE
- FOREIGN KEY (moved_by) REFERENCES users(id)
- CHECK (((action)::text = ANY ((ARRAY['CREATE'::character varying, 'UPDATE'::character varying])::text[])))

### asset_number_counter (schema)

| column | type | null | default |
|---|---|---|---|
| mat_code | character varying(20) | NO |  |
| last_seq | integer | NO |  |

- PRIMARY KEY (mat_code)
- FOREIGN KEY (mat_code) REFERENCES material_code(mat_code)
- CHECK ((last_seq >= 0))

### borrow (schema)

| column | type | null | default |
|---|---|---|---|
| id | bigint | NO |  |
| borrow_no | character varying(30) | NO |  |
| borrow_type | character varying(20) | NO | 'BORROW'::character varying |
| warehouse_code | character varying(20) | NO |  |
| borrower_id | bigint | NO |  |
| location_code | character varying(20) | YES |  |
| borrow_date | date | NO | CURRENT_DATE |
| expected_return | date | YES |  |
| actual_return | date | YES |  |
| status | character varying(20) | NO | 'OPEN'::character varying |
| remarks | text | YES |  |
| created_at | timestamp without time zone | NO | now() |
| updated_at | timestamp without time zone | NO | now() |
| created_by | bigint | NO |  |
| updated_by | bigint | YES |  |
| purpose | text | YES |  |
| approved_by | bigint | YES |  |
| approved_at | timestamp without time zone | YES |  |
| project_code | character varying(50) | YES |  |

- PRIMARY KEY (id)
- UNIQUE (borrow_no)
- FOREIGN KEY (approved_by) REFERENCES users(id)
- FOREIGN KEY (borrower_id) REFERENCES users(id)
- FOREIGN KEY (created_by) REFERENCES users(id)
- FOREIGN KEY (location_code) REFERENCES location(location_code)
- FOREIGN KEY (updated_by) REFERENCES users(id)
- FOREIGN KEY (warehouse_code) REFERENCES warehouse(warehouse_code)
- CHECK (((status)::text = ANY (ARRAY['DRAFT'::text, 'PENDING_APPROVAL'::text, 'APPROVED'::text, 'REJECTED'::text, 'BORROWED'::text, 'RETURNED'::text, 'PARTIALLY_RETURNED'::text, 'CANCELLED'::text])))
- CHECK (((borrow_type)::text = ANY (ARRAY['BORROW'::text, 'RETURN'::text])))

### borrow_line (schema)

| column | type | null | default |
|---|---|---|---|
| id | bigint | NO |  |
| borrow_id | bigint | NO |  |
| mat_code | character varying(20) | NO |  |
| mat_type | character varying(20) | NO | 'RETURNABLE'::character varying |
| qty_borrowed | numeric(18,4) | NO |  |
| qty_returned | numeric(18,4) | NO | 0 |
| condition_out | character varying(50) | YES |  |
| condition_in | character varying(50) | YES |  |
| remarks | text | YES |  |
| stock_item_id | bigint | YES |  |
| location_code | character varying(20) | YES |  |
| qty_requested | numeric(18,4) | YES |  |
| qty_approved | numeric(18,4) | YES |  |
| line_no | integer | YES |  |
| unit | character varying(50) | YES |  |

- PRIMARY KEY (id)
- FOREIGN KEY (borrow_id) REFERENCES borrow(id) ON DELETE CASCADE
- FOREIGN KEY (mat_code) REFERENCES material_code(mat_code) DEFERRABLE
- FOREIGN KEY (stock_item_id) REFERENCES stock_item(id) ON DELETE RESTRICT
- CHECK (((condition_in)::text = ANY (ARRAY['GOOD'::text, 'FAIR'::text, 'DAMAGED'::text])))
- CHECK (((condition_out)::text = ANY (ARRAY['GOOD'::text, 'FAIR'::text, 'DAMAGED'::text])))
- CHECK (((mat_type)::text = ANY (ARRAY['RETURNABLE'::text, 'CONSUMABLE'::text])))
- CHECK ((qty_borrowed > (0)::numeric))

### borrow_status_log (schema)

| column | type | null | default |
|---|---|---|---|
| id | bigint | NO |  |
| borrow_id | bigint | NO |  |
| from_status | character varying(30) | YES |  |
| to_status | character varying(30) | NO |  |
| changed_by | bigint | NO |  |
| changed_at | timestamp without time zone | NO | now() |
| remarks | text | YES |  |

- PRIMARY KEY (id)
- FOREIGN KEY (borrow_id) REFERENCES borrow(id) ON DELETE CASCADE
- FOREIGN KEY (changed_by) REFERENCES users(id)

### brand (schema)

| column | type | null | default |
|---|---|---|---|
| id | integer | NO | nextval('brand_id_seq'::regclass) |
| brand_code | character varying(10) | NO |  |
| spec_id | integer | NO |  |
| brand_name | character varying(100) | NO |  |
| is_active | boolean | NO | true |
| created_at | timestamp without time zone | NO | now() |
| updated_at | timestamp without time zone | NO | now() |
| created_by | bigint | YES |  |
| updated_by | bigint | YES |  |

- PRIMARY KEY (id)
- UNIQUE (brand_code, spec_id)
- FOREIGN KEY (created_by) REFERENCES users(id)
- FOREIGN KEY (spec_id) REFERENCES spec_size(id)
- FOREIGN KEY (updated_by) REFERENCES users(id)

### cost_group (schema)

| column | type | null | default |
|---|---|---|---|
| id | integer | NO | nextval('cost_group_id_seq'::regclass) |
| job_id | integer | NO |  |
| group_code | character varying(5) | NO |  |
| group_name | character varying(100) | NO |  |
| is_active | boolean | NO | true |
| created_at | timestamp without time zone | NO | now() |
| updated_at | timestamp without time zone | NO | now() |
| created_by | bigint | YES |  |
| updated_by | bigint | YES |  |

- PRIMARY KEY (id)
- UNIQUE (job_id, group_code)
- FOREIGN KEY (created_by) REFERENCES users(id)
- FOREIGN KEY (job_id) REFERENCES cost_job(id)
- FOREIGN KEY (updated_by) REFERENCES users(id)

### cost_job (schema)

| column | type | null | default |
|---|---|---|---|
| id | integer | NO | nextval('cost_job_id_seq'::regclass) |
| subject_id | integer | NO |  |
| job_code | character varying(5) | NO |  |
| job_name | character varying(100) | NO |  |
| is_active | boolean | NO | true |
| created_at | timestamp without time zone | NO | now() |
| updated_at | timestamp without time zone | NO | now() |
| created_by | bigint | YES |  |
| updated_by | bigint | YES |  |

- PRIMARY KEY (id)
- UNIQUE (subject_id, job_code)
- FOREIGN KEY (created_by) REFERENCES users(id)
- FOREIGN KEY (subject_id) REFERENCES cost_subject(id)
- FOREIGN KEY (updated_by) REFERENCES users(id)

### cost_subgroup (schema)

| column | type | null | default |
|---|---|---|---|
| id | integer | NO | nextval('cost_subgroup_id_seq'::regclass) |
| group_id | integer | NO |  |
| subgroup_code | character varying(5) | NO |  |
| subgroup_name | character varying(100) | YES |  |
| is_active | boolean | NO | true |
| created_at | timestamp without time zone | NO | now() |
| updated_at | timestamp without time zone | NO | now() |
| created_by | bigint | YES |  |
| updated_by | bigint | YES |  |
| is_head | boolean | NO | false |
| is_major | boolean | NO | false |

- PRIMARY KEY (id)
- UNIQUE (group_id, subgroup_code)
- FOREIGN KEY (created_by) REFERENCES users(id)
- FOREIGN KEY (group_id) REFERENCES cost_group(id)
- FOREIGN KEY (updated_by) REFERENCES users(id)
- CHECK ((NOT (is_major AND is_head)))

### cost_subject (schema)

| column | type | null | default |
|---|---|---|---|
| id | integer | NO | nextval('cost_subject_id_seq'::regclass) |
| subject_code | character varying(5) | NO |  |
| subject_name | character varying(100) | NO |  |
| is_active | boolean | NO | true |
| created_at | timestamp without time zone | NO | now() |
| updated_at | timestamp without time zone | NO | now() |
| created_by | bigint | YES |  |
| updated_by | bigint | YES |  |

- PRIMARY KEY (id)
- UNIQUE (subject_code)
- FOREIGN KEY (created_by) REFERENCES users(id)
- FOREIGN KEY (updated_by) REFERENCES users(id)

### customer (schema)

| column | type | null | default |
|---|---|---|---|
| cus_id | integer | NO | nextval('customer_cus_id_seq'::regclass) |
| customer_code | character varying(20) | NO |  |
| customer_name | character varying(255) | NO |  |
| address | text | YES |  |
| contact | text | YES |  |
| credit_term | character varying(50) | YES |  |
| remarks | text | YES |  |
| is_active | boolean | NO | true |
| created_at | timestamp with time zone | NO | now() |
| created_by | bigint | YES |  |
| updated_at | timestamp with time zone | NO | now() |
| tel | character varying(50) | YES |  |
| updated_by | bigint | YES |  |
| contact_phone | character varying(50) | YES |  |
| tax_id | character varying(20) | YES |  |

- PRIMARY KEY (cus_id)
- UNIQUE (customer_code)
- FOREIGN KEY (updated_by) REFERENCES users(id)

### departments (schema)

| column | type | null | default |
|---|---|---|---|
| id | bigint | NO |  |
| dept_code | character varying(50) | NO |  |
| dept_name | character varying(200) | NO |  |
| is_active | boolean | NO | true |
| sort_order | integer | NO | 0 |
| created_at | timestamp without time zone | NO | now() |
| updated_at | timestamp without time zone | NO | now() |
| short_code | character varying(10) | YES |  |

- PRIMARY KEY (id)
- UNIQUE (dept_code)

### dept_menu_permissions (schema)

| column | type | null | default |
|---|---|---|---|
| id | bigint | NO |  |
| menu_id | bigint | NO |  |
| can_read | boolean | NO | false |
| can_write | boolean | NO | false |
| can_update | boolean | NO | false |
| can_delete | boolean | NO | false |
| created_at | timestamp without time zone | NO | now() |
| updated_at | timestamp without time zone | NO | now() |
| created_by | bigint | YES |  |
| updated_by | bigint | YES |  |
| dept_code | character varying(50) | NO |  |

- PRIMARY KEY (id)
- UNIQUE (dept_code, menu_id)
- FOREIGN KEY (created_by) REFERENCES users(id)
- FOREIGN KEY (dept_code) REFERENCES departments(dept_code) ON UPDATE CASCADE
- FOREIGN KEY (menu_id) REFERENCES menus(id) ON DELETE CASCADE
- FOREIGN KEY (updated_by) REFERENCES users(id)

### doc_number_counter (schema)

| column | type | null | default |
|---|---|---|---|
| prefix | text | NO |  |
| year_month | text | NO |  |
| last_seq | integer | NO | 0 |

- PRIMARY KEY (prefix, year_month)

### erp_audit_log (schema)

| column | type | null | default |
|---|---|---|---|
| id | bigint | NO |  |
| table_name | character varying(100) | NO |  |
| record_id | bigint | NO |  |
| action | character varying(10) | NO |  |
| changed_by | bigint | YES |  |
| changed_at | timestamp without time zone | NO | now() |
| old_data | jsonb | YES |  |
| new_data | jsonb | YES |  |
| session_info | jsonb | YES |  |

- PRIMARY KEY (id)
- FOREIGN KEY (changed_by) REFERENCES users(id)
- CHECK (((action)::text = ANY (ARRAY['INSERT'::text, 'UPDATE'::text, 'DELETE'::text])))

### erp_issue (schema)

| column | type | null | default |
|---|---|---|---|
| id | bigint | NO | nextval('erp_issue_id_seq'::regclass) |
| issue_no | character varying(30) | NO |  |
| issue_type | character varying(20) | NO |  |
| menu_code | character varying(100) | YES |  |
| module_name | character varying(200) | YES |  |
| title | character varying(200) | NO |  |
| detail | text | NO |  |
| status | character varying(30) | NO | 'PENDING'::character varying |
| reported_by | bigint | NO |  |
| reported_at | timestamp without time zone | NO | now() |
| approver_id | bigint | YES |  |
| admin_remark | text | YES |  |
| handled_by | bigint | YES |  |
| handled_at | timestamp without time zone | YES |  |
| updated_at | timestamp without time zone | NO | now() |

- PRIMARY KEY (id)
- UNIQUE (issue_no)
- FOREIGN KEY (approver_id) REFERENCES users(id)
- FOREIGN KEY (handled_by) REFERENCES users(id)
- FOREIGN KEY (menu_code) REFERENCES menus(menu_code) ON UPDATE CASCADE ON DELETE SET NULL
- FOREIGN KEY (reported_by) REFERENCES users(id)
- CHECK (((((issue_type)::text = 'NEW_MODULE'::text) AND (module_name IS NOT NULL) AND (approver_id IS NOT NULL)) OR (((issue_type)::text <> 'NEW_MODULE'::text) AND (menu_code IS NOT NULL))))
- CHECK (((status)::text = ANY ((ARRAY['PENDING_APPROVAL'::character varying, 'REJECTED'::character varying, 'PENDING'::character varying, 'IN_PROGRESS'::character varying, 'PREVIEW'::character varying, 'RESOLVED'::character varying, 'CLOSED'::character varying])::text[])))
- CHECK (((issue_type)::text = ANY ((ARRAY['BUG'::character varying, 'USAGE'::character varying, 'IMPROVE'::character varying, 'NEW_MODULE'::character varying])::text[])))

### erp_issue_attachment (schema)

| column | type | null | default |
|---|---|---|---|
| id | bigint | NO | nextval('erp_issue_attachment_id_seq'::regclass) |
| issue_id | bigint | NO |  |
| file_name | character varying(255) | NO |  |
| file_path | text | NO |  |
| file_size | bigint | YES |  |
| file_type | character varying(100) | YES |  |
| uploaded_by | bigint | YES |  |
| uploaded_at | timestamp without time zone | NO | now() |
| log_id | bigint | YES |  |

- PRIMARY KEY (id)
- FOREIGN KEY (issue_id) REFERENCES erp_issue(id) ON DELETE CASCADE
- FOREIGN KEY (log_id) REFERENCES erp_issue_status_log(id) ON DELETE CASCADE
- FOREIGN KEY (uploaded_by) REFERENCES users(id)

### erp_issue_number_counter (schema)

| column | type | null | default |
|---|---|---|---|
| year_month | character varying(6) | NO |  |
| last_seq | integer | NO | 0 |

- PRIMARY KEY (year_month)

### erp_issue_status_log (schema)

| column | type | null | default |
|---|---|---|---|
| id | bigint | NO | nextval('erp_issue_status_log_id_seq'::regclass) |
| issue_id | bigint | NO |  |
| from_status | character varying(30) | YES |  |
| to_status | character varying(30) | NO |  |
| changed_by | bigint | YES |  |
| changed_at | timestamp without time zone | NO | now() |
| remarks | text | YES |  |

- PRIMARY KEY (id)
- FOREIGN KEY (changed_by) REFERENCES users(id)
- FOREIGN KEY (issue_id) REFERENCES erp_issue(id) ON DELETE CASCADE

### grn (schema)

| column | type | null | default |
|---|---|---|---|
| id | bigint | NO |  |
| grn_no | character varying(30) | NO |  |
| grn_date | date | NO | CURRENT_DATE |
| po_id | bigint | NO |  |
| warehouse_code | character varying(20) | NO |  |
| delivery_note | character varying(100) | YES |  |
| status | character varying(20) | NO | 'DRAFT'::character varying |
| quality_status | character varying(20) | NO | 'PENDING'::character varying |
| received_by | bigint | NO |  |
| confirmed_by | bigint | YES |  |
| confirmed_at | timestamp without time zone | YES |  |
| remarks | text | YES |  |
| created_at | timestamp without time zone | NO | now() |
| updated_at | timestamp without time zone | NO | now() |
| created_by | bigint | YES |  |
| updated_by | bigint | YES |  |
| score_quality | smallint | YES |  |
| score_quantity | smallint | YES |  |
| score_ontime | smallint | YES |  |
| score_notes | text | YES |  |
| supplier_id | integer | YES |  |
| invoice_no | character varying(100) | YES |  |
| delivery_date | date | YES |  |

- PRIMARY KEY (id)
- UNIQUE (grn_no)
- FOREIGN KEY (supplier_id) REFERENCES supplier(id)
- FOREIGN KEY (confirmed_by) REFERENCES users(id)
- FOREIGN KEY (created_by) REFERENCES users(id)
- FOREIGN KEY (po_id) REFERENCES purchase_order(id)
- FOREIGN KEY (received_by) REFERENCES users(id)
- FOREIGN KEY (updated_by) REFERENCES users(id)
- FOREIGN KEY (warehouse_code) REFERENCES warehouse(warehouse_code)
- CHECK (((quality_status)::text = ANY (ARRAY['PENDING'::text, 'PASSED'::text, 'FAILED'::text, 'PARTIAL'::text])))
- CHECK (((score_ontime IS NULL) OR ((score_ontime >= 1) AND (score_ontime <= 5))))
- CHECK (((score_quality IS NULL) OR ((score_quality >= 1) AND (score_quality <= 5))))
- CHECK (((score_quantity IS NULL) OR ((score_quantity >= 1) AND (score_quantity <= 5))))
- CHECK (((status)::text = ANY (ARRAY['DRAFT'::text, 'CONFIRMED'::text, 'POSTED'::text])))

### grn_line (schema)

| column | type | null | default |
|---|---|---|---|
| id | bigint | NO |  |
| grn_id | bigint | NO |  |
| line_no | integer | NO |  |
| po_line_id | bigint | NO |  |
| mat_code | character varying(20) | NO |  |
| zone_id | integer | YES |  |
| qty_received | numeric(18,4) | NO |  |
| qty_accepted | numeric(18,4) | NO | 0 |
| qty_rejected | numeric(18,4) | NO | 0 |
| quality_remarks | text | YES |  |

- PRIMARY KEY (id)
- UNIQUE (grn_id, line_no)
- FOREIGN KEY (grn_id) REFERENCES grn(id) ON DELETE CASCADE
- FOREIGN KEY (mat_code) REFERENCES material_code(mat_code) DEFERRABLE
- FOREIGN KEY (po_line_id) REFERENCES purchase_order_line(id)
- FOREIGN KEY (zone_id) REFERENCES storage_zone(id)
- CHECK ((qty_received >= (0)::numeric))

### howto_section (schema)

| column | type | null | default |
|---|---|---|---|
| id | bigint | NO | nextval('howto_section_id_seq'::regclass) |
| name | character varying(200) | NO |  |
| description | text | YES |  |
| menu_code | character varying(100) | YES |  |
| sort_order | integer | NO | 0 |
| is_active | boolean | NO | true |
| created_at | timestamp without time zone | NO | now() |
| updated_at | timestamp without time zone | NO | now() |
| created_by | bigint | YES |  |
| updated_by | bigint | YES |  |

- PRIMARY KEY (id)
- FOREIGN KEY (created_by) REFERENCES users(id)
- FOREIGN KEY (menu_code) REFERENCES menus(menu_code) ON UPDATE CASCADE ON DELETE RESTRICT
- FOREIGN KEY (updated_by) REFERENCES users(id)

### howto_video (schema)

| column | type | null | default |
|---|---|---|---|
| id | bigint | NO | nextval('howto_video_id_seq'::regclass) |
| section_id | bigint | NO |  |
| title | character varying(200) | NO |  |
| description | text | YES |  |
| file_path | text | NO |  |
| original_name | text | YES |  |
| mime_type | character varying(100) | YES |  |
| size_bytes | bigint | YES |  |
| sort_order | integer | NO | 0 |
| created_at | timestamp without time zone | NO | now() |
| created_by | bigint | YES |  |

- PRIMARY KEY (id)
- FOREIGN KEY (created_by) REFERENCES users(id)
- FOREIGN KEY (section_id) REFERENCES howto_section(id) ON DELETE CASCADE

### ic_po_receive_document (schema)

| column | type | null | default |
|---|---|---|---|
| id | bigint | NO | nextval('ic_po_receive_document_id_seq'::regclass) |
| po_id | bigint | NO |  |
| tax_invoice_no | character varying(50) | YES |  |
| tax_invoice_date | date | YES |  |
| temp_delivery_no | character varying(50) | YES |  |
| temp_delivery_date | date | YES |  |
| credit_days | integer | YES |  |
| due_date | date | YES |  |
| exchange_rate | numeric(18,6) | YES |  |
| remarks | text | YES |  |
| created_at | timestamp without time zone | NO | now() |
| updated_at | timestamp without time zone | NO | now() |
| created_by | bigint | YES |  |
| updated_by | bigint | YES |  |
| receive_no | character varying(30) | YES |  |
| score_quality | numeric | YES |  |
| score_quantity | numeric | YES |  |
| score_ontime | numeric | YES |  |
| score_notes | text | YES |  |
| rated_at | timestamp with time zone | YES |  |
| rated_by | bigint | YES |  |

- PRIMARY KEY (id)
- FOREIGN KEY (po_id) REFERENCES purchase_order(id)
- CHECK ((((score_quality IS NULL) OR ((score_quality >= (1)::numeric) AND (score_quality <= (5)::numeric))) AND ((score_quantity IS NULL) OR ((score_quantity >= (1)::numeric) AND (score_quantity <= (5)::numeric))) AND ((score_ontime IS NULL) OR ((score_ontime >= (1)::numeric) AND (score_ontime <= (5)::numeric)))))

### ic_po_return_document (schema)

| column | type | null | default |
|---|---|---|---|
| id | bigint | NO |  |
| po_id | bigint | NO |  |
| return_no | character varying(30) | NO |  |
| return_date | date | NO | (timezone('Asia/Bangkok'::text, now()))::date |
| remarks | text | YES |  |
| created_by | bigint | YES |  |
| created_at | timestamp without time zone | NO | now() |
| updated_at | timestamp without time zone | NO | now() |

- PRIMARY KEY (id)
- UNIQUE (return_no)
- FOREIGN KEY (po_id) REFERENCES purchase_order(id)

### ic_po_return_line (schema)

| column | type | null | default |
|---|---|---|---|
| id | bigint | NO |  |
| return_id | bigint | NO |  |
| line_no | integer | NO |  |
| po_line_id | bigint | NO |  |
| mat_code | character varying(30) | NO |  |
| cost_subgroup_id | bigint | YES |  |
| return_qty | numeric(18,4) | NO |  |
| remarks | text | YES |  |
| created_at | timestamp without time zone | NO | now() |

- PRIMARY KEY (id)
- UNIQUE (return_id, line_no)
- FOREIGN KEY (cost_subgroup_id) REFERENCES cost_subgroup(id)
- FOREIGN KEY (po_line_id) REFERENCES purchase_order_line(id)
- FOREIGN KEY (return_id) REFERENCES ic_po_return_document(id)
- CHECK ((return_qty > (0)::numeric))

### ic_project_cost_item (schema)

| column | type | null | default |
|---|---|---|---|
| id | bigint | NO | nextval('ic_project_cost_item_id_seq'::regclass) |
| project_code | character varying(20) | NO |  |
| mat_code | character varying(20) | NO |  |
| cost_subgroup_id | bigint | NO |  |
| item_name | character varying(255) | YES |  |
| unit | character varying(50) | YES |  |
| qty_on_hand | numeric(18,4) | NO | 0 |
| last_unit_cost | numeric(18,4) | NO | 0 |
| created_at | timestamp without time zone | NO | now() |
| updated_at | timestamp without time zone | NO | now() |

- PRIMARY KEY (id)
- UNIQUE (project_code, mat_code, cost_subgroup_id)
- FOREIGN KEY (cost_subgroup_id) REFERENCES cost_subgroup(id)

### ic_project_cost_item_transaction (schema)

| column | type | null | default |
|---|---|---|---|
| id | bigint | NO | nextval('ic_project_cost_item_transaction_id_seq'::regclass) |
| project_cost_item_id | bigint | NO |  |
| po_id | bigint | YES |  |
| po_line_id | bigint | YES |  |
| qty | numeric(18,4) | NO |  |
| qty_before | numeric(18,4) | NO |  |
| qty_after | numeric(18,4) | NO |  |
| unit_cost | numeric(18,4) | NO |  |
| txn_date | date | NO | CURRENT_DATE |
| created_at | timestamp without time zone | NO | now() |
| created_by | bigint | YES |  |
| remarks | text | YES |  |
| receive_document_id | bigint | YES |  |
| movement_id | bigint | YES |  |
| movement_line_id | bigint | YES |  |
| ref_type | character varying(20) | NO | 'PO'::character varying |
| pr_id | bigint | YES |  |
| pr_line_id | bigint | YES |  |
| return_document_id | bigint | YES |  |

- PRIMARY KEY (id)
- FOREIGN KEY (movement_id) REFERENCES ic_project_movement(id)
- FOREIGN KEY (movement_line_id) REFERENCES ic_project_movement_line(id)
- FOREIGN KEY (po_id) REFERENCES purchase_order(id)
- FOREIGN KEY (po_line_id) REFERENCES purchase_order_line(id)
- FOREIGN KEY (pr_id) REFERENCES purchase_request(id)
- FOREIGN KEY (pr_line_id) REFERENCES purchase_request_line(id)
- FOREIGN KEY (project_cost_item_id) REFERENCES ic_project_cost_item(id)
- FOREIGN KEY (receive_document_id) REFERENCES ic_po_receive_document(id)
- FOREIGN KEY (return_document_id) REFERENCES ic_po_return_document(id)
- CHECK (((((ref_type)::text = 'PO'::text) AND (po_id IS NOT NULL) AND (po_line_id IS NOT NULL) AND (movement_id IS NULL) AND (movement_line_id IS NULL) AND (pr_id IS NULL) AND (pr_line_id IS NULL)) OR (((ref_type)::text = ANY ((ARRAY['MOVEMENT_ISSUE'::character varying, 'MOVEMENT_TRANSFER'::character varying])::text[])) AND (movement_id IS NOT NULL) AND (movement_line_id IS NOT NULL) AND (po_id IS NULL) AND (po_line_id IS NULL) AND (pr_id IS NULL) AND (pr_line_id IS NULL)) OR (((ref_type)::text = 'PR'::text) AND (pr_id IS NOT NULL) AND (pr_line_id IS NOT NULL) AND (po_id IS NULL) AND (po_line_id IS NULL) AND (movement_id IS NULL) AND (movement_line_id IS NULL))))

### ic_project_movement (schema)

| column | type | null | default |
|---|---|---|---|
| id | bigint | NO |  |
| doc_no | character varying(30) | NO |  |
| doc_type | character varying(10) | NO |  |
| doc_date | date | NO | CURRENT_DATE |
| project_code | character varying(20) | NO |  |
| job_code | character varying(20) | NO |  |
| requested_by | bigint | NO |  |
| status | character varying(20) | NO | 'DRAFT'::character varying |
| remarks | text | YES |  |
| created_at | timestamp without time zone | NO | now() |
| updated_at | timestamp without time zone | NO | now() |
| created_by | bigint | YES |  |
| updated_by | bigint | YES |  |

- PRIMARY KEY (id)
- UNIQUE (doc_no)
- FOREIGN KEY (project_code) REFERENCES project(project_code)
- FOREIGN KEY (requested_by) REFERENCES users(id)
- CHECK (((doc_type)::text = ANY ((ARRAY['ISSUE'::character varying, 'TRANSFER'::character varying])::text[])))

### ic_project_movement_line (schema)

| column | type | null | default |
|---|---|---|---|
| id | bigint | NO |  |
| movement_id | bigint | NO |  |
| line_no | integer | NO |  |
| mat_code | character varying(20) | NO |  |
| cost_subgroup_id | bigint | YES |  |
| qty | numeric(18,4) | NO |  |
| to_project_code | character varying(20) | NO |  |
| to_cost_subgroup_id | bigint | YES |  |
| remarks | text | YES |  |
| created_at | timestamp without time zone | NO | now() |
| created_by | bigint | YES |  |

- PRIMARY KEY (id)
- FOREIGN KEY (cost_subgroup_id) REFERENCES cost_subgroup(id)
- FOREIGN KEY (mat_code) REFERENCES material_code(mat_code)
- FOREIGN KEY (movement_id) REFERENCES ic_project_movement(id)
- FOREIGN KEY (to_cost_subgroup_id) REFERENCES cost_subgroup(id)
- FOREIGN KEY (to_project_code) REFERENCES project(project_code)
- CHECK ((qty > (0)::numeric))

### ic_project_receipt_pool (schema)

| column | type | null | default |
|---|---|---|---|
| id | bigint | NO |  |
| project_code | character varying(20) | NO |  |
| mat_code | character varying(20) | NO |  |
| cost_subgroup_id | bigint | NO |  |
| qty_received | numeric(18,4) | NO | 0 |
| qty_issued | numeric(18,4) | NO | 0 |
| item_name | character varying(255) | YES |  |
| unit | character varying(20) | YES |  |
| last_unit_cost | numeric(18,4) | YES |  |
| created_at | timestamp without time zone | NO | now() |
| updated_at | timestamp without time zone | NO | now() |

- PRIMARY KEY (id)
- UNIQUE (project_code, mat_code, cost_subgroup_id)
- FOREIGN KEY (cost_subgroup_id) REFERENCES cost_subgroup(id)
- FOREIGN KEY (mat_code) REFERENCES material_code(mat_code)
- FOREIGN KEY (project_code) REFERENCES project(project_code)
- CHECK ((qty_issued <= qty_received))

### ic_project_receipt_pool_transaction (schema)

| column | type | null | default |
|---|---|---|---|
| id | bigint | NO |  |
| receipt_pool_id | bigint | NO |  |
| txn_type | character varying(20) | NO |  |
| qty | numeric(18,4) | NO |  |
| ref_type | character varying(20) | NO |  |
| po_id | bigint | YES |  |
| po_line_id | bigint | YES |  |
| receive_document_id | bigint | YES |  |
| movement_id | bigint | YES |  |
| movement_line_id | bigint | YES |  |
| created_at | timestamp without time zone | NO | now() |
| created_by | bigint | YES |  |
| pc_id | bigint | YES |  |
| pc_line_id | bigint | YES |  |

- PRIMARY KEY (id)
- FOREIGN KEY (movement_id) REFERENCES ic_project_movement(id)
- FOREIGN KEY (movement_line_id) REFERENCES ic_project_movement_line(id)
- FOREIGN KEY (pc_id) REFERENCES petty_cash_requisition(id)
- FOREIGN KEY (pc_line_id) REFERENCES petty_cash_requisition_line(id)
- FOREIGN KEY (po_id) REFERENCES purchase_order(id)
- FOREIGN KEY (po_line_id) REFERENCES purchase_order_line(id)
- FOREIGN KEY (receipt_pool_id) REFERENCES ic_project_receipt_pool(id)
- FOREIGN KEY (receive_document_id) REFERENCES ic_po_receive_document(id)
- CHECK (((txn_type)::text = ANY (ARRAY[('RETURN'::character varying)::text, ('RECEIVE'::character varying)::text, ('ISSUE_OUT'::character varying)::text])))

### inventory (schema)

| column | type | null | default |
|---|---|---|---|
| id | bigint | NO |  |
| mat_code | character varying(20) | NO |  |
| warehouse_code | character varying(20) | NO |  |
| zone_id | integer | YES |  |
| qty_on_hand | numeric(18,4) | NO | 0 |
| qty_reserved | numeric(18,4) | NO | 0 |
| qty_on_order | numeric(18,4) | NO | 0 |
| reorder_point | numeric(18,4) | YES |  |
| reorder_qty | numeric(18,4) | YES |  |
| min_stock | numeric(18,4) | YES |  |
| max_stock | numeric(18,4) | YES |  |
| last_counted_at | timestamp without time zone | YES |  |
| created_at | timestamp without time zone | NO | now() |
| updated_at | timestamp without time zone | NO | now() |
| created_by | bigint | YES |  |
| updated_by | bigint | YES |  |

- PRIMARY KEY (id)
- UNIQUE (mat_code, warehouse_code)
- FOREIGN KEY (created_by) REFERENCES users(id)
- FOREIGN KEY (mat_code) REFERENCES material_code(mat_code) DEFERRABLE
- FOREIGN KEY (updated_by) REFERENCES users(id)
- FOREIGN KEY (warehouse_code) REFERENCES warehouse(warehouse_code)
- FOREIGN KEY (zone_id) REFERENCES storage_zone(id)

### inventory_transaction (schema)

| column | type | null | default |
|---|---|---|---|
| id | bigint | NO |  |
| txn_no | character varying(30) | NO |  |
| txn_type | character varying(30) | NO |  |
| mat_code | character varying(20) | NO |  |
| from_warehouse | character varying(20) | YES |  |
| to_warehouse | character varying(20) | YES |  |
| from_zone_id | integer | YES |  |
| to_zone_id | integer | YES |  |
| qty | numeric(18,4) | NO |  |
| ref_doc_type | character varying(30) | YES |  |
| ref_doc_no | character varying(30) | YES |  |
| location_code | character varying(20) | YES |  |
| reason | text | YES |  |
| txn_date | date | NO | CURRENT_DATE |
| created_at | timestamp without time zone | NO | now() |
| updated_at | timestamp without time zone | NO | now() |
| created_by | bigint | NO |  |
| updated_by | bigint | YES |  |

- PRIMARY KEY (id)
- UNIQUE (txn_no)
- FOREIGN KEY (created_by) REFERENCES users(id)
- FOREIGN KEY (from_warehouse) REFERENCES warehouse(warehouse_code)
- FOREIGN KEY (from_zone_id) REFERENCES storage_zone(id)
- FOREIGN KEY (location_code) REFERENCES location(location_code)
- FOREIGN KEY (mat_code) REFERENCES material_code(mat_code) DEFERRABLE
- FOREIGN KEY (to_warehouse) REFERENCES warehouse(warehouse_code)
- FOREIGN KEY (to_zone_id) REFERENCES storage_zone(id)
- FOREIGN KEY (updated_by) REFERENCES users(id)
- CHECK ((qty > (0)::numeric))
- CHECK (((txn_type)::text = ANY (ARRAY['ISSUE'::text, 'RETURN'::text, 'TRANSFER_OUT'::text, 'TRANSFER_IN'::text, 'ADJUST_PLUS'::text, 'ADJUST_MINUS'::text, 'GRN_IN'::text, 'BORROW_OUT'::text, 'BORROW_RETURN'::text])))

### location (schema)

| column | type | null | default |
|---|---|---|---|
| id | integer | NO | nextval('location_id_seq'::regclass) |
| location_code | character varying(20) | NO |  |
| location_name | character varying(200) | NO |  |
| location_type | character varying(50) | NO |  |
| parent_id | integer | YES |  |
| is_active | boolean | NO | true |
| created_at | timestamp without time zone | NO | now() |
| updated_at | timestamp without time zone | NO | now() |
| created_by | bigint | YES |  |
| updated_by | bigint | YES |  |
| warehouse_code | character varying(20) | YES |  |

- PRIMARY KEY (id)
- UNIQUE (location_code)
- FOREIGN KEY (created_by) REFERENCES users(id)
- FOREIGN KEY (parent_id) REFERENCES location(id)
- FOREIGN KEY (updated_by) REFERENCES users(id)
- FOREIGN KEY (warehouse_code) REFERENCES warehouse(warehouse_code)
- CHECK (((location_type)::text = ANY (ARRAY['department'::text, 'project'::text, 'site'::text])))

### mat_group (schema)

| column | type | null | default |
|---|---|---|---|
| id | integer | NO | nextval('mat_group_id_seq'::regclass) |
| group_code | character varying(10) | NO |  |
| group_name | character varying(100) | NO |  |
| is_active | boolean | NO | true |
| created_at | timestamp without time zone | NO | now() |
| updated_at | timestamp without time zone | NO | now() |
| created_by | bigint | YES |  |
| updated_by | bigint | YES |  |

- PRIMARY KEY (id)
- UNIQUE (group_code)
- FOREIGN KEY (created_by) REFERENCES users(id)
- FOREIGN KEY (updated_by) REFERENCES users(id)

### mat_name (schema)

| column | type | null | default |
|---|---|---|---|
| id | integer | NO | nextval('mat_name_id_seq'::regclass) |
| mat_name_code | character varying(10) | NO |  |
| subgroup_id | integer | NO |  |
| mat_name | character varying(200) | NO |  |
| is_active | boolean | NO | true |
| created_at | timestamp without time zone | NO | now() |
| updated_at | timestamp without time zone | NO | now() |
| created_by | bigint | YES |  |
| updated_by | bigint | YES |  |

- PRIMARY KEY (id)
- UNIQUE (mat_name_code, subgroup_id)
- FOREIGN KEY (created_by) REFERENCES users(id)
- FOREIGN KEY (subgroup_id) REFERENCES subgroup(id)
- FOREIGN KEY (updated_by) REFERENCES users(id)

### material_code (schema)

| column | type | null | default |
|---|---|---|---|
| id | integer | NO | nextval('material_code_id_seq'::regclass) |
| mat_code | character varying(20) | NO |  |
| group_id | integer | NO |  |
| subgroup_id | integer | NO |  |
| mat_name_id | integer | NO |  |
| spec_id | integer | NO |  |
| brand_id | integer | NO |  |
| unit_id | integer | NO |  |
| is_active | boolean | NO | true |
| created_at | timestamp without time zone | NO | now() |
| updated_at | timestamp without time zone | NO | now() |
| created_by | bigint | YES |  |
| updated_by | bigint | YES |  |
| cost_subgroup_id | integer | YES |  |

- PRIMARY KEY (id)
- UNIQUE (mat_code)
- FOREIGN KEY (brand_id) REFERENCES brand(id)
- FOREIGN KEY (cost_subgroup_id) REFERENCES cost_subgroup(id)
- FOREIGN KEY (created_by) REFERENCES users(id)
- FOREIGN KEY (group_id) REFERENCES mat_group(id)
- FOREIGN KEY (mat_name_id) REFERENCES mat_name(id)
- FOREIGN KEY (spec_id) REFERENCES spec_size(id)
- FOREIGN KEY (subgroup_id) REFERENCES subgroup(id)
- FOREIGN KEY (unit_id) REFERENCES unit(id)
- FOREIGN KEY (updated_by) REFERENCES users(id)

### material_delivery_tracking (schema)

| column | type | null | default |
|---|---|---|---|
| id | bigint | NO | nextval('material_delivery_tracking_id_seq'::regclass) |
| topic | character varying(40) | NO | 'MATERIAL_DELIVERY_TRACKING'::character varying |
| project_code | character varying(50) | NO |  |
| job_code | character varying(20) | YES |  |
| po_id | bigint | NO |  |
| po_line_id | bigint | NO |  |
| onsite_date | date | YES |  |
| delivery_status | character varying(20) | NO | 'IN_TRANSIT'::character varying |
| created_at | timestamp without time zone | NO | now() |
| updated_at | timestamp without time zone | NO | now() |
| created_by | bigint | YES |  |
| updated_by | bigint | YES |  |
| reminded_for | date | YES |  |

- PRIMARY KEY (id)
- UNIQUE (topic, po_line_id)
- FOREIGN KEY (created_by) REFERENCES users(id)
- FOREIGN KEY (po_id) REFERENCES purchase_order(id)
- FOREIGN KEY (po_line_id) REFERENCES purchase_order_line(id)
- FOREIGN KEY (updated_by) REFERENCES users(id)
- CHECK (((delivery_status)::text = ANY ((ARRAY['IN_TRANSIT'::character varying, 'DELIVERED'::character varying])::text[])))
- CHECK (((topic)::text = ANY ((ARRAY['MATERIAL_DELIVERY_TRACKING'::character varying, 'TEST_COMMISSIONING'::character varying])::text[])))

### memo (schema)

| column | type | null | default |
|---|---|---|---|
| id | bigint | NO |  |
| memo_no | character varying(30) | NO |  |
| title | character varying(255) | YES |  |
| project_code | character varying(20) | YES |  |
| requested_by | bigint | NO |  |
| department | character varying(100) | YES |  |
| note | text | YES |  |
| created_at | timestamp without time zone | NO | now() |
| updated_at | timestamp without time zone | NO | now() |
| created_by | bigint | YES |  |
| updated_by | bigint | YES |  |
| status | character varying(30) | NO | 'DRAFT'::character varying |
| approver_id | bigint | YES |  |
| delivery_location | text | YES |  |
| site_delivery_date | date | YES |  |
| responsible_factory | character varying(255) | YES |  |
| job_code | character varying(20) | YES |  |
| is_flagged | boolean | NO | false |
| edited_by | bigint | YES |  |

- PRIMARY KEY (id)
- UNIQUE (memo_no)
- FOREIGN KEY (approver_id) REFERENCES users(id)
- FOREIGN KEY (edited_by) REFERENCES users(id)
- CHECK (((status)::text = ANY (ARRAY['DRAFT'::text, 'PENDING_APPROVAL'::text, 'APPROVED'::text, 'REJECTED'::text, 'CANCELLED'::text])))

### memo_attachment (schema)

| column | type | null | default |
|---|---|---|---|
| id | bigint | NO |  |
| memo_id | bigint | NO |  |
| file_path | text | NO |  |
| file_name | character varying(255) | NO |  |
| file_size | bigint | NO |  |
| file_type | character varying(20) | YES |  |
| uploaded_by | bigint | YES |  |
| uploaded_at | timestamp without time zone | NO | now() |

- PRIMARY KEY (id)
- FOREIGN KEY (memo_id) REFERENCES memo(id) ON DELETE CASCADE
- FOREIGN KEY (uploaded_by) REFERENCES users(id)

### memo_line (schema)

| column | type | null | default |
|---|---|---|---|
| id | bigint | NO |  |
| memo_id | bigint | NO |  |
| line_no | integer | NO |  |
| description | text | NO |  |
| unit | character varying(50) | NO |  |
| quantity | numeric(18,4) | NO |  |
| remark | text | YES |  |

- PRIMARY KEY (id)
- UNIQUE (memo_id, line_no)
- FOREIGN KEY (memo_id) REFERENCES memo(id) ON DELETE CASCADE
- CHECK ((quantity >= (0)::numeric))

### memo_line_reduction (schema)

| column | type | null | default |
|---|---|---|---|
| id | bigint | NO |  |
| memo_id | bigint | NO |  |
| memo_line_id | bigint | NO |  |
| qty_before | numeric(18,4) | NO |  |
| qty_decrement | numeric(18,4) | NO |  |
| qty_after | numeric(18,4) | NO |  |
| reason | text | NO |  |
| reduced_by | bigint | NO |  |
| reduced_at | timestamp without time zone | NO | now() |

- PRIMARY KEY (id)
- FOREIGN KEY (memo_id) REFERENCES memo(id) ON DELETE CASCADE
- FOREIGN KEY (memo_line_id) REFERENCES memo_line(id) ON DELETE CASCADE
- FOREIGN KEY (reduced_by) REFERENCES users(id)
- CHECK ((qty_after >= (0)::numeric))
- CHECK ((qty_decrement > (0)::numeric))
- CHECK ((length(btrim(reason)) > 0))

### memo_number_counter (schema)

| column | type | null | default |
|---|---|---|---|
| year_month | character varying(6) | NO |  |
| last_seq | integer | NO | 0 |

- PRIMARY KEY (year_month)

### memo_pd (schema)

| column | type | null | default |
|---|---|---|---|
| id | bigint | NO |  |
| memo_pd_no | character varying(20) | NO |  |
| project_code | character varying(20) | NO |  |
| job_code | character varying(20) | YES |  |
| delivery_place | character varying(255) | YES |  |
| received_drawing_date | date | YES |  |
| need_date | date | YES |  |
| site_delivery_date | date | YES |  |
| requested_by | bigint | NO |  |
| approver_id | bigint | YES |  |
| remark | character varying(500) | YES |  |
| status | character varying(20) | NO | 'DRAFT'::character varying |
| submitted_at | timestamp without time zone | YES |  |
| created_at | timestamp without time zone | NO | now() |
| updated_at | timestamp without time zone | NO | now() |
| updated_by | bigint | YES |  |
| approved_by | bigint | YES |  |
| approved_at | timestamp without time zone | YES |  |
| reject_reason | character varying(500) | YES |  |
| ic_notified_at | timestamp without time zone | YES |  |
| ic_recorded_at | timestamp without time zone | YES |  |
| job_ref | character varying(100) | YES |  |

- PRIMARY KEY (id)
- UNIQUE (memo_pd_no)
- FOREIGN KEY (approved_by) REFERENCES users(id)
- FOREIGN KEY (approver_id) REFERENCES users(id)
- FOREIGN KEY (project_code) REFERENCES project(project_code)
- FOREIGN KEY (requested_by) REFERENCES users(id)
- FOREIGN KEY (updated_by) REFERENCES users(id)
- CHECK (((status)::text = ANY ((ARRAY['DRAFT'::character varying, 'PENDING_APPROVAL'::character varying, 'APPROVED'::character varying, 'REJECTED'::character varying, 'CANCELLED'::character varying])::text[])))

### memo_pd_attachment (schema)

| column | type | null | default |
|---|---|---|---|
| id | bigint | NO |  |
| memo_pd_id | bigint | NO |  |
| file_name | character varying(255) | NO |  |
| file_path | text | NO |  |
| file_size | bigint | YES |  |
| file_type | character varying(100) | YES |  |
| uploaded_by | bigint | YES |  |
| uploaded_at | timestamp without time zone | NO | now() |

- PRIMARY KEY (id)
- FOREIGN KEY (memo_pd_id) REFERENCES memo_pd(id) ON DELETE CASCADE
- FOREIGN KEY (uploaded_by) REFERENCES users(id)

### memo_pd_item (schema)

| column | type | null | default |
|---|---|---|---|
| id | bigint | NO |  |
| memo_pd_id | bigint | NO |  |
| line_no | integer | NO |  |
| item_type | character varying(20) | NO | 'METAL'::character varying |
| mat_code | character varying(50) | NO |  |
| mat_name | character varying(500) | NO |  |
| qty | numeric(18,4) | NO | 1 |
| unit | character varying(50) | NO |  |
| net_bom | numeric(18,4) | YES |  |
| net_bom_unit | character varying(10) | YES |  |
| scrap_qty_plan | numeric(18,4) | YES |  |
| scrap_pct | numeric(10,4) | YES |  |
| dept_code | character varying(50) | YES |  |
| used_qty | numeric(18,4) | YES |  |
| scrap_qty | numeric(18,4) | YES |  |
| scrap_note | character varying(500) | YES |  |
| full_weight | numeric(18,4) | YES |  |
| full_weight_unit | character varying(10) | YES |  |
| scrap_qty_plan_unit | character varying(10) | YES |  |
| used_qty_unit | character varying(10) | YES |  |
| scrap_qty_unit | character varying(10) | YES |  |
| scrap_actual_unit | character varying(10) | YES |  |
| scrap_sheet_printed_at | timestamp without time zone | YES |  |
| scrap_sheet_printed_by | bigint | YES |  |

- PRIMARY KEY (id)
- UNIQUE (memo_pd_id, line_no)
- FOREIGN KEY (memo_pd_id) REFERENCES memo_pd(id) ON DELETE CASCADE
- FOREIGN KEY (scrap_sheet_printed_by) REFERENCES users(id)
- CHECK (((full_weight_unit IS NULL) OR ((full_weight_unit)::text = ANY ((ARRAY['kg'::character varying, 'm'::character varying])::text[]))))
- CHECK (((item_type)::text = ANY ((ARRAY['METAL'::character varying, 'SUPPORT_FITTING'::character varying])::text[])))
- CHECK (((net_bom_unit IS NULL) OR ((net_bom_unit)::text = ANY ((ARRAY['kg'::character varying, 'm'::character varying])::text[]))))
- CHECK ((qty >= (0)::numeric))
- CHECK (((scrap_actual_unit IS NULL) OR ((scrap_actual_unit)::text = ANY ((ARRAY['kg'::character varying, 'm'::character varying])::text[]))))
- CHECK (((scrap_qty_plan_unit IS NULL) OR ((scrap_qty_plan_unit)::text = ANY ((ARRAY['kg'::character varying, 'm'::character varying])::text[]))))
- CHECK (((scrap_qty_unit IS NULL) OR ((scrap_qty_unit)::text = ANY ((ARRAY['kg'::character varying, 'm'::character varying])::text[]))))
- CHECK ((((item_type)::text = 'METAL'::text) OR ((net_bom IS NULL) AND (net_bom_unit IS NULL) AND (scrap_qty_plan IS NULL) AND (scrap_pct IS NULL) AND (dept_code IS NULL) AND (used_qty IS NULL) AND (scrap_qty IS NULL) AND (scrap_note IS NULL))))
- CHECK (((used_qty_unit IS NULL) OR ((used_qty_unit)::text = ANY ((ARRAY['kg'::character varying, 'm'::character varying])::text[]))))
- CHECK (((dept_code IS NULL) OR ((dept_code)::text = ANY ((ARRAY['CUT_BEND_PUNCH'::character varying, 'TURN_SAW_DRILL'::character varying, 'ASSEMBLE_WELD_GRIND'::character varying, 'PAINT'::character varying, 'ASSEMBLE_TEST'::character varying])::text[]))))

### memo_pd_number_counter (schema)

| column | type | null | default |
|---|---|---|---|
| year_month | character varying(6) | NO |  |
| last_seq | integer | NO | 0 |

- PRIMARY KEY (year_month)

### memo_status_log (schema)

| column | type | null | default |
|---|---|---|---|
| id | bigint | NO |  |
| memo_id | bigint | NO |  |
| from_status | character varying(30) | YES |  |
| to_status | character varying(30) | NO |  |
| changed_by | bigint | NO |  |
| changed_at | timestamp without time zone | NO | now() |
| remarks | text | YES |  |

- PRIMARY KEY (id)
- FOREIGN KEY (memo_id) REFERENCES memo(id) ON DELETE CASCADE
- FOREIGN KEY (changed_by) REFERENCES users(id)

### menus (schema)

| column | type | null | default |
|---|---|---|---|
| id | bigint | NO |  |
| parent_id | bigint | YES |  |
| menu_code | character varying(100) | NO |  |
| menu_name | character varying(255) | NO |  |
| menu_path | character varying(255) | YES |  |
| icon_name | character varying(100) | YES |  |
| sort_order | integer | YES | 0 |
| is_active | boolean | YES | true |
| created_at | timestamp without time zone | NO | now() |
| updated_at | timestamp without time zone | NO | now() |
| created_by | bigint | YES |  |
| updated_by | bigint | YES |  |

- PRIMARY KEY (id)
- UNIQUE (menu_code)
- FOREIGN KEY (created_by) REFERENCES users(id)
- FOREIGN KEY (parent_id) REFERENCES menus(id) ON DELETE CASCADE
- FOREIGN KEY (updated_by) REFERENCES users(id)

### modules (schema)

| column | type | null | default |
|---|---|---|---|
| id | bigint | NO |  |
| module_code | character varying(100) | NO |  |
| module_name | character varying(255) | NO |  |
| sort_order | integer | YES | 0 |
| is_active | boolean | YES | true |
| created_at | timestamp without time zone | NO | now() |
| updated_at | timestamp without time zone | NO | now() |
| created_by | bigint | YES |  |
| updated_by | bigint | YES |  |

- PRIMARY KEY (id)
- UNIQUE (module_code)
- FOREIGN KEY (created_by) REFERENCES users(id)
- FOREIGN KEY (updated_by) REFERENCES users(id)

### notification (schema)

| column | type | null | default |
|---|---|---|---|
| id | bigint | NO | nextval('notification_id_seq'::regclass) |
| user_id | bigint | NO |  |
| type | character varying(30) | NO |  |
| title | character varying(200) | NO |  |
| message | text | YES |  |
| doc_type | character varying(30) | YES |  |
| doc_id | bigint | YES |  |
| doc_no | character varying(50) | YES |  |
| link | character varying(300) | YES |  |
| is_read | boolean | NO | false |
| created_at | timestamp without time zone | NO | now() |
| read_at | timestamp without time zone | YES |  |

- PRIMARY KEY (id)
- FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE

### payment_installment (schema)

| column | type | null | default |
|---|---|---|---|
| id | bigint | NO |  |
| doc_type | character varying(10) | NO |  |
| doc_id | bigint | NO |  |
| installment_no | integer | NO |  |
| percent | numeric(7,4) | YES |  |
| amount | numeric(18,2) | NO | 0 |
| description | text | YES |  |
| is_paid | boolean | NO | false |
| paid_at | timestamp without time zone | YES |  |
| paid_by | bigint | YES |  |
| created_at | timestamp without time zone | NO | now() |
| updated_at | timestamp without time zone | NO | now() |
| created_by | bigint | YES |  |
| updated_by | bigint | YES |  |
| payment_log_id | bigint | YES |  |

- PRIMARY KEY (id)
- UNIQUE (doc_type, doc_id, installment_no)
- FOREIGN KEY (paid_by) REFERENCES users(id)
- FOREIGN KEY (payment_log_id) REFERENCES payment_log(id)
- CHECK ((amount >= (0)::numeric))
- CHECK (((doc_type)::text = ANY ((ARRAY['PO'::character varying, 'WO'::character varying, 'PC'::character varying])::text[])))
- CHECK (((percent IS NULL) OR ((percent >= (0)::numeric) AND (percent <= (100)::numeric))))

### payment_log (schema)

| column | type | null | default |
|---|---|---|---|
| id | bigint | NO |  |
| doc_type | character varying(30) | NO |  |
| doc_id | bigint | NO |  |
| doc_no | character varying(30) | NO |  |
| amount_paid | numeric(18,2) | NO |  |
| paid_date | date | NO | CURRENT_DATE |
| paid_by | bigint | NO |  |
| remark | text | YES |  |
| reverses_id | bigint | YES |  |
| created_at | timestamp without time zone | NO | now() |
| created_by | bigint | NO |  |
| cover_payment_id | bigint | YES |  |

- PRIMARY KEY (id)
- FOREIGN KEY (cover_payment_id) REFERENCES petty_cash_cover_payment(id)
- FOREIGN KEY (created_by) REFERENCES users(id)
- FOREIGN KEY (paid_by) REFERENCES users(id)
- FOREIGN KEY (reverses_id) REFERENCES payment_log(id)
- CHECK ((amount_paid <> (0)::numeric))
- CHECK ((((reverses_id IS NULL) AND (amount_paid > (0)::numeric)) OR ((reverses_id IS NOT NULL) AND (amount_paid < (0)::numeric))))
- CHECK (((doc_type)::text = ANY ((ARRAY['PO'::character varying, 'WO'::character varying, 'PC'::character varying])::text[])))

### pc_number_counter (schema)

| column | type | null | default |
|---|---|---|---|
| year_month | character varying(6) | NO |  |
| last_seq | integer | NO | 0 |

- PRIMARY KEY (year_month)

### permission_audit_logs (schema)

| column | type | null | default |
|---|---|---|---|
| id | bigint | NO |  |
| user_id | bigint | YES |  |
| action | character varying(100) | YES |  |
| target_type | character varying(100) | YES |  |
| target_id | bigint | YES |  |
| old_value | jsonb | YES |  |
| new_value | jsonb | YES |  |
| created_at | timestamp without time zone | NO | now() |

- PRIMARY KEY (id)
- FOREIGN KEY (user_id) REFERENCES users(id)

### permissions (schema)

| column | type | null | default |
|---|---|---|---|
| id | bigint | NO |  |
| permission_key | character varying(200) | NO |  |
| permission_name | character varying(255) | YES |  |
| module_id | bigint | NO |  |
| created_at | timestamp without time zone | NO | now() |
| updated_at | timestamp without time zone | NO | now() |
| created_by | bigint | YES |  |
| updated_by | bigint | YES |  |

- PRIMARY KEY (id)
- UNIQUE (permission_key)
- FOREIGN KEY (created_by) REFERENCES users(id)
- FOREIGN KEY (module_id) REFERENCES modules(id) ON DELETE CASCADE
- FOREIGN KEY (updated_by) REFERENCES users(id)

### petty_cash_attachment (schema)

| column | type | null | default |
|---|---|---|---|
| id | bigint | NO |  |
| pc_id | bigint | NO |  |
| file_name | character varying(255) | NO |  |
| file_path | text | NO |  |
| file_size | bigint | YES |  |
| file_type | character varying(100) | YES |  |
| uploaded_at | timestamp without time zone | NO | now() |
| uploaded_by | bigint | YES |  |

- PRIMARY KEY (id)
- FOREIGN KEY (pc_id) REFERENCES petty_cash_requisition(id) ON DELETE CASCADE
- FOREIGN KEY (uploaded_by) REFERENCES users(id)

### petty_cash_cover (schema)

| column | type | null | default |
|---|---|---|---|
| id | bigint | NO | nextval('petty_cash_cover_id_seq'::regclass) |
| printed_at | timestamp with time zone | NO | now() |
| printed_by | bigint | YES |  |
| data | jsonb | NO |  |

- PRIMARY KEY (id)
- FOREIGN KEY (printed_by) REFERENCES users(id)

### petty_cash_cover_doc (schema)

| column | type | null | default |
|---|---|---|---|
| cover_id | bigint | NO |  |
| pc_id | bigint | NO |  |

- PRIMARY KEY (cover_id, pc_id)
- UNIQUE (pc_id)
- FOREIGN KEY (cover_id) REFERENCES petty_cash_cover(id) ON DELETE CASCADE
- FOREIGN KEY (pc_id) REFERENCES petty_cash_requisition(id) ON DELETE CASCADE

### petty_cash_cover_payment (schema)

| column | type | null | default |
|---|---|---|---|
| id | bigint | NO | nextval('petty_cash_cover_payment_id_seq'::regclass) |
| cover_id | bigint | NO |  |
| paid_date | date | NO |  |
| paid_by | bigint | NO |  |
| amount | numeric(14,2) | NO |  |
| remark | text | YES |  |
| created_at | timestamp with time zone | NO | now() |
| created_by | bigint | NO |  |
| ap_voucher_no | character varying(100) | YES |  |

- PRIMARY KEY (id)
- FOREIGN KEY (cover_id) REFERENCES petty_cash_cover(id)
- FOREIGN KEY (created_by) REFERENCES users(id)
- FOREIGN KEY (paid_by) REFERENCES users(id)
- CHECK ((amount > (0)::numeric))

### petty_cash_requisition (schema)

| column | type | null | default |
|---|---|---|---|
| id | bigint | NO |  |
| pc_no | character varying(30) | NO |  |
| pc_date | date | NO | CURRENT_DATE |
| requested_by | bigint | NO |  |
| purpose | text | YES |  |
| currency | character varying(10) | NO | 'THB'::character varying |
| total_amount | numeric(18,4) | NO | 0 |
| use_discount | boolean | NO | false |
| discount_type | character varying(10) | NO | 'pct'::character varying |
| discount_amount | numeric(18,4) | NO | 0 |
| use_vat | boolean | NO | false |
| vat_amount | numeric(18,4) | NO | 0 |
| use_wht | boolean | NO | false |
| wht_amount | numeric(18,4) | NO | 0 |
| net_amount | numeric(18,4) | NO | 0 |
| status | character varying(20) | NO | 'DRAFT'::character varying |
| approver_id | bigint | YES |  |
| remarks | text | YES |  |
| created_at | timestamp without time zone | NO | now() |
| updated_at | timestamp without time zone | NO | now() |
| created_by | bigint | NO |  |
| updated_by | bigint | YES |  |
| doc_type | character varying(30) | NO | 'PETTY_CASH'::character varying |
| branch_code | character varying(20) | YES |  |
| payee_emp_code | character varying(30) | YES |  |
| payee_name | character varying(200) | YES |  |
| project_code | character varying(20) | YES |  |
| project_name | character varying(200) | YES |  |
| order_type | character varying(30) | YES |  |
| dept_code | character varying(20) | YES |  |
| dept_name | character varying(200) | YES |  |
| ref_doc_no | character varying(50) | YES |  |
| approver_remarks | text | YES |  |

- PRIMARY KEY (id)
- UNIQUE (pc_no)
- FOREIGN KEY (approver_id) REFERENCES users(id)
- FOREIGN KEY (project_code) REFERENCES project(project_code)
- FOREIGN KEY (requested_by) REFERENCES users(id)
- CHECK (((discount_type)::text = ANY ((ARRAY['pct'::character varying, 'amt'::character varying])::text[])))
- CHECK (((status)::text = ANY ((ARRAY['DRAFT'::character varying, 'PENDING_APPROVAL'::character varying, 'APPROVED'::character varying, 'REJECTED'::character varying, 'CANCELLED'::character varying])::text[])))
- CHECK (((order_type IS NULL) OR ((order_type)::text = ANY ((ARRAY['stock'::character varying, 'cost'::character varying, 'asset_machine'::character varying, 'asset_office_equipment'::character varying, 'asset_tools'::character varying])::text[]))))

### petty_cash_requisition_line (schema)

| column | type | null | default |
|---|---|---|---|
| id | bigint | NO |  |
| pc_id | bigint | NO |  |
| line_no | integer | NO |  |
| mat_code | character varying(20) | YES |  |
| cost_subgroup_id | bigint | YES |  |
| description | text | YES |  |
| qty | numeric(18,4) | NO |  |
| unit_price | numeric(18,4) | NO |  |
| amount | numeric(18,4) | YES |  |
| discount | numeric(18,4) | NO | 0 |
| disc_type | character varying(10) | NO | 'pct'::character varying |
| line_discount | numeric(18,4) | NO | 0 |
| line_vat | numeric(18,4) | NO | 0 |
| line_wht | numeric(18,4) | NO | 0 |
| line_net | numeric(18,4) | NO | 0 |
| wht_rate | numeric(5,2) | YES |  |
| remarks | text | YES |  |
| project_code | character varying(20) | YES |  |
| supplier_id | integer | YES |  |
| supplier_name | character varying(200) | YES |  |
| supplier_address | text | YES |  |
| supplier_tax_id | character varying(50) | YES |  |
| has_tax_invoice | boolean | NO | false |
| tax_invoice_no | character varying(50) | YES |  |
| tax_invoice_date | date | YES |  |
| has_wht | boolean | NO | false |
| wht_base_amount | numeric(18,4) | YES |  |
| tax_form_code | character varying(20) | YES |  |
| wht_income_type_id | integer | YES |  |
| wht_pay_date | date | YES |  |
| invoice_no | character varying(50) | YES |  |
| invoice_date | date | YES |  |
| unit | character varying(50) | YES |  |
| stock_mode | character varying(10) | NO | 'ISSUE'::character varying |
| from_po | boolean | NO | false |

- PRIMARY KEY (id)
- FOREIGN KEY (project_code) REFERENCES project(project_code)
- FOREIGN KEY (supplier_id) REFERENCES supplier(id)
- FOREIGN KEY (wht_income_type_id) REFERENCES wht_income_type(id)
- FOREIGN KEY (cost_subgroup_id) REFERENCES cost_subgroup(id)
- FOREIGN KEY (mat_code) REFERENCES material_code(mat_code)
- FOREIGN KEY (pc_id) REFERENCES petty_cash_requisition(id) ON DELETE CASCADE
- CHECK (((disc_type)::text = ANY ((ARRAY['pct'::character varying, 'amt'::character varying])::text[])))
- CHECK (((mat_code IS NOT NULL) OR (length(btrim(COALESCE(description, ''::text))) > 0)))
- CHECK (((tax_form_code IS NULL) OR ((tax_form_code)::text = ANY ((ARRAY['PND3'::character varying, 'PND53'::character varying])::text[]))))
- CHECK (((NOT has_wht) OR ((wht_income_type_id IS NOT NULL) AND (wht_rate IS NOT NULL))))
- CHECK ((((stock_mode)::text <> 'STOCK_IN'::text) OR (mat_code IS NOT NULL)))
- CHECK (((stock_mode)::text = ANY ((ARRAY['ISSUE'::character varying, 'STOCK_IN'::character varying])::text[])))

### petty_cash_status_log (schema)

| column | type | null | default |
|---|---|---|---|
| id | bigint | NO |  |
| pc_id | bigint | NO |  |
| from_status | character varying(30) | YES |  |
| to_status | character varying(30) | NO |  |
| changed_by | bigint | NO |  |
| changed_at | timestamp without time zone | NO | now() |
| remarks | text | YES |  |

- PRIMARY KEY (id)
- FOREIGN KEY (changed_by) REFERENCES users(id)
- FOREIGN KEY (pc_id) REFERENCES petty_cash_requisition(id) ON DELETE CASCADE

### po_attachment (schema)

| column | type | null | default |
|---|---|---|---|
| id | integer | NO |  |
| po_id | bigint | NO |  |
| file_name | character varying | NO |  |
| file_path | character varying | NO |  |
| file_size | bigint | YES |  |
| file_type | character varying | YES |  |
| uploaded_at | timestamp without time zone | YES | now() |
| uploaded_by | bigint | YES |  |
| source_pr_attachment_id | bigint | YES |  |

- PRIMARY KEY (id)
- FOREIGN KEY (po_id) REFERENCES purchase_order(id)
- FOREIGN KEY (uploaded_by) REFERENCES users(id)

### po_edit_log (schema)

| column | type | null | default |
|---|---|---|---|
| id | bigint | NO |  |
| po_id | bigint | NO |  |
| edited_by | bigint | NO |  |
| reason | text | NO |  |
| edited_at | timestamp without time zone | NO | now() |

- PRIMARY KEY (id)
- FOREIGN KEY (po_id) REFERENCES purchase_order(id)
- FOREIGN KEY (edited_by) REFERENCES users(id)

### po_number_counter (schema)

| column | type | null | default |
|---|---|---|---|
| year_month | character varying(6) | NO |  |
| last_seq | integer | NO | 0 |

- PRIMARY KEY (year_month)

### po_status_log (schema)

| column | type | null | default |
|---|---|---|---|
| id | bigint | NO |  |
| po_id | bigint | NO |  |
| from_status | character varying(30) | YES |  |
| to_status | character varying(30) | NO |  |
| changed_by | bigint | NO |  |
| changed_at | timestamp without time zone | NO | now() |
| remarks | text | YES |  |

- PRIMARY KEY (id)
- FOREIGN KEY (changed_by) REFERENCES users(id)
- FOREIGN KEY (po_id) REFERENCES purchase_order(id)

### por_number_counter (schema)

| column | type | null | default |
|---|---|---|---|
| year_month | character varying(6) | NO |  |
| last_seq | integer | NO | 0 |

- PRIMARY KEY (year_month)

### pr_attachment (schema)

| column | type | null | default |
|---|---|---|---|
| id | integer | NO | nextval('pr_attachment_id_seq'::regclass) |
| pr_id | bigint | NO |  |
| file_name | character varying(255) | NO |  |
| file_path | character varying(500) | NO |  |
| file_size | bigint | YES |  |
| file_type | character varying(100) | YES |  |
| uploaded_at | timestamp without time zone | NO | now() |
| uploaded_by | bigint | YES |  |

- PRIMARY KEY (id)
- FOREIGN KEY (pr_id) REFERENCES purchase_request(id)

### pr_line_reduction (schema)

| column | type | null | default |
|---|---|---|---|
| id | bigint | NO |  |
| pr_id | bigint | NO |  |
| pr_line_id | bigint | NO |  |
| mat_code | character varying(20) | NO |  |
| qty_before | numeric(18,4) | NO |  |
| qty_decrement | numeric(18,4) | NO |  |
| qty_after | numeric(18,4) | NO |  |
| reason | text | NO |  |
| reduced_by | bigint | NO |  |
| reduced_at | timestamp without time zone | NO | now() |

- PRIMARY KEY (id)
- FOREIGN KEY (pr_id) REFERENCES purchase_request(id)
- FOREIGN KEY (pr_line_id) REFERENCES purchase_request_line(id)
- FOREIGN KEY (reduced_by) REFERENCES users(id)
- CHECK ((qty_after >= (0)::numeric))
- CHECK ((qty_decrement > (0)::numeric))
- CHECK ((length(btrim(reason)) > 0))

### pr_number_counter (schema)

| column | type | null | default |
|---|---|---|---|
| year_month | character varying(6) | NO |  |
| last_seq | integer | NO | 0 |

- PRIMARY KEY (year_month)

### pr_status_log (schema)

| column | type | null | default |
|---|---|---|---|
| id | bigint | NO |  |
| pr_id | bigint | NO |  |
| from_status | character varying(30) | YES |  |
| to_status | character varying(30) | NO |  |
| changed_by | bigint | NO |  |
| changed_at | timestamp without time zone | NO | now() |
| remarks | text | YES |  |

- PRIMARY KEY (id)
- FOREIGN KEY (changed_by) REFERENCES users(id)
- FOREIGN KEY (pr_id) REFERENCES purchase_request(id)

### project (schema)

| column | type | null | default |
|---|---|---|---|
| id | integer | NO | nextval('project_id_seq'::regclass) |
| project_code | character varying(20) | NO |  |
| project_name | character varying(200) | NO |  |
| location_code | character varying(500) | YES |  |
| start_date | date | YES |  |
| end_date | date | YES |  |
| status | character varying(20) | NO | 'ACTIVE'::character varying |
| is_active | boolean | NO | true |
| created_at | timestamp without time zone | NO | now() |
| updated_at | timestamp without time zone | NO | now() |
| created_by | bigint | YES |  |
| updated_by | bigint | YES |  |
| owner_id | bigint | YES |  |
| budget_amount | numeric(18,4) | NO | 0 |
| consultant_name | character varying(255) | YES |  |
| job_codes | text[] | YES |  |
| owner_name | character varying(200) | YES |  |
| credit | character varying(200) | YES |  |
| dept_code | character varying(20) | YES |  |
| responsible_person_name | character varying(200) | YES |  |
| consultant_phone | character varying(50) | YES |  |
| customer_id | bigint | YES |  |
| warehouse_code | character varying(50) | YES |  |
| linked_warehouse_code | character varying(20) | YES |  |
| project_kind | character varying(10) | NO | 'NEW'::character varying |
| contract_amount | numeric(18,4) | NO | 0 |
| cost_amount | numeric(18,4) | NO | 0 |
| vo_amount | numeric(18,4) | NO | 0 |
| project_tier | smallint | YES | 
CASE
    WHEN (COALESCE(NULLIF(
    CASE
        WHEN ((pro |

- PRIMARY KEY (id)
- UNIQUE (project_code)
- FOREIGN KEY (customer_id) REFERENCES customer(cus_id)
- FOREIGN KEY (dept_code) REFERENCES departments(dept_code) ON UPDATE CASCADE
- FOREIGN KEY (linked_warehouse_code) REFERENCES warehouse(warehouse_code)
- FOREIGN KEY (owner_id) REFERENCES users(id)
- CHECK (((project_kind)::text = ANY ((ARRAY['NEW'::character varying, 'VO'::character varying])::text[])))
- CHECK (((status)::text = ANY ((ARRAY['ACTIVE'::character varying, 'INACTIVE'::character varying, 'CLOSED'::character varying])::text[])))

### project_code_counter (schema)

| column | type | null | default |
|---|---|---|---|
| code_year | integer | NO |  |
| cus_id | integer | NO |  |
| last_no | integer | NO | 0 |

- PRIMARY KEY (code_year, cus_id)
- FOREIGN KEY (cus_id) REFERENCES customer(cus_id)

### project_code_year_counter (schema)

| column | type | null | default |
|---|---|---|---|
| code_year | integer | NO |  |
| last_no | integer | NO | 0 |

- PRIMARY KEY (code_year)

### project_cost_budget (schema)

| column | type | null | default |
|---|---|---|---|
| id | bigint | NO |  |
| project_id | integer | NO |  |
| cost_subgroup_id | integer | NO |  |
| budget_amount | numeric(18,2) | NO | 0 |
| created_at | timestamp without time zone | NO | now() |
| updated_at | timestamp without time zone | NO | now() |
| created_by | bigint | YES |  |
| updated_by | bigint | YES |  |

- PRIMARY KEY (id)
- UNIQUE (project_id, cost_subgroup_id)
- FOREIGN KEY (cost_subgroup_id) REFERENCES cost_subgroup(id)
- FOREIGN KEY (project_id) REFERENCES project(id) ON DELETE CASCADE
- CHECK ((budget_amount >= (0)::numeric))

### project_job_share (schema)

| column | type | null | default |
|---|---|---|---|
| project_id | bigint | NO |  |
| job_code | character varying(10) | NO |  |
| share_percent | numeric(5,2) | NO |  |
| created_at | timestamp without time zone | NO | now() |
| created_by | bigint | YES |  |

- PRIMARY KEY (project_id, job_code)
- FOREIGN KEY (project_id) REFERENCES project(id) ON DELETE CASCADE
- CHECK (((share_percent > (0)::numeric) AND (share_percent <= (100)::numeric)))

### project_related_person (schema)

| column | type | null | default |
|---|---|---|---|
| project_id | bigint | NO |  |
| user_id | bigint | NO |  |
| created_at | timestamp with time zone | NO | now() |
| created_by | bigint | YES |  |

- PRIMARY KEY (project_id, user_id)
- FOREIGN KEY (project_id) REFERENCES project(id) ON DELETE CASCADE
- FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE

### project_responsible_person (schema)

| column | type | null | default |
|---|---|---|---|
| project_id | bigint | NO |  |
| user_id | bigint | NO |  |
| created_at | timestamp with time zone | NO | now() |
| created_by | bigint | YES |  |

- PRIMARY KEY (project_id, user_id)
- FOREIGN KEY (project_id) REFERENCES project(id) ON DELETE CASCADE
- FOREIGN KEY (user_id) REFERENCES users(id)

### project_stock (schema)

| column | type | null | default |
|---|---|---|---|
| id | bigint | NO |  |
| project_code | character varying(20) | NO |  |
| mat_code | character varying(30) | NO |  |
| unit | character varying(50) | YES |  |
| qty_on_hand | numeric(18,4) | NO | 0 |
| updated_at | timestamp without time zone | NO | now() |

- PRIMARY KEY (id)
- UNIQUE (project_code, mat_code)

### purchase_order (schema)

| column | type | null | default |
|---|---|---|---|
| id | bigint | NO |  |
| po_no | character varying(30) | NO |  |
| po_date | date | NO | CURRENT_DATE |
| pr_id | bigint | YES |  |
| rfq_id | bigint | YES |  |
| currency | character varying(10) | NO | 'THB'::character varying |
| total_amount | numeric(18,4) | NO | 0 |
| vat_amount | numeric(18,4) | NO | 0 |
| net_amount | numeric(18,4) | NO | 0 |
| expected_date | date | YES |  |
| status | character varying(30) | NO | 'DRAFT'::character varying |
| payment_terms | character varying(100) | YES |  |
| delivery_address | text | YES |  |
| remarks | text | YES |  |
| created_at | timestamp without time zone | NO | now() |
| updated_at | timestamp without time zone | NO | now() |
| created_by | bigint | NO |  |
| updated_by | bigint | YES |  |
| use_discount | boolean | NO | false |
| discount_type | character varying(10) | NO | 'pct'::character varying |
| use_vat | boolean | NO | false |
| use_wht | boolean | NO | false |
| discount_amount | numeric(18,4) | NO | 0 |
| wht_amount | numeric(18,4) | NO | 0 |
| location_code | character varying(20) | YES |  |
| location_text | character varying(255) | YES |  |
| warehouse_code | character varying(20) | YES |  |
| project_code | character varying(20) | YES |  |
| requested_by | bigint | YES |  |
| approver_id | bigint | YES |  |
| ref | character varying | YES |  |
| status_receive | character varying(20) | NO | 'NOT_SENT'::character varying |
| order_type | character varying(30) | NO | 'stock'::character varying |
| job_code | character varying(10) | NO |  |
| supplier_id | integer | YES |  |
| receiver_name | character varying(100) | YES |  |
| receiver_phone | character varying(20) | YES |  |
| deleted_at | timestamp with time zone | YES |  |
| deleted_by | bigint | YES |  |
| deposit_paid | boolean | NO | false |
| deposit_paid_at | timestamp without time zone | YES |  |
| deposit_paid_by | bigint | YES |  |
| last_edited_by | bigint | YES |  |
| last_edited_at | timestamp without time zone | YES |  |
| dept_code | character varying(20) | YES |  |
| special_discount_type | text | NO | 'amt'::text |
| special_discount_value | numeric(18,4) | NO | 0 |
| special_discount_avg | boolean | NO | false |
| special_discount_amount | numeric(18,2) | NO | 0 |
| step_discount_amount | numeric(18,2) | NO | 0 |
| vat_amount_manual | numeric(18,2) | YES |  |
| is_flagged | boolean | NO | false |

- PRIMARY KEY (id)
- UNIQUE (po_no)
- FOREIGN KEY (supplier_id) REFERENCES supplier(id)
- FOREIGN KEY (approver_id) REFERENCES users(id)
- FOREIGN KEY (created_by) REFERENCES users(id)
- FOREIGN KEY (deposit_paid_by) REFERENCES users(id)
- FOREIGN KEY (last_edited_by) REFERENCES users(id)
- FOREIGN KEY (location_code) REFERENCES location(location_code)
- FOREIGN KEY (pr_id) REFERENCES purchase_request(id)
- FOREIGN KEY (project_code) REFERENCES project(project_code)
- FOREIGN KEY (requested_by) REFERENCES users(id)
- FOREIGN KEY (rfq_id) REFERENCES rfq(id)
- FOREIGN KEY (updated_by) REFERENCES users(id)
- FOREIGN KEY (warehouse_code) REFERENCES warehouse(warehouse_code) ON DELETE SET NULL
- CHECK (((discount_type)::text = ANY ((ARRAY['pct'::character varying, 'amt'::character varying])::text[])))
- CHECK (((status)::text = ANY (ARRAY['DRAFT'::text, 'PENDING_APPROVAL'::text, 'APPROVED'::text, 'REJECTED'::text, 'PENDING_REAPPROVAL'::text, 'SENT'::text, 'PARTIALLY_RECEIVED'::text, 'RECEIVED'::text, 'CANCELLED'::text])))
- CHECK (((job_code)::text = ANY ((ARRAY['MS'::character varying, 'EE'::character varying, 'SN'::character varying, 'FF'::character varying, 'GS'::character varying, 'AC'::character varying, 'CS'::character varying, 'AR'::character varying, 'FS'::character varying, 'FP'::character varying, 'FB'::character varying, 'DE'::character varying, 'RE'::character varying, 'G'::character varying])::text[])))
- CHECK (((order_type)::text = ANY (ARRAY['stock'::text, 'cost'::text, 'office_equipment'::text, 'asset_equipment'::text, 'asset_tool'::text, 'asset_office_equipment'::text, 'asset_machine'::text, 'asset_tools'::text])))
- CHECK ((special_discount_type = ANY (ARRAY['pct'::text, 'amt'::text])))
- CHECK (((status_receive)::text = ANY ((ARRAY['NOT_SENT'::character varying, 'SENT'::character varying, 'PARTIALLY_RECEIVED'::character varying, 'RECEIVED'::character varying])::text[])))
- CHECK (((vat_amount_manual IS NULL) OR (vat_amount_manual >= (0)::numeric)))

### purchase_order_line (schema)

| column | type | null | default |
|---|---|---|---|
| id | bigint | NO |  |
| po_id | bigint | NO |  |
| line_no | integer | NO |  |
| mat_code | character varying(20) | NO |  |
| pr_line_id | bigint | YES |  |
| qty_ordered | numeric(18,4) | NO |  |
| qty_received | numeric(18,4) | NO | 0 |
| unit_price | numeric(18,4) | NO |  |
| amount | numeric(18,4) | YES | (qty_ordered * unit_price) |
| remarks | text | YES |  |
| status | character varying(20) | NO | 'OPEN'::character varying |
| description | text | YES |  |
| discount | numeric(18,4) | NO | 0 |
| wht_rate | numeric(5,2) | YES |  |
| line_discount | numeric(18,4) | NO | 0 |
| line_vat | numeric(18,4) | NO | 0 |
| line_wht | numeric(18,4) | NO | 0 |
| line_net | numeric(18,4) | NO | 0 |
| disc_type | character varying(3) | NO | 'pct'::character varying |
| cost_subgroup_id | bigint | YES |  |
| special_disc_alloc | numeric(18,2) | NO | 0 |
| discount2 | numeric(9,4) | NO | 0 |
| step_disc_amt | numeric(18,2) | NO | 0 |
| discount3 | numeric(9,4) | NO | 0 |

- PRIMARY KEY (id)
- UNIQUE (po_id, line_no)
- FOREIGN KEY (cost_subgroup_id) REFERENCES cost_subgroup(id)
- FOREIGN KEY (mat_code) REFERENCES material_code(mat_code) DEFERRABLE
- FOREIGN KEY (po_id) REFERENCES purchase_order(id) ON DELETE CASCADE
- FOREIGN KEY (pr_line_id) REFERENCES purchase_request_line(id)
- CHECK (((status)::text = ANY (ARRAY['OPEN'::text, 'PARTIAL'::text, 'RECEIVED'::text, 'CANCELLED'::text])))
- CHECK (((wht_rate IS NULL) OR (wht_rate = ANY (ARRAY[(1)::numeric, (3)::numeric, (5)::numeric]))))
- CHECK ((qty_ordered > (0)::numeric))
- CHECK ((unit_price >= (0)::numeric))

### purchase_request (schema)

| column | type | null | default |
|---|---|---|---|
| id | bigint | NO |  |
| pr_no | character varying(30) | NO |  |
| pr_date | date | NO | CURRENT_DATE |
| requested_by | bigint | NO |  |
| warehouse_code | character varying(20) | YES |  |
| required_date | date | YES |  |
| status | character varying(30) | NO | 'DRAFT'::character varying |
| priority | character varying(20) | YES | 'NORMAL'::character varying |
| remarks | text | YES |  |
| created_at | timestamp without time zone | NO | now() |
| updated_at | timestamp without time zone | NO | now() |
| created_by | bigint | YES |  |
| updated_by | bigint | YES |  |
| project_code | character varying(20) | YES |  |
| memo_id | bigint | YES |  |
| location_text | character varying(255) | YES |  |
| order_type | character varying(30) | NO | 'stock'::character varying |
| pr_type | character varying(10) | NO | 'PO_WO'::character varying |
| job_code | character varying(10) | NO |  |
| dept_code | character varying(50) | YES |  |
| deleted_at | timestamp with time zone | YES |  |
| deleted_by | bigint | YES |  |
| approver_id | bigint | YES |  |
| memo_pd_id | bigint | YES |  |

- PRIMARY KEY (id)
- UNIQUE (pr_no)
- FOREIGN KEY (memo_id) REFERENCES memo(id) ON DELETE SET NULL
- FOREIGN KEY (approver_id) REFERENCES users(id)
- FOREIGN KEY (created_by) REFERENCES users(id)
- FOREIGN KEY (memo_pd_id) REFERENCES memo_pd(id)
- FOREIGN KEY (requested_by) REFERENCES users(id)
- FOREIGN KEY (updated_by) REFERENCES users(id)
- FOREIGN KEY (warehouse_code) REFERENCES warehouse(warehouse_code) ON DELETE SET NULL
- FOREIGN KEY (warehouse_code) REFERENCES warehouse(warehouse_code)
- CHECK (((priority)::text = ANY (ARRAY['LOW'::text, 'NORMAL'::text, 'HIGH'::text, 'URGENT'::text])))
- CHECK (((status)::text = ANY (ARRAY['DRAFT'::text, 'PENDING_APPROVAL'::text, 'REJECTED'::text, 'COMPLETED'::text, 'STOCK_CHECK'::text, 'PARTIALLY_FILLED'::text, 'FULFILLED'::text, 'CANCELLED'::text])))
- CHECK (((job_code)::text = ANY ((ARRAY['MS'::character varying, 'EE'::character varying, 'SN'::character varying, 'FF'::character varying, 'GS'::character varying, 'AC'::character varying, 'CS'::character varying, 'AR'::character varying, 'FS'::character varying, 'FP'::character varying, 'FB'::character varying, 'DE'::character varying, 'RE'::character varying, 'G'::character varying])::text[])))
- CHECK (((order_type)::text = ANY (ARRAY['stock'::text, 'cost'::text, 'office_equipment'::text, 'asset_equipment'::text, 'asset_tool'::text, 'asset_office_equipment'::text, 'asset_machine'::text, 'asset_tools'::text])))
- CHECK (((pr_type)::text = ANY ((ARRAY['PO_WO'::character varying, 'PO_ONLY'::character varying, 'WO_ONLY'::character varying])::text[])))

### purchase_request_line (schema)

| column | type | null | default |
|---|---|---|---|
| id | bigint | NO |  |
| pr_id | bigint | NO |  |
| line_no | integer | NO |  |
| mat_code | character varying(20) | NO |  |
| qty_requested | numeric(18,4) | NO |  |
| qty_reserved | numeric(18,4) | NO | 0 |
| qty_to_order | numeric(18,4) | NO | 0 |
| remarks | text | YES |  |
| status | character varying(30) | NO | 'OPEN'::character varying |
| qty_ordered | numeric(18,4) | NO | 0 |
| cost_subgroup_id | bigint | YES |  |
| deduct_stock | boolean | NO | true |
| memo_line_id | bigint | YES |  |
| memo_pd_item_id | bigint | YES |  |

- PRIMARY KEY (id)
- UNIQUE (pr_id, line_no)
- FOREIGN KEY (cost_subgroup_id) REFERENCES cost_subgroup(id)
- FOREIGN KEY (mat_code) REFERENCES material_code(mat_code) DEFERRABLE
- FOREIGN KEY (memo_line_id) REFERENCES memo_line(id)
- FOREIGN KEY (memo_pd_item_id) REFERENCES memo_pd_item(id) ON DELETE SET NULL
- FOREIGN KEY (pr_id) REFERENCES purchase_request(id) ON DELETE CASCADE
- CHECK (((status)::text = ANY (ARRAY['OPEN'::text, 'RESERVED'::text, 'ORDERED'::text, 'FULFILLED'::text, 'CANCELLED'::text])))
- CHECK ((qty_requested >= (0)::numeric))

### push_subscription (schema)

| column | type | null | default |
|---|---|---|---|
| id | bigint | NO | nextval('push_subscription_id_seq'::regclass) |
| user_id | bigint | NO |  |
| endpoint | text | NO |  |
| p256dh | text | NO |  |
| auth | text | NO |  |
| user_agent | character varying(300) | YES |  |
| created_at | timestamp without time zone | NO | now() |

- PRIMARY KEY (id)
- UNIQUE (endpoint)
- FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE

### repair_request (schema)

| column | type | null | default |
|---|---|---|---|
| id | bigint | NO |  |
| request_no | character varying(20) | NO |  |
| request_date | date | NO | CURRENT_DATE |
| project_code | character varying(20) | NO |  |
| dept_code | character varying(50) | YES |  |
| branch_code | character varying(20) | YES |  |
| repairer | character varying(100) | NO | 'GNE'::character varying |
| equipment_category_id | smallint | YES |  |
| need_date | date | YES |  |
| priority | character varying(20) | NO | 'NORMAL'::character varying |
| status | character varying(20) | NO | 'DRAFT'::character varying |
| requested_by | bigint | NO |  |
| submitted_at | timestamp without time zone | YES |  |
| created_at | timestamp without time zone | NO | now() |
| updated_at | timestamp without time zone | NO | now() |
| updated_by | bigint | YES |  |
| requires_approval | boolean | NO | false |
| approver_id | bigint | YES |  |

- PRIMARY KEY (id)
- UNIQUE (request_no)
- FOREIGN KEY (approver_id) REFERENCES users(id)
- FOREIGN KEY (branch_code) REFERENCES warehouse(warehouse_code)
- FOREIGN KEY (dept_code) REFERENCES departments(dept_code)
- FOREIGN KEY (equipment_category_id) REFERENCES asset_category(id)
- FOREIGN KEY (project_code) REFERENCES project(project_code)
- FOREIGN KEY (requested_by) REFERENCES users(id)
- FOREIGN KEY (updated_by) REFERENCES users(id)
- CHECK (((priority)::text = ANY ((ARRAY['VERY_URGENT'::character varying, 'URGENT'::character varying, 'NORMAL'::character varying])::text[])))
- CHECK (((status)::text = ANY ((ARRAY['DRAFT'::character varying, 'SUBMITTED'::character varying, 'PENDING_APPROVAL'::character varying, 'APPROVED'::character varying, 'REJECTED'::character varying, 'CANCELLED'::character varying])::text[])))

### repair_request_attachment (schema)

| column | type | null | default |
|---|---|---|---|
| id | bigint | NO |  |
| request_id | bigint | NO |  |
| file_name | character varying(255) | NO |  |
| file_path | text | NO |  |
| file_size | bigint | YES |  |
| file_type | character varying(100) | YES |  |
| uploaded_by | bigint | YES |  |
| uploaded_at | timestamp without time zone | NO | now() |

- PRIMARY KEY (id)
- FOREIGN KEY (request_id) REFERENCES repair_request(id) ON DELETE CASCADE
- FOREIGN KEY (uploaded_by) REFERENCES users(id)

### repair_request_item (schema)

| column | type | null | default |
|---|---|---|---|
| id | bigint | NO |  |
| request_id | bigint | NO |  |
| line_no | integer | NO |  |
| machine_name | character varying(100) | NO |  |
| machine_code | character varying(50) | YES |  |
| qty | numeric(18,4) | NO | 1 |
| unit | character varying(50) | YES |  |
| symptom | character varying(1000) | NO |  |

- PRIMARY KEY (id)
- UNIQUE (request_id, line_no)
- FOREIGN KEY (request_id) REFERENCES repair_request(id) ON DELETE CASCADE
- CHECK ((qty > (0)::numeric))

### repair_request_number_counter (schema)

| column | type | null | default |
|---|---|---|---|
| year_month | character varying(6) | NO |  |
| last_seq | integer | NO | 0 |

- PRIMARY KEY (year_month)

### repair_request_status_log (schema)

| column | type | null | default |
|---|---|---|---|
| id | bigint | NO | nextval('repair_request_status_log_id_seq'::regclass) |
| request_id | bigint | NO |  |
| from_status | character varying(30) | YES |  |
| to_status | character varying(30) | NO |  |
| changed_by | bigint | YES |  |
| changed_at | timestamp without time zone | NO | now() |
| remarks | text | YES |  |

- PRIMARY KEY (id)
- FOREIGN KEY (changed_by) REFERENCES users(id)
- FOREIGN KEY (request_id) REFERENCES repair_request(id) ON DELETE CASCADE

### requisition (schema)

| column | type | null | default |
|---|---|---|---|
| id | bigint | NO | nextval('requisition_id_seq'::regclass) |
| req_no | character varying(30) | NO |  |
| project_code | character varying(20) | NO |  |
| warehouse_code | character varying(20) | NO |  |
| requester_id | bigint | NO |  |
| req_date | date | NO | CURRENT_DATE |
| purpose | text | YES |  |
| status | character varying(20) | NO | 'DRAFT'::character varying |
| checked_by | bigint | YES |  |
| checked_at | timestamp without time zone | YES |  |
| remarks | text | YES |  |
| created_at | timestamp without time zone | NO | now() |
| updated_at | timestamp without time zone | NO | now() |
| created_by | bigint | NO |  |
| updated_by | bigint | YES |  |
| is_stock_house | boolean | NO | false |
| container_no | character varying(100) | YES |  |

- PRIMARY KEY (id)
- UNIQUE (req_no)
- FOREIGN KEY (checked_by) REFERENCES users(id)
- FOREIGN KEY (project_code) REFERENCES project(project_code)
- FOREIGN KEY (requester_id) REFERENCES users(id)
- CHECK (((is_stock_house = false) OR (container_no IS NOT NULL)))
- CHECK (((status)::text = ANY ((ARRAY['DRAFT'::character varying, 'SUBMITTED'::character varying, 'ISSUED'::character varying, 'CANCELLED'::character varying])::text[])))

### requisition_line (schema)

| column | type | null | default |
|---|---|---|---|
| id | bigint | NO | nextval('requisition_line_id_seq'::regclass) |
| req_id | bigint | NO |  |
| line_no | integer | YES |  |
| stock_item_id | bigint | YES |  |
| mat_code | character varying(20) | NO |  |
| unit | character varying(50) | YES |  |
| qty_requested | numeric(18,4) | NO |  |
| qty_issued | numeric(18,4) | NO | 0 |
| unit_cost | numeric(18,4) | YES |  |
| total_cost | numeric(18,4) | YES |  |
| remarks | text | YES |  |

- PRIMARY KEY (id)
- FOREIGN KEY (req_id) REFERENCES requisition(id)
- FOREIGN KEY (stock_item_id) REFERENCES stock_item(id)

### requisition_status_log (schema)

| column | type | null | default |
|---|---|---|---|
| id | bigint | NO | nextval('requisition_status_log_id_seq'::regclass) |
| req_id | bigint | NO |  |
| from_status | character varying(30) | YES |  |
| to_status | character varying(30) | NO |  |
| changed_by | bigint | NO |  |
| changed_at | timestamp without time zone | NO | now() |
| remarks | text | YES |  |

- PRIMARY KEY (id)
- FOREIGN KEY (changed_by) REFERENCES users(id)
- FOREIGN KEY (req_id) REFERENCES requisition(id)

### ret_number_counter (schema)

| column | type | null | default |
|---|---|---|---|
| year_month | character varying | NO |  |
| last_seq | integer | NO | 0 |

- PRIMARY KEY (year_month)

### rfq (schema)

| column | type | null | default |
|---|---|---|---|
| id | bigint | NO |  |
| rfq_no | character varying(30) | NO |  |
| rfq_date | date | NO | CURRENT_DATE |
| pr_id | bigint | YES |  |
| status | character varying(20) | NO | 'SENT'::character varying |
| remarks | text | YES |  |
| created_at | timestamp without time zone | NO | now() |
| updated_at | timestamp without time zone | NO | now() |
| created_by | bigint | NO |  |
| updated_by | bigint | YES |  |
| supplier_id | integer | YES |  |

- PRIMARY KEY (id)
- UNIQUE (rfq_no)
- FOREIGN KEY (supplier_id) REFERENCES supplier(id)
- FOREIGN KEY (created_by) REFERENCES users(id)
- FOREIGN KEY (pr_id) REFERENCES purchase_request(id)
- FOREIGN KEY (updated_by) REFERENCES users(id)
- CHECK (((status)::text = ANY (ARRAY['SENT'::text, 'RECEIVED'::text, 'SELECTED'::text, 'REJECTED'::text])))

### rfq_line (schema)

| column | type | null | default |
|---|---|---|---|
| id | bigint | NO |  |
| rfq_id | bigint | NO |  |
| line_no | integer | NO |  |
| mat_code | character varying(20) | NO |  |
| qty | numeric(18,4) | NO |  |
| unit_price | numeric(18,4) | YES |  |
| currency | character varying(10) | YES | 'THB'::character varying |
| lead_time_days | integer | YES |  |
| remarks | text | YES |  |

- PRIMARY KEY (id)
- UNIQUE (rfq_id, line_no)
- FOREIGN KEY (mat_code) REFERENCES material_code(mat_code) DEFERRABLE
- FOREIGN KEY (rfq_id) REFERENCES rfq(id) ON DELETE CASCADE

### role_menu_permissions (schema)

| column | type | null | default |
|---|---|---|---|
| id | bigint | NO | nextval('role_menu_permissions_id_seq'::regclass) |
| role_id | bigint | NO |  |
| menu_id | bigint | NO |  |
| can_read | boolean | NO | false |
| can_write | boolean | NO | false |
| can_update | boolean | NO | false |
| can_delete | boolean | NO | false |
| created_at | timestamp without time zone | NO | now() |
| updated_at | timestamp without time zone | NO | now() |
| created_by | bigint | YES |  |
| updated_by | bigint | YES |  |

- PRIMARY KEY (id)
- UNIQUE (role_id, menu_id)
- FOREIGN KEY (created_by) REFERENCES users(id)
- FOREIGN KEY (menu_id) REFERENCES menus(id) ON DELETE CASCADE
- FOREIGN KEY (role_id) REFERENCES roles(id) ON DELETE CASCADE
- FOREIGN KEY (updated_by) REFERENCES users(id)

### role_menus (schema)

| column | type | null | default |
|---|---|---|---|
| role_id | bigint | NO |  |
| menu_id | bigint | NO |  |
| created_at | timestamp without time zone | NO | now() |
| created_by | bigint | YES |  |

- PRIMARY KEY (role_id, menu_id)
- FOREIGN KEY (created_by) REFERENCES users(id)
- FOREIGN KEY (menu_id) REFERENCES menus(id) ON DELETE CASCADE
- FOREIGN KEY (role_id) REFERENCES roles(id) ON DELETE CASCADE

### role_permissions (schema)

| column | type | null | default |
|---|---|---|---|
| role_id | bigint | NO |  |
| permission_id | bigint | NO |  |
| created_at | timestamp without time zone | NO | now() |
| created_by | bigint | YES |  |

- PRIMARY KEY (role_id, permission_id)
- FOREIGN KEY (created_by) REFERENCES users(id)
- FOREIGN KEY (permission_id) REFERENCES permissions(id) ON DELETE CASCADE
- FOREIGN KEY (role_id) REFERENCES roles(id) ON DELETE CASCADE

### roles (schema)

| column | type | null | default |
|---|---|---|---|
| id | bigint | NO |  |
| role_code | character varying(100) | NO |  |
| role_name | character varying(255) | NO |  |
| description | text | YES |  |
| created_at | timestamp without time zone | NO | now() |
| updated_at | timestamp without time zone | NO | now() |
| created_by | bigint | YES |  |
| updated_by | bigint | YES |  |
| is_active | boolean | NO | true |
| level | integer | NO | 0 |
| department | character varying(100) | YES |  |
| dept_code | character varying(50) | YES |  |

- PRIMARY KEY (id)
- UNIQUE (role_code)
- FOREIGN KEY (dept_code) REFERENCES departments(dept_code) ON UPDATE CASCADE
- FOREIGN KEY (created_by) REFERENCES users(id)
- FOREIGN KEY (dept_code) REFERENCES departments(dept_code) ON UPDATE CASCADE
- FOREIGN KEY (updated_by) REFERENCES users(id)

### schema_migrations (schema)

| column | type | null | default |
|---|---|---|---|
| version | text | NO |  |
| applied_at | timestamp with time zone | NO | now() |
| baseline | boolean | NO | false |

- PRIMARY KEY (version)

### spec_size (schema)

| column | type | null | default |
|---|---|---|---|
| id | integer | NO | nextval('spec_size_id_seq'::regclass) |
| spec_code | character varying(10) | NO |  |
| mat_name_id | integer | NO |  |
| spec_description | character varying(200) | NO |  |
| is_active | boolean | NO | true |
| created_at | timestamp without time zone | NO | now() |
| updated_at | timestamp without time zone | NO | now() |
| created_by | bigint | YES |  |
| updated_by | bigint | YES |  |

- PRIMARY KEY (id)
- UNIQUE (spec_code, mat_name_id)
- FOREIGN KEY (created_by) REFERENCES users(id)
- FOREIGN KEY (mat_name_id) REFERENCES mat_name(id)
- FOREIGN KEY (updated_by) REFERENCES users(id)

### stock_category (schema)

| column | type | null | default |
|---|---|---|---|
| id | bigint | NO |  |
| code | character varying(20) | NO |  |
| name | character varying(100) | NO |  |
| description | text | YES |  |
| is_active | boolean | NO | true |
| created_at | timestamp without time zone | NO | now() |

- PRIMARY KEY (id)
- UNIQUE (code)

### stock_count (schema)

| column | type | null | default |
|---|---|---|---|
| id | bigint | NO |  |
| count_no | character varying(30) | NO |  |
| warehouse_code | character varying(20) | NO |  |
| count_date | date | NO |  |
| status | character varying(20) | NO | 'DRAFT'::character varying |
| remarks | text | YES |  |
| approved_by | bigint | YES |  |
| approved_at | timestamp without time zone | YES |  |
| created_at | timestamp without time zone | NO | now() |
| updated_at | timestamp without time zone | NO | now() |
| created_by | bigint | NO |  |
| updated_by | bigint | YES |  |

- PRIMARY KEY (id)
- UNIQUE (count_no)
- FOREIGN KEY (approved_by) REFERENCES users(id)
- FOREIGN KEY (created_by) REFERENCES users(id)
- FOREIGN KEY (updated_by) REFERENCES users(id)
- FOREIGN KEY (warehouse_code) REFERENCES warehouse(warehouse_code)
- CHECK (((status)::text = ANY (ARRAY['DRAFT'::text, 'IN_PROGRESS'::text, 'COMPLETED'::text])))

### stock_count_line (schema)

| column | type | null | default |
|---|---|---|---|
| id | bigint | NO |  |
| count_id | bigint | NO |  |
| mat_code | character varying(20) | NO |  |
| zone_id | integer | YES |  |
| qty_system | numeric(18,4) | YES |  |
| qty_counted | numeric(18,4) | YES |  |
| qty_diff | numeric(18,4) | YES | (qty_counted - qty_system) |
| remarks | text | YES |  |

- PRIMARY KEY (id)
- FOREIGN KEY (count_id) REFERENCES stock_count(id) ON DELETE CASCADE
- FOREIGN KEY (mat_code) REFERENCES material_code(mat_code) DEFERRABLE
- FOREIGN KEY (zone_id) REFERENCES storage_zone(id)

### stock_inventory (schema)

| column | type | null | default |
|---|---|---|---|
| id | bigint | NO |  |
| item_id | bigint | NO |  |
| location_code | character varying(20) | NO |  |
| warehouse_code | character varying(20) | NO |  |
| qty_on_hand | numeric(18,4) | NO | 0 |
| qty_reserved | numeric(18,4) | NO | 0 |
| qty_available | numeric(18,4) | YES | (qty_on_hand - qty_reserved) |
| updated_at | timestamp without time zone | NO | now() |

- PRIMARY KEY (id)
- UNIQUE (item_id, location_code)
- FOREIGN KEY (item_id) REFERENCES stock_item(id)
- FOREIGN KEY (location_code) REFERENCES location(location_code)
- CHECK ((qty_on_hand >= (0)::numeric))
- CHECK ((qty_reserved >= (0)::numeric))

### stock_item (schema)

| column | type | null | default |
|---|---|---|---|
| id | bigint | NO |  |
| mat_code | character varying(30) | NO |  |
| item_name | character varying(255) | NO |  |
| description | text | YES |  |
| category_id | bigint | YES |  |
| item_type | character varying(20) | NO | 'RETURNABLE'::character varying |
| tracking_type | character varying(10) | NO | 'sku'::character varying |
| unit | character varying(50) | NO |  |
| qty | numeric(18,4) | NO | 0 |
| qr_code | text | YES |  |
| is_active | boolean | NO | true |
| created_at | timestamp without time zone | NO | now() |
| updated_at | timestamp without time zone | NO | now() |
| created_by | bigint | YES |  |
| updated_by | bigint | YES |  |
| unit_cost | numeric(18,4) | NO | 0 |
| warehouse_code | character varying(20) | NO | 'FAC-S'::character varying |
| location_code | character varying(20) | NO | 'SAL'::character varying |
| description_store | text | YES |  |

- PRIMARY KEY (id)
- FOREIGN KEY (category_id) REFERENCES stock_category(id) ON DELETE SET NULL
- FOREIGN KEY (created_by) REFERENCES users(id)
- FOREIGN KEY (location_code) REFERENCES location(location_code)
- FOREIGN KEY (updated_by) REFERENCES users(id)
- CHECK ((qty >= (0)::numeric))
- CHECK (((tracking_type)::text = ANY (ARRAY['sku'::text, 'serial'::text])))
- CHECK (((item_type)::text = ANY (ARRAY['RETURNABLE'::text, 'CONSUMABLE'::text])))
- CHECK ((unit_cost >= (0)::numeric))

### stock_item_image (schema)

| column | type | null | default |
|---|---|---|---|
| id | bigint | NO | nextval('stock_item_image_id_seq'::regclass) |
| item_id | bigint | NO |  |
| file_path | text | NO |  |
| file_name | character varying(255) | YES |  |
| is_primary | boolean | NO | false |
| sort_order | integer | NO | 0 |
| created_at | timestamp without time zone | NO | now() |
| created_by | bigint | YES |  |

- PRIMARY KEY (id)
- FOREIGN KEY (item_id) REFERENCES stock_item(id) ON DELETE CASCADE

### stock_item_qty_backup_20261011 (schema)

| column | type | null | default |
|---|---|---|---|
| id | bigint | YES |  |
| mat_code | character varying(30) | YES |  |
| item_name | character varying(255) | YES |  |
| description | text | YES |  |
| category_id | bigint | YES |  |
| item_type | character varying(20) | YES |  |
| tracking_type | character varying(10) | YES |  |
| unit | character varying(50) | YES |  |
| qty | numeric(18,4) | YES |  |
| qr_code | text | YES |  |
| is_active | boolean | YES |  |
| created_at | timestamp without time zone | YES |  |
| updated_at | timestamp without time zone | YES |  |
| created_by | bigint | YES |  |
| updated_by | bigint | YES |  |
| unit_cost | numeric(18,4) | YES |  |
| warehouse_code | character varying(20) | YES |  |
| location_code | character varying(20) | YES |  |
| description_store | text | YES |  |

### stock_reservation (schema)

| column | type | null | default |
|---|---|---|---|
| id | bigint | NO |  |
| reservation_no | character varying(30) | NO |  |
| item_id | bigint | NO |  |
| location_code | character varying(20) | NO |  |
| qty_reserved | numeric(18,4) | NO |  |
| qty_fulfilled | numeric(18,4) | NO | 0 |
| status | character varying(20) | NO | 'PENDING'::character varying |
| requested_by | bigint | NO |  |
| needed_by | date | YES |  |
| purpose | text | YES |  |
| ref_doc_type | character varying(20) | YES |  |
| ref_doc_id | bigint | YES |  |
| created_at | timestamp without time zone | NO | now() |
| updated_at | timestamp without time zone | NO | now() |
| cancelled_at | timestamp without time zone | YES |  |

- PRIMARY KEY (id)
- UNIQUE (reservation_no)
- FOREIGN KEY (item_id) REFERENCES stock_item(id)
- FOREIGN KEY (location_code) REFERENCES location(location_code)
- FOREIGN KEY (requested_by) REFERENCES users(id)
- CHECK ((qty_reserved > (0)::numeric))
- CHECK (((status)::text = ANY (ARRAY['PENDING'::text, 'CONFIRMED'::text, 'CANCELLED'::text, 'FULFILLED'::text])))

### stock_transaction (schema)

| column | type | null | default |
|---|---|---|---|
| id | bigint | NO |  |
| txn_no | character varying(30) | NO |  |
| txn_type | character varying(20) | NO |  |
| item_id | bigint | NO |  |
| from_location | character varying(20) | YES |  |
| to_location | character varying(20) | YES |  |
| qty | numeric(18,4) | NO |  |
| ref_doc_type | character varying(20) | YES |  |
| ref_doc_id | bigint | YES |  |
| remarks | text | YES |  |
| txn_date | date | NO | CURRENT_DATE |
| created_at | timestamp without time zone | NO | now() |
| created_by | bigint | NO |  |
| qty_before | numeric(18,4) | YES |  |
| qty_after | numeric(18,4) | YES |  |
| reversed_at | timestamp without time zone | YES |  |
| receive_document_id | bigint | YES |  |
| return_document_id | bigint | YES |  |

- PRIMARY KEY (id)
- UNIQUE (txn_no)
- FOREIGN KEY (receive_document_id) REFERENCES ic_po_receive_document(id)
- FOREIGN KEY (return_document_id) REFERENCES ic_po_return_document(id)
- FOREIGN KEY (created_by) REFERENCES users(id)
- FOREIGN KEY (item_id) REFERENCES stock_item(id)
- CHECK ((qty > (0)::numeric))
- CHECK (((txn_type)::text = ANY (ARRAY['IN'::text, 'OUT'::text, 'TRANSFER'::text, 'ADJUST_PLUS'::text, 'ADJUST_MINUS'::text, 'BORROW_OUT'::text, 'BORROW_RETURN'::text])))

### stock_transfer (schema)

| column | type | null | default |
|---|---|---|---|
| id | bigint | NO |  |
| transfer_no | character varying(30) | NO |  |
| transfer_type | character varying(20) | NO |  |
| transfer_date | date | NO |  |
| from_warehouse_code | character varying(20) | YES |  |
| from_project_code | character varying(20) | YES |  |
| to_warehouse_code | character varying(20) | YES |  |
| to_project_code | character varying(20) | YES |  |
| requested_by | bigint | NO |  |
| purpose | text | YES |  |
| remarks | text | YES |  |
| status | character varying(20) | NO | 'DRAFT'::character varying |
| checked_by | bigint | YES |  |
| checked_at | timestamp without time zone | YES |  |
| created_by | bigint | NO |  |
| updated_by | bigint | YES |  |
| created_at | timestamp without time zone | NO | now() |
| updated_at | timestamp without time zone | NO | now() |

- PRIMARY KEY (id)
- UNIQUE (transfer_no)
- FOREIGN KEY (checked_by) REFERENCES users(id)
- FOREIGN KEY (created_by) REFERENCES users(id)
- FOREIGN KEY (requested_by) REFERENCES users(id)
- FOREIGN KEY (updated_by) REFERENCES users(id)

### stock_transfer_line (schema)

| column | type | null | default |
|---|---|---|---|
| id | bigint | NO |  |
| transfer_id | bigint | NO |  |
| line_no | integer | NO |  |
| item_id | bigint | NO |  |
| mat_code | character varying(30) | NO |  |
| unit | character varying(50) | YES |  |
| qty_requested | numeric | NO |  |
| qty_confirmed | numeric | YES |  |
| remarks | text | YES |  |

- PRIMARY KEY (id)
- FOREIGN KEY (item_id) REFERENCES stock_item(id)
- FOREIGN KEY (transfer_id) REFERENCES stock_transfer(id)

### stock_transfer_status_log (schema)

| column | type | null | default |
|---|---|---|---|
| id | bigint | NO |  |
| transfer_id | bigint | NO |  |
| from_status | character varying(20) | YES |  |
| to_status | character varying(20) | NO |  |
| changed_by | bigint | NO |  |
| created_at | timestamp without time zone | NO | now() |

- PRIMARY KEY (id)
- FOREIGN KEY (changed_by) REFERENCES users(id)
- FOREIGN KEY (transfer_id) REFERENCES stock_transfer(id)

### storage_zone (schema)

| column | type | null | default |
|---|---|---|---|
| id | integer | NO | nextval('storage_zone_id_seq'::regclass) |
| warehouse_id | integer | NO |  |
| zone_code | character varying(30) | NO |  |
| zone_name | character varying(100) | NO |  |
| zone_type | character varying(50) | YES |  |
| created_at | timestamp without time zone | NO | now() |
| updated_at | timestamp without time zone | NO | now() |
| created_by | bigint | YES |  |
| updated_by | bigint | YES |  |

- PRIMARY KEY (id)
- UNIQUE (warehouse_id, zone_code)
- FOREIGN KEY (created_by) REFERENCES users(id)
- FOREIGN KEY (updated_by) REFERENCES users(id)
- FOREIGN KEY (warehouse_id) REFERENCES warehouse(id)
- CHECK (((zone_type)::text = ANY (ARRAY['rack'::text, 'shelf'::text, 'bin'::text, 'area'::text])))

### subgroup (schema)

| column | type | null | default |
|---|---|---|---|
| id | integer | NO | nextval('subgroup_id_seq'::regclass) |
| subgroup_code | character varying(10) | NO |  |
| group_id | integer | NO |  |
| subgroup_name | character varying(100) | NO |  |
| is_active | boolean | NO | true |
| created_at | timestamp without time zone | NO | now() |
| updated_at | timestamp without time zone | NO | now() |
| created_by | bigint | YES |  |
| updated_by | bigint | YES |  |

- PRIMARY KEY (id)
- UNIQUE (subgroup_code)
- FOREIGN KEY (created_by) REFERENCES users(id)
- FOREIGN KEY (group_id) REFERENCES mat_group(id)
- FOREIGN KEY (updated_by) REFERENCES users(id)

### supplier (schema)

| column | type | null | default |
|---|---|---|---|
| id | integer | NO | nextval('supplier_id_seq'::regclass) |
| supplier_name | character varying(200) | NO |  |
| tax_id | character varying(50) | YES |  |
| address | text | YES |  |
| contact_name | character varying(200) | YES |  |
| contact_phone | character varying(50) | YES |  |
| contact_email | character varying(200) | YES |  |
| payment_terms | character varying(100) | YES |  |
| is_active | boolean | NO | true |
| created_at | timestamp without time zone | NO | now() |
| updated_at | timestamp without time zone | NO | now() |
| created_by | bigint | YES |  |
| updated_by | bigint | YES |  |
| office_phone | character varying(50) | YES |  |
| fax | character varying(50) | YES |  |
| currency | character varying(10) | YES | 'BH'::character varying |
| sales_person | character varying | YES |  |
| sales_person_phone | character varying(50) | YES |  |
| remarks | text | YES |  |

- PRIMARY KEY (id)
- FOREIGN KEY (created_by) REFERENCES users(id)
- FOREIGN KEY (updated_by) REFERENCES users(id)
- CHECK (((currency)::text = ANY ((ARRAY['BH'::character varying, 'US'::character varying])::text[])))

### unit (schema)

| column | type | null | default |
|---|---|---|---|
| id | integer | NO | nextval('unit_id_seq'::regclass) |
| unit_code | character varying(10) | NO |  |
| unit_name | character varying(50) | NO |  |
| is_active | boolean | NO | true |
| created_at | timestamp without time zone | NO | now() |
| updated_at | timestamp without time zone | NO | now() |
| created_by | bigint | YES |  |
| updated_by | bigint | YES |  |

- PRIMARY KEY (id)
- UNIQUE (unit_code)
- FOREIGN KEY (created_by) REFERENCES users(id)
- FOREIGN KEY (updated_by) REFERENCES users(id)

### user_menu_permissions (schema)

| column | type | null | default |
|---|---|---|---|
| id | bigint | NO |  |
| user_id | bigint | NO |  |
| menu_id | bigint | NO |  |
| can_read | boolean | NO | false |
| can_write | boolean | NO | false |
| can_update | boolean | NO | false |
| can_delete | boolean | NO | false |
| created_at | timestamp without time zone | NO | now() |
| updated_at | timestamp without time zone | NO | now() |
| created_by | bigint | YES |  |
| updated_by | bigint | YES |  |

- PRIMARY KEY (id)
- UNIQUE (user_id, menu_id)
- FOREIGN KEY (created_by) REFERENCES users(id)
- FOREIGN KEY (menu_id) REFERENCES menus(id) ON DELETE CASCADE
- FOREIGN KEY (updated_by) REFERENCES users(id)
- FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE

### user_permissions (schema)

| column | type | null | default |
|---|---|---|---|
| user_id | bigint | NO |  |
| permission_id | bigint | NO |  |
| is_allow | boolean | NO |  |
| created_at | timestamp without time zone | NO | now() |
| updated_at | timestamp without time zone | NO | now() |
| created_by | bigint | YES |  |
| updated_by | bigint | YES |  |

- PRIMARY KEY (user_id, permission_id)
- FOREIGN KEY (created_by) REFERENCES users(id)
- FOREIGN KEY (permission_id) REFERENCES permissions(id) ON DELETE CASCADE
- FOREIGN KEY (updated_by) REFERENCES users(id)
- FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE

### user_roles (schema)

| column | type | null | default |
|---|---|---|---|
| user_id | bigint | NO |  |
| role_id | bigint | NO |  |
| created_at | timestamp without time zone | NO | now() |
| created_by | bigint | YES |  |

- PRIMARY KEY (user_id, role_id)
- FOREIGN KEY (created_by) REFERENCES users(id)
- FOREIGN KEY (role_id) REFERENCES roles(id) ON DELETE CASCADE
- FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE

### user_warehouse (schema)

| column | type | null | default |
|---|---|---|---|
| user_id | bigint | NO |  |
| warehouse_code | character varying(30) | NO |  |
| created_at | timestamp without time zone | NO | now() |
| created_by | bigint | YES |  |

- PRIMARY KEY (user_id, warehouse_code)
- FOREIGN KEY (created_by) REFERENCES users(id)
- FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
- FOREIGN KEY (warehouse_code) REFERENCES warehouse(warehouse_code) ON UPDATE CASCADE ON DELETE CASCADE

### users (schema)

| column | type | null | default |
|---|---|---|---|
| id | bigint | NO |  |
| username | character varying(100) | NO |  |
| full_name | character varying(255) | NO |  |
| email | character varying(255) | YES |  |
| password_hash | text | YES |  |
| is_active | boolean | NO | true |
| location_code | character varying(20) | YES |  |
| employee_code | character varying(50) | YES |  |
| department | character varying(200) | YES |  |
| created_at | timestamp without time zone | NO | now() |
| updated_at | timestamp without time zone | NO | now() |
| created_by | bigint | YES |  |
| updated_by | bigint | YES |  |
| dept_code | character varying(50) | YES |  |
| signature_path | text | YES |  |
| signature_mime | character varying(50) | YES |  |
| signature_updated_at | timestamp without time zone | YES |  |
| full_name_th | character varying(255) | YES |  |
| phone | character varying(30) | YES |  |
| is_sc_project | boolean | NO | false |
| ref_see_project | boolean | NO | true |
| ref_see_production | boolean | NO | true |

- PRIMARY KEY (id)
- UNIQUE (username)
- FOREIGN KEY (dept_code) REFERENCES departments(dept_code) ON UPDATE CASCADE
- FOREIGN KEY (created_by) REFERENCES users(id)
- FOREIGN KEY (dept_code) REFERENCES departments(dept_code) ON UPDATE CASCADE
- FOREIGN KEY (updated_by) REFERENCES users(id)

### warehouse (schema)

| column | type | null | default |
|---|---|---|---|
| id | integer | NO | nextval('warehouse_id_seq'::regclass) |
| warehouse_code | character varying(20) | NO |  |
| warehouse_name | character varying(200) | NO |  |
| address | text | YES |  |
| is_active | boolean | NO | true |
| created_at | timestamp without time zone | NO | now() |
| updated_at | timestamp without time zone | NO | now() |
| created_by | bigint | YES |  |
| updated_by | bigint | YES |  |

- PRIMARY KEY (id)
- UNIQUE (warehouse_code)
- FOREIGN KEY (created_by) REFERENCES users(id)
- FOREIGN KEY (updated_by) REFERENCES users(id)

### wht_income_type (schema)

| column | type | null | default |
|---|---|---|---|
| id | integer | NO |  |
| code | character varying(30) | NO |  |
| label_th | character varying(150) | NO |  |
| rate | numeric(5,2) | NO |  |
| sort_order | integer | NO | 0 |
| is_active | boolean | NO | true |
| created_at | timestamp with time zone | NO | now() |

- PRIMARY KEY (id)
- UNIQUE (code)
- CHECK (((rate > (0)::numeric) AND (rate <= (15)::numeric)))

### wo_contractor_log (schema)

| column | type | null | default |
|---|---|---|---|
| id | bigint | NO |  |
| wo_id | bigint | YES |  |
| project_code | character varying(20) | YES |  |
| created_at | timestamp without time zone | NO | now() |
| updated_at | timestamp without time zone | NO | now() |
| created_by | bigint | YES |  |
| updated_by | bigint | YES |  |
| po_id | bigint | YES |  |
| pc_id | bigint | YES |  |

- PRIMARY KEY (id)
- FOREIGN KEY (pc_id) REFERENCES petty_cash_requisition(id)
- FOREIGN KEY (po_id) REFERENCES purchase_order(id)
- FOREIGN KEY (project_code) REFERENCES project(project_code)
- FOREIGN KEY (wo_id) REFERENCES work_order(id)
- CHECK ((((((wo_id IS NOT NULL))::integer + ((po_id IS NOT NULL))::integer) + ((pc_id IS NOT NULL))::integer) = 1))

### wo_contractor_log_attachment (schema)

| column | type | null | default |
|---|---|---|---|
| id | bigint | NO | nextval('wo_contractor_log_attachment_id_seq'::regclass) |
| log_id | bigint | NO |  |
| file_name | character varying(255) | NO |  |
| file_path | text | NO |  |
| file_size | bigint | YES |  |
| file_type | character varying(100) | YES |  |
| uploaded_by | bigint | YES |  |
| uploaded_at | timestamp without time zone | NO | now() |

- PRIMARY KEY (id)
- FOREIGN KEY (log_id) REFERENCES wo_contractor_log(id) ON DELETE CASCADE

### wo_contractor_log_bill (schema)

| column | type | null | default |
|---|---|---|---|
| id | bigint | NO |  |
| log_id | bigint | NO |  |
| bill_type | character varying(20) | NO |  |
| installment_no | integer | YES |  |
| ap_voucher_no | character varying(50) | YES |  |
| pay_to | character varying(200) | YES |  |
| credit_term_days | integer | YES |  |
| description | text | YES |  |
| progress_installment_no | integer | YES |  |
| wht_type | character varying(50) | YES |  |
| subtotal | numeric(18,2) | NO | 0 |
| net_amount | numeric(18,2) | NO | 0 |
| status | character varying(20) | NO | 'DRAFT'::character varying |
| created_at | timestamp without time zone | NO | now() |
| updated_at | timestamp without time zone | NO | now() |
| created_by | bigint | YES |  |
| updated_by | bigint | YES |  |
| progress_note | character varying(500) | YES |  |
| retention_mode | character varying(10) | NO | 'EVERY'::character varying |

- PRIMARY KEY (id)
- FOREIGN KEY (log_id) REFERENCES wo_contractor_log(id) ON DELETE CASCADE
- CHECK (((bill_type)::text = ANY ((ARRAY['ADV'::character varying, 'PROGRESS'::character varying, 'RETENTION'::character varying])::text[])))
- CHECK (((retention_mode)::text = ANY ((ARRAY['EVERY'::character varying, 'ONCE'::character varying])::text[])))
- CHECK (((status)::text = ANY ((ARRAY['DRAFT'::character varying, 'SAVED'::character varying])::text[])))

### wo_contractor_log_bill_invoice (schema)

| column | type | null | default |
|---|---|---|---|
| id | bigint | NO |  |
| bill_id | bigint | NO |  |
| line_no | integer | NO |  |
| invoice_no | character varying(50) | YES |  |
| invoice_date | date | YES |  |
| delivery_date | date | YES |  |
| bill_date | date | YES |  |
| pay_date | date | YES |  |
| invoice_amount | numeric(15,2) | YES |  |

- PRIMARY KEY (id)
- FOREIGN KEY (bill_id) REFERENCES wo_contractor_log_bill(id) ON DELETE CASCADE

### wo_contractor_log_bill_line (schema)

| column | type | null | default |
|---|---|---|---|
| id | bigint | NO |  |
| bill_id | bigint | NO |  |
| line_code | character varying(20) | NO |  |
| percent | numeric(7,2) | YES |  |
| amount | numeric(18,2) | NO | 0 |

- PRIMARY KEY (id)
- UNIQUE (bill_id, line_code)
- FOREIGN KEY (bill_id) REFERENCES wo_contractor_log_bill(id) ON DELETE CASCADE
- CHECK (((line_code)::text = ANY ((ARRAY['ADV'::character varying, 'PROGRESS'::character varying, 'ADV_DEDUCT'::character varying, 'VAT'::character varying, 'RETENTION'::character varying, 'WHT'::character varying, 'OTHER'::character varying])::text[])))

### wo_contractor_log_term (schema)

| column | type | null | default |
|---|---|---|---|
| id | bigint | NO |  |
| log_id | bigint | NO |  |
| item_type | character varying(20) | NO |  |
| percent | numeric(7,2) | YES |  |
| amount | numeric(18,2) | YES |  |
| accumulate | numeric(18,2) | YES |  |
| balance | numeric(18,2) | YES |  |
| created_at | timestamp without time zone | NO | now() |
| updated_at | timestamp without time zone | NO | now() |

- PRIMARY KEY (id)
- UNIQUE (log_id, item_type)
- FOREIGN KEY (log_id) REFERENCES wo_contractor_log(id) ON DELETE CASCADE
- CHECK (((item_type)::text = ANY ((ARRAY['CONTRACT'::character varying, 'ADVANCE'::character varying, 'RETENTION'::character varying])::text[])))

### wo_number_counter (schema)

| column | type | null | default |
|---|---|---|---|
| year_month | character varying(6) | NO |  |
| last_seq | integer | NO | 0 |

- PRIMARY KEY (year_month)

### work_order (schema)

| column | type | null | default |
|---|---|---|---|
| id | bigint | NO |  |
| wo_no | character varying(30) | NO |  |
| wo_date | date | NO | CURRENT_DATE |
| employer_name | character varying(200) | NO |  |
| project_code | character varying(20) | YES |  |
| project_scope_text | text | YES |  |
| supplier_name | character varying(200) | NO |  |
| contact_person | character varying(100) | YES |  |
| supplier_address | text | YES |  |
| supplier_phone | character varying(50) | YES |  |
| contract_type | character varying(20) | NO | 'LABOR_MATERIAL'::character varying |
| work_system | text[] | NO |  |
| contract_description | text | YES |  |
| contract_amount | numeric(18,2) | NO | 0 |
| vat_rate | numeric(5,2) | NO | 7.00 |
| wht_rate | numeric(5,2) | NO | 3.00 |
| advance_pct | numeric(5,2) | NO | 0 |
| advance_amount | numeric(18,2) | NO | 0 |
| progress_payment_note | text | YES |  |
| retention_pct | numeric(5,2) | NO | 5.00 |
| advance_deduct_pct | numeric(5,2) | NO | 0 |
| other_deduction_note | text | YES |  |
| start_date | date | YES |  |
| duration_days | integer | YES |  |
| end_date | date | YES |  |
| penalty_pct_per_day | numeric(5,2) | NO | 0 |
| warranty_years | integer | NO | 1 |
| ref_no | character varying(50) | YES |  |
| other_terms | text | YES |  |
| cost_code | character varying(50) | YES |  |
| status | character varying(20) | NO | 'DRAFT'::character varying |
| entered_by | bigint | YES |  |
| entered_at | timestamp without time zone | YES |  |
| section_head_id | bigint | YES |  |
| section_head_signed_at | timestamp without time zone | YES |  |
| authorized_by | bigint | YES |  |
| authorized_at | timestamp without time zone | YES |  |
| subcontractor_signed_name | character varying(200) | YES |  |
| subcontractor_signed_at | timestamp without time zone | YES |  |
| remarks | text | YES |  |
| created_at | timestamp without time zone | NO | now() |
| updated_at | timestamp without time zone | NO | now() |
| created_by | bigint | NO |  |
| updated_by | bigint | YES |  |
| use_discount | boolean | NO | false |
| discount_type | character varying(10) | NO | 'pct'::character varying |
| use_vat | boolean | NO | false |
| use_wht | boolean | NO | false |
| total_amount | numeric(18,4) | NO | 0 |
| discount_amount | numeric(18,4) | NO | 0 |
| vat_amount | numeric(18,4) | NO | 0 |
| wht_amount | numeric(18,4) | NO | 0 |
| net_amount | numeric(18,4) | NO | 0 |
| supplier_id | integer | YES |  |
| project_name_text | character varying(200) | YES |  |
| advance_deduct_amount | numeric(18,2) | NO | 0 |
| approver_id | bigint | YES |  |
| has_penalty | boolean | NO | false |
| warranty_note | text | YES |  |
| pr_id | bigint | YES |  |
| advance_return_pct | numeric(5,2) | NO | 0 |

- PRIMARY KEY (id)
- UNIQUE (wo_no)
- FOREIGN KEY (supplier_id) REFERENCES supplier(id)
- FOREIGN KEY (approver_id) REFERENCES users(id)
- FOREIGN KEY (pr_id) REFERENCES purchase_request(id)
- CHECK (((advance_return_pct >= (0)::numeric) AND (advance_return_pct <= (100)::numeric)))
- CHECK (((contract_type)::text = ANY ((ARRAY['LABOR_MATERIAL'::character varying, 'LABOR_ONLY'::character varying, 'RENTAL'::character varying, 'SERVICE'::character varying])::text[])))
- CHECK (((status)::text = ANY (ARRAY['DRAFT'::text, 'PENDING_APPROVAL'::text, 'APPROVED'::text, 'REJECTED'::text, 'PENDING_REAPPROVAL'::text, 'CANCELLED'::text])))
- CHECK (((cardinality(work_system) >= 1) AND (work_system <@ ARRAY['MS'::text, 'EE'::text, 'SN'::text, 'FF'::text, 'GS'::text, 'AC'::text, 'CS'::text, 'AR'::text, 'G'::text])))
- CHECK (((discount_type)::text = ANY ((ARRAY['pct'::character varying, 'amt'::character varying])::text[])))

### work_order_attachment (schema)

| column | type | null | default |
|---|---|---|---|
| id | bigint | NO |  |
| wo_id | bigint | NO |  |
| file_name | character varying(255) | NO |  |
| file_path | character varying(500) | NO |  |
| file_size | bigint | YES |  |
| file_type | character varying(50) | YES |  |
| uploaded_at | timestamp without time zone | NO | now() |
| uploaded_by | bigint | NO |  |

- PRIMARY KEY (id)
- FOREIGN KEY (wo_id) REFERENCES work_order(id)

### work_order_cost_code (schema)

| column | type | null | default |
|---|---|---|---|
| id | bigint | NO |  |
| wo_id | bigint | NO |  |
| cost_code | character varying(50) | NO |  |
| remarks | character varying(255) | YES |  |
| created_at | timestamp without time zone | NO | now() |
| created_by | bigint | NO |  |

- PRIMARY KEY (id)
- UNIQUE (wo_id, cost_code)
- FOREIGN KEY (wo_id) REFERENCES work_order(id)

### work_order_edit_log (schema)

| column | type | null | default |
|---|---|---|---|
| id | bigint | NO |  |
| wo_id | bigint | NO |  |
| edited_by | bigint | NO |  |
| reason | text | NO |  |
| edited_at | timestamp without time zone | NO | now() |

- PRIMARY KEY (id)
- FOREIGN KEY (edited_by) REFERENCES users(id)
- FOREIGN KEY (wo_id) REFERENCES work_order(id) ON DELETE CASCADE

### work_order_line (schema)

| column | type | null | default |
|---|---|---|---|
| id | bigint | NO |  |
| wo_id | bigint | NO |  |
| sort_order | integer | NO |  |
| cost_code | character varying(50) | NO |  |
| description | text | YES |  |
| qty | numeric(18,4) | NO |  |
| unit_price | numeric(18,4) | NO |  |
| amount | numeric(18,4) | YES | (qty * unit_price) |
| disc | numeric(18,4) | NO | 0 |
| disc_type | character varying(10) | NO | 'pct'::character varying |
| vat_rate | numeric(5,2) | YES |  |
| wht_rate | numeric(5,2) | YES |  |
| created_at | timestamp without time zone | NO | now() |
| created_by | bigint | NO |  |
| remarks | text | YES |  |
| unit | character varying(20) | YES |  |

- PRIMARY KEY (id)
- FOREIGN KEY (wo_id) REFERENCES work_order(id)
- CHECK (((wht_rate IS NULL) OR (wht_rate = ANY (ARRAY[(1)::numeric, (3)::numeric, (5)::numeric]))))
- CHECK (((disc_type)::text = ANY ((ARRAY['pct'::character varying, 'amt'::character varying])::text[])))
- CHECK ((qty > (0)::numeric))
- CHECK ((unit_price >= (0)::numeric))
- CHECK (((wht_rate IS NULL) OR (wht_rate = ANY (ARRAY[(1)::numeric, (3)::numeric, (5)::numeric]))))

### work_order_payment_installment (schema)

| column | type | null | default |
|---|---|---|---|
| id | bigint | NO | nextval('work_order_payment_installment_id_seq'::regclass) |
| wo_id | bigint | NO |  |
| installment_no | integer | NO |  |
| description | text | YES |  |
| percent_of_contract | numeric(5,2) | YES |  |
| amount | numeric(18,2) | NO | 0 |
| due_date | date | YES |  |
| payment_status | character varying(20) | NO | 'UNPAID'::character varying |
| paid_date | date | YES |  |
| remarks | text | YES |  |
| created_at | timestamp without time zone | NO | now() |
| updated_at | timestamp without time zone | NO | now() |
| created_by | bigint | YES |  |
| updated_by | bigint | YES |  |

- PRIMARY KEY (id)
- FOREIGN KEY (wo_id) REFERENCES work_order(id)

### work_order_penalty (schema)

| column | type | null | default |
|---|---|---|---|
| id | bigint | NO | nextval('work_order_penalty_id_seq'::regclass) |
| wo_id | bigint | NO |  |
| description | text | YES |  |
| percent_per_day | numeric(5,2) | YES |  |
| contract_start_date | date | YES |  |
| contract_end_date | date | YES |  |
| remarks | text | YES |  |
| created_at | timestamp without time zone | NO | now() |
| updated_at | timestamp without time zone | NO | now() |
| created_by | bigint | YES |  |
| updated_by | bigint | YES |  |

- PRIMARY KEY (id)
- FOREIGN KEY (wo_id) REFERENCES work_order(id)

### work_order_retention (schema)

| column | type | null | default |
|---|---|---|---|
| id | bigint | NO | nextval('work_order_retention_id_seq'::regclass) |
| wo_id | bigint | NO |  |
| description | text | YES |  |
| percent_of_contract | numeric(5,2) | YES |  |
| amount | numeric(18,2) | NO | 0 |
| remarks | text | YES |  |
| created_at | timestamp without time zone | NO | now() |
| updated_at | timestamp without time zone | NO | now() |
| created_by | bigint | YES |  |
| updated_by | bigint | YES |  |

- PRIMARY KEY (id)
- FOREIGN KEY (wo_id) REFERENCES work_order(id)

### work_order_status_log (schema)

| column | type | null | default |
|---|---|---|---|
| id | bigint | NO |  |
| wo_id | bigint | NO |  |
| from_status | character varying(20) | YES |  |
| to_status | character varying(20) | NO |  |
| changed_by | bigint | NO |  |
| changed_at | timestamp without time zone | NO | now() |
| remarks | text | YES |  |

- PRIMARY KEY (id)
- FOREIGN KEY (wo_id) REFERENCES work_order(id)

<!-- SCHEMA:END -->
