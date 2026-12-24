-- PO "Advance Payment": the PO shows on the AP payment pages once approved, without waiting for goods to be received.
ALTER TABLE public.purchase_order
    ADD COLUMN IF NOT EXISTS is_advance_payment   boolean NOT NULL DEFAULT false,
    ADD COLUMN IF NOT EXISTS advance_payment_note text;
