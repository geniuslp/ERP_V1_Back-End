-- 100: unit of Memo PD item "Scrap Qty." (scrap_qty_plan_unit: kg | m). Needs 098. Idempotent.
-- From this version the backend computes scrap_qty_plan = full_weight - net_bom; existing rows are not backfilled.
-- Dev: run via script. UAT/prod: run this file manually BEFORE starting the new backend build.

BEGIN;

ALTER TABLE public.memo_pd_item ADD COLUMN IF NOT EXISTS scrap_qty_plan_unit VARCHAR(10)
    CHECK (scrap_qty_plan_unit IS NULL OR scrap_qty_plan_unit IN ('kg','m'));
COMMENT ON COLUMN public.memo_pd_item.scrap_qty_plan_unit IS 'หน่วยของ Scrap Qty. (METAL only)';

COMMIT;
