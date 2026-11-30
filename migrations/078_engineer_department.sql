-- 078: new department "Engineer" (EN) with the usual 6 role levels, same pattern as the other departments
--   ROLE_A_EN (1) / ROLE_S_EN (2) / ROLE_SV_EN (3) / ROLE_H2_EN (4) / ROLE_H1_EN (5) / ROLE_M_EN (6)
-- No menu permissions are granted here (owner sets them later in the Permission Matrix).
-- Approval: Manager (Engineer) is added as a MEMO approver (only Manager level and up may approve;
-- company-level roles D/E/B are already in MEMO's config). Safe to re-run.
BEGIN;

INSERT INTO public.departments (dept_code, dept_name, is_active, sort_order, short_code)
SELECT 'EN', 'Engineer', true, 9, 'EN'
WHERE NOT EXISTS (SELECT 1 FROM public.departments WHERE dept_code = 'EN');

INSERT INTO public.roles (role_code, role_name, level, dept_code, is_active)
SELECT v.role_code, v.role_name, v.level, 'EN', true
FROM (VALUES
    ('ROLE_A_EN',  'Admin (Engineer)',        1),
    ('ROLE_S_EN',  'Staff (Engineer)',        2),
    ('ROLE_SV_EN', 'Supervisor (Engineer)',   3),
    ('ROLE_H2_EN', 'Senior Staff (Engineer)', 4),
    ('ROLE_H1_EN', 'Section Head (Engineer)', 5),
    ('ROLE_M_EN',  'Manager (Engineer)',      6)
) AS v(role_code, role_name, level)
WHERE NOT EXISTS (SELECT 1 FROM public.roles r WHERE r.role_code = v.role_code);

INSERT INTO public.approval_config (doc_type, step_no, step_name, approver_role_id, is_active)
SELECT 'MEMO',
       (SELECT COALESCE(MAX(step_no), 0) + 1 FROM public.approval_config WHERE doc_type = 'MEMO'),
       'Manager (Engineer) approve', r.id, true
FROM public.roles r
WHERE r.role_code = 'ROLE_M_EN'
  AND NOT EXISTS (SELECT 1 FROM public.approval_config c WHERE c.doc_type = 'MEMO' AND c.approver_role_id = r.id);

COMMIT;
