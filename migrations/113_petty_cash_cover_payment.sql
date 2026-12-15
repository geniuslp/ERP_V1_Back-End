-- 113: pay a petty cash cover page (ใบปะหน้า) as ONE payment. One row here = one payment event for the whole cover
-- (one amount, one date, one payer); the per-document payment_log rows it created point back to it through
-- payment_log.cover_payment_id, so the cover's documents are known to have been paid together.
-- Needs 096. Idempotent. Dev: run directly. UAT/prod: run this file manually BEFORE the matching backend.
BEGIN;

CREATE TABLE IF NOT EXISTS public.petty_cash_cover_payment (
    id         BIGSERIAL     PRIMARY KEY,
    cover_id   BIGINT        NOT NULL REFERENCES public.petty_cash_cover(id),
    paid_date  DATE          NOT NULL,
    paid_by    BIGINT        NOT NULL REFERENCES public.users(id),
    amount     NUMERIC(14,2) NOT NULL CHECK (amount > 0),
    remark     TEXT,
    ap_voucher_no VARCHAR(100),
    created_at TIMESTAMPTZ   NOT NULL DEFAULT now(),
    created_by BIGINT        NOT NULL REFERENCES public.users(id)
);
-- AP Voucher Number of the payment: required by the API (a cover cannot be paid without one).
ALTER TABLE public.petty_cash_cover_payment ADD COLUMN IF NOT EXISTS ap_voucher_no VARCHAR(100);
CREATE INDEX IF NOT EXISTS idx_pc_cover_payment_cover ON public.petty_cash_cover_payment (cover_id);

ALTER TABLE public.payment_log
    ADD COLUMN IF NOT EXISTS cover_payment_id BIGINT REFERENCES public.petty_cash_cover_payment(id);
CREATE INDEX IF NOT EXISTS idx_payment_log_cover_payment ON public.payment_log (cover_payment_id) WHERE cover_payment_id IS NOT NULL;

COMMIT;
