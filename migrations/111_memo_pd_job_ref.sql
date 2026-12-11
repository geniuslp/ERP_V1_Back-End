-- 111: Memo PD "Job" — free text typed by the user (not the job type in job_code); printed next to the project.
-- Idempotent. Dev: run directly. UAT/prod: run this file manually BEFORE the backend.
ALTER TABLE public.memo_pd ADD COLUMN IF NOT EXISTS job_ref varchar(100);
