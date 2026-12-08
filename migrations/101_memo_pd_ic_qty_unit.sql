-- 101: units of Memo PD item block 3 (IC): used_qty_unit, scrap_qty_unit, scrap_actual_unit (kg | m). Needs 086. Idempotent.
-- Existing rows are not backfilled.
-- Dev: run via script. UAT/prod: run this file manually BEFORE starting the new backend build.

BEGIN;

ALTER TABLE public.memo_pd_item ADD COLUMN IF NOT EXISTS used_qty_unit VARCHAR(10)
    CHECK (used_qty_unit IS NULL OR used_qty_unit IN ('kg','m'));
ALTER TABLE public.memo_pd_item ADD COLUMN IF NOT EXISTS scrap_qty_unit VARCHAR(10)
    CHECK (scrap_qty_unit IS NULL OR scrap_qty_unit IN ('kg','m'));
ALTER TABLE public.memo_pd_item ADD COLUMN IF NOT EXISTS scrap_actual_unit VARCHAR(10)
    CHECK (scrap_actual_unit IS NULL OR scrap_actual_unit IN ('kg','m'));
COMMENT ON COLUMN public.memo_pd_item.scrap_actual_unit IS 'หน่วยที่เลือกข้างช่อง % Scrap จริง (METAL only)';
COMMENT ON COLUMN public.memo_pd_item.used_qty_unit IS 'หน่วยของ Qty ที่เบิกใช้ (METAL only)';
COMMENT ON COLUMN public.memo_pd_item.scrap_qty_unit IS 'หน่วยของ Scrap Qty ที่เกิดจริง (METAL only)';

COMMIT;
