-- 075: an asset lives in a warehouse (คลัง Fac) OR in a project's own store (คลังโครงการ) — exactly one of them.
--   asset.warehouse_code = home warehouse (HO / FAC-S / FAC-P / BO)   — NULL for project assets
--   asset.project_code   = home project  (the project's คลัง)          — NULL for warehouse assets
-- (074 used project_code for "lent to a site"; that flow was never built and the column was always NULL, so it is
-- repurposed here. Lending a unit to another site later gets its own column.)
-- Visibility follows the usual project rule (projectRelatedScopeSQL): everyone outside the Project department, plus
-- ADMIN_CENTER / Board roles, sees every asset; a Project-department user sees only the assets of the projects they
-- are responsible for or involved in (warehouse assets are hidden from them). Needs 074. Safe to re-run.
BEGIN;

ALTER TABLE public.asset ALTER COLUMN warehouse_code DROP NOT NULL;

ALTER TABLE public.asset DROP CONSTRAINT IF EXISTS asset_home_check;
ALTER TABLE public.asset ADD CONSTRAINT asset_home_check
    CHECK ((warehouse_code IS NULL) <> (project_code IS NULL));

COMMIT;
