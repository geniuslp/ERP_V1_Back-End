-- 066: PO Special Discount (end-of-bill discount, step 2 of the stepped discount).
-- Applied after the line discounts: a % of, or a baht amount off, the total left after line discounts.
-- special_discount_avg = true spreads it equally over every line (inside each line's line_discount);
-- false shows it as its own row under the table. Each line's equal share is kept in
-- purchase_order_line.special_disc_alloc either way (VAT / WHT / line_net are computed after it).
-- Old POs default to no special discount, so their totals do not change.
BEGIN;

ALTER TABLE purchase_order
    ADD COLUMN IF NOT EXISTS special_discount_type   text          NOT NULL DEFAULT 'amt',
    ADD COLUMN IF NOT EXISTS special_discount_value  numeric(18,4) NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS special_discount_avg    boolean       NOT NULL DEFAULT false,
    ADD COLUMN IF NOT EXISTS special_discount_amount numeric(18,2) NOT NULL DEFAULT 0;

DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'purchase_order_special_discount_type_check') THEN
        ALTER TABLE purchase_order
            ADD CONSTRAINT purchase_order_special_discount_type_check CHECK (special_discount_type IN ('pct', 'amt'));
    END IF;
END $$;

ALTER TABLE purchase_order_line
    ADD COLUMN IF NOT EXISTS special_disc_alloc numeric(18,2) NOT NULL DEFAULT 0;

COMMIT;

-- Second-round line discount (ส่วนลด 2): a % taken from what is left after the line's first discount
-- (stepped / sequential: 5% then 3% = 7.85%, not 8%). discount2 = the % typed, step_disc_amt = baht.
BEGIN;
ALTER TABLE purchase_order_line
    ADD COLUMN IF NOT EXISTS discount2     numeric(9,4)  NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS step_disc_amt numeric(18,2) NOT NULL DEFAULT 0;
ALTER TABLE purchase_order
    ADD COLUMN IF NOT EXISTS step_discount_amount numeric(18,2) NOT NULL DEFAULT 0;
COMMIT;

-- Third-round line discount (ส่วนลดที่ 3): a % taken from what is left after ส่วนลดที่ 2. Its baht amount is
-- added into step_disc_amt together with ส่วนลดที่ 2.
ALTER TABLE purchase_order_line
    ADD COLUMN IF NOT EXISTS discount3 numeric(9,4) NOT NULL DEFAULT 0;
