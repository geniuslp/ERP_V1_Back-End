-- 120: work_order.special_discount_amount: a flat baht discount on the whole WO, taken before VAT / WHT.
-- work_order.discount_amount already includes it (line discounts + special), so totals that read
-- total_amount - discount_amount need no change. Idempotent.

BEGIN;

ALTER TABLE public.work_order
    ADD COLUMN IF NOT EXISTS special_discount_amount numeric(18,2) NOT NULL DEFAULT 0;

COMMIT;
