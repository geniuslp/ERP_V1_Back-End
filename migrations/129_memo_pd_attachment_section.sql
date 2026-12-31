-- 129: Memo PD files are kept apart by who attaches them: GENERAL = the manager (tab ข้อมูลทั่วไป),
-- ITEMS = the Section Head (tab รายละเอียดสินค้า). Existing files are all GENERAL (until now only the
-- full-edit path saved files). Idempotent. Run after 128, before rebuilding the backend.

BEGIN;

ALTER TABLE public.memo_pd_attachment ADD COLUMN IF NOT EXISTS section VARCHAR(10) NOT NULL DEFAULT 'GENERAL';

ALTER TABLE public.memo_pd_attachment DROP CONSTRAINT IF EXISTS memo_pd_attachment_section_check;
ALTER TABLE public.memo_pd_attachment ADD CONSTRAINT memo_pd_attachment_section_check CHECK (section IN ('GENERAL', 'ITEMS'));

COMMIT;
