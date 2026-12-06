-- 087: Memo PD item "แผนกที่รับผิดชอบ" (memo_pd_item.dept_code) is NOT a departments row: the owner gave a fixed list of 5
-- production work groups. Drop the FK to departments and restrict the column to those codes (needs 086). Safe to re-run.
--   CUT_BEND_PUNCH       งานตัด พับ พันช์
--   TURN_SAW_DRILL       งานกลึง เลื่อย เจาะ
--   ASSEMBLE_WELD_GRIND  งานประกอบ เชื่อม เจียร์
--   PAINT                งานทำสี
--   ASSEMBLE_TEST        งานประกอบ ทดสอบ
BEGIN;

ALTER TABLE public.memo_pd_item DROP CONSTRAINT IF EXISTS memo_pd_item_dept_code_fkey;
ALTER TABLE public.memo_pd_item DROP CONSTRAINT IF EXISTS memo_pd_item_work_group_check;
ALTER TABLE public.memo_pd_item ADD CONSTRAINT memo_pd_item_work_group_check
    CHECK (dept_code IS NULL OR dept_code IN ('CUT_BEND_PUNCH','TURN_SAW_DRILL','ASSEMBLE_WELD_GRIND','PAINT','ASSEMBLE_TEST'));

COMMIT;
