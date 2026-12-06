-- 095: project Memo numbers get the prefix MEMPJ:  MEM2612-0001 -> MEMPJ2612-0001
-- (Memo PD already uses MEMPD; the backend generator formatMemoNo now writes MEMPJ.)
-- Only strings that match the old pattern exactly are changed, so it is idempotent. Counters are keyed by month, not by text.
-- Copies of the number: approval_request.doc_no, payment_log.doc_no, notification.doc_no and notification.message.
-- erp_audit_log is deliberately not rewritten. Dev: run via script. UAT/prod: run this file manually with the new backend build.

BEGIN;

UPDATE public.memo             SET memo_no = regexp_replace(memo_no, '^MEM(\d{4}-\d{4})$', 'MEMPJ\1') WHERE memo_no ~ '^MEM\d{4}-\d{4}$';
UPDATE public.approval_request SET doc_no  = regexp_replace(doc_no,  '^MEM(\d{4}-\d{4})$', 'MEMPJ\1') WHERE doc_no  ~ '^MEM\d{4}-\d{4}$';
UPDATE public.payment_log      SET doc_no  = regexp_replace(doc_no,  '^MEM(\d{4}-\d{4})$', 'MEMPJ\1') WHERE doc_no  ~ '^MEM\d{4}-\d{4}$';
UPDATE public.notification     SET doc_no  = regexp_replace(doc_no,  '^MEM(\d{4}-\d{4})$', 'MEMPJ\1') WHERE doc_no  ~ '^MEM\d{4}-\d{4}$';
UPDATE public.notification
   SET message = regexp_replace(message, '\mMEM(\d{4}-\d{4})\M', 'MEMPJ\1', 'g')
 WHERE message ~ '\mMEM\d{4}-\d{4}\M';

-- safety net: report any other text column still holding an old-format Memo number
DO $$
DECLARE r record; n bigint;
BEGIN
  FOR r IN
    SELECT c.table_name, c.column_name
    FROM information_schema.columns c
    JOIN information_schema.tables t ON t.table_schema = c.table_schema AND t.table_name = c.table_name AND t.table_type = 'BASE TABLE'
    WHERE c.table_schema = 'public' AND c.data_type IN ('text', 'character varying') AND c.table_name <> 'erp_audit_log'
  LOOP
    EXECUTE format('SELECT count(*) FROM public.%I WHERE %I ~ %L', r.table_name, r.column_name, '(^|[^A-Za-z])MEM[0-9]{4}-[0-9]{4}') INTO n;
    IF n > 0 THEN
      RAISE NOTICE 'old-format memo number still in %.% (% rows) - review', r.table_name, r.column_name, n;
    END IF;
  END LOOP;
END $$;

COMMIT;
