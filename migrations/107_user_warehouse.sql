-- 107: the warehouses a user is stationed at, set on the user edit page. A user with rows sees only those warehouses
--   (and the documents of their warehouse projects); no rows = every warehouse. Board, Finance (FN) and ADMIN_CENTER
--   always see every warehouse. Idempotent.
--   Dev: run directly. UAT/prod: run this file manually (after 103), then deploy the backend and the frontend.

CREATE TABLE IF NOT EXISTS public.user_warehouse (
    user_id        bigint      NOT NULL REFERENCES public.users(id) ON DELETE CASCADE,
    warehouse_code varchar(30) NOT NULL REFERENCES public.warehouse(warehouse_code) ON UPDATE CASCADE ON DELETE CASCADE,
    created_at     timestamp   NOT NULL DEFAULT now(),
    created_by     bigint      REFERENCES public.users(id),
    PRIMARY KEY (user_id, warehouse_code)
);
