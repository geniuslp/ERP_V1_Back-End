-- 072: Memo reports — new group "รายงาน MEMO" under the Memo menu (MENU_MEMO) with 3 pages, plus the history table
-- for the first real one, "รายการลดยอด MEMO" (reduce the quantity of approved memo lines that are not fully used by a PR).
-- Only the reduce page is implemented; the other two menus are listed but greyed out in the UI for now
-- (memo delete is a hard delete today, so a "deleted" report needs soft delete first).
-- Permissions are not created here: grant them in the permission matrix (same as 060_of_reports.sql). Safe to re-run.
BEGIN;

-- 1. history of every reduction (memo_line itself only keeps the new quantity)
CREATE TABLE IF NOT EXISTS public.memo_line_reduction (
    id            BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    memo_id       BIGINT        NOT NULL REFERENCES public.memo(id) ON DELETE CASCADE,
    memo_line_id  BIGINT        NOT NULL REFERENCES public.memo_line(id) ON DELETE CASCADE,
    qty_before    NUMERIC(18,4) NOT NULL,
    qty_decrement NUMERIC(18,4) NOT NULL CHECK (qty_decrement > 0),
    qty_after     NUMERIC(18,4) NOT NULL CHECK (qty_after >= 0),
    reason        TEXT          NOT NULL CHECK (length(btrim(reason)) > 0),
    reduced_by    BIGINT        NOT NULL REFERENCES public.users(id),
    reduced_at    TIMESTAMP     NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_memo_line_reduction_memo ON public.memo_line_reduction (memo_id);
CREATE INDEX IF NOT EXISTS idx_memo_line_reduction_line ON public.memo_line_reduction (memo_line_id);

-- 2. a memo line may be reduced to exactly 0 (same rule as PR lines, 061). New memos are still validated > 0 by the API.
ALTER TABLE public.memo_line DROP CONSTRAINT IF EXISTS memo_line_qty_check;
ALTER TABLE public.memo_line ADD CONSTRAINT memo_line_qty_check CHECK (quantity >= 0);

-- 3. menus: group "รายงาน MEMO" (no path) as entry 4 under MENU_MEMO, then its 3 pages
INSERT INTO public.menus (parent_id, menu_code, menu_name, menu_path, icon_name, sort_order, is_active)
SELECT p.id, 'MENU_MEMO_REPORT', 'รายงาน MEMO', NULL, NULL, 4, true
FROM public.menus p
WHERE p.menu_code = 'MENU_MEMO'
  AND NOT EXISTS (SELECT 1 FROM public.menus x WHERE x.menu_code = 'MENU_MEMO_REPORT');

INSERT INTO public.menus (parent_id, menu_code, menu_name, menu_path, icon_name, sort_order, is_active)
SELECT g.id, v.menu_code, v.menu_name, v.menu_path, NULL, v.sort_order, true
FROM public.menus g
CROSS JOIN (VALUES
    ('MENU_MEMO_RPT_ALL',     'รายงานใบ MEMO (ทุกใบ + ลบทิ้ง)', '/reports/memo/all',     1),
    ('MENU_MEMO_RPT_DELETED', 'รายงานรายการที่ถูกลบ',            '/reports/memo/deleted', 2),
    ('MENU_MEMO_RPT_REDUCE',  'รายการลดยอด MEMO',               '/reports/memo/reduce',  3)
) AS v(menu_code, menu_name, menu_path, sort_order)
WHERE g.menu_code = 'MENU_MEMO_REPORT'
  AND NOT EXISTS (SELECT 1 FROM public.menus x WHERE x.menu_code = v.menu_code);

COMMIT;
