-- 094: Memo PD block 3 (Qty ที่เบิกใช้ / Scrap Qty / % Scrap จริง) is filled in by the approver AFTER the goods are received.
--  * purchase_request.memo_pd_id : a PR can be opened against an approved Memo PD (PO -> PR -> Memo PD is how a receive is tied to it)
--  * memo_pd.ic_notified_at      : when the approver was told "all POs of this Memo PD are received, please fill in block 3" (once)
--  * memo_pd.ic_recorded_at      : when the approver saved block 3
--  * trigger on purchase_order.status_receive -> 'RECEIVED': when every live PO tied to a Memo PD is RECEIVED, notify its approver
--    (type MEMO_PD_FILL_IC, link /memo-pd/:id?fill_ic=true). A PO is tied to a Memo PD through purchase_order.pr_id or through
--    its lines' pr_line_id -> purchase_request_line.pr_id. Needs 053 (fn_push_notification). Idempotent.
ALTER TABLE public.purchase_request ADD COLUMN IF NOT EXISTS memo_pd_id BIGINT REFERENCES public.memo_pd(id);
CREATE INDEX IF NOT EXISTS idx_pr_memo_pd ON public.purchase_request (memo_pd_id) WHERE memo_pd_id IS NOT NULL;
ALTER TABLE public.memo_pd ADD COLUMN IF NOT EXISTS ic_notified_at TIMESTAMP;
ALTER TABLE public.memo_pd ADD COLUMN IF NOT EXISTS ic_recorded_at TIMESTAMP;

-- POs tied to a Memo PD (header pr_id or any line's PR)
CREATE OR REPLACE FUNCTION public.fn_memo_pd_po_ids(p_memo_pd_id bigint) RETURNS TABLE (po_id bigint) AS $$
    SELECT po.id FROM public.purchase_order po
      JOIN public.purchase_request pr ON pr.id = po.pr_id AND pr.memo_pd_id = p_memo_pd_id AND pr.deleted_at IS NULL
     WHERE po.deleted_at IS NULL AND po.status NOT IN ('CANCELLED', 'REJECTED')
    UNION
    SELECT po.id FROM public.purchase_order po
      JOIN public.purchase_order_line pol ON pol.po_id = po.id
      JOIN public.purchase_request_line prl ON prl.id = pol.pr_line_id
      JOIN public.purchase_request pr ON pr.id = prl.pr_id AND pr.memo_pd_id = p_memo_pd_id AND pr.deleted_at IS NULL
     WHERE po.deleted_at IS NULL AND po.status NOT IN ('CANCELLED', 'REJECTED')
$$ LANGUAGE sql STABLE;

CREATE OR REPLACE FUNCTION public.fn_notify_memo_pd_received() RETURNS trigger AS $$
DECLARE
    r record;
BEGIN
    IF NEW.status_receive IS DISTINCT FROM 'RECEIVED' OR OLD.status_receive IS NOT DISTINCT FROM NEW.status_receive THEN
        RETURN NEW;
    END IF;
    FOR r IN
        SELECT m.id, m.memo_pd_no, COALESCE(m.approved_by, m.approver_id) AS notify_to
          FROM public.memo_pd m
         WHERE m.status = 'APPROVED' AND m.ic_notified_at IS NULL AND m.ic_recorded_at IS NULL
           AND m.id IN (SELECT pr.memo_pd_id FROM public.purchase_request pr
                          WHERE pr.memo_pd_id IS NOT NULL
                            AND (pr.id = NEW.pr_id
                                 OR pr.id IN (SELECT prl.pr_id FROM public.purchase_order_line pol
                                                JOIN public.purchase_request_line prl ON prl.id = pol.pr_line_id
                                               WHERE pol.po_id = NEW.id)))
           AND NOT EXISTS (SELECT 1 FROM public.fn_memo_pd_po_ids(m.id) x
                             JOIN public.purchase_order p ON p.id = x.po_id
                            WHERE p.status_receive IS DISTINCT FROM 'RECEIVED')
    LOOP
        PERFORM public.fn_push_notification(r.notify_to, 'MEMO_PD_FILL_IC', 'โปรดกรอกข้อมูลการเบิกใช้ Memo PD',
            'ใบบันทึกขอซื้อ (Memo PD) ' || r.memo_pd_no || ' รับของครบแล้ว กรุณากรอก Qty ที่เบิกใช้ / Scrap Qty',
            'MEMO_PD', r.id, r.memo_pd_no, '/memo-pd/' || r.id || '?fill_ic=true');
        UPDATE public.memo_pd SET ic_notified_at = now() WHERE id = r.id;
    END LOOP;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS trg_notify_memo_pd_received ON public.purchase_order;
CREATE TRIGGER trg_notify_memo_pd_received
    AFTER UPDATE OF status_receive ON public.purchase_order
    FOR EACH ROW EXECUTE FUNCTION public.fn_notify_memo_pd_received();
