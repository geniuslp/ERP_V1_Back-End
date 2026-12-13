-- 112: Memo PD "ใบตรวจ Scrap" (Step 3 sheet, printed from the Memo PD status page): remember which items were already
--   printed, so the pick list shows them as Completed (grey, not selectable again). Set when the user prints the sheet.
--   Idempotent. Dev: run directly. UAT/prod: run this file manually BEFORE the backend.
ALTER TABLE public.memo_pd_item ADD COLUMN IF NOT EXISTS scrap_sheet_printed_at timestamp;
ALTER TABLE public.memo_pd_item ADD COLUMN IF NOT EXISTS scrap_sheet_printed_by bigint REFERENCES public.users(id);
