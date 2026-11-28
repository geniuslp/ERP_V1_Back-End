-- 071: ERP issue — new admin status PREVIEW = "Preview (Test on UAT)": the fix is on UAT for the reporter to try,
-- between IN_PROGRESS and RESOLVED. Admin flow: PENDING -> IN_PROGRESS -> PREVIEW -> RESOLVED | CLOSED (any order allowed).
-- Needs 068. Idempotent. Dev: run through cmd/migrate. UAT/prod: run manually BEFORE the matching API.

ALTER TABLE public.erp_issue DROP CONSTRAINT IF EXISTS erp_issue_status_check;
ALTER TABLE public.erp_issue ADD CONSTRAINT erp_issue_status_check CHECK (status IN
    ('PENDING_APPROVAL','REJECTED','PENDING','IN_PROGRESS','PREVIEW','RESOLVED','CLOSED'));
