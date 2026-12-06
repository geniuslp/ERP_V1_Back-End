-- 092: bell notifications for Memo PD (the approval flow itself is not wired yet, so approval_request rows do not exist and the
-- generic 053 trigger cannot be used). A trigger on memo_pd does the same job directly, using the helpers from 053:
--   status becomes PENDING_APPROVAL (or the approver is changed while pending) -> APPROVAL_REQUEST to the approver
--   the approver changed / the document leaves PENDING_APPROVAL / is deleted     -> the stale APPROVAL_REQUEST rows are removed
--   status becomes APPROVED / REJECTED                                          -> APPROVED / REJECTED to the creator
-- Link = the Memo PD view page (/memo-pd/:id) until an approval page (3.2) exists. Needs 053. Idempotent.
CREATE OR REPLACE FUNCTION public.fn_notify_memo_pd() RETURNS trigger AS $$
DECLARE
    r record;
BEGIN
    IF TG_OP = 'DELETE' THEN
        FOR r IN
            DELETE FROM public.notification
             WHERE type = 'APPROVAL_REQUEST' AND doc_type = 'MEMO_PD' AND doc_id = OLD.id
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

    -- waiting for the approver (first send, re-sent after a rejection, or re-assigned)
    IF NEW.status = 'PENDING_APPROVAL' AND NEW.approver_id IS NOT NULL
       AND (TG_OP = 'INSERT' OR OLD.status IS DISTINCT FROM 'PENDING_APPROVAL' OR OLD.approver_id IS DISTINCT FROM NEW.approver_id) THEN
        PERFORM public.fn_push_notification(NEW.approver_id, 'APPROVAL_REQUEST', 'มีเอกสารรออนุมัติ',
            'ใบบันทึกขอซื้อ (Memo PD) ' || NEW.memo_pd_no || ' รอคุณอนุมัติ',
            'MEMO_PD', NEW.id, NEW.memo_pd_no, '/memo-pd/' || NEW.id);
    END IF;

    -- the decision, to the creator
    IF TG_OP = 'UPDATE' AND NEW.status IN ('APPROVED', 'REJECTED') AND OLD.status IS DISTINCT FROM NEW.status THEN
        PERFORM public.fn_push_notification(NEW.requested_by, NEW.status,
            CASE NEW.status WHEN 'APPROVED' THEN 'เอกสารของคุณได้รับการอนุมัติ' ELSE 'เอกสารของคุณไม่ได้รับการอนุมัติ' END,
            'ใบบันทึกขอซื้อ (Memo PD) ' || NEW.memo_pd_no
                || CASE NEW.status WHEN 'APPROVED' THEN ' ได้รับการอนุมัติแล้ว' ELSE ' ไม่ได้รับการอนุมัติ' END,
            'MEMO_PD', NEW.id, NEW.memo_pd_no, '/memo-pd/' || NEW.id);
    END IF;

    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS trg_notify_memo_pd ON public.memo_pd;
CREATE TRIGGER trg_notify_memo_pd
    AFTER INSERT OR UPDATE OF status, approver_id OR DELETE ON public.memo_pd
    FOR EACH ROW EXECUTE FUNCTION public.fn_notify_memo_pd();
