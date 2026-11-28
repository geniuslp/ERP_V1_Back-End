-- 070: ERP issue — the admin side gets its own page under Administration.
--   MENU_ERP_ISSUE_ADMIN "จัดการใบแจ้งปัญหา ERP" -> /admin/erp-issues (child of MENU_ADMIN)
--     read   = open the admin page, see every ticket
--     update = change status / reply / attach files, and receive the "new ticket" notification
--   MENU_ERP_ISSUE (How To use) is now the reporter side only: read = own tickets, write = create.
--   Its update/delete flags are cleared so the Permission Matrix no longer suggests they mean "admin".
-- Who gets the admin menu: everyone who had update on MENU_ERP_ISSUE (role / user / department layers),
-- i.e. ADMIN_CENTER from 068. Needs 068. Idempotent. Dev: run through cmd/migrate. UAT/prod: run manually BEFORE the matching API.

BEGIN;

INSERT INTO public.menus (parent_id, menu_code, menu_name, menu_path, icon_name, sort_order, is_active)
SELECT p.id, 'MENU_ERP_ISSUE_ADMIN', 'จัดการใบแจ้งปัญหา ERP', '/admin/erp-issues', NULL,
       COALESCE((SELECT MAX(c.sort_order) FROM public.menus c WHERE c.parent_id = p.id), 0) + 1, true
FROM public.menus p
WHERE p.menu_code = 'MENU_ADMIN'
  AND NOT EXISTS (SELECT 1 FROM public.menus x WHERE x.menu_code = 'MENU_ERP_ISSUE_ADMIN');

-- carry the old "admin" holders over (update on MENU_ERP_ISSUE -> full rights on the admin menu)
INSERT INTO public.role_menu_permissions (role_id, menu_id, can_read, can_write, can_update, can_delete)
SELECT r.role_id, n.id, true, true, true, true
FROM public.role_menu_permissions r
JOIN public.menus o ON o.id = r.menu_id AND o.menu_code = 'MENU_ERP_ISSUE'
JOIN public.menus n ON n.menu_code = 'MENU_ERP_ISSUE_ADMIN'
WHERE r.can_update
ON CONFLICT (role_id, menu_id) DO NOTHING;

INSERT INTO public.user_menu_permissions (user_id, menu_id, can_read, can_write, can_update, can_delete)
SELECT u.user_id, n.id, true, true, true, true
FROM public.user_menu_permissions u
JOIN public.menus o ON o.id = u.menu_id AND o.menu_code = 'MENU_ERP_ISSUE'
JOIN public.menus n ON n.menu_code = 'MENU_ERP_ISSUE_ADMIN'
WHERE u.can_update
ON CONFLICT (user_id, menu_id) DO NOTHING;

INSERT INTO public.dept_menu_permissions (dept_code, menu_id, can_read, can_write, can_update, can_delete)
SELECT d.dept_code, n.id, true, true, true, true
FROM public.dept_menu_permissions d
JOIN public.menus o ON o.id = d.menu_id AND o.menu_code = 'MENU_ERP_ISSUE'
JOIN public.menus n ON n.menu_code = 'MENU_ERP_ISSUE_ADMIN'
WHERE d.can_update
ON CONFLICT (dept_code, menu_id) DO NOTHING;

-- reporter menu: update/delete no longer mean anything
UPDATE public.role_menu_permissions SET can_update = false, can_delete = false
WHERE menu_id = (SELECT id FROM public.menus WHERE menu_code = 'MENU_ERP_ISSUE') AND (can_update OR can_delete);
UPDATE public.user_menu_permissions SET can_update = false, can_delete = false
WHERE menu_id = (SELECT id FROM public.menus WHERE menu_code = 'MENU_ERP_ISSUE') AND (can_update OR can_delete);
UPDATE public.dept_menu_permissions SET can_update = false, can_delete = false
WHERE menu_id = (SELECT id FROM public.menus WHERE menu_code = 'MENU_ERP_ISSUE') AND (can_update OR can_delete);

-- "new ticket" notification: admins = update on MENU_ERP_ISSUE_ADMIN; the link opens the admin page
CREATE OR REPLACE FUNCTION public.fn_notify_erp_issue() RETURNS trigger AS $$
DECLARE
    r record;
BEGIN
    IF NEW.status = 'PENDING' AND (TG_OP = 'INSERT' OR OLD.status IS DISTINCT FROM 'PENDING') THEN
        FOR r IN
            SELECT u.id
              FROM public.users u
              JOIN public.menus m ON m.menu_code = 'MENU_ERP_ISSUE_ADMIN'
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
                'ERP_ISSUE', NEW.id, NEW.issue_no, '/admin/erp-issues/' || NEW.id);
        END LOOP;
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

COMMIT;
