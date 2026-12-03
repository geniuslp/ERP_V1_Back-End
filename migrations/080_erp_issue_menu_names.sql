-- 080: rename the two ERP issue menus.
--   MENU_ERP_ISSUE        (How To use)     "ใบแจ้งปัญหาการใช้งาน ERP" -> "แจ้งปัญหาการใช้งาน ERP"
--   MENU_ERP_ISSUE_ADMIN  (Administration) "จัดการใบแจ้งปัญหา ERP"     -> "ใบแจ้งปัญหา ERP"
-- Names only; codes, paths and permissions are untouched. Idempotent. Dev: run through cmd/migrate.
-- UAT/prod: run manually (the sidebar reads menu_name from this table).
BEGIN;

UPDATE public.menus SET menu_name = 'แจ้งปัญหาการใช้งาน ERP' WHERE menu_code = 'MENU_ERP_ISSUE';
UPDATE public.menus SET menu_name = 'ใบแจ้งปัญหา ERP'        WHERE menu_code = 'MENU_ERP_ISSUE_ADMIN';

COMMIT;
