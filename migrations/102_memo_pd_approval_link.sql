-- 102: the bell "waiting for you" row of a Memo PD opens the document in approval mode (page 3.2, ?for_approval=true),
-- like PR / PO / WO. 092 linked it to the plain view page, which belongs to 2.2 (status) and has no approve / reject buttons.
-- Only the APPROVAL_REQUEST link changes; APPROVED / REJECTED (to the creator) keep the plain view page. Needs 092. Idempotent.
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
            'MEMO_PD', NEW.id, NEW.memo_pd_no, '/memo-pd/' || NEW.id || '?for_approval=true');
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

-- rows already waiting in someone's bell
UPDATE public.notification
   SET link = '/memo-pd/' || doc_id || '?for_approval=true'
 WHERE type = 'APPROVAL_REQUEST' AND doc_type = 'MEMO_PD'
   AND link IS DISTINCT FROM '/memo-pd/' || doc_id || '?for_approval=true';
