-- 099: one stock_item row per material PER WAREHOUSE (was: one row per material for the whole company, so every receive
-- landed in whichever warehouse that row belonged to). No data is moved or deleted: existing rows stay where they are.
-- Needs 033 (no 'WH01' rows). Idempotent.
-- UAT/prod: run together with the new backend build (the old build uses ON CONFLICT (mat_code), which stops working).

BEGIN;

DO $$
BEGIN
  IF EXISTS (SELECT 1 FROM public.stock_item WHERE warehouse_code = 'WH01') THEN
    RAISE EXCEPTION 'stock_item still has WH01 rows: run 033_stock_item_wh01_to_fac_s.sql first';
  END IF;
END $$;

ALTER TABLE public.stock_item DROP CONSTRAINT IF EXISTS stock_item_code_uq;
DROP INDEX IF EXISTS public.stock_item_code_uq;
CREATE UNIQUE INDEX IF NOT EXISTS stock_item_mat_wh_uq ON public.stock_item (mat_code, warehouse_code);

COMMIT;
