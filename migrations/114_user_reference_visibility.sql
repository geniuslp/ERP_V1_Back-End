-- 114: per-user "who sees the reference panels" ticks, set on the user edit page (Supply Chain department only).
--   ref_see_project    = sees the Project tab of "Memo Reference" (PR page) and "PR Order" (PO page)
--   ref_see_production = sees the Production tab of the same panels
--   Only users of dept SC are limited by these ticks; everyone else always sees both. Default true = nothing changes
--   until someone unticks a box. Idempotent.
--   Dev: run directly. UAT/prod: run this file manually BEFORE deploying the backend.

BEGIN;

ALTER TABLE public.users ADD COLUMN IF NOT EXISTS ref_see_project    boolean NOT NULL DEFAULT true;
ALTER TABLE public.users ADD COLUMN IF NOT EXISTS ref_see_production boolean NOT NULL DEFAULT true;

COMMIT;
