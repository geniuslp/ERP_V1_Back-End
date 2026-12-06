-- 082: new main menu "PM" (Project Management) and its sub menus (from the owner's sketch, "Transaction (Module PM)").
--   1 Project Budget            1.1 Budget Cost (MOVED here from PO: MENU_PO_COST_BUDGET)  1.2 Control Budget 100%-85%
--                               1.3 Approve Project Budget  1.4 View Revise Project Budget (Compare Budget)
--   2 Project Material Mgmt     2.1 Material on Site
--   3 Project Forecast Income   4 Project Forecast Budget   5 Project Forecast Monthly   6 Department Budget (Back Office)
--   7 Inquiry                   7.1 Project Control Management  7.2 Project Status Overview (= existing /project-overview)
--                               7.3 Project Monitor Monthly  7.4 Project Cashflow  7.5 Project Billing
--                               7.6 Head Office Expense Management  7.7 Search Material Price for PO
--   8 PM Report                 8.1 Actual Cost  8.2 Purchase Cost  8.3 Summary Cost Report  8.4 Project Cash Flow
-- The numbers are added by the frontend (topNavData.ts numberLeaves). Only 1.1 and 7.2 have a page today (1.1 is the
-- existing PO menu moved here, same menu_code/permissions; 7.2 reuses the AP page and copies its permissions); every other entry has menu_path NULL, which the menu shows greyed out
-- ("ยังไม่เปิดใช้งาน") until its page is built and the path is filled in. ADMIN_CENTER gets full rights on all of them.
-- Idempotent. Dev: run through cmd/migrate. UAT/prod: run manually BEFORE the matching frontend.
BEGIN;

-- 1. main menu, between AP (7) and Warehouse (9)
INSERT INTO public.menus (parent_id, menu_code, menu_name, menu_path, icon_name, sort_order, is_active)
SELECT NULL, 'MENU_PM', 'PM Project Management ระบบบริหารโครงการ', '/pm', NULL, 8, true
WHERE NOT EXISTS (SELECT 1 FROM public.menus x WHERE x.menu_code = 'MENU_PM');

-- 2. groups + sub menus (parent_code NULL = child of MENU_PM)
CREATE TEMP TABLE _pm_menus ON COMMIT DROP AS
WITH v(menu_code, parent_code, menu_name, menu_path, sort_order) AS (VALUES
    ('MENU_PM_BUDGET',            NULL,              'Project Budget',                       NULL, 1),
    ('MENU_PM_BUDGET_CONTROL',    'MENU_PM_BUDGET',  'Control Budget 100% - 85%',            NULL, 2),
    ('MENU_PM_BUDGET_APPROVE',    'MENU_PM_BUDGET',  'Approve Project Budget',               NULL, 3),
    ('MENU_PM_BUDGET_REVISE',     'MENU_PM_BUDGET',  'View Revise Project Budget (Compare Budget)', NULL, 4),
    ('MENU_PM_MATERIAL',          NULL,              'Project Material Management',          NULL, 2),
    ('MENU_PM_MATERIAL_ON_SITE',  'MENU_PM_MATERIAL','Material on Site',                     NULL, 1),
    ('MENU_PM_FORECAST_INCOME',   NULL,              'Project Forecast Income',              NULL, 3),
    ('MENU_PM_FORECAST_BUDGET',   NULL,              'Project Forecast Budget',              NULL, 4),
    ('MENU_PM_FORECAST_MONTHLY',  NULL,              'Project Forecast Monthly',             NULL, 5),
    ('MENU_PM_DEPT_BUDGET',       NULL,              'Department Budget (Back Office)',      NULL, 6),
    ('MENU_PM_INQUIRY',           NULL,              'Inquiry',                              NULL, 7),
    ('MENU_PM_INQ_CONTROL',       'MENU_PM_INQUIRY', 'Project Control Management',           NULL, 1),
    ('MENU_PM_INQ_STATUS',        'MENU_PM_INQUIRY', 'Project Status Overview',              '/project-overview', 2),
    ('MENU_PM_INQ_MONITOR',       'MENU_PM_INQUIRY', 'Project Monitor Monthly',              NULL, 3),
    ('MENU_PM_INQ_CASHFLOW',      'MENU_PM_INQUIRY', 'Project Cashflow',                     NULL, 4),
    ('MENU_PM_INQ_BILLING',       'MENU_PM_INQUIRY', 'Project Billing',                      NULL, 5),
    ('MENU_PM_INQ_HO_EXPENSE',    'MENU_PM_INQUIRY', 'Head Office Expense Management',       NULL, 6),
    ('MENU_PM_INQ_MAT_PRICE',     'MENU_PM_INQUIRY', 'Search Material Price for PO',         NULL, 7),
    ('MENU_PM_REPORT',            NULL,              'PM Report',                            NULL, 8),
    ('MENU_PM_RPT_ACTUAL_COST',   'MENU_PM_REPORT',  'Actual Cost',                          NULL, 1),
    ('MENU_PM_RPT_PURCHASE_COST', 'MENU_PM_REPORT',  'Purchase Cost',                        NULL, 2),
    ('MENU_PM_RPT_SUMMARY_COST',  'MENU_PM_REPORT',  'Summary Cost Report',                  NULL, 3),
    ('MENU_PM_RPT_CASHFLOW',      'MENU_PM_REPORT',  'Project Cash Flow',                    NULL, 4)
)
SELECT * FROM v;

-- groups first (children need their parent row to exist), then the pages
INSERT INTO public.menus (parent_id, menu_code, menu_name, menu_path, icon_name, sort_order, is_active)
SELECT p.id, v.menu_code, v.menu_name, v.menu_path, NULL, v.sort_order, true
FROM _pm_menus v JOIN public.menus p ON p.menu_code = 'MENU_PM'
WHERE v.parent_code IS NULL AND NOT EXISTS (SELECT 1 FROM public.menus x WHERE x.menu_code = v.menu_code);

INSERT INTO public.menus (parent_id, menu_code, menu_name, menu_path, icon_name, sort_order, is_active)
SELECT p.id, v.menu_code, v.menu_name, v.menu_path, NULL, v.sort_order, true
FROM _pm_menus v JOIN public.menus p ON p.menu_code = v.parent_code
WHERE v.parent_code IS NOT NULL AND NOT EXISTS (SELECT 1 FROM public.menus x WHERE x.menu_code = v.menu_code);

-- 2b. 1.1 Budget Cost = the existing PO menu, moved under PM > Project Budget (same menu id: permissions and route guard unchanged)
UPDATE public.menus m
SET parent_id = g.id, sort_order = 1, updated_at = now()
FROM public.menus g
WHERE g.menu_code = 'MENU_PM_BUDGET' AND m.menu_code = 'MENU_PO_COST_BUDGET'
  AND m.parent_id IS DISTINCT FROM g.id;

-- 3. ADMIN_CENTER: full rights on the main menu and every PM entry
INSERT INTO public.role_menu_permissions (role_id, menu_id, can_read, can_write, can_update, can_delete)
SELECT r.id, m.id, true, true, true, true
FROM public.roles r
JOIN public.menus m ON m.menu_code = 'MENU_PM' OR m.menu_code LIKE 'MENU\_PM\_%'
WHERE r.role_code = 'ADMIN_CENTER'
ON CONFLICT (role_id, menu_id) DO NOTHING;

-- 4. 1.1 / 7.2 reuse existing pages: copy the permissions of the original menus (role / user / department)
WITH pairs(old_code, new_code) AS (VALUES
    ('MENU_PROJECT_OVERVIEW', 'MENU_PM_INQ_STATUS')
)
INSERT INTO public.role_menu_permissions (role_id, menu_id, can_read, can_write, can_update, can_delete)
SELECT r.role_id, n.id, r.can_read, r.can_write, r.can_update, r.can_delete
FROM pairs
JOIN public.menus o ON o.menu_code = pairs.old_code
JOIN public.menus n ON n.menu_code = pairs.new_code
JOIN public.role_menu_permissions r ON r.menu_id = o.id
ON CONFLICT (role_id, menu_id) DO NOTHING;

WITH pairs(old_code, new_code) AS (VALUES
    ('MENU_PROJECT_OVERVIEW', 'MENU_PM_INQ_STATUS')
)
INSERT INTO public.user_menu_permissions (user_id, menu_id, can_read, can_write, can_update, can_delete)
SELECT u.user_id, n.id, u.can_read, u.can_write, u.can_update, u.can_delete
FROM pairs
JOIN public.menus o ON o.menu_code = pairs.old_code
JOIN public.menus n ON n.menu_code = pairs.new_code
JOIN public.user_menu_permissions u ON u.menu_id = o.id
ON CONFLICT (user_id, menu_id) DO NOTHING;

WITH pairs(old_code, new_code) AS (VALUES
    ('MENU_PROJECT_OVERVIEW', 'MENU_PM_INQ_STATUS')
)
INSERT INTO public.dept_menu_permissions (dept_code, menu_id, can_read, can_write, can_update, can_delete)
SELECT d.dept_code, n.id, d.can_read, d.can_write, d.can_update, d.can_delete
FROM pairs
JOIN public.menus o ON o.menu_code = pairs.old_code
JOIN public.menus n ON n.menu_code = pairs.new_code
JOIN public.dept_menu_permissions d ON d.menu_id = o.id
ON CONFLICT (dept_code, menu_id) DO NOTHING;

-- the main menu and the two groups that hold a live page must be readable by whoever can read one of those pages
INSERT INTO public.role_menu_permissions (role_id, menu_id, can_read, can_write, can_update, can_delete)
SELECT DISTINCT r.role_id, g.id, true, false, false, false
FROM public.role_menu_permissions r
JOIN public.menus c ON c.id = r.menu_id AND c.menu_code IN ('MENU_PO_COST_BUDGET', 'MENU_PM_INQ_STATUS') AND r.can_read
JOIN public.menus g ON g.menu_code IN ('MENU_PM', 'MENU_PM_BUDGET', 'MENU_PM_INQUIRY')
ON CONFLICT (role_id, menu_id) DO NOTHING;

COMMIT;
