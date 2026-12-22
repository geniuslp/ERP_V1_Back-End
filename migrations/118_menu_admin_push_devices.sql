-- 118: admin page "ตรวจสอบการแจ้งเตือนมือถือ" (/admin/push-devices, child of MENU_ADMIN).
--   read  = see who has a device subscribed for push notifications
--   write = send a test notification
-- Granted to ADMIN_CENTER; add others in the Permission Matrix. Idempotent. Needs 057.

BEGIN;

INSERT INTO public.menus (parent_id, menu_code, menu_name, menu_path, icon_name, sort_order, is_active)
SELECT p.id, 'MENU_ADMIN_PUSH_DEVICES', 'ตรวจสอบการแจ้งเตือนมือถือ', '/admin/push-devices', NULL,
       COALESCE((SELECT MAX(c.sort_order) FROM public.menus c WHERE c.parent_id = p.id), 0) + 1, true
FROM public.menus p
WHERE p.menu_code = 'MENU_ADMIN'
  AND NOT EXISTS (SELECT 1 FROM public.menus x WHERE x.menu_code = 'MENU_ADMIN_PUSH_DEVICES');

INSERT INTO public.role_menu_permissions (role_id, menu_id, can_read, can_write, can_update, can_delete)
SELECT r.id, m.id, true, true, false, false
FROM public.roles r
JOIN public.menus m ON m.menu_code = 'MENU_ADMIN_PUSH_DEVICES'
WHERE r.role_code = 'ADMIN_CENTER'
ON CONFLICT (role_id, menu_id) DO NOTHING;

COMMIT;
