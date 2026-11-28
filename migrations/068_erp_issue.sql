-- 068: ใบแจ้งปัญหาการใช้งาน ERP (ERP issue / feedback ticket), under "How To use".
--
-- Menu MENU_ERP_ISSUE "ใบแจ้งปัญหาการใช้งาน ERP" -> /howto/issues (child of MENU_HOWTO):
--   read  = open the page and see your own tickets      write = create a ticket
--   update = ADMIN: see every ticket, change its status/reply, and receive the "new ticket" notification
--   (all roles get read+write; ADMIN_CENTER also gets update+delete — change it in the Permission Matrix)
--
-- Flow:
--   issue_type <> NEW_MODULE : created as PENDING                       -> admins notified at once
--   issue_type =  NEW_MODULE : created as PENDING_APPROVAL (approver chosen from GET /master/eligible-approvers
--                              ?doc_type=ERP_ISSUE, roles from the Approval Matrix) -> approved = PENDING (admins notified)
--                              | REJECTED. Approve/reject go through the generic PUT /approval/ERP_ISSUE/:id/approve|reject.
--   admin then moves PENDING -> IN_PROGRESS -> RESOLVED | CLOSED (CLOSED also = "won't do").
-- Reporter, report date and menu are fixed at creation (never updated).
-- Idempotent. Dev: run through cmd/migrate. UAT/prod: run this file manually BEFORE deploying the matching API.

BEGIN;

CREATE TABLE IF NOT EXISTS public.erp_issue_number_counter (
    year_month character varying(6) NOT NULL PRIMARY KEY,
    last_seq   integer NOT NULL DEFAULT 0
);

CREATE TABLE IF NOT EXISTS public.erp_issue (
    id           bigserial PRIMARY KEY,
    issue_no     varchar(30)  NOT NULL UNIQUE,
    issue_type   varchar(20)  NOT NULL,
    menu_code    varchar(100) REFERENCES public.menus(menu_code) ON UPDATE CASCADE ON DELETE SET NULL,
    module_name  varchar(200),                      -- NEW_MODULE only: the module being asked for
    title        varchar(200) NOT NULL,
    detail       text         NOT NULL,
    status       varchar(30)  NOT NULL DEFAULT 'PENDING',
    reported_by  bigint       NOT NULL REFERENCES public.users(id),
    reported_at  timestamp    NOT NULL DEFAULT now(),
    approver_id  bigint REFERENCES public.users(id),  -- NEW_MODULE only
    admin_remark text,
    handled_by   bigint REFERENCES public.users(id),
    handled_at   timestamp,
    updated_at   timestamp    NOT NULL DEFAULT now(),
    CONSTRAINT erp_issue_type_check   CHECK (issue_type IN ('BUG','USAGE','IMPROVE','NEW_MODULE')),
    CONSTRAINT erp_issue_status_check CHECK (status IN
        ('PENDING_APPROVAL','REJECTED','PENDING','IN_PROGRESS','RESOLVED','CLOSED')),
    CONSTRAINT erp_issue_menu_or_module CHECK (
        (issue_type =  'NEW_MODULE' AND module_name IS NOT NULL AND approver_id IS NOT NULL)
     OR (issue_type <> 'NEW_MODULE' AND menu_code IS NOT NULL))
);
CREATE INDEX IF NOT EXISTS idx_erp_issue_reported_by ON public.erp_issue (reported_by, reported_at DESC);
CREATE INDEX IF NOT EXISTS idx_erp_issue_status ON public.erp_issue (status, reported_at DESC);

-- same shape as po_status_log / pr_status_log (required by the generic approval engine)
CREATE TABLE IF NOT EXISTS public.erp_issue_status_log (
    id          bigserial PRIMARY KEY,
    issue_id    bigint      NOT NULL REFERENCES public.erp_issue(id) ON DELETE CASCADE,
    from_status varchar(30),
    to_status   varchar(30) NOT NULL,
    changed_by  bigint REFERENCES public.users(id),
    changed_at  timestamp   NOT NULL DEFAULT now(),
    remarks     text
);
CREATE INDEX IF NOT EXISTS idx_erp_issue_status_log_issue ON public.erp_issue_status_log (issue_id, changed_at);

CREATE TABLE IF NOT EXISTS public.erp_issue_attachment (
    id          bigserial PRIMARY KEY,
    issue_id    bigint       NOT NULL REFERENCES public.erp_issue(id) ON DELETE CASCADE,
    file_name   varchar(255) NOT NULL,
    file_path   text         NOT NULL,
    file_size   bigint,
    file_type   varchar(100),
    uploaded_by bigint REFERENCES public.users(id),
    uploaded_at timestamp    NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_erp_issue_attachment_issue ON public.erp_issue_attachment (issue_id);

-- menu (child of How To use, after the two video pages)
INSERT INTO public.menus (parent_id, menu_code, menu_name, menu_path, icon_name, sort_order, is_active)
SELECT p.id, 'MENU_ERP_ISSUE', 'ใบแจ้งปัญหาการใช้งาน ERP', '/howto/issues', NULL, 3, true
FROM public.menus p
WHERE p.menu_code = 'MENU_HOWTO'
  AND NOT EXISTS (SELECT 1 FROM public.menus x WHERE x.menu_code = 'MENU_ERP_ISSUE');

INSERT INTO public.role_menu_permissions (role_id, menu_id, can_read, can_write, can_update, can_delete)
SELECT r.id, m.id, true, true, r.role_code = 'ADMIN_CENTER', r.role_code = 'ADMIN_CENTER'
FROM public.roles r
JOIN public.menus m ON m.menu_code = 'MENU_ERP_ISSUE'
WHERE NOT EXISTS (SELECT 1 FROM public.role_menu_permissions x WHERE x.role_id = r.id AND x.menu_id = m.id);

-- generic approval registration (also shows ERP_ISSUE in the Approval Matrix page).
-- approved_value = PENDING: an approved new-module request enters the normal admin queue.
INSERT INTO public.approval_doc_types
    (doc_type, doc_label, is_active, table_name, id_column, status_column, approved_value, rejected_value,
     status_log_table, status_log_fk_column)
SELECT 'ERP_ISSUE', 'ใบแจ้งปัญหา ERP (ขอ Module ใหม่)', true, 'erp_issue', 'id', 'status', 'PENDING', 'REJECTED',
       'erp_issue_status_log', 'issue_id'
WHERE NOT EXISTS (SELECT 1 FROM public.approval_doc_types WHERE doc_type = 'ERP_ISSUE');

-- approver roles = a copy of PR's roles (edit later in the Approval Matrix)
INSERT INTO public.approval_config (doc_type, step_no, step_name, approver_role_id, min_amount, max_amount, is_active)
SELECT 'ERP_ISSUE', step_no, step_name, approver_role_id, min_amount, max_amount, is_active
FROM public.approval_config
WHERE doc_type = 'PR'
  AND NOT EXISTS (SELECT 1 FROM public.approval_config WHERE doc_type = 'ERP_ISSUE');

-- ── notifications ──────────────────────────────────────────────────────────────────────────────
-- (a) admins (update on MENU_ERP_ISSUE, same 4-layer precedence as the API) when a ticket reaches PENDING:
--     straight at creation, or when a new-module request is approved.
CREATE OR REPLACE FUNCTION public.fn_notify_erp_issue() RETURNS trigger AS $$
DECLARE
    r record;
BEGIN
    IF NEW.status = 'PENDING' AND (TG_OP = 'INSERT' OR OLD.status IS DISTINCT FROM 'PENDING') THEN
        FOR r IN
            SELECT u.id
              FROM public.users u
              JOIN public.menus m ON m.menu_code = 'MENU_ERP_ISSUE'
             WHERE u.is_active = true
               AND COALESCE(
                     (SELECT up.can_update FROM public.user_menu_permissions up
                       WHERE up.user_id = u.id AND up.menu_id = m.id),
                     (SELECT bool_or(rp.can_update) FROM public.user_roles ur
                        JOIN public.role_menu_permissions rp ON rp.role_id = ur.role_id AND rp.menu_id = m.id
                       WHERE ur.user_id = u.id),
                     (SELECT dp.can_update FROM public.dept_menu_permissions dp
                       WHERE dp.dept_code = u.dept_code AND dp.menu_id = m.id),
                     false)
        LOOP
            PERFORM public.fn_push_notification(r.id, 'ERP_ISSUE', 'มีใบแจ้งปัญหาการใช้งาน ERP ใหม่',
                'ใบแจ้งปัญหา ' || NEW.issue_no || ' : ' || NEW.title,
                'ERP_ISSUE', NEW.id, NEW.issue_no, '/howto/issues/' || NEW.id);
        END LOOP;
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS trg_notify_erp_issue ON public.erp_issue;
CREATE TRIGGER trg_notify_erp_issue
    AFTER INSERT OR UPDATE OF status ON public.erp_issue
    FOR EACH ROW EXECUTE FUNCTION public.fn_notify_erp_issue();

-- (b) approval side for ERP_ISSUE (fn_notify_approval_request ignores unknown doc types, so it is left untouched):
--     the approver gets "waiting for you", the reporter gets the decision. The APPROVAL_REQUEST row is removed
--     by the existing fn_clear_approval_notification (054), which is doc-type agnostic.
CREATE OR REPLACE FUNCTION public.fn_notify_erp_issue_approval() RETURNS trigger AS $$
BEGIN
    IF NEW.doc_type <> 'ERP_ISSUE' THEN
        RETURN NEW;
    END IF;
    IF NEW.status = 'PENDING' AND NEW.assigned_to IS NOT NULL
       AND (TG_OP = 'INSERT' OR OLD.status IS DISTINCT FROM 'PENDING' OR OLD.assigned_to IS DISTINCT FROM NEW.assigned_to) THEN
        PERFORM public.fn_push_notification(NEW.assigned_to, 'APPROVAL_REQUEST', 'มีเอกสารรออนุมัติ',
            'ใบแจ้งปัญหา ERP (ขอ Module ใหม่) ' || NEW.doc_no || ' รอคุณอนุมัติ',
            NEW.doc_type, NEW.doc_id, NEW.doc_no, '/howto/issues/' || NEW.doc_id || '?for_approval=true');
    END IF;
    IF TG_OP = 'UPDATE' AND NEW.status IN ('APPROVED', 'REJECTED') AND OLD.status IS DISTINCT FROM NEW.status THEN
        PERFORM public.fn_push_notification(NEW.requested_by, NEW.status,
            CASE NEW.status WHEN 'APPROVED' THEN 'เอกสารของคุณได้รับการอนุมัติ' ELSE 'เอกสารของคุณไม่ได้รับการอนุมัติ' END,
            'ใบแจ้งปัญหา ERP (ขอ Module ใหม่) ' || NEW.doc_no
                || CASE NEW.status WHEN 'APPROVED' THEN ' ได้รับการอนุมัติแล้ว' ELSE ' ไม่ได้รับการอนุมัติ' END,
            NEW.doc_type, NEW.doc_id, NEW.doc_no, '/howto/issues/' || NEW.doc_id);
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS trg_notify_erp_issue_approval ON public.approval_request;
CREATE TRIGGER trg_notify_erp_issue_approval
    AFTER INSERT OR UPDATE OF status, assigned_to ON public.approval_request
    FOR EACH ROW EXECUTE FUNCTION public.fn_notify_erp_issue_approval();

COMMIT;
