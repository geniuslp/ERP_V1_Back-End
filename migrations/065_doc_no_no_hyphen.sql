-- 065: document numbers lose the hyphen after the prefix:  PO-202611-0092 -> PO202611-0092
--   PO   PO-YYYYMM-NNNN   -> POYYYYMM-NNNN        WO   WO-YYYYMM-NNNN   -> WOYYYYMM-NNNN
--   Memo MEM-YYMM-NNNN    -> MEMYYMM-NNNN         IC   IC|IS|TF|RT-YYYYMM-NNNN -> IC|IS|TF|RTYYYYMM-NNNN
-- (PR is already PRYYYYMM-NNNN. Petty cash PC-, GRN-, BOR-, TXN- are NOT changed.)
-- The backend generator (internal/handlers/doc_number.go) writes the new format from now on; this file renames the rows
-- that already exist. Counters (*_number_counter, doc_number_counter) are keyed by prefix + month, not by the text, so
-- they are untouched and the next number continues the same sequence.
-- Only strings that match the OLD pattern exactly are changed, so it is idempotent and legacy numbers of another shape
-- (e.g. WO-YYYY-NNNNNN) stay as they are. erp_audit_log is deliberately NOT rewritten (history keeps what was true then).
-- Deploy together with the backend build that has the new format. Dev: run directly. UAT/prod: run this file manually.
-- Copies of the number in other tables are renamed too: approval_request.doc_no, payment_log.doc_no, notification.doc_no
-- and the number inside notification.message. A dynamic scan at the end lists any other text column that still holds an
-- old-format number (NOTICE only) so nothing is silently left behind.

BEGIN;

-- ---- the documents themselves (UNIQUE columns: new text cannot collide, the old text is unique and so is the new one)
UPDATE public.purchase_order        SET po_no     = regexp_replace(po_no,     '^PO-(\d{6}-\d{4})$',            'PO\1')      WHERE po_no     ~ '^PO-\d{6}-\d{4}$';
UPDATE public.memo                  SET memo_no   = regexp_replace(memo_no,   '^MEM-(\d{4}-\d{4})$',           'MEM\1')     WHERE memo_no   ~ '^MEM-\d{4}-\d{4}$';
UPDATE public.work_order            SET wo_no     = regexp_replace(wo_no,     '^WO-(\d{6}-\d{4})$',            'WO\1')      WHERE wo_no     ~ '^WO-\d{6}-\d{4}$';
UPDATE public.ic_po_receive_document SET receive_no = regexp_replace(receive_no, '^(IC)-(\d{6}-\d{4})$',        '\1\2')      WHERE receive_no ~ '^IC-\d{6}-\d{4}$';
UPDATE public.ic_po_return_document SET return_no = regexp_replace(return_no, '^(RT)-(\d{6}-\d{4})$',          '\1\2')      WHERE return_no ~ '^RT-\d{6}-\d{4}$';
UPDATE public.ic_project_movement   SET doc_no    = regexp_replace(doc_no,    '^(IS|TF)-(\d{6}-\d{4})$',       '\1\2')      WHERE doc_no    ~ '^(IS|TF)-\d{6}-\d{4}$';

-- ---- copies of the number (no trigger fires: the approval_request triggers only watch status / assigned_to)
UPDATE public.approval_request SET doc_no = regexp_replace(doc_no, '^(PO|WO)-(\d{6}-\d{4})$', '\1\2') WHERE doc_no ~ '^(PO|WO)-\d{6}-\d{4}$';
UPDATE public.approval_request SET doc_no = regexp_replace(doc_no, '^MEM-(\d{4}-\d{4})$',     'MEM\1') WHERE doc_no ~ '^MEM-\d{4}-\d{4}$';
UPDATE public.payment_log      SET doc_no = regexp_replace(doc_no, '^(PO|WO)-(\d{6}-\d{4})$', '\1\2') WHERE doc_no ~ '^(PO|WO)-\d{6}-\d{4}$';
UPDATE public.payment_log      SET doc_no = regexp_replace(doc_no, '^MEM-(\d{4}-\d{4})$',     'MEM\1') WHERE doc_no ~ '^MEM-\d{4}-\d{4}$';
UPDATE public.notification     SET doc_no = regexp_replace(doc_no, '^(PO|WO)-(\d{6}-\d{4})$', '\1\2') WHERE doc_no ~ '^(PO|WO)-\d{6}-\d{4}$';
UPDATE public.notification     SET doc_no = regexp_replace(doc_no, '^MEM-(\d{4}-\d{4})$',     'MEM\1') WHERE doc_no ~ '^MEM-\d{4}-\d{4}$';
UPDATE public.notification
   SET message = regexp_replace(
                   regexp_replace(message, '\m(PO|WO)-(\d{6}-\d{4})\M', '\1\2', 'g'),
                   '\mMEM-(\d{4}-\d{4})\M', 'MEM\1', 'g')
 WHERE message ~ '\m(PO|WO)-\d{6}-\d{4}\M' OR message ~ '\mMEM-\d{4}-\d{4}\M';

-- ---- safety net: report any other text column still holding an old-format number (erp_audit_log is expected, skipped)
DO $$
DECLARE r record; n bigint;
BEGIN
  FOR r IN
    SELECT c.table_name, c.column_name, c.data_type
    FROM information_schema.columns c
    JOIN information_schema.tables t ON t.table_schema = c.table_schema AND t.table_name = c.table_name AND t.table_type = 'BASE TABLE'
    WHERE c.table_schema = 'public' AND c.data_type IN ('text', 'character varying')
      AND c.table_name <> 'erp_audit_log'
  LOOP
    EXECUTE format('SELECT count(*) FROM public.%I WHERE %I ~ %L', r.table_name, r.column_name,
                   '(^|[^A-Za-z])(PO|WO|IC|IS|TF|RT)-[0-9]{6}-[0-9]{4}|(^|[^A-Za-z])MEM-[0-9]{4}-[0-9]{4}')
      INTO n;
    IF n > 0 THEN
      RAISE NOTICE 'old-format number still in %.% (% rows) - review', r.table_name, r.column_name, n;
    END IF;
  END LOOP;
END $$;

COMMIT;
