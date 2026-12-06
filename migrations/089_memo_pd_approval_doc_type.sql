-- 089: register Memo PD (Production) as its own document type in the Approval Matrix (page /admin/approval-matrix).
-- The approval flow of memo_pd itself is not wired yet (status is only DRAFT -> SUBMITTED), so there is no status-log table
-- (same as BORROW). approved / rejected values are the ones the flow will use.
INSERT INTO public.approval_doc_types
    (doc_type, doc_label, is_active, table_name, id_column, status_column, approved_value, rejected_value)
SELECT 'MEMO_PD', 'บันทึกข้อความ (Production)', true, 'memo_pd', 'id', 'status', 'APPROVED', 'REJECTED'
WHERE NOT EXISTS (SELECT 1 FROM public.approval_doc_types WHERE doc_type = 'MEMO_PD');

-- approver roles = a copy of MEMO's (owner can edit them in the matrix)
INSERT INTO public.approval_config (doc_type, step_no, step_name, approver_role_id, min_amount, max_amount, is_active)
SELECT 'MEMO_PD', step_no, step_name, approver_role_id, min_amount, max_amount, is_active
FROM public.approval_config
WHERE doc_type = 'MEMO'
  AND NOT EXISTS (SELECT 1 FROM public.approval_config WHERE doc_type = 'MEMO_PD');
