-- 073: PO VAT can be typed by hand (rounding on the supplier's invoice may differ from 7% of the total by a few satang).
-- NULL = VAT is calculated (7% of the amount after all discounts, as before). A value = that exact VAT amount is used for
-- purchase_order.vat_amount and net_amount. Per-line VAT is not changed. Safe to re-run.
ALTER TABLE public.purchase_order ADD COLUMN IF NOT EXISTS vat_amount_manual NUMERIC(18,2) NULL;
ALTER TABLE public.purchase_order DROP CONSTRAINT IF EXISTS purchase_order_vat_amount_manual_check;
ALTER TABLE public.purchase_order ADD CONSTRAINT purchase_order_vat_amount_manual_check CHECK (vat_amount_manual IS NULL OR vat_amount_manual >= 0);
