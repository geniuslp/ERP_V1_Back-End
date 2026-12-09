-- 104: approval limit per user for PO and petty cash. The amount compared is before VAT and before withholding tax.
--   No row or max_amount 0 = the user cannot approve that document type; max_amount NULL = unlimited.
--   The limit never grants approval by itself: the user must also be an approver in the Approval Matrix. Idempotent.

-- The first draft of this migration (per project, PO/WO) was only ever applied on dev; replace it.
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM information_schema.columns
               WHERE table_schema = 'public' AND table_name = 'approval_limit' AND column_name = 'project_id') THEN
        DROP TABLE public.approval_limit;
    END IF;
END $$;

CREATE TABLE IF NOT EXISTS public.approval_limit (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id    bigint NOT NULL REFERENCES public.users(id) ON DELETE CASCADE,
    doc_type   varchar(30) NOT NULL CHECK (doc_type IN ('PO', 'PETTY_CASH')),
    max_amount numeric(18,2) DEFAULT 0 CHECK (max_amount >= 0),
    created_at timestamp NOT NULL DEFAULT now(),
    created_by bigint REFERENCES public.users(id),
    UNIQUE (user_id, doc_type)
);
