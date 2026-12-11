-- 109: PO history page "Flag" column, same rules as the Memo flag (064): one red flag per PO, shared by everyone who may
--   see the column (Supply Chain and ADMIN_CENTER). Idempotent. Dev: run directly. UAT/prod: run this file manually
--   BEFORE deploying the backend.
ALTER TABLE public.purchase_order
    ADD COLUMN IF NOT EXISTS is_flagged boolean NOT NULL DEFAULT false;
