-- 081: AP — a PO / WO / petty cash document paid in full is locked; only a Finance Manager (ROLE_M_FINANCE) may still add
-- or change its bills, with a reason. Every such edit is kept here. Idempotent. Dev: run through cmd/migrate.
-- UAT/prod: run manually BEFORE the matching API.
BEGIN;

CREATE TABLE IF NOT EXISTS public.ap_override_log (
    id         BIGSERIAL PRIMARY KEY,
    doc_type   VARCHAR(10) NOT NULL CHECK (doc_type IN ('PO', 'WO', 'PC')),
    doc_id     BIGINT      NOT NULL,
    bill_id    BIGINT,
    action     VARCHAR(30) NOT NULL,
    reason     TEXT        NOT NULL,
    created_by BIGINT      REFERENCES public.users(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_ap_override_log_doc ON public.ap_override_log (doc_type, doc_id);

COMMIT;
