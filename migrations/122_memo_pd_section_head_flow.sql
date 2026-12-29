-- 122: Memo PD two-step entry. The production manager fills "ข้อมูลทั่วไป" and submits (PENDING_DETAIL); any production
-- Section Head (ROLE_H1_PRODUCT) fills "รายละเอียดสินค้า" and submits back (PENDING_APPROVAL); the manager (the creator)
-- approves. check_printed_at = the Step 4 sheet (ใบสำหรับตรวจสอบ) was printed: Net Bom / Scrap and block 3 are locked from then on.
-- Needs 053 and 102. Idempotent.
ALTER TABLE public.memo_pd DROP CONSTRAINT IF EXISTS memo_pd_status_check;
ALTER TABLE public.memo_pd ADD CONSTRAINT memo_pd_status_check
    CHECK (status IN ('DRAFT','PENDING_DETAIL','PENDING_APPROVAL','APPROVED','REJECTED','CANCELLED'));
ALTER TABLE public.memo_pd ADD COLUMN IF NOT EXISTS check_printed_at TIMESTAMP;
ALTER TABLE public.memo_pd ADD COLUMN IF NOT EXISTS check_printed_by BIGINT REFERENCES public.users(id);

CREATE OR REPLACE FUNCTION public.fn_notify_memo_pd() RETURNS trigger AS $$
DECLARE
    r record;
BEGIN
    IF TG_OP = 'DELETE' THEN
        FOR r IN
            DELETE FROM public.notification
             WHERE type IN ('APPROVAL_REQUEST', 'MEMO_PD_FILL_DETAIL') AND doc_type = 'MEMO_PD' AND doc_id = OLD.id
            RETURNING id, user_id
        LOOP
            PERFORM pg_notify('erp_notification', json_build_object('action', 'remove', 'id', r.id, 'user_id', r.user_id)::text);
        END LOOP;
        RETURN OLD;
    END IF;

    -- stale "waiting for you" rows: left PENDING_APPROVAL, or handed to another approver
    IF TG_OP = 'UPDATE' AND (
           (OLD.status = 'PENDING_APPROVAL' AND NEW.status <> 'PENDING_APPROVAL')
        OR (NEW.status = 'PENDING_APPROVAL' AND OLD.approver_id IS DISTINCT FROM NEW.approver_id)) THEN
        FOR r IN
            DELETE FROM public.notification
             WHERE type = 'APPROVAL_REQUEST' AND doc_type = 'MEMO_PD' AND doc_id = NEW.id
               AND (NEW.status <> 'PENDING_APPROVAL' OR user_id IS DISTINCT FROM NEW.approver_id)
            RETURNING id, user_id
        LOOP
            PERFORM pg_notify('erp_notification', json_build_object('action', 'remove', 'id', r.id, 'user_id', r.user_id)::text);
        END LOOP;
    END IF;

    -- the Section Heads' rows go once the document leaves the status that asked for them
    IF TG_OP = 'UPDATE' AND OLD.status IN ('PENDING_DETAIL', 'REJECTED') AND NEW.status IS DISTINCT FROM OLD.status THEN
        FOR r IN
            DELETE FROM public.notification
             WHERE type = 'MEMO_PD_FILL_DETAIL' AND doc_type = 'MEMO_PD' AND doc_id = NEW.id
            RETURNING id, user_id
        LOOP
            PERFORM pg_notify('erp_notification', json_build_object('action', 'remove', 'id', r.id, 'user_id', r.user_id)::text);
        END LOOP;
    END IF;

    -- waiting for the Section Heads: sent by the manager, or sent back by a rejection
    IF NEW.status IN ('PENDING_DETAIL', 'REJECTED') AND (TG_OP = 'INSERT' OR OLD.status IS DISTINCT FROM NEW.status) THEN
        FOR r IN
            SELECT DISTINCT u.id FROM public.users u
              JOIN public.user_roles ur ON ur.user_id = u.id
              JOIN public.roles ro ON ro.id = ur.role_id
             WHERE ro.role_code = 'ROLE_H1_PRODUCT' AND u.is_active
        LOOP
            PERFORM public.fn_push_notification(r.id, 'MEMO_PD_FILL_DETAIL',
                CASE NEW.status WHEN 'REJECTED' THEN 'Memo PD ถูกส่งกลับให้แก้ไข' ELSE 'โปรดกรอกรายละเอียดสินค้า Memo PD' END,
                'ใบบันทึกขอซื้อ (Memo PD) ' || NEW.memo_pd_no
                    || CASE NEW.status WHEN 'REJECTED' THEN ' ไม่ได้รับการอนุมัติ กรุณาแก้ไขแล้วส่งใหม่' ELSE ' รอกรอกรายละเอียดสินค้า' END,
                'MEMO_PD', NEW.id, NEW.memo_pd_no, '/memo-pd/' || NEW.id || '/edit');
        END LOOP;
    END IF;

    -- waiting for the approver (first send, re-sent after a rejection, or re-assigned)
    IF NEW.status = 'PENDING_APPROVAL' AND NEW.approver_id IS NOT NULL
       AND (TG_OP = 'INSERT' OR OLD.status IS DISTINCT FROM 'PENDING_APPROVAL' OR OLD.approver_id IS DISTINCT FROM NEW.approver_id) THEN
        PERFORM public.fn_push_notification(NEW.approver_id, 'APPROVAL_REQUEST', 'มีเอกสารรออนุมัติ',
            'ใบบันทึกขอซื้อ (Memo PD) ' || NEW.memo_pd_no || ' รอคุณอนุมัติ',
            'MEMO_PD', NEW.id, NEW.memo_pd_no, '/memo-pd/' || NEW.id || '?for_approval=true');
    END IF;

    -- the decision, to the creator (not when the creator is the approver: they just pressed the button)
    IF TG_OP = 'UPDATE' AND NEW.status IN ('APPROVED', 'REJECTED') AND OLD.status IS DISTINCT FROM NEW.status
       AND NEW.requested_by IS DISTINCT FROM NEW.approver_id THEN
        PERFORM public.fn_push_notification(NEW.requested_by, NEW.status,
            CASE NEW.status WHEN 'APPROVED' THEN 'เอกสารของคุณได้รับการอนุมัติ' ELSE 'เอกสารของคุณไม่ได้รับการอนุมัติ' END,
            'ใบบันทึกขอซื้อ (Memo PD) ' || NEW.memo_pd_no
                || CASE NEW.status WHEN 'APPROVED' THEN ' ได้รับการอนุมัติแล้ว' ELSE ' ไม่ได้รับการอนุมัติ' END,
            'MEMO_PD', NEW.id, NEW.memo_pd_no, '/memo-pd/' || NEW.id);
    END IF;

    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

-- Whoever opens the PR may reject an item of an approved Memo PD back to the production manager (with a reason); a rejected
-- item cannot go onto a PR, and the manager removes it from the document.
ALTER TABLE public.memo_pd_item ADD COLUMN IF NOT EXISTS rejected_at TIMESTAMP;
ALTER TABLE public.memo_pd_item ADD COLUMN IF NOT EXISTS rejected_by BIGINT REFERENCES public.users(id);
ALTER TABLE public.memo_pd_item ADD COLUMN IF NOT EXISTS reject_reason VARCHAR(500);
