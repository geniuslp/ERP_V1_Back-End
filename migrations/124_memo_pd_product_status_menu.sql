-- 124: menu "Product Status" (6th item under Memo). Read permission is copied from 2.2 ตรวจสอบสถานะ (Production),
-- MENU_MEMO_PD_LIST (role / department / user), filling in only what is missing. Idempotent.
BEGIN;
INSERT INTO public.menus (parent_id, menu_code, menu_name, menu_path, sort_order, is_active)
SELECT p.id, 'MENU_MEMO_PD_STATUS', 'Product Status', '/memo-pd/product-status', 6, true
FROM public.menus p
WHERE p.menu_code = 'MENU_MEMO' AND NOT EXISTS (SELECT 1 FROM public.menus WHERE menu_code = 'MENU_MEMO_PD_STATUS');

INSERT INTO public.role_menu_permissions (role_id, menu_id, can_read, can_write, can_update, can_delete)
SELECT x.role_id, d.id, x.can_read, false, false, false
FROM public.role_menu_permissions x
JOIN public.menus s ON s.id = x.menu_id AND s.menu_code = 'MENU_MEMO_PD_LIST'
JOIN public.menus d ON d.menu_code = 'MENU_MEMO_PD_STATUS'
WHERE NOT EXISTS (SELECT 1 FROM public.role_menu_permissions e WHERE e.role_id = x.role_id AND e.menu_id = d.id);

INSERT INTO public.dept_menu_permissions (dept_code, menu_id, can_read, can_write, can_update, can_delete)
SELECT x.dept_code, d.id, x.can_read, false, false, false
FROM public.dept_menu_permissions x
JOIN public.menus s ON s.id = x.menu_id AND s.menu_code = 'MENU_MEMO_PD_LIST'
JOIN public.menus d ON d.menu_code = 'MENU_MEMO_PD_STATUS'
WHERE NOT EXISTS (SELECT 1 FROM public.dept_menu_permissions e WHERE e.dept_code = x.dept_code AND e.menu_id = d.id);

INSERT INTO public.user_menu_permissions (user_id, menu_id, can_read, can_write, can_update, can_delete)
SELECT x.user_id, d.id, x.can_read, false, false, false
FROM public.user_menu_permissions x
JOIN public.menus s ON s.id = x.menu_id AND s.menu_code = 'MENU_MEMO_PD_LIST'
JOIN public.menus d ON d.menu_code = 'MENU_MEMO_PD_STATUS'
WHERE NOT EXISTS (SELECT 1 FROM public.user_menu_permissions e WHERE e.user_id = x.user_id AND e.menu_id = d.id);
COMMIT;
