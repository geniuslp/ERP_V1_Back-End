-- 098: unit of Memo PD item "น้ำหนักเต็ม" (full_weight_unit: kg | m), same choices as net_bom_unit. Needs 097. Idempotent.
-- Dev: run via script. UAT/prod: run this file manually BEFORE starting the new backend build.

BEGIN;

ALTER TABLE public.memo_pd_item ADD COLUMN IF NOT EXISTS full_weight_unit VARCHAR(10)
    CHECK (full_weight_unit IS NULL OR full_weight_unit IN ('kg','m'));
COMMENT ON COLUMN public.memo_pd_item.full_weight_unit IS 'หน่วยของน้ำหนักเต็ม (METAL only)';

COMMIT;
