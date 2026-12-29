-- 126: WO 8.1 the penalty % per day is typed by the user (penalty_pct_per_day); 8.2 warranty gets months next to years.
-- Until now every WO with has_penalty was shown and printed as 1.00% whatever was stored, so those rows are set to 1.
-- That backfill runs only the first time (when warranty_months does not exist yet), so a later re-run keeps typed values.

BEGIN;

DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM information_schema.columns
                   WHERE table_schema = 'public' AND table_name = 'work_order' AND column_name = 'warranty_months') THEN
        UPDATE public.work_order SET penalty_pct_per_day = 1 WHERE has_penalty AND penalty_pct_per_day <> 1;
        ALTER TABLE public.work_order
            ADD COLUMN warranty_months integer NOT NULL DEFAULT 0 CHECK (warranty_months BETWEEN 0 AND 11);
    END IF;
END $$;

COMMIT;
