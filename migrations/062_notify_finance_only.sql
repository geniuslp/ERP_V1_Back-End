-- 062: "รอจ่ายเงิน" (FINANCE_PAYABLE) notifications go to the Finance team only.
-- Before: every user who could read MENU_FINANCE_PAYMENTS got it (through a user override, a role or a department
-- grant), so whole departments with that menu enabled (and admins) were notified for every approved PO / WO / petty cash.
-- Now the recipient must ALSO belong to Finance: users.dept_code = 'FN', or hold a role whose roles.dept_code = 'FN'
-- (the *_FINANCE roles). The menu-permission check is kept, so a Finance user without access to the page still gets nothing.
-- Only the FINANCE_PAYABLE branch changes; everything else is identical to 053. Idempotent (CREATE OR REPLACE).
-- Dev: run through cmd/migrate. UAT/prod: run this file manually.

CREATE OR REPLACE FUNCTION public.fn_notify_approval_request() RETURNS trigger AS $$
DECLARE
    v_label     text;
    v_open      text;   -- link for the approver (opens the page with approve / reject buttons)
    v_view      text;   -- link for everyone else (plain detail page)
    v_fin_type  text;
    r           record;
BEGIN
    v_label := CASE NEW.doc_type
        WHEN 'PR'         THEN 'ใบขอซื้อ (PR)'
        WHEN 'PO'         THEN 'ใบสั่งซื้อ (PO)'
        WHEN 'MEMO'       THEN 'ใบบันทึกขอซื้อ (Memo)'
        WHEN 'WO'         THEN 'ใบสั่งจ้าง (WO)'
        WHEN 'PETTY_CASH' THEN 'ใบเบิกเงินสดย่อย'
        ELSE NULL END;
    IF v_label IS NULL THEN
        RETURN NEW;   -- other doc types are not part of the bell
    END IF;

    v_open := CASE NEW.doc_type
        WHEN 'PR'         THEN '/pr/' || NEW.doc_id || '?for_approval=true'
        WHEN 'PO'         THEN '/po/approval/' || NEW.doc_id || '?for_approval=true'
        WHEN 'MEMO'       THEN '/memo/' || NEW.doc_id || '/approval-detail'
        WHEN 'WO'         THEN '/work-order/' || NEW.doc_id || '?for_approval=true'
        WHEN 'PETTY_CASH' THEN '/petty-cash/' || NEW.doc_id END;
    v_view := CASE NEW.doc_type
        WHEN 'PR'         THEN '/pr/' || NEW.doc_id
        WHEN 'PO'         THEN '/po/approval/' || NEW.doc_id
        WHEN 'MEMO'       THEN '/memo/' || NEW.doc_id
        WHEN 'WO'         THEN '/work-order/' || NEW.doc_id
        WHEN 'PETTY_CASH' THEN '/petty-cash/' || NEW.doc_id END;

    -- 1) a document is waiting for the assigned approver (first request, re-sent, or re-assigned)
    IF NEW.status = 'PENDING' AND NEW.assigned_to IS NOT NULL
       AND (TG_OP = 'INSERT' OR OLD.status IS DISTINCT FROM 'PENDING' OR OLD.assigned_to IS DISTINCT FROM NEW.assigned_to) THEN
        PERFORM public.fn_push_notification(NEW.assigned_to, 'APPROVAL_REQUEST', 'มีเอกสารรออนุมัติ',
            v_label || ' ' || NEW.doc_no || ' รอคุณอนุมัติ',
            NEW.doc_type, NEW.doc_id, NEW.doc_no, v_open);
    END IF;

    -- 2) the decision, to whoever sent the document
    IF TG_OP = 'UPDATE' AND NEW.status IN ('APPROVED', 'REJECTED') AND OLD.status IS DISTINCT FROM NEW.status THEN
        PERFORM public.fn_push_notification(NEW.requested_by, NEW.status,
            CASE NEW.status WHEN 'APPROVED' THEN 'เอกสารของคุณได้รับการอนุมัติ' ELSE 'เอกสารของคุณไม่ได้รับการอนุมัติ' END,
            v_label || ' ' || NEW.doc_no || CASE NEW.status WHEN 'APPROVED' THEN ' ได้รับการอนุมัติแล้ว' ELSE ' ไม่ได้รับการอนุมัติ' END,
            NEW.doc_type, NEW.doc_id, NEW.doc_no, v_view);

        -- 3) approved PO / WO / petty cash -> ready for the Finance team to pay (Finance users only)
        IF NEW.status = 'APPROVED' AND NEW.doc_type IN ('PO', 'WO', 'PETTY_CASH') THEN
            v_fin_type := CASE NEW.doc_type WHEN 'PETTY_CASH' THEN 'PC' ELSE NEW.doc_type END;
            FOR r IN
                SELECT u.id
                  FROM public.users u
                  JOIN public.menus m ON m.menu_code = 'MENU_FINANCE_PAYMENTS'
                 WHERE u.is_active = true
                   AND (
                         u.dept_code = 'FN'
                         OR EXISTS (SELECT 1 FROM public.user_roles ur
                                      JOIN public.roles ro ON ro.id = ur.role_id
                                     WHERE ur.user_id = u.id AND ro.dept_code = 'FN')
                       )
                   AND COALESCE(
                         (SELECT up.can_read FROM public.user_menu_permissions up
                           WHERE up.user_id = u.id AND up.menu_id = m.id),
                         COALESCE((SELECT bool_or(rp.can_read) FROM public.user_roles ur
                                     JOIN public.role_menu_permissions rp ON rp.role_id = ur.role_id AND rp.menu_id = m.id
                                    WHERE ur.user_id = u.id), false)
                         OR COALESCE((SELECT dp.can_read FROM public.dept_menu_permissions dp
                                       WHERE dp.dept_code = u.dept_code AND dp.menu_id = m.id), false)
                       )
            LOOP
                PERFORM public.fn_push_notification(r.id, 'FINANCE_PAYABLE', 'มีรายการรอจ่ายเงิน',
                    v_label || ' ' || NEW.doc_no || ' อนุมัติแล้ว พร้อมบันทึกการจ่ายเงิน',
                    NEW.doc_type, NEW.doc_id, NEW.doc_no,
                    '/finance/payments/' || v_fin_type || '/' || NEW.doc_id);
            END LOOP;
        END IF;
    END IF;

    RETURN NEW;
END;
$$ LANGUAGE plpgsql;
