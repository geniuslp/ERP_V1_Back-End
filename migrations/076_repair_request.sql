-- 076: เอกสารแจ้งซ่อม — new group under the Memo menu (MENU_MEMO, entry 5) with 5 pages:
--   5.1 บันทึกการแจ้งซ่อม             MENU_REPAIR_REQUEST   /repair/requests   (built now)
--   5.2 บันทึกวิเคราะห์สาเหตุ - วางแผน  MENU_REPAIR_ANALYSIS  /repair/analysis   (listed, not built yet — the approval step lives here)
--   5.3 เบิกจัดซื้ออะไหล่วัสดุ          MENU_REPAIR_PARTS     /repair/parts      (listed, not built yet)
--   5.4 ทดสอบ - ส่งมอบ                MENU_REPAIR_HANDOVER  /repair/handover   (listed, not built yet)
--   5.5 บันทึกประวัติเพื่อจัดจ้าง PM     MENU_REPAIR_PM        /repair/pm         (listed, not built yet)
-- (number prefixes come from the frontend).
--
-- Repair request (5.1): header + item rows + attachments. No approval: DRAFT -> SUBMITTED (SAVE). request_date is
-- stamped by the server (today, no back-dating). Number MNYYYYMMNNNN (e.g. MN2026110001) from a monthly counter, issued on first save.
-- Permissions: every role may open 5.1 and create requests (read + write); ADMIN_CENTER also update/delete.
-- Safe to re-run.
BEGIN;

CREATE TABLE IF NOT EXISTS public.repair_request_number_counter (
    year_month VARCHAR(6) NOT NULL PRIMARY KEY,
    last_seq   INTEGER    NOT NULL DEFAULT 0
);

CREATE TABLE IF NOT EXISTS public.repair_request (
    id                    BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    request_no            VARCHAR(20)  NOT NULL UNIQUE,
    request_date          DATE         NOT NULL DEFAULT CURRENT_DATE,
    project_code          VARCHAR(20)  NOT NULL REFERENCES public.project(project_code),
    dept_code             VARCHAR(50)  REFERENCES public.departments(dept_code),
    branch_code           VARCHAR(20)  REFERENCES public.warehouse(warehouse_code),   -- สาขา
    repairer              VARCHAR(100) NOT NULL DEFAULT 'GNE',                       -- ผู้รับซ่อม
    equipment_category_id SMALLINT     REFERENCES public.asset_category(id),         -- อุปกรณ์ (ประเภท)
    need_date             DATE,                                                       -- วันที่ต้องใช้งาน
    priority              VARCHAR(20)  NOT NULL DEFAULT 'NORMAL'
                          CHECK (priority IN ('VERY_URGENT','URGENT','NORMAL')),
    status                VARCHAR(20)  NOT NULL DEFAULT 'DRAFT'
                          CHECK (status IN ('DRAFT','SUBMITTED','CANCELLED')),
    requested_by          BIGINT       NOT NULL REFERENCES public.users(id),
    submitted_at          TIMESTAMP,
    created_at            TIMESTAMP    NOT NULL DEFAULT now(),
    updated_at            TIMESTAMP    NOT NULL DEFAULT now(),
    updated_by            BIGINT       REFERENCES public.users(id)
);
CREATE INDEX IF NOT EXISTS idx_repair_request_project ON public.repair_request (project_code);
CREATE INDEX IF NOT EXISTS idx_repair_request_by      ON public.repair_request (requested_by);

CREATE TABLE IF NOT EXISTS public.repair_request_item (
    id           BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    request_id   BIGINT        NOT NULL REFERENCES public.repair_request(id) ON DELETE CASCADE,
    line_no      INT           NOT NULL,
    machine_name VARCHAR(100)  NOT NULL,   -- ชื่อเครื่องจักร
    machine_code VARCHAR(50),              -- รหัสเครื่อง
    qty          NUMERIC(18,4) NOT NULL DEFAULT 1 CHECK (qty > 0),
    unit         VARCHAR(50),
    symptom      VARCHAR(1000) NOT NULL,   -- อาการเสีย / ปัญหาที่พบ
    UNIQUE (request_id, line_no)
);

CREATE TABLE IF NOT EXISTS public.repair_request_attachment (
    id          BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    request_id  BIGINT       NOT NULL REFERENCES public.repair_request(id) ON DELETE CASCADE,
    file_name   VARCHAR(255) NOT NULL,
    file_path   TEXT         NOT NULL,
    file_size   BIGINT,
    file_type   VARCHAR(100),
    uploaded_by BIGINT       REFERENCES public.users(id),
    uploaded_at TIMESTAMP    NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_repair_request_attachment_req ON public.repair_request_attachment (request_id);

-- menus
INSERT INTO public.menus (parent_id, menu_code, menu_name, menu_path, icon_name, sort_order, is_active)
SELECT p.id, 'MENU_REPAIR', 'เอกสารแจ้งซ่อม', NULL, NULL, 5, true
FROM public.menus p
WHERE p.menu_code = 'MENU_MEMO'
  AND NOT EXISTS (SELECT 1 FROM public.menus x WHERE x.menu_code = 'MENU_REPAIR');

INSERT INTO public.menus (parent_id, menu_code, menu_name, menu_path, icon_name, sort_order, is_active)
SELECT g.id, v.menu_code, v.menu_name, v.menu_path, NULL, v.sort_order, true
FROM public.menus g
CROSS JOIN (VALUES
    ('MENU_REPAIR_REQUEST',  'บันทึกการแจ้งซ่อม',              '/repair/requests', 1),
    ('MENU_REPAIR_ANALYSIS', 'บันทึกวิเคราะห์สาเหตุ - วางแผน',   '/repair/analysis', 2),
    ('MENU_REPAIR_PARTS',    'เบิกจัดซื้ออะไหล่วัสดุ',           '/repair/parts',    3),
    ('MENU_REPAIR_HANDOVER', 'ทดสอบ - ส่งมอบ',                 '/repair/handover', 4),
    ('MENU_REPAIR_PM',       'บันทึกประวัติเพื่อจัดจ้าง PM',      '/repair/pm',       5)
) AS v(menu_code, menu_name, menu_path, sort_order)
WHERE g.menu_code = 'MENU_REPAIR'
  AND NOT EXISTS (SELECT 1 FROM public.menus x WHERE x.menu_code = v.menu_code);

-- 5.1: everyone reports (read + write); ADMIN_CENTER also update / delete
INSERT INTO public.role_menu_permissions (role_id, menu_id, can_read, can_write, can_update, can_delete, created_at, updated_at)
SELECT r.id, m.id, true, true, r.role_code = 'ADMIN_CENTER', r.role_code = 'ADMIN_CENTER', now(), now()
FROM public.roles r
JOIN public.menus m ON m.menu_code = 'MENU_REPAIR_REQUEST'
WHERE NOT EXISTS (SELECT 1 FROM public.role_menu_permissions x WHERE x.role_id = r.id AND x.menu_id = m.id);

COMMIT;
