-- 064: Memo status page "Flag" column — a red flag any user can toggle on a memo to mark it important.
-- Shared by everyone (one flag per memo, not per user). Idempotent. Dev: run directly. UAT/prod: run this file manually.

ALTER TABLE public.memo
    ADD COLUMN IF NOT EXISTS is_flagged boolean NOT NULL DEFAULT false;

-- Memo status page "Edit By": who last edited the memo's content via the edit form (PUT /memo/:id).
-- NULL = never edited since creation (submit / cancel / approve do not set it). Existing memos stay NULL.
ALTER TABLE public.memo
    ADD COLUMN IF NOT EXISTS edited_by bigint REFERENCES public.users(id);
