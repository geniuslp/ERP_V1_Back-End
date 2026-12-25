-- 125: PM calendar notifications (Material on Site), on top of 110.
--   1. A second reminder on the On-site date itself (not delivered yet). The 30-day one stays.
--   2. calendar_notify_user: people who get EVERY calendar notification (CALENDAR_ONSITE and CALENDAR_PAID) besides the
--      responsible / related persons of the PO's project. Add or remove people with plain SQL on this table.
-- Idempotent. Needs 110. Dev: run directly. UAT/prod: run this file manually (no API or web change).

CREATE TABLE IF NOT EXISTS public.calendar_notify_user (
    username text PRIMARY KEY            -- matched to users.username ignoring case
);

INSERT INTO public.calendar_notify_user (username) VALUES
    ('Kitipat.t'), ('Sombat.p'), ('Apisada.t'), ('Sivadon.p'), ('pondsnara.s')
ON CONFLICT DO NOTHING;

-- UNION: someone on both lists is notified once. Also used by fn_notify_calendar_paid (110).
CREATE OR REPLACE FUNCTION public.fn_calendar_recipients(p_po_id bigint) RETURNS SETOF bigint AS $$
    SELECT u.id
      FROM public.users u
      JOIN public.purchase_order po ON po.id = p_po_id
      JOIN public.project p ON p.project_code = po.project_code
     WHERE u.is_active
       AND (EXISTS (SELECT 1 FROM public.project_responsible_person a WHERE a.project_id = p.id AND a.user_id = u.id)
         OR EXISTS (SELECT 1 FROM public.project_related_person b WHERE b.project_id = p.id AND b.user_id = u.id))
    UNION
    SELECT u.id
      FROM public.users u
      JOIN public.calendar_notify_user c ON lower(c.username) = lower(u.username)
     WHERE u.is_active;
$$ LANGUAGE sql STABLE;

-- the On-site date already reminded about on the day itself (NULL = none)
ALTER TABLE public.material_delivery_tracking ADD COLUMN IF NOT EXISTS reminded_day_for date;

-- One notification per PO and On-site date (not one per material line). Returns how many PO / date pairs were reminded.
CREATE OR REPLACE FUNCTION public.fn_calendar_reminders() RETURNS integer AS $$
DECLARE
    v_today date := (now() AT TIME ZONE 'Asia/Bangkok')::date;
    v_count integer := 0;
    r record;
    u bigint;
BEGIN
    -- marking the rows first means two API instances cannot remind twice

    -- within 30 days, before the On-site date
    FOR r IN
        WITH due AS (
            UPDATE public.material_delivery_tracking t SET reminded_for = t.onsite_date
              FROM public.purchase_order po
             WHERE po.id = t.po_id AND po.deleted_at IS NULL AND po.status NOT IN ('CANCELLED', 'REJECTED')
               AND t.delivery_status <> 'DELIVERED'
               AND t.onsite_date BETWEEN v_today + 1 AND v_today + 30
               AND t.reminded_for IS DISTINCT FROM t.onsite_date
         RETURNING t.po_id, po.po_no, t.onsite_date)
        SELECT po_id, po_no, onsite_date, count(*) AS lines FROM due GROUP BY po_id, po_no, onsite_date
    LOOP
        v_count := v_count + 1;
        FOR u IN SELECT public.fn_calendar_recipients(r.po_id) LOOP
            PERFORM public.fn_push_notification(u, 'CALENDAR_ONSITE', 'ใกล้ถึงกำหนดรับของ',
                'PO ' || r.po_no || ' กำหนดเข้าหน้างาน ' || to_char(r.onsite_date, 'DD/MM/YYYY')
                    || ' (อีก ' || (r.onsite_date - v_today) || ' วัน, ' || r.lines || ' รายการ)',
                'PO', r.po_id, r.po_no, '/po/approval/' || r.po_id);
        END LOOP;
    END LOOP;

    -- on the On-site date
    FOR r IN
        WITH due AS (
            UPDATE public.material_delivery_tracking t SET reminded_day_for = t.onsite_date
              FROM public.purchase_order po
             WHERE po.id = t.po_id AND po.deleted_at IS NULL AND po.status NOT IN ('CANCELLED', 'REJECTED')
               AND t.delivery_status <> 'DELIVERED'
               AND t.onsite_date = v_today
               AND t.reminded_day_for IS DISTINCT FROM t.onsite_date
         RETURNING t.po_id, po.po_no, t.onsite_date)
        SELECT po_id, po_no, onsite_date, count(*) AS lines FROM due GROUP BY po_id, po_no, onsite_date
    LOOP
        v_count := v_count + 1;
        FOR u IN SELECT public.fn_calendar_recipients(r.po_id) LOOP
            PERFORM public.fn_push_notification(u, 'CALENDAR_ONSITE', 'ถึงกำหนดรับของวันนี้',
                'PO ' || r.po_no || ' กำหนดเข้าหน้างานวันนี้ ' || to_char(r.onsite_date, 'DD/MM/YYYY')
                    || ' (' || r.lines || ' รายการ)',
                'PO', r.po_id, r.po_no, '/po/approval/' || r.po_id);
        END LOOP;
    END LOOP;
    RETURN v_count;
END;
$$ LANGUAGE plpgsql;
