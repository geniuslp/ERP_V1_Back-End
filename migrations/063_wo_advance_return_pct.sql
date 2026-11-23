-- 063: WO 7.4 "หักเงินคืนล่วงหน้า (%)" becomes its own value, entered by the user only when the contract value is reduced.
-- Before, the form / print derived 7.4 from 7.1 (advance_deduct_pct), which printed a percentage the system never held.
-- Every existing work order gets 0 (= "ไม่มี"). Idempotent. Dev: run directly. UAT/prod: run this file manually.

ALTER TABLE public.work_order
    ADD COLUMN IF NOT EXISTS advance_return_pct numeric(5,2) NOT NULL DEFAULT 0;

ALTER TABLE public.work_order DROP CONSTRAINT IF EXISTS chk_wo_advance_return_pct;
ALTER TABLE public.work_order
    ADD CONSTRAINT chk_wo_advance_return_pct CHECK (advance_return_pct >= 0 AND advance_return_pct <= 100);
