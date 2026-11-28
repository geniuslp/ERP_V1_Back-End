-- 067: OF menu — "4. สร้างใบเบิกเงินสดย่อย" becomes a group "4. ใบเบิกเงินสดย่อย" with two pages:
--   4.1 สร้างใบเบิกเงินสดย่อย      (the existing MENU_PETTY_CASH_CREATE, moved under the group, path unchanged)
--   4.2 สร้างใบปะหน้าเงินสดย่อย   (new MENU_PETTY_CASH_ADVANCE_CREATE — page not built yet, the menu shows it
--                                    greyed out "ยังไม่เปิดใช้งาน" until it is)
-- The numbers are added by the frontend (topNavData.ts numberLeaves). The new page gets the same permissions
-- as MENU_PETTY_CASH_CREATE (role / user / department). Safe to re-run.
BEGIN;

-- 1. the group, in the slot the create page had (sort 4 under MENU_PR)
INSERT INTO public.menus (parent_id, menu_code, menu_name, menu_path, icon_name, sort_order, is_active)
SELECT p.id, 'MENU_PETTY_CASH_GROUP', 'ใบเบิกเงินสดย่อย', NULL, NULL, 4, true
FROM public.menus p
WHERE p.menu_code = 'MENU_PR'
  AND NOT EXISTS (SELECT 1 FROM public.menus x WHERE x.menu_code = 'MENU_PETTY_CASH_GROUP');

-- 2. 4.1 = the existing create page, moved under the group
UPDATE public.menus m
SET parent_id = g.id, sort_order = 1, updated_at = now()
FROM public.menus g
WHERE g.menu_code = 'MENU_PETTY_CASH_GROUP' AND m.menu_code = 'MENU_PETTY_CASH_CREATE';

-- 3. 4.2 = new page
INSERT INTO public.menus (parent_id, menu_code, menu_name, menu_path, icon_name, sort_order, is_active)
SELECT g.id, 'MENU_PETTY_CASH_ADVANCE_CREATE', 'สร้างใบปะหน้าเงินสดย่อย', '/petty-cash/cover', NULL, 2, true
FROM public.menus g
WHERE g.menu_code = 'MENU_PETTY_CASH_GROUP'
  AND NOT EXISTS (SELECT 1 FROM public.menus x WHERE x.menu_code = 'MENU_PETTY_CASH_ADVANCE_CREATE');

-- 4. 4.2 gets the same permissions as 4.1
INSERT INTO public.role_menu_permissions (role_id, menu_id, can_read, can_write, can_update, can_delete, created_at, updated_at)
SELECT r.role_id, n.id, r.can_read, r.can_write, r.can_update, r.can_delete, now(), now()
FROM public.role_menu_permissions r
JOIN public.menus o ON o.id = r.menu_id AND o.menu_code = 'MENU_PETTY_CASH_CREATE'
JOIN public.menus n ON n.menu_code = 'MENU_PETTY_CASH_ADVANCE_CREATE'
ON CONFLICT (role_id, menu_id) DO NOTHING;

INSERT INTO public.user_menu_permissions (user_id, menu_id, can_read, can_write, can_update, can_delete, created_at, updated_at)
SELECT u.user_id, n.id, u.can_read, u.can_write, u.can_update, u.can_delete, now(), now()
FROM public.user_menu_permissions u
JOIN public.menus o ON o.id = u.menu_id AND o.menu_code = 'MENU_PETTY_CASH_CREATE'
JOIN public.menus n ON n.menu_code = 'MENU_PETTY_CASH_ADVANCE_CREATE'
ON CONFLICT (user_id, menu_id) DO NOTHING;

INSERT INTO public.dept_menu_permissions (dept_code, menu_id, can_read, can_write, can_update, can_delete, created_at, updated_at)
SELECT d.dept_code, n.id, d.can_read, d.can_write, d.can_update, d.can_delete, now(), now()
FROM public.dept_menu_permissions d
JOIN public.menus o ON o.id = d.menu_id AND o.menu_code = 'MENU_PETTY_CASH_CREATE'
JOIN public.menus n ON n.menu_code = 'MENU_PETTY_CASH_ADVANCE_CREATE'
ON CONFLICT (dept_code, menu_id) DO NOTHING;

INSERT INTO public.role_menus (role_id, menu_id, created_at)
SELECT r.role_id, n.id, now()
FROM public.role_menus r
JOIN public.menus o ON o.id = r.menu_id AND o.menu_code = 'MENU_PETTY_CASH_CREATE'
JOIN public.menus n ON n.menu_code = 'MENU_PETTY_CASH_ADVANCE_CREATE'
WHERE NOT EXISTS (SELECT 1 FROM public.role_menus x WHERE x.role_id = r.role_id AND x.menu_id = n.id);

-- 5. distinct sort numbers under MENU_PR (อนุมัติใบขอซื้อ and the group both had 4, so their order flipped):
--    สร้างใบขอซื้อ 1, (ตรวจสอบสถานะ 2, hidden), ประวัติ 3, อนุมัติใบขอซื้อ 4, ใบเบิกเงินสดย่อย 5,
--    รายการเบิกเงินสดย่อย 6, อนุมัติเบิกเงินสดย่อย 7, รายงาน OF 8
UPDATE public.menus m
SET sort_order = v.sort_order, updated_at = now()
FROM (VALUES
    ('MENU_PR_APPROVAL', 4), ('MENU_PETTY_CASH_GROUP', 5), ('MENU_PETTY_CASH_LIST', 6),
    ('MENU_PETTY_CASH_APPROVAL', 7), ('MENU_OF_REPORT', 8)
) AS v(menu_code, sort_order)
WHERE m.menu_code = v.menu_code AND m.sort_order IS DISTINCT FROM v.sort_order;

COMMIT;

-- 4.2: name + path (an earlier draft of this file inserted it as "สร้างใบเบิกหน้าเงินสดย่อย" at /petty-cash/advance/create).
UPDATE public.menus SET menu_name = 'สร้างใบปะหน้าเงินสดย่อย', updated_at = now()
WHERE menu_code = 'MENU_PETTY_CASH_ADVANCE_CREATE' AND menu_name <> 'สร้างใบปะหน้าเงินสดย่อย';
UPDATE public.menus SET menu_path = '/petty-cash/cover', updated_at = now()
WHERE menu_code = 'MENU_PETTY_CASH_ADVANCE_CREATE' AND menu_path IS DISTINCT FROM '/petty-cash/cover';
