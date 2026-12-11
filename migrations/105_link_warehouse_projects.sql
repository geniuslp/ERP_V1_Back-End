-- Warehouse projects (project.warehouse_code set) must be warehouse-LINKED too, so ISSUE / TRANSFER (ตัดเบิก/โอน) deduct
-- stock_item of their warehouse. Only 2026-WH-002 (FAC-S) was linked; HO / BO / FAC-P were not, so their stock never went down.
-- Same definition of "warehouse project" as the Stock page: COALESCE(linked_warehouse_code, warehouse_code).
-- Idempotent. If these projects already hold goods in ic_project_receipt_pool (PO received before linking), run
-- scratch_sql/move_warehouse_project_pool_to_stock.sql afterwards to move them into stock_item.
UPDATE project
   SET linked_warehouse_code = warehouse_code
 WHERE NULLIF(warehouse_code, '') IS NOT NULL
   AND NULLIF(linked_warehouse_code, '') IS NULL;
