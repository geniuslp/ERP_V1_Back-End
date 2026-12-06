-- 090: saving a Memo PD (action = submit) now puts it in PENDING_APPROVAL (รออนุมัติ) instead of SUBMITTED (บันทึกแล้ว).
-- Statuses: DRAFT -> PENDING_APPROVAL -> APPROVED | REJECTED, plus CANCELLED. The approval itself is not wired yet.
ALTER TABLE public.memo_pd DROP CONSTRAINT IF EXISTS memo_pd_status_check;
ALTER TABLE public.memo_pd ADD CONSTRAINT memo_pd_status_check
    CHECK (status IN ('DRAFT','SUBMITTED','PENDING_APPROVAL','APPROVED','REJECTED','CANCELLED'));
UPDATE public.memo_pd SET status = 'PENDING_APPROVAL', updated_at = now() WHERE status = 'SUBMITTED';
ALTER TABLE public.memo_pd DROP CONSTRAINT memo_pd_status_check;
ALTER TABLE public.memo_pd ADD CONSTRAINT memo_pd_status_check
    CHECK (status IN ('DRAFT','PENDING_APPROVAL','APPROVED','REJECTED','CANCELLED'));
