-- 086: Memo PD (Production) — menu 1.2 สร้างใบบันทึกขอซื้อ MEMO (PD) (MENU_MEMO_PD_CREATE, migrations 084/085).
-- Header + item rows + attachments. Number PDYYYYMMNNNN (e.g. PD2026120001) from its own monthly counter, issued on first save.
-- Status for now: DRAFT -> SUBMITTED (บันทึก). The approver picked on the form is stored (approver_id) but the approval
-- flow itself (menu 3.2 / generic approval engine) is NOT wired yet.
-- Items: item_type METAL needs the Net Bom / Scrap block (net_bom, scrap_qty_plan, scrap_pct, dept_code) when submitted;
-- the IC block (used_qty = A, scrap_qty = B, scrap_note) is recorded only after the goods are received (not built yet);
-- SUPPORT_FITTING never carries those columns (CHECK below keeps them NULL).
--   scrap_pct (5) = (scrap_qty_plan (7) - net_bom (3)) / net_bom * 100, always computed by the server.
-- Permissions: none granted here beyond what 084 gave ADMIN_CENTER (grant others in the permission matrix). Safe to re-run.
BEGIN;

CREATE TABLE IF NOT EXISTS public.memo_pd_number_counter (
    year_month VARCHAR(6) NOT NULL PRIMARY KEY,
    last_seq   INTEGER    NOT NULL DEFAULT 0
);

CREATE TABLE IF NOT EXISTS public.memo_pd (
    id                    BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    memo_pd_no            VARCHAR(20)  NOT NULL UNIQUE,
    project_code          VARCHAR(20)  NOT NULL REFERENCES public.project(project_code),
    job_code              VARCHAR(20),
    delivery_place        VARCHAR(255),
    received_drawing_date DATE,
    need_date             DATE,
    site_delivery_date    DATE,
    requested_by          BIGINT       NOT NULL REFERENCES public.users(id),
    approver_id           BIGINT       REFERENCES public.users(id),
    remark                VARCHAR(500),
    status                VARCHAR(20)  NOT NULL DEFAULT 'DRAFT' CHECK (status IN ('DRAFT','SUBMITTED','CANCELLED')),
    submitted_at          TIMESTAMP,
    created_at            TIMESTAMP    NOT NULL DEFAULT now(),
    updated_at            TIMESTAMP    NOT NULL DEFAULT now(),
    updated_by            BIGINT       REFERENCES public.users(id)
);
CREATE INDEX IF NOT EXISTS idx_memo_pd_project ON public.memo_pd (project_code);
CREATE INDEX IF NOT EXISTS idx_memo_pd_by      ON public.memo_pd (requested_by);

CREATE TABLE IF NOT EXISTS public.memo_pd_item (
    id              BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    memo_pd_id      BIGINT        NOT NULL REFERENCES public.memo_pd(id) ON DELETE CASCADE,
    line_no         INT           NOT NULL,
    item_type       VARCHAR(20)   NOT NULL DEFAULT 'METAL' CHECK (item_type IN ('METAL','SUPPORT_FITTING')),
    mat_code        VARCHAR(50)   NOT NULL,
    mat_name        VARCHAR(500)  NOT NULL,
    qty             NUMERIC(18,4) NOT NULL DEFAULT 1 CHECK (qty >= 0),
    unit            VARCHAR(50)   NOT NULL,
    net_bom         NUMERIC(18,4),            -- 3 ปริมาณตามแบบ Net Bom
    net_bom_unit    VARCHAR(10) CHECK (net_bom_unit IS NULL OR net_bom_unit IN ('kg','m')),
    scrap_qty_plan  NUMERIC(18,4),            -- 7 Scrap Qty.
    scrap_pct       NUMERIC(10,4),            -- 5 % เผื่อ Qty. + Scrap (computed)
    dept_code       VARCHAR(50)  REFERENCES public.departments(dept_code), -- แผนกที่รับผิดชอบ
    used_qty        NUMERIC(18,4),            -- A Qty. ที่เบิกใช้ (IC)
    scrap_qty       NUMERIC(18,4),            -- B Scrap Qty. ที่เกิดจริง (IC)
    scrap_note      VARCHAR(500),
    UNIQUE (memo_pd_id, line_no),
    CONSTRAINT memo_pd_item_support_no_metal_cols CHECK (
        item_type = 'METAL' OR (net_bom IS NULL AND net_bom_unit IS NULL AND scrap_qty_plan IS NULL AND scrap_pct IS NULL
                                AND dept_code IS NULL AND used_qty IS NULL AND scrap_qty IS NULL AND scrap_note IS NULL))
);

CREATE TABLE IF NOT EXISTS public.memo_pd_attachment (
    id          BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    memo_pd_id  BIGINT       NOT NULL REFERENCES public.memo_pd(id) ON DELETE CASCADE,
    file_name   VARCHAR(255) NOT NULL,
    file_path   TEXT         NOT NULL,
    file_size   BIGINT,
    file_type   VARCHAR(100),
    uploaded_by BIGINT       REFERENCES public.users(id),
    uploaded_at TIMESTAMP    NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_memo_pd_attachment_doc ON public.memo_pd_attachment (memo_pd_id);

COMMIT;
