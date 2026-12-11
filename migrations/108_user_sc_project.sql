-- 108: "Supply Chain Project" is a per-user flag ticked on the user edit page, not a role (replaces ROLE_SC_SITE of 103),
--   so it never changes the user's roles or permissions. A flagged user sees only the projects they are responsible for /
--   involved in (warehouses follow user_warehouse, 107). Holders of the old role get the flag; the role itself and its
--   assignments are left as they are. 103 is not needed for this file. Idempotent.
--   Dev: run directly. UAT/prod: run this file manually BEFORE deploying the backend.

ALTER TABLE public.users ADD COLUMN IF NOT EXISTS is_sc_project boolean NOT NULL DEFAULT false;

UPDATE public.users u SET is_sc_project = true
 WHERE EXISTS (SELECT 1 FROM public.user_roles ur JOIN public.roles r ON r.id = ur.role_id
                WHERE ur.user_id = u.id AND r.role_code = 'ROLE_SC_SITE');
