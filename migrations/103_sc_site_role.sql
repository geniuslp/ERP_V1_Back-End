-- 103: role "SC หน้างาน" (Supply Chain staff posted at a site or a warehouse). A holder sees only the projects they are
-- listed in (ผู้รับผิดชอบ / ผู้เกี่ยวข้อง); a warehouse = being listed in that warehouse's project (project.warehouse_code).
-- The data rule lives in the API (handlers/project_scope.go, site_scope.go). Menu rights start as a copy of ROLE_S_SC and
-- are edited in the Permission Matrix. Idempotent.
INSERT INTO public.roles (role_code, role_name, description, level, dept_code)
SELECT 'ROLE_SC_SITE', 'SC หน้างาน (Supply Chain Site)',
       'เห็นเฉพาะโครงการ/คลังที่มีชื่ออยู่ในโครงการ', r.level, 'SC'
  FROM public.roles r
 WHERE r.role_code = 'ROLE_S_SC'
ON CONFLICT (role_code) DO NOTHING;

INSERT INTO public.role_menu_permissions (role_id, menu_id, can_read, can_write, can_update, can_delete)
SELECT n.id, p.menu_id, p.can_read, p.can_write, p.can_update, p.can_delete
  FROM public.role_menu_permissions p
  JOIN public.roles s ON s.id = p.role_id AND s.role_code = 'ROLE_S_SC'
  JOIN public.roles n ON n.role_code = 'ROLE_SC_SITE'
 WHERE NOT EXISTS (SELECT 1 FROM public.role_menu_permissions x WHERE x.role_id = n.id)
ON CONFLICT (role_id, menu_id) DO NOTHING;
