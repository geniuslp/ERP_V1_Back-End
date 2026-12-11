-- 110: bell notifications from the PM calendar (Material on Site), shown light purple.
--   CALENDAR_ONSITE: once, when an On-site date is 30 days away or closer (not delivered yet). Written by
--                    fn_calendar_reminders(), which the API runs every hour. Editing the date reminds again.
--   CALENDAR_PAID  : when AP records a payment of a PO that is in the calendar (trigger on payment_log).
-- Recipients: the responsible and related persons of the PO's project (project master). A project with nobody listed
-- notifies nobody. Idempotent. Needs 053. Dev: run directly. UAT/prod: run this file manually BEFORE the backend.

-- the On-site date already reminded about (NULL = none)
ALTER TABLE public.material_delivery_tracking ADD COLUMN IF NOT EXISTS reminded_for date;

CREATE OR REPLACE FUNCTION public.fn_calendar_recipients(p_po_id bigint) RETURNS SETOF bigint AS $$
    SELECT u.id
      FROM public.users u
      JOIN public.purchase_order po ON po.id = p_po_id
      JOIN public.project p ON p.project_code = po.project_code
     WHERE u.is_active
       AND (EXISTS (SELECT 1 FROM public.project_responsible_person a WHERE a.project_id = p.id AND a.user_id = u.id)
         OR EXISTS (SELECT 1 FROM public.project_related_person b WHERE b.project_id = p.id AND b.user_id = u.id));
$$ LANGUAGE sql STABLE;

-- One notification per PO and On-site date (not one per material line). Returns how many PO / date pairs were reminded.
CREATE OR REPLACE FUNCTION public.fn_calendar_reminders() RETURNS integer AS $$
DECLARE
    v_today date := (now() AT TIME ZONE 'Asia/Bangkok')::date;
    v_count integer := 0;
    r record;
    u bigint;
BEGIN
    -- marking the rows first means two API instances cannot remind twice
    FOR r IN
        WITH due AS (
            UPDATE public.material_delivery_tracking t SET reminded_for = t.onsite_date
              FROM public.purchase_order po
             WHERE po.id = t.po_id AND po.deleted_at IS NULL AND po.status NOT IN ('CANCELLED', 'REJECTED')
               AND t.delivery_status <> 'DELIVERED'
               AND t.onsite_date BETWEEN v_today AND v_today + 30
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
    RETURN v_count;
END;
$$ LANGUAGE plpgsql;

CREATE OR REPLACE FUNCTION public.fn_notify_calendar_paid() RETURNS trigger AS $$
DECLARE
    v_po_no varchar;
    u bigint;
BEGIN
    IF NEW.doc_type <> 'PO' OR NEW.amount_paid <= 0 OR NEW.reverses_id IS NOT NULL
       OR NOT EXISTS (SELECT 1 FROM public.material_delivery_tracking t WHERE t.po_id = NEW.doc_id) THEN
        RETURN NEW;
    END IF;
    SELECT po_no INTO v_po_no FROM public.purchase_order WHERE id = NEW.doc_id;
    FOR u IN SELECT public.fn_calendar_recipients(NEW.doc_id) LOOP
        PERFORM public.fn_push_notification(u, 'CALENDAR_PAID', 'จ่ายเงิน PO แล้ว',
            'PO ' || v_po_no || ' จ่ายเงิน ' || to_char(NEW.amount_paid, 'FM999,999,999,990.00') || ' บาท วันที่ '
                || to_char(NEW.paid_date, 'DD/MM/YYYY'),
            'PO', NEW.doc_id, v_po_no, '/po/approval/' || NEW.doc_id);
    END LOOP;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS trg_notify_calendar_paid ON public.payment_log;
CREATE TRIGGER trg_notify_calendar_paid
    AFTER INSERT ON public.payment_log
    FOR EACH ROW EXECUTE FUNCTION public.fn_notify_calendar_paid();
