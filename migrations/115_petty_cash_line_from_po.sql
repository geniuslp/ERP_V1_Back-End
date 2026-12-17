-- 115: "เบิกค่าใช้จ่ายจาก PO" tick on a petty cash line. The money was paid out first for goods that have a PO, so the
--   PO is the project cost and the ticked line is only the reimbursement: it is left out of the project cost
--   (Pu.Cost and Ac.Cost). No link to a particular PO. Idempotent.
--   Dev: run directly. UAT/prod: run this file manually BEFORE deploying the backend.

ALTER TABLE public.petty_cash_requisition_line
    ADD COLUMN IF NOT EXISTS from_po boolean NOT NULL DEFAULT false;
