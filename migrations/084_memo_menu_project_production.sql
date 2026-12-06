-- 084: Memo menu (MENU_MEMO) — the three entries become three groups, each split into Project / Production:
--   1  สร้างใบบันทึก      1.1 (Project)    = the existing MENU_MEMO_CREATE   (moved, same menu id -> permissions + route guard unchanged)
--                         1.2 (Production) = new MENU_MEMO_PD_CREATE         (page not built yet: path NULL, shown greyed out)
--   2  ตรวจสอบสถานะ       2.1 (Project)    = the existing MENU_MEMO_LIST
--                         2.2 (Production) = new MENU_MEMO_PD_LIST
--   3  อนุมัติใบบันทึก     3.1 (Project)    = the existing MENU_MEMO_APPROVAL
--                         3.2 (Production) = new MENU_MEMO_PD_APPROVAL
-- Sort order under MENU_MEMO: 1, 2, 3 = the groups, 4 = รายงาน MEMO (072), 5 = เอกสารแจ้งซ่อม (076) — unchanged.
-- The numbers (1., 1.1 ...) are added by the frontend (topNavData.ts numberLeaves; the three groups are in FLYOUT_GROUP_CODES).
-- Permissions: the moved entries keep theirs; the 3 new Production entries get ADMIN_CENTER only (grant others in the
-- permission matrix once the pages exist). Idempotent.
BEGIN;

-- 1. groups
INSERT INTO public.menus (parent_id, menu_code, menu_name, menu_path, icon_name, sort_order, is_active)
SELECT p.id, v.menu_code, v.menu_name, NULL, NULL, v.sort_order, true
FROM public.menus p
CROSS JOIN (VALUES
    ('MENU_MEMO_CREATE_GROUP',   'สร้างใบบันทึก',     1),
    ('MENU_MEMO_STATUS_GROUP',   'ตรวจสอบสถานะ',      2),
    ('MENU_MEMO_APPROVAL_GROUP', 'อนุมัติใบบันทึก',    3)
) AS v(menu_code, menu_name, sort_order)
WHERE p.menu_code = 'MENU_MEMO'
  AND NOT EXISTS (SELECT 1 FROM public.menus x WHERE x.menu_code = v.menu_code);

-- 2. the existing pages become x.1 (Project): moved under their group + renamed
UPDATE public.menus m
SET parent_id = g.id, sort_order = 1, menu_name = v.menu_name, updated_at = now()
FROM (VALUES
    ('MENU_MEMO_CREATE',   'MENU_MEMO_CREATE_GROUP',   'สร้างใบบันทึก (Project)'),
    ('MENU_MEMO_LIST',     'MENU_MEMO_STATUS_GROUP',   'ตรวจสอบสถานะ (Project)'),
    ('MENU_MEMO_APPROVAL', 'MENU_MEMO_APPROVAL_GROUP', 'อนุมัติใบบันทึก (Project)')
) AS v(menu_code, group_code, menu_name)
JOIN public.menus g ON g.menu_code = v.group_code
WHERE m.menu_code = v.menu_code;

-- 3. x.2 (Production): new entries, no page yet (menu_path NULL = "ยังไม่เปิดใช้งาน")
INSERT INTO public.menus (parent_id, menu_code, menu_name, menu_path, icon_name, sort_order, is_active)
SELECT g.id, v.menu_code, v.menu_name, NULL, NULL, 2, true
FROM (VALUES
    ('MENU_MEMO_PD_CREATE',   'MENU_MEMO_CREATE_GROUP',   'สร้างใบบันทึก (Production)'),
    ('MENU_MEMO_PD_LIST',     'MENU_MEMO_STATUS_GROUP',   'ตรวจสอบสถานะ (Production)'),
    ('MENU_MEMO_PD_APPROVAL', 'MENU_MEMO_APPROVAL_GROUP', 'อนุมัติใบบันทึก (Production)')
) AS v(menu_code, group_code, menu_name)
JOIN public.menus g ON g.menu_code = v.group_code
WHERE NOT EXISTS (SELECT 1 FROM public.menus x WHERE x.menu_code = v.menu_code);

-- 4. ADMIN_CENTER: full rights on the groups and the new entries
INSERT INTO public.role_menu_permissions (role_id, menu_id, can_read, can_write, can_update, can_delete)
SELECT r.id, m.id, true, true, true, true
FROM public.roles r
JOIN public.menus m ON m.menu_code IN ('MENU_MEMO_CREATE_GROUP', 'MENU_MEMO_STATUS_GROUP', 'MENU_MEMO_APPROVAL_GROUP',
                                       'MENU_MEMO_PD_CREATE', 'MENU_MEMO_PD_LIST', 'MENU_MEMO_PD_APPROVAL')
WHERE r.role_code = 'ADMIN_CENTER'
ON CONFLICT (role_id, menu_id) DO NOTHING;

COMMIT;
