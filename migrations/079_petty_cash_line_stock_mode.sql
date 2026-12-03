-- 079: ใบเบิกเงินสดย่อย — each line is either ตัดเบิก (ISSUE) or เข้าคลัง (STOCK_IN).
--   ISSUE    : as before — the cost goes to the project budget when the document is APPROVED, no stock movement.
--   STOCK_IN : the cost still goes to the budget, AND at APPROVED the item is received into stock, same rule as the
--              IC PO receive: header order_type 'stock' or a warehouse-linked project -> general stock
--              (stock_item / stock_transaction, ref_doc_type 'PETTY_CASH', ref_doc_id = petty_cash_requisition.id);
--              otherwise -> the project's receipt pool (ic_project_receipt_pool / _transaction, ref_type 'PETTY_CASH').
-- Existing lines become ISSUE (what they always were). Safe to re-run.
BEGIN;

ALTER TABLE public.petty_cash_requisition_line
    ADD COLUMN IF NOT EXISTS stock_mode VARCHAR(10) NOT NULL DEFAULT 'ISSUE';

ALTER TABLE public.petty_cash_requisition_line DROP CONSTRAINT IF EXISTS petty_cash_requisition_line_stock_mode_check;
ALTER TABLE public.petty_cash_requisition_line ADD CONSTRAINT petty_cash_requisition_line_stock_mode_check
    CHECK (stock_mode IN ('ISSUE', 'STOCK_IN'));

-- a STOCK_IN line must name a material (stock is kept per mat_code)
ALTER TABLE public.petty_cash_requisition_line DROP CONSTRAINT IF EXISTS petty_cash_requisition_line_stock_in_mat_check;
ALTER TABLE public.petty_cash_requisition_line ADD CONSTRAINT petty_cash_requisition_line_stock_in_mat_check
    CHECK (stock_mode <> 'STOCK_IN' OR mat_code IS NOT NULL);

-- receipt-pool rows posted by a petty cash approval point back to the document and line
ALTER TABLE public.ic_project_receipt_pool_transaction
    ADD COLUMN IF NOT EXISTS pc_id BIGINT REFERENCES public.petty_cash_requisition(id);
ALTER TABLE public.ic_project_receipt_pool_transaction
    ADD COLUMN IF NOT EXISTS pc_line_id BIGINT REFERENCES public.petty_cash_requisition_line(id);
CREATE INDEX IF NOT EXISTS idx_ic_project_receipt_pool_txn_pc ON public.ic_project_receipt_pool_transaction (pc_id);

CREATE INDEX IF NOT EXISTS idx_stock_transaction_ref_doc ON public.stock_transaction (ref_doc_type, ref_doc_id);

COMMIT;
