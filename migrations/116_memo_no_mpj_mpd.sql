-- 116: Memo number prefixes are shortened, the digits stay the same:
--   MEMPJ2612-0001  -> MPJ2612-0001    (project Memo)
--   MEMPD202612-0001 -> MPD202612-0001 (Memo PD)
-- Idempotent (the new prefixes do not match the old patterns). Counters are keyed by month, not by text.
-- erp_audit_log is deliberately not rewritten. Deploy together with the backend build that generates MPJ / MPD.

BEGIN;

DO $$
DECLARE r record; n bigint;
BEGIN
  FOR r IN
    SELECT * FROM (VALUES
      ('memo', 'memo_no'),
      ('memo_pd', 'memo_pd_no'),
      ('approval_request', 'doc_no'),
      ('payment_log', 'doc_no'),
      ('notification', 'doc_no'),
      ('notification', 'message'),
      ('memo_line_reduction', 'reason')
    ) AS v(tbl, col)
  LOOP
    EXECUTE format(
      'UPDATE public.%I SET %I = regexp_replace(regexp_replace(%I, %L, %L, ''g''), %L, %L, ''g'') WHERE %I ~ %L',
      r.tbl, r.col, r.col,
      'MEMPJ(\d{4}-\d{4})', 'MPJ\1',
      'MEMPD(\d{6}-\d{4})', 'MPD\1',
      r.col, 'MEMPJ\d{4}-\d{4}|MEMPD\d{6}-\d{4}');
    GET DIAGNOSTICS n = ROW_COUNT;
    RAISE NOTICE '%.%: % rows renamed', r.tbl, r.col, n;
  END LOOP;

  -- safety net: report any other text column still holding an old-format Memo number
  FOR r IN
    SELECT c.table_name AS tbl, c.column_name AS col
    FROM information_schema.columns c
    JOIN information_schema.tables t ON t.table_schema = c.table_schema AND t.table_name = c.table_name AND t.table_type = 'BASE TABLE'
    WHERE c.table_schema = 'public' AND c.data_type IN ('text', 'character varying') AND c.table_name <> 'erp_audit_log'
  LOOP
    EXECUTE format('SELECT count(*) FROM public.%I WHERE %I ~ %L', r.tbl, r.col, 'MEMPJ\d{4}-\d{4}|MEMPD\d{6}-\d{4}') INTO n;
    IF n > 0 THEN
      RAISE NOTICE 'old-format memo number still in %.% (% rows) - review', r.tbl, r.col, n;
    END IF;
  END LOOP;
END $$;

COMMIT;
