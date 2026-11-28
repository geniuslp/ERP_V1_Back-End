-- 074: คลังสินค้าใหม่ under Inventory Control — the old "คลัง (Stock)" entry (master-stock) becomes a group:
--   2.1 คลังโครงการ   (MENU_IC_STOCK_PROJECT, /master/stock      — the existing page, normal projects only)
--   2.2 คลัง Fac      (MENU_IC_STOCK_FAC,     /master/stock-fac  — same page, warehouse projects only)
--   2.3 คลัง Asset    (MENU_IC_STOCK_ASSET,   /master/stock-asset — new asset register, 3 types)
-- (the number prefixes are added by the frontend). The new pages copy master-stock's role / user / department
-- permissions, so whoever saw "คลัง (Stock)" sees all three.
--
-- Asset register: one row = one physical unit. Units of the same material share mat_code and get their own
-- asset_no = '{mat_code}-{NNNN}' (running number per mat_code, never reused; 5+ digits after 9999).
-- warehouse_code = the home warehouse; project_code = where the unit is right now when lent to a site
-- (NULL = in its warehouse; the borrow flow is not built yet). Every change is logged in asset_movement.
-- Safe to re-run.
BEGIN;

-- 1. asset types — one per OH order_type of PR/PO
CREATE TABLE IF NOT EXISTS public.asset_category (
    id         SMALLINT     PRIMARY KEY,
    code       VARCHAR(30)  NOT NULL UNIQUE,
    name       VARCHAR(100) NOT NULL,
    order_type VARCHAR(30)  UNIQUE,
    sort_order SMALLINT     NOT NULL DEFAULT 0,
    is_active  BOOLEAN      NOT NULL DEFAULT true
);
INSERT INTO public.asset_category (id, code, name, order_type, sort_order) VALUES
    (1, 'OFFICE_EQUIPMENT', 'Asset Office Equipment', 'asset_office_equipment', 1),
    (2, 'MACHINE',          'Asset Machine',          'asset_machine',          2),
    (3, 'TOOL',             'Asset Tools',            'asset_tools',            3)
ON CONFLICT (id) DO NOTHING;

-- 2. running number per mat_code (same counter-row pattern as pr/po/memo numbering)
CREATE TABLE IF NOT EXISTS public.asset_number_counter (
    mat_code VARCHAR(20) PRIMARY KEY REFERENCES public.material_code(mat_code),
    last_seq INT         NOT NULL CHECK (last_seq >= 0)
);

-- 3. the register
CREATE TABLE IF NOT EXISTS public.asset (
    id                BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    asset_no          VARCHAR(40)   NOT NULL UNIQUE,
    mat_code          VARCHAR(20)   NOT NULL REFERENCES public.material_code(mat_code),
    category_id       SMALLINT      NOT NULL REFERENCES public.asset_category(id),
    serial_no         VARCHAR(100),
    brand_model       VARCHAR(200),
    warehouse_code    VARCHAR(20)   NOT NULL REFERENCES public.warehouse(warehouse_code),
    location_code     VARCHAR(20)   REFERENCES public.location(location_code),
    project_code      VARCHAR(20)   REFERENCES public.project(project_code),
    custodian_user_id BIGINT        REFERENCES public.users(id),
    status            VARCHAR(20)   NOT NULL DEFAULT 'IN_STOCK'
                      CHECK (status IN ('IN_STOCK','IN_USE','REPAIR','LOST','DISPOSED')),
    po_id             BIGINT        REFERENCES public.purchase_order(id),
    po_line_id        BIGINT        REFERENCES public.purchase_order_line(id),
    acquired_date     DATE,
    cost              NUMERIC(18,2) CHECK (cost IS NULL OR cost >= 0),
    remark            TEXT,
    created_at        TIMESTAMP     NOT NULL DEFAULT now(),
    created_by        BIGINT        REFERENCES public.users(id),
    updated_at        TIMESTAMP     NOT NULL DEFAULT now(),
    updated_by        BIGINT        REFERENCES public.users(id)
);
CREATE INDEX IF NOT EXISTS idx_asset_mat_code  ON public.asset (mat_code);
CREATE INDEX IF NOT EXISTS idx_asset_category  ON public.asset (category_id);
CREATE INDEX IF NOT EXISTS idx_asset_warehouse ON public.asset (warehouse_code);
CREATE INDEX IF NOT EXISTS idx_asset_project   ON public.asset (project_code);

-- 4. history: one row per change (CREATE / UPDATE); from_* / to_* hold the values that changed
CREATE TABLE IF NOT EXISTS public.asset_movement (
    id                  BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    asset_id            BIGINT       NOT NULL REFERENCES public.asset(id) ON DELETE CASCADE,
    action              VARCHAR(20)  NOT NULL CHECK (action IN ('CREATE','UPDATE')),
    from_warehouse_code VARCHAR(20),
    to_warehouse_code   VARCHAR(20),
    from_location_code  VARCHAR(20),
    to_location_code    VARCHAR(20),
    from_project_code   VARCHAR(20),
    to_project_code     VARCHAR(20),
    from_custodian_id   BIGINT,
    to_custodian_id     BIGINT,
    from_status         VARCHAR(20),
    to_status           VARCHAR(20),
    remark              TEXT,
    moved_at            TIMESTAMP    NOT NULL DEFAULT now(),
    moved_by            BIGINT       REFERENCES public.users(id)
);
CREATE INDEX IF NOT EXISTS idx_asset_movement_asset ON public.asset_movement (asset_id, moved_at);

-- 5. menus: master-stock becomes a group (no path), its page moves to 2.1
UPDATE public.menus SET menu_path = NULL, updated_at = now() WHERE menu_code = 'master-stock';

INSERT INTO public.menus (parent_id, menu_code, menu_name, menu_path, icon_name, sort_order, is_active)
SELECT g.id, v.menu_code, v.menu_name, v.menu_path, NULL, v.sort_order, true
FROM public.menus g
CROSS JOIN (VALUES
    ('MENU_IC_STOCK_PROJECT', 'คลังโครงการ', '/master/stock',       1),
    ('MENU_IC_STOCK_FAC',     'คลัง Fac',    '/master/stock-fac',   2),
    ('MENU_IC_STOCK_ASSET',   'คลัง Asset',  '/master/stock-asset', 3)
) AS v(menu_code, menu_name, menu_path, sort_order)
WHERE g.menu_code = 'master-stock'
  AND NOT EXISTS (SELECT 1 FROM public.menus x WHERE x.menu_code = v.menu_code);

-- 6. the 3 pages get master-stock's permissions (role / user / department)
INSERT INTO public.role_menu_permissions (role_id, menu_id, can_read, can_write, can_update, can_delete, created_at, updated_at)
SELECT r.role_id, n.id, r.can_read, r.can_write, r.can_update, r.can_delete, now(), now()
FROM public.role_menu_permissions r
JOIN public.menus o ON o.id = r.menu_id AND o.menu_code = 'master-stock'
JOIN public.menus n ON n.menu_code IN ('MENU_IC_STOCK_PROJECT','MENU_IC_STOCK_FAC','MENU_IC_STOCK_ASSET')
WHERE NOT EXISTS (SELECT 1 FROM public.role_menu_permissions x WHERE x.role_id = r.role_id AND x.menu_id = n.id);

INSERT INTO public.user_menu_permissions (user_id, menu_id, can_read, can_write, can_update, can_delete, created_at, updated_at)
SELECT u.user_id, n.id, u.can_read, u.can_write, u.can_update, u.can_delete, now(), now()
FROM public.user_menu_permissions u
JOIN public.menus o ON o.id = u.menu_id AND o.menu_code = 'master-stock'
JOIN public.menus n ON n.menu_code IN ('MENU_IC_STOCK_PROJECT','MENU_IC_STOCK_FAC','MENU_IC_STOCK_ASSET')
WHERE NOT EXISTS (SELECT 1 FROM public.user_menu_permissions x WHERE x.user_id = u.user_id AND x.menu_id = n.id);

INSERT INTO public.dept_menu_permissions (dept_code, menu_id, can_read, can_write, can_update, can_delete, created_at, updated_at)
SELECT d.dept_code, n.id, d.can_read, d.can_write, d.can_update, d.can_delete, now(), now()
FROM public.dept_menu_permissions d
JOIN public.menus o ON o.id = d.menu_id AND o.menu_code = 'master-stock'
JOIN public.menus n ON n.menu_code IN ('MENU_IC_STOCK_PROJECT','MENU_IC_STOCK_FAC','MENU_IC_STOCK_ASSET')
WHERE NOT EXISTS (SELECT 1 FROM public.dept_menu_permissions x WHERE x.dept_code = d.dept_code AND x.menu_id = n.id);

-- 7. ADMIN_CENTER gets full rights on คลัง Asset (add / edit units); other roles: grant in the Permission Matrix.
INSERT INTO public.role_menu_permissions (role_id, menu_id, can_read, can_write, can_update, can_delete, created_at, updated_at)
SELECT r.id, m.id, true, true, true, true, now(), now()
FROM public.roles r
JOIN public.menus m ON m.menu_code = 'MENU_IC_STOCK_ASSET'
WHERE r.role_code = 'ADMIN_CENTER'
ON CONFLICT (role_id, menu_id) DO UPDATE
SET can_read = true, can_write = true, can_update = true, can_delete = true, updated_at = now();

COMMIT;
