-- 077: ใบแจ้งซ่อม (5.1) — OPTIONAL approval ("บางเคสต้องอนุมัติ"). Needs 076.
--   requires_approval = false : SAVE -> SUBMITTED (as before, no approver)
--   requires_approval = true  : SAVE -> PENDING_APPROVAL with approver_id (picked from GET /master/eligible-approvers
--                               ?doc_type=REPAIR, roles from the Approval Matrix) -> APPROVED | REJECTED through the
--                               generic PUT /approval/REPAIR/:id/approve|reject. A REJECTED request goes back to the
--                               requester, who edits and sends it again.
-- Status history in repair_request_status_log (same shape as pr_status_log / erp_issue_status_log, required by the
-- generic approval engine). Approver roles start as a copy of PR's (edit in the Approval Matrix). Safe to re-run.
BEGIN;

ALTER TABLE public.repair_request ADD COLUMN IF NOT EXISTS requires_approval BOOLEAN NOT NULL DEFAULT false;
ALTER TABLE public.repair_request ADD COLUMN IF NOT EXISTS approver_id BIGINT REFERENCES public.users(id);

ALTER TABLE public.repair_request DROP CONSTRAINT IF EXISTS repair_request_status_check;
ALTER TABLE public.repair_request ADD CONSTRAINT repair_request_status_check
    CHECK (status IN ('DRAFT','SUBMITTED','PENDING_APPROVAL','APPROVED','REJECTED','CANCELLED'));

CREATE TABLE IF NOT EXISTS public.repair_request_status_log (
    id          BIGSERIAL PRIMARY KEY,
    request_id  BIGINT      NOT NULL REFERENCES public.repair_request(id) ON DELETE CASCADE,
    from_status VARCHAR(30),
    to_status   VARCHAR(30) NOT NULL,
    changed_by  BIGINT REFERENCES public.users(id),
    changed_at  TIMESTAMP   NOT NULL DEFAULT now(),
    remarks     TEXT
);
CREATE INDEX IF NOT EXISTS idx_repair_request_status_log_req ON public.repair_request_status_log (request_id, changed_at);

-- generic approval registration (also lists REPAIR in the Approval Matrix page)
INSERT INTO public.approval_doc_types
    (doc_type, doc_label, is_active, table_name, id_column, status_column, approved_value, rejected_value,
     status_log_table, status_log_fk_column)
SELECT 'REPAIR', 'ใบแจ้งซ่อม', true, 'repair_request', 'id', 'status', 'APPROVED', 'REJECTED',
       'repair_request_status_log', 'request_id'
WHERE NOT EXISTS (SELECT 1 FROM public.approval_doc_types WHERE doc_type = 'REPAIR');

INSERT INTO public.approval_config (doc_type, step_no, step_name, approver_role_id, min_amount, max_amount, is_active)
SELECT 'REPAIR', step_no, step_name, approver_role_id, min_amount, max_amount, is_active
FROM public.approval_config
WHERE doc_type = 'PR'
  AND NOT EXISTS (SELECT 1 FROM public.approval_config WHERE doc_type = 'REPAIR');

-- notifications: the approver gets "waiting for you", the requester gets the decision
-- (fn_notify_approval_request ignores unknown doc types; the bell row is cleared by the doc-type agnostic
-- fn_clear_approval_notification from 054).
CREATE OR REPLACE FUNCTION public.fn_notify_repair_approval() RETURNS trigger AS $$
BEGIN
    IF NEW.doc_type <> 'REPAIR' THEN
        RETURN NEW;
    END IF;
    IF NEW.status = 'PENDING' AND NEW.assigned_to IS NOT NULL
       AND (TG_OP = 'INSERT' OR OLD.status IS DISTINCT FROM 'PENDING' OR OLD.assigned_to IS DISTINCT FROM NEW.assigned_to) THEN
        PERFORM public.fn_push_notification(NEW.assigned_to, 'APPROVAL_REQUEST', 'มีเอกสารรออนุมัติ',
            'ใบแจ้งซ่อม ' || NEW.doc_no || ' รอคุณอนุมัติ',
            NEW.doc_type, NEW.doc_id, NEW.doc_no, '/repair/requests/' || NEW.doc_id);
    END IF;
    IF TG_OP = 'UPDATE' AND NEW.status IN ('APPROVED', 'REJECTED') AND OLD.status IS DISTINCT FROM NEW.status THEN
        PERFORM public.fn_push_notification(NEW.requested_by, NEW.status,
            CASE NEW.status WHEN 'APPROVED' THEN 'เอกสารของคุณได้รับการอนุมัติ' ELSE 'เอกสารของคุณไม่ได้รับการอนุมัติ' END,
            'ใบแจ้งซ่อม ' || NEW.doc_no
                || CASE NEW.status WHEN 'APPROVED' THEN ' ได้รับการอนุมัติแล้ว' ELSE ' ไม่ได้รับการอนุมัติ' END,
            NEW.doc_type, NEW.doc_id, NEW.doc_no, '/repair/requests/' || NEW.doc_id);
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS trg_notify_repair_approval ON public.approval_request;
CREATE TRIGGER trg_notify_repair_approval
    AFTER INSERT OR UPDATE OF status, assigned_to ON public.approval_request
    FOR EACH ROW EXECUTE FUNCTION public.fn_notify_repair_approval();

COMMIT;
