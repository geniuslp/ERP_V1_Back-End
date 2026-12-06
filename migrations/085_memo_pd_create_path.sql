-- 085: 1.2 สร้างใบบันทึก (Production) now has a (draft, UI-only) page: set its path. Permissions stay ADMIN_CENTER only (from 084).
UPDATE public.menus SET menu_path = '/memo-pd/create', updated_at = now()
WHERE menu_code = 'MENU_MEMO_PD_CREATE' AND menu_path IS DISTINCT FROM '/memo-pd/create';
