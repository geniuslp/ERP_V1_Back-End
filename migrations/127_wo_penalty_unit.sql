-- 127: WO 8.1 the penalty % can be per day, per month, or a % of the contract value (penalty_pct_per_day holds the %
-- for all three). Existing rows are per day. Idempotent. Run after 126.

BEGIN;

ALTER TABLE public.work_order
    ADD COLUMN IF NOT EXISTS penalty_unit text NOT NULL DEFAULT 'DAY' CHECK (penalty_unit IN ('DAY', 'MONTH', 'CONTRACT'));

COMMIT;
