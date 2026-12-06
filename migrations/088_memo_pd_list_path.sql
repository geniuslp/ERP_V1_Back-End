-- 088: 2.2 ตรวจสอบสถานะ (Production) now has a page: set its path. Permissions stay ADMIN_CENTER only (from 084).
UPDATE public.menus SET menu_path = '/memo-pd', updated_at = now()
WHERE menu_code = 'MENU_MEMO_PD_LIST' AND menu_path IS DISTINCT FROM '/memo-pd';
