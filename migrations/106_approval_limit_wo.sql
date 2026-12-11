-- 106: approval limit for WO as well (same rules as PO / petty cash, see 104). The amount compared is the contract value
--   before VAT. After this, a WO approver needs a WO limit (no row or 0 = cannot approve). Needs 104. Idempotent.
--   Dev: run directly. UAT/prod: run this file manually, then deploy the backend and the frontend, then set the limits.

ALTER TABLE public.approval_limit DROP CONSTRAINT IF EXISTS approval_limit_doc_type_check;
ALTER TABLE public.approval_limit
    ADD CONSTRAINT approval_limit_doc_type_check CHECK (doc_type IN ('PO', 'PETTY_CASH', 'WO'));
