-- 096: Petty cash cover page history. A printed cover is stored (snapshot of what was printed, so a reprint is
-- identical) and its documents drop out of the "to print" lists. Idempotent. Dev: run through cmd/migrate.
-- UAT/prod: run manually BEFORE the matching API.
BEGIN;

CREATE TABLE IF NOT EXISTS public.petty_cash_cover (
    id         BIGSERIAL   PRIMARY KEY,
    printed_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    printed_by BIGINT      REFERENCES public.users(id),
    data       JSONB       NOT NULL
);

-- One document can be on one cover only.
CREATE TABLE IF NOT EXISTS public.petty_cash_cover_doc (
    cover_id BIGINT NOT NULL REFERENCES public.petty_cash_cover(id) ON DELETE CASCADE,
    pc_id    BIGINT NOT NULL UNIQUE REFERENCES public.petty_cash_requisition(id) ON DELETE CASCADE,
    PRIMARY KEY (cover_id, pc_id)
);

COMMIT;
