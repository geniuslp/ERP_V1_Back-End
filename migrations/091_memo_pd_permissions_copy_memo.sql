-- 091: Memo PD menus get the same permissions as their Memo counterparts (role / department / user level).
--   MENU_MEMO_CREATE   -> MENU_MEMO_PD_CREATE
--   MENU_MEMO_LIST     -> MENU_MEMO_PD_LIST
--   MENU_MEMO_APPROVAL -> MENU_MEMO_PD_APPROVAL
-- Only fills in what is missing (never overwrites a row that already exists, e.g. ADMIN_CENTER from 084).
-- Afterwards fine-tune in the Permission Matrix page (/admin/permission-matrix).
BEGIN;

CREATE TEMP TABLE _memo_pd_menu_map (src_code text, dst_code text) ON COMMIT DROP;
INSERT INTO _memo_pd_menu_map VALUES
    ('MENU_MEMO_CREATE',   'MENU_MEMO_PD_CREATE'),
    ('MENU_MEMO_LIST',     'MENU_MEMO_PD_LIST'),
    ('MENU_MEMO_APPROVAL', 'MENU_MEMO_PD_APPROVAL');

INSERT INTO public.role_menu_permissions (role_id, menu_id, can_read, can_write, can_update, can_delete)
SELECT p.role_id, d.id, p.can_read, p.can_write, p.can_update, p.can_delete
FROM _memo_pd_menu_map x
JOIN public.menus s ON s.menu_code = x.src_code
JOIN public.menus d ON d.menu_code = x.dst_code
JOIN public.role_menu_permissions p ON p.menu_id = s.id
WHERE NOT EXISTS (SELECT 1 FROM public.role_menu_permissions e WHERE e.role_id = p.role_id AND e.menu_id = d.id);

INSERT INTO public.dept_menu_permissions (dept_code, menu_id, can_read, can_write, can_update, can_delete)
SELECT p.dept_code, d.id, p.can_read, p.can_write, p.can_update, p.can_delete
FROM _memo_pd_menu_map x
JOIN public.menus s ON s.menu_code = x.src_code
JOIN public.menus d ON d.menu_code = x.dst_code
JOIN public.dept_menu_permissions p ON p.menu_id = s.id
WHERE NOT EXISTS (SELECT 1 FROM public.dept_menu_permissions e WHERE e.dept_code = p.dept_code AND e.menu_id = d.id);

INSERT INTO public.user_menu_permissions (user_id, menu_id, can_read, can_write, can_update, can_delete)
SELECT p.user_id, d.id, p.can_read, p.can_write, p.can_update, p.can_delete
FROM _memo_pd_menu_map x
JOIN public.menus s ON s.menu_code = x.src_code
JOIN public.menus d ON d.menu_code = x.dst_code
JOIN public.user_menu_permissions p ON p.menu_id = s.id
WHERE NOT EXISTS (SELECT 1 FROM public.user_menu_permissions e WHERE e.user_id = p.user_id AND e.menu_id = d.id);

COMMIT;
