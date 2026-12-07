-- 097: Memo PD item "น้ำหนักเต็ม" (full_weight).
-- New formula: scrap_pct = (full_weight - net_bom) / net_bom * 100 (was based on scrap_qty_plan); computed by the backend.
-- Existing rows are not backfilled and keep their stored scrap_pct. Idempotent.
-- Dev: run via script. UAT/prod: run this file manually BEFORE starting the new backend build.

BEGIN;

ALTER TABLE public.memo_pd_item ADD COLUMN IF NOT EXISTS full_weight NUMERIC(18,4);
COMMENT ON COLUMN public.memo_pd_item.full_weight IS 'น้ำหนักเต็ม (METAL only)';

COMMIT;
