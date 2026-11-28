-- 069: ERP issue — the admin can attach files (e.g. screenshots of the fix) when changing a ticket's status.
-- erp_issue_attachment.log_id NULL  = attached by the reporter at creation
-- erp_issue_attachment.log_id = n   = attached by the admin with status-log entry n (shown to the reporter under that update)
-- Needs 068. Idempotent. Dev: run through cmd/migrate. UAT/prod: run this file manually BEFORE deploying the matching API.

ALTER TABLE public.erp_issue_attachment
    ADD COLUMN IF NOT EXISTS log_id bigint REFERENCES public.erp_issue_status_log(id) ON DELETE CASCADE;
CREATE INDEX IF NOT EXISTS idx_erp_issue_attachment_log ON public.erp_issue_attachment (log_id);
