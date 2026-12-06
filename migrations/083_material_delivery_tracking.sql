-- 083: PM > 2.1 Material on Site ("Material Delivery Tracking").
--   One row per PO line being tracked toward a site delivery: the planned On-site date + delivery status.
--   Qty Order (PO) and Qty Shipped (IC) are NOT stored: they are read live from purchase_order_line
--   (qty_ordered / qty_received, the latter is what IC receiving writes).
--   topic: MATERIAL_DELIVERY_TRACKING | TEST_COMMISSIONING (only the first has a UI so far).
--   The menu MENU_PM_MATERIAL_ON_SITE gets its path, so it is no longer greyed out.
-- Idempotent. Dev: run through cmd/migrate. UAT/prod: run manually BEFORE the matching API + frontend.
BEGIN;

CREATE TABLE IF NOT EXISTS public.material_delivery_tracking (
    id              bigserial PRIMARY KEY,
    topic           varchar(40)  NOT NULL DEFAULT 'MATERIAL_DELIVERY_TRACKING'
                    CHECK (topic IN ('MATERIAL_DELIVERY_TRACKING', 'TEST_COMMISSIONING')),
    project_code    varchar(50)  NOT NULL,
    job_code        varchar(20),
    po_id           bigint       NOT NULL REFERENCES public.purchase_order(id),
    po_line_id      bigint       NOT NULL REFERENCES public.purchase_order_line(id),
    onsite_date     date,
    delivery_status varchar(20)  NOT NULL DEFAULT 'IN_TRANSIT'
                    CHECK (delivery_status IN ('IN_TRANSIT', 'DELIVERED')),
    created_at      timestamp    NOT NULL DEFAULT now(),
    updated_at      timestamp    NOT NULL DEFAULT now(),
    created_by      bigint REFERENCES public.users(id),
    updated_by      bigint REFERENCES public.users(id),
    UNIQUE (topic, po_line_id)
);
CREATE INDEX IF NOT EXISTS idx_mdt_project ON public.material_delivery_tracking(project_code, onsite_date);

UPDATE public.menus SET menu_path = '/pm/material-on-site', updated_at = now()
WHERE menu_code = 'MENU_PM_MATERIAL_ON_SITE' AND menu_path IS DISTINCT FROM '/pm/material-on-site';

COMMIT;
