package routes

import (
	"erp-api/internal/config"
	"erp-api/internal/handlers"
	"erp-api/internal/middleware"
	"erp-api/internal/repository"
	"erp-api/internal/service"

	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5/pgxpool"
)

func Register(app *fiber.App, db *pgxpool.Pool, cfg *config.Config) {
	// How-to videos live under <upload root>/howto and must only be reachable through the signed
	// /api/v1/howto/videos/:id/stream URL — never through the public static route below. Registered BEFORE it.
	app.Use("/uploads/howto", func(c *fiber.Ctx) error {
		return c.SendStatus(fiber.StatusNotFound)
	})

	// Serve uploaded files as static assets
	app.Static("/uploads", handlers.UploadRoot())

	// Absolutize relative file_path values returned in attachment/image responses
	handlers.SetPublicBaseURL(cfg.PublicBaseURL)

	// Handler instances
	authH := handlers.NewAuthHandler(db, cfg)
	masterH := handlers.NewMasterHandler(db)
	locationH := handlers.NewLocationHandler(db)
	projectH := handlers.NewProjectHandler(db)
	projectOverviewH := handlers.NewProjectOverviewHandler(db)
	inventoryH := handlers.NewInventoryHandler(db)
	prH := handlers.NewPRHandler(db)
	poH := handlers.NewPOHandler(db)
	grnH := handlers.NewGRNHandler(db)
	goodsReceiptH := handlers.NewGoodsReceiptHandler(db)
	approvalH := handlers.NewApprovalHandler(db)
	usersH := handlers.NewUsersHandler(db, cfg)
	groupH := handlers.NewGroupHandler(db)
	attachH := handlers.NewAttachmentHandler(db)
	matRepo := repository.NewMaterialRepo(db)
	matSvc := service.NewMaterialService(matRepo)
	matH := handlers.NewMaterialCodeHandler(matSvc)
	memoH := handlers.NewMemoHandler(db)
	costCodeH := handlers.NewCostCodeHandler(db)
	pettyCashH := handlers.NewPettyCashHandler(db)

	api := app.Group("/api/v1")
	site := handlers.NewSiteScope(db) // "SC หน้างาน": 403 outside their own projects / warehouse

	// ── Public ──────────────────────────────────────────────────────────────
	auth := api.Group("/auth")
	auth.Post("/login", authH.Login)
	auth.Post("/refresh", authH.RefreshToken)

	// ── Protected ───────────────────────────────────────────────────────────
	jwt := middleware.JWTProtected(cfg)

	// Auth
	auth.Get("/me", jwt, authH.Me)
	auth.Post("/change-password", jwt, authH.ChangePassword)

	// Master data
	master := api.Group("/master")
	master.Use(jwt)
	// Changing material master data needs the matching right on the Material menu; reading stays open (pickers).
	matPerm := func(action string) fiber.Handler {
		return middleware.RequireMenuPermission(db, "MENU_MASTER_MATERIALS", action)
	}
	master.Get("/groups", masterH.ListGroups)
	master.Put("/groups/:id", matPerm("update"), masterH.UpdateMatGroup)
	master.Get("/units", masterH.ListUnits)
	master.Get("/units/used", masterH.ListUsedUnits)
	master.Put("/units/:id", matPerm("update"), masterH.UpdateUnit)
	master.Get("/roles", masterH.ListRoles)
	master.Get("/eligible-approvers", masterH.ListEligibleApprovers)
	master.Get("/materials", masterH.ListMaterials)
	master.Post("/materials", matPerm("write"), masterH.CreateMaterial)
	master.Post("/materials/bulk", matPerm("write"), masterH.BulkCreateMaterial)
	master.Post("/materials/check-codes", matPerm("write"), masterH.CheckMaterialCodes)
	master.Get("/materials/export", jwt, masterH.ExportMaterials)
	master.Get("/materials/stats", masterH.GetMaterialStats)
	master.Put("/materials/:code", matPerm("update"), masterH.UpdateMaterial)
	master.Get("/materials/:code", masterH.GetMaterial)
	master.Get("/materials/:code/price-history", masterH.GetMaterialPriceHistory)
	master.Get("/allMaterial", masterH.GetAllMaterial)

	// Cost Code hierarchy (subject → job → group → subgroup)
	// Cost Code is selected per PR line item (purchase_request_line.cost_subgroup_id),
	// not assigned to a material — there is no material↔cost-code linking endpoint.
	// Changing cost codes needs the matching right on the Group Cost Code menu; reading stays open (PR / PO pickers).
	costPerm := func(action string) fiber.Handler {
		return middleware.RequireMenuPermission(db, "MENU_MASTER_COST_CODE", action)
	}
	master.Get("/cost-code/subjects", costCodeH.ListSubjects)
	master.Get("/cost-code/jobs", costCodeH.ListJobs)
	master.Get("/cost-code/groups", costCodeH.ListGroupsByJob)
	master.Post("/cost-code/groups", costPerm("write"), costCodeH.CreateGroup)
	master.Patch("/cost-code/groups/:id", costPerm("update"), costCodeH.UpdateGroup)
	master.Patch("/cost-code/groups/:id/deactivate", costPerm("delete"), costCodeH.DeactivateGroup)
	master.Get("/cost-code/subgroups", costCodeH.ListSubgroupsByGroup)
	master.Post("/cost-code/subgroups", costPerm("write"), costCodeH.CreateSubgroup)
	master.Patch("/cost-code/subgroups/:id/head", costPerm("update"), costCodeH.SetSubgroupHead)
	master.Patch("/cost-code/subgroups/:id/major", costPerm("update"), costCodeH.SetSubgroupMajor)
	master.Patch("/cost-code/subgroups/:id", costPerm("update"), costCodeH.UpdateSubgroup)
	master.Patch("/cost-code/subgroups/:id/deactivate", costPerm("delete"), costCodeH.DeactivateSubgroup)
	master.Get("/cost-code/full", costCodeH.ListFull)
	master.Get("/cost-code/options", costCodeH.GetCostCodeOptions)
	master.Get("/cost-code/export", costCodeH.ExportCostCode)
	master.Post("/cost-code/import", costPerm("write"), costCodeH.ImportCostCode)
	master.Get("/cost-code/list", costCodeH.ListCostCode)
	master.Get("/cost-code/stats", costCodeH.GetCostCodeStats)

	// Material type-ahead search (Create PO combobox)
	api.Get("/materials/search", masterH.SearchMaterials)
	master.Get("/subgroups", masterH.ListSubgroups)
	master.Put("/subgroups/:id", matPerm("update"), masterH.UpdateSubgroup)
	master.Get("/mat-names", masterH.ListMatNames)
	master.Put("/mat-names/:id", matPerm("update"), masterH.UpdateMatName)
	master.Get("/specs", masterH.ListSpecs)
	master.Put("/specs/:id", matPerm("update"), masterH.UpdateSpecSize)
	master.Get("/brands", masterH.ListBrands)
	master.Put("/brands/:id", matPerm("update"), masterH.UpdateBrand)
	master.Get("/locations", locationH.ListLocations)
	master.Get("/locations/:id", locationH.GetLocation)
	master.Post("/locations", locationH.CreateLocation)
	master.Put("/locations/:id", locationH.UpdateLocation)
	master.Delete("/locations/:id", locationH.DeleteLocation)

	master.Get("/job-types", projectH.ListJobTypes)
	master.Get("/projects", projectH.List)
	master.Get("/projects/next-code", projectH.NextCode) // static, before /projects/:id
	master.Get("/projects/options", projectH.Options)   // static, before /projects/:id — unpaginated dropdown list
	master.Get("/projects/:id", projectH.GetByID)
	master.Post("/projects", projectH.Create)
	master.Post("/projects/import", projectH.Import)
	master.Get("/projects/import/template", projectH.ImportTemplate)
	master.Put("/projects/:id", projectH.Update)
	master.Delete("/projects/:id", projectH.SoftDelete)
	master.Get("/warehouses", masterH.ListWarehouses)
	master.Post("/warehouses", masterH.CreateWarehouse)
	master.Get("/warehouses/:code/zones", masterH.ListZones)
	supplierH := handlers.NewSupplierHandler(db)
	master.Get("/suppliers", supplierH.ListSuppliers)
	master.Get("/suppliers/:id", supplierH.GetSupplier)
	master.Post("/suppliers", supplierH.CreateSupplier)
	master.Put("/suppliers/:id", supplierH.UpdateSupplier)
	master.Delete("/suppliers/:id", supplierH.DeleteSupplier)
	master.Post("/suppliers/bulk", supplierH.BulkCreateSupplier)

	// Supplier (standalone group — bulk insert)
	supplier := api.Group("/supplier")
	supplier.Use(jwt)
	supplier.Post("/bulk", supplierH.BulkInsertSupplier)

	// Project Overview (cross-entity search: projects + approved PO line items)
	projectOverview := api.Group("/project-overview")
	projectOverview.Use(jwt)
	projectOverview.Get("/", projectOverviewH.List) // money columns: Contract Budget / Pu / Ac / Status
	projectOverview.Get("/search", projectOverviewH.Search)

	// PM > 2.1 Material on Site (Material Delivery Tracking)
	pmMat := handlers.NewPMMaterialOnSiteHandler(db)
	pmMatG := api.Group("/pm/material-on-site", jwt)
	pmMatG.Get("/pos", middleware.RequireMenuPermission(db, "MENU_PM_MATERIAL_ON_SITE", "read"), pmMat.POOptions)
	pmMatG.Get("/pos/:poId/lines", middleware.RequireMenuPermission(db, "MENU_PM_MATERIAL_ON_SITE", "read"), pmMat.POLines)
	pmMatG.Get("/", middleware.RequireMenuPermission(db, "MENU_PM_MATERIAL_ON_SITE", "read"), pmMat.List)
	pmMatG.Post("/", middleware.RequireMenuPermission(db, "MENU_PM_MATERIAL_ON_SITE", "write"), pmMat.Create)
	pmMatG.Put("/:id", middleware.RequireMenuPermission(db, "MENU_PM_MATERIAL_ON_SITE", "update"), pmMat.Update)
	pmMatG.Delete("/:id", middleware.RequireMenuPermission(db, "MENU_PM_MATERIAL_ON_SITE", "delete"), pmMat.Delete)

	// Inventory
	inv := api.Group("/inventory")
	inv.Get("/", inventoryH.ListInventory)
	inv.Post("/transactions", inventoryH.CreateTransaction)
	inv.Get("/transactions", inventoryH.ListTransactions)

	// File upload
	// NOTE: /upload/pr and /upload/memo remain — both PR and Memo create/update accept a
	// batch of already-uploaded attachment refs in the same JSON body as the rest of the
	// document, before the PR/Memo id exists, so a pre-upload step is still required there.
	// /upload/po was removed: PO attachments are only ever added to an existing PO, so
	// POST /po/{id}/attachments now accepts the file directly (see AddPO in attachment.go).
	upload := api.Group("/upload")
	upload.Post("/pr", attachH.UploadPRFile)
	upload.Post("/memo", attachH.UploadMemoFile)

	// Purchase Request
	pr := api.Group("/pr")
	pr.Use(jwt)
	pr.Get("/list-test", func(c *fiber.Ctx) error {
		return c.SendString("list works")
	})
	pr.Post("/", prH.Create)
	pr.Put("/:id", site.PR(), prH.Update)
	pr.Delete("/:id", site.PR(), prH.Delete)
	pr.Post("/:id/submit", site.PR(), prH.Submit)
	pr.Put("/:id/reopen", site.PR(), prH.Reopen)
	pr.Get("/:id/logs", site.PR(), prH.GetLogs)
	pr.Get("/:id/lines-with-po-status", site.PR(), prH.LinesWithPOStatus)
	pr.Post("/:id/attachments", site.PR(), attachH.Add)
	pr.Get("/:id/attachments", site.PR(), attachH.List)
	pr.Delete("/:id/attachments/:attach_id", site.PR(), attachH.Delete)

	RegisterPRApprovalRoutes(pr, db)

	// OF reports (submenu "รายงาน OF"): PR quantity reduction. Gated by menu permission, not by role.
	ofReportH := handlers.NewOFReportHandler(db)
	ofReport := api.Group("/reports/of")
	ofReport.Use(jwt)
	ofReport.Get("/pr-reduce/prs", middleware.RequireMenuPermission(db, "MENU_OF_RPT_PR_REDUCE", "read"), ofReportH.ListPRs)
	ofReport.Get("/pr-reduce/prs/:id/lines", middleware.RequireMenuPermission(db, "MENU_OF_RPT_PR_REDUCE", "read"), ofReportH.ListLines)
	ofReport.Get("/pr-reduce/prs/:id/reductions", middleware.RequireMenuPermission(db, "MENU_OF_RPT_PR_REDUCE", "read"), ofReportH.ListReductions)
	ofReport.Post("/pr-reduce/prs/:id/reduce", middleware.RequireMenuPermission(db, "MENU_OF_RPT_PR_REDUCE", "update"), ofReportH.Reduce)

	// รายงาน MEMO — รายการลดยอด MEMO
	memoReportH := handlers.NewMemoReportHandler(db)
	memoReport := api.Group("/reports/memo")
	memoReport.Use(jwt)
	memoReport.Get("/reduce/memos", middleware.RequireMenuPermission(db, "MENU_MEMO_RPT_REDUCE", "read"), memoReportH.ListMemos)
	memoReport.Get("/reduce/memos/:id/lines", middleware.RequireMenuPermission(db, "MENU_MEMO_RPT_REDUCE", "read"), memoReportH.ListLines)
	memoReport.Post("/reduce/memos/:id/reduce", middleware.RequireMenuPermission(db, "MENU_MEMO_RPT_REDUCE", "update"), memoReportH.Reduce)

	// Purchase Order
	po := api.Group("/po")
	po.Use(jwt)
	po.Get("/search", goodsReceiptH.SearchApprovedPO)
	po.Get("/available-prs", poH.GetAvailablePRs)
	po.Get("/pr-lines/:pr_id", poH.GetPRLinesForPO)
	po.Get("/receivable", poH.GetReceivablePOs)
	po.Get("/line-items", poH.ListLineItems)
	po.Get("/export", poH.ExportSummary)
	po.Get("/list-export", poH.ListExport)
	po.Get("/cost-budget", poH.CostBudget)
	po.Get("/cost-budget/:projectCode/cost-codes/:costSubgroupId/po-lines", poH.CostBudgetPOLines)
	po.Get("/:projectCode/cost-budget-detail", poH.CostBudgetDetail)
	po.Get("/:projectCode/cost-budget-detail/:subgroupId/purchases", poH.CostBudgetDetailPurchases)
	po.Get("/", poH.List)
	po.Get("/:id", site.PO(), poH.Get)
	po.Patch("/:id/flag", site.PO(), poH.SetFlag)
	po.Get("/:id/receivable-lines", site.PO(), poH.GetReceivableLines)
	po.Post("/", poH.Create)
	po.Put("/:id", site.PO(), poH.Update)
	po.Delete("/:id", site.PO(), poH.Delete)
	po.Post("/:id/approve", site.PO(), middleware.RequireRole("MANAGER", "DIRECTOR", "MD", "ADMIN_CENTER"), poH.Approve)
	po.Put("/:id/edit-approved", site.PO(), poH.EditApprovedPO)
	po.Post("/:id/send", site.PO(), poH.Send)
	po.Put("/:id/deposit-paid", site.PO(), poH.SetDepositPaid)
	po.Post("/:id/lines", site.PO(), poH.AddLines)
	po.Put("/:id/lines/:line_id", site.PO(), poH.UpdateLine)
	po.Get("/:id/logs", site.PO(), poH.GetLogs)
	po.Get("/:id/print-data", site.PO(), poH.PrintData)
	po.Post("/:id/attachments", site.PO(), attachH.AddPO)
	po.Get("/:id/attachments", site.PO(), attachH.ListPO)
	po.Delete("/:id/attachments/:attach_id", site.PO(), attachH.DeletePO)
	// RegisterPOApprovalRoutes only adds PUT approve/reject/cancel here now — its GET "/" and
	// GET "/:id" (POApprovalHandler.List/GetDetail) were removed as unreachable dead code,
	// permanently shadowed by poH.List/poH.Get above. See internal/routes/po.go.
	RegisterPOApprovalRoutes(po, db)

	// Memo
	memo := api.Group("/memo", jwt)
	memo.Get("/", memoH.List)
	memo.Post("/", memoH.Create)
	memo.Get("/:id/available-lines", site.Memo(), memoH.AvailableLines)
	memo.Patch("/:id/flag", site.Memo(), memoH.SetFlag)
	memo.Get("/:id", site.Memo(), memoH.GetByID)
	memo.Put("/:id", site.Memo(), memoH.Update)
	memo.Delete("/:id", site.Memo(), memoH.Delete)
	memo.Post("/:id/submit", site.Memo(), memoH.Submit)
	memo.Post("/:id/approve", site.Memo(), memoH.Approve)
	memo.Patch("/:id/cancel", site.Memo(), memoH.Cancel)

	// Petty Cash Requisition (ใบเบิกเงินสดย่อย)
	// Material picker reuses GET /master/allMaterial (extended with an optional
	// project_code param for stock_on_hand) — no petty-cash-specific search endpoint.
	pc := api.Group("/petty-cash", jwt)
	pc.Get("/line-options", pettyCashH.LineOptions) // static — must stay before /:id
	pc.Get("/pending-approval", pettyCashH.PendingApproval) // static - must stay before /:id
	pc.Get("/covers", middleware.RequireMenuPermission(db, "MENU_PETTY_CASH_ADVANCE_CREATE", "read"), pettyCashH.ListCovers) // static - before /:id
	pc.Post("/covers", middleware.RequireMenuPermission(db, "MENU_PETTY_CASH_ADVANCE_CREATE", "read"), pettyCashH.CreateCover)
	pc.Get("/", pettyCashH.List)
	pc.Post("/", pettyCashH.Create)
	pc.Get("/:id/attachments", pettyCashH.ListAttachments)
	pc.Post("/:id/attachments", pettyCashH.AddAttachment)
	pc.Delete("/:id/attachments/:attId", pettyCashH.DeleteAttachment)
	pc.Get("/:id/approval-chain", pettyCashH.ApprovalChain)
	pc.Get("/:id", pettyCashH.Get)
	pc.Put("/:id", pettyCashH.Update)
	pc.Delete("/:id", pettyCashH.Delete)
	pc.Post("/:id/submit", pettyCashH.Submit)
	pc.Post("/:id/approve", pettyCashH.Approve)
	pc.Post("/:id/reject", pettyCashH.Reject)
	pc.Post("/:id/cancel", pettyCashH.Cancel)
	pc.Post("/:id/reopen", pettyCashH.Reopen)

	// GRN
	grn := api.Group("/grn")
	grn.Get("/", grnH.List)
	grn.Get("/reserve-number", jwt, goodsReceiptH.ReserveGRNNumber)
	grn.Post("/", grnH.Create)
	grn.Post("/:id/confirm", grnH.Confirm)
	grn.Get("/history", jwt, goodsReceiptH.History)
	grn.Post("/receive", jwt, goodsReceiptH.Receive)
	grn.Post("/:id/score", jwt, goodsReceiptH.Score)

	// Approvals & Audit
	approvals := api.Group("/approvals")
	approvals.Get("/pending", approvalH.Pending)
	approvals.Get("/my-pending-counts", jwt, approvalH.MyPendingCounts) // Memo/PO/WO approver-scoped badge counts
	approvals.Get("/logs", approvalH.Logs)
	approvals.Get("/audit", approvalH.AuditLogs)

	// Notifications (bell): REST + live WebSocket. The socket authenticates with ?token= (no headers on a browser WS).
	notificationH := handlers.NewNotificationHandler(db, cfg)
	notificationH.StartListener()
	notificationH.StartCalendarReminders()
	notifications := api.Group("/notifications", jwt)
	notifications.Get("/", notificationH.List)
	notifications.Get("/push/public-key", notificationH.PushPublicKey)
	notifications.Post("/push/subscribe", notificationH.PushSubscribe)
	notifications.Post("/push/unsubscribe", notificationH.PushUnsubscribe)
	notifications.Put("/read-all", notificationH.MarkAllRead) // static route before /:id/read
	notifications.Put("/:id/read", notificationH.MarkRead)
	api.Get("/ws/notifications", notificationH.WSAuth, notificationH.WS())

	// Admin: who receives phone notifications + per-user test push. /push-ack is public: the service worker has no
	// token, the one-time random token in the path is the whole authorisation.
	pushAdmin := api.Group("/admin/push-devices", jwt)
	pushAdmin.Get("/", middleware.RequireMenuPermission(db, "MENU_ADMIN_PUSH_DEVICES", "read"), notificationH.PushAdminList)
	pushAdmin.Get("/acks", middleware.RequireMenuPermission(db, "MENU_ADMIN_PUSH_DEVICES", "read"), notificationH.PushAdminAcks)
	pushAdmin.Post("/:userId/test", middleware.RequireMenuPermission(db, "MENU_ADMIN_PUSH_DEVICES", "write"), notificationH.PushAdminTest)
	api.Post("/push-ack/:token", notificationH.PushAck)

	// Approval Request — my-status (backs Approve/Reject button gating on the frontend)
	approvalReq := api.Group("/approval-request", jwt)
	approvalReq.Get("/:docType/:docId/my-status", approvalH.MyApprovalStatus)

	// Generic, config-driven Approve/Reject (approval_doc_types-based). New doc type =
	// approval_doc_types + approval_config rows, zero new Go code. Currently configured for
	// PO and MEMO; supersedes po_approval.go/memo.go's Approve for those two doc types, but
	// the old handlers are left registered and unused-by-frontend for now (rollback safety).
	genericApprovalH := handlers.NewGenericApprovalHandler(db)
	genericApprovalH.SetPostApprove("PR", prH.PostApprove) // PR reserves stock when it is approved
	genericApproval := api.Group("/approval", jwt)
	// PETTY_CASH is handled by its own Approve/Reject (writes approval_log + approver remark, Thai errors);
	// registered BEFORE the generic /:docType routes so Fiber matches these first.
	genericApproval.Put("/PETTY_CASH/:docId/approve", pettyCashH.Approve)
	genericApproval.Put("/PETTY_CASH/:docId/reject", pettyCashH.Reject)
	genericApproval.Put("/:docType/:docId/approve", genericApprovalH.Approve)
	genericApproval.Put("/:docType/:docId/reject", genericApprovalH.Reject)

	// Users
	users := api.Group("/users")
	users.Use(jwt)
	users.Get("/allUser", usersH.List)
	users.Get("/options", usersH.Options) // static, before /users/:id
	users.Get("/:id", usersH.Get)
	users.Get("/:id/signature", usersH.GetSignature)
	users.Post("/", middleware.RequireRole("ADMIN_CENTER"), usersH.Create)
	users.Post("/:id/signature", middleware.RequireRole("ADMIN_CENTER"), usersH.UploadSignature)
	users.Put("/:id", middleware.RequireRole("ADMIN_CENTER"), usersH.Update)
	users.Put("/:id/roles", middleware.RequireRole("ADMIN_CENTER"), usersH.UpdateRoles)
	users.Put("/:id/password", middleware.RequireRole("ADMIN_CENTER"), usersH.ResetPassword)
	users.Delete("/:id", middleware.RequireRole("ADMIN_CENTER"), usersH.Delete)
	users.Delete("/:id/signature", middleware.RequireRole("ADMIN_CENTER"), usersH.DeleteSignature)
	users.Get("/:id/approval-limits", middleware.RequireRole("ADMIN_CENTER"), usersH.GetApprovalLimits)
	users.Put("/:id/approval-limits", middleware.RequireRole("ADMIN_CENTER"), usersH.UpdateApprovalLimits)
	users.Get("/:id/warehouses", middleware.RequireRole("ADMIN_CENTER"), usersH.GetWarehouses)
	users.Put("/:id/warehouses", middleware.RequireRole("ADMIN_CENTER"), usersH.UpdateWarehouses)

	// Material Code Management (unit → group → subgroup → mat_name → spec → brand → material_code)
	mc := api.Group("/matcode")
	mc.Get("/units", matH.ListUnits)
	mc.Get("/units/:code", matH.GetUnit)
	mc.Post("/units", matH.UpsertUnit)
	mc.Delete("/units/:code", matH.DeleteUnit)

	mc.Get("/subgroups", matH.ListSubgroups)
	mc.Get("/subgroups/:code", matH.GetSubgroup)
	mc.Post("/subgroups", matH.UpsertSubgroup)
	mc.Delete("/subgroups/:code", matH.DeleteSubgroup)

	mc.Get("/matnames", matH.ListMatNames)
	mc.Get("/matnames/:subgroup/:code", matH.GetMatName)
	mc.Post("/matnames", matH.UpsertMatName)
	mc.Delete("/matnames/:subgroup/:code", matH.DeleteMatName)

	mc.Get("/specs", matH.ListSpecSizes)
	mc.Get("/specs/:matname/:code", matH.GetSpecSize)
	mc.Post("/specs", matH.UpsertSpecSize)
	mc.Delete("/specs/:matname/:code", matH.DeleteSpecSize)

	mc.Get("/brands", matH.ListBrands)
	mc.Get("/brands/:code", matH.GetBrand)
	mc.Post("/brands", matH.UpsertBrand)
	mc.Delete("/brands/:code", matH.DeleteBrand)

	mc.Get("/codes", matH.ListMaterialCodes)
	mc.Get("/codes/:code", matH.GetMaterialCode)
	mc.Post("/codes", matH.CreateMaterialCode)
	mc.Put("/codes/:code", matH.UpdateMaterialCode)
	mc.Delete("/codes/:code", matH.DeleteMaterialCode)

	// Groups
	groups := api.Group("/groups", jwt)
	groups.Get("/", groupH.ListGroups)
	groups.Get("/:code", groupH.GetGroup)
	groups.Post("/", groupH.CreateGroup)
	groups.Put("/:code", groupH.UpdateGroup)
	groups.Delete("/:code", groupH.DeleteGroup)

	// Stock Management
	stockItemH := handlers.NewStockItemHandler(db)
	stockItemImgH := handlers.NewStockItemImageHandler(db)
	stockInvH := handlers.NewStockInventoryHandler(db)
	stockTxnH := handlers.NewStockTransactionHandler(db)
	// Borrow & Return retired (2026-09-25): /stock/borrow routes intentionally unregistered — see stock_borrow.go
	// (kept, reversible). Its rollupStockItemQty would zero stock_item.qty while stock_inventory is empty.
	stockResH := handlers.NewStockReservationHandler(db)

	stock := api.Group("/stock", jwt)

	// Project-first Stock page (/master/stock): project list -> balance -> history. Registered before
	// the other /stock routes; the two stock systems are returned typed by `source`, never UNIONed.
	// เอกสารแจ้งซ่อม > 5.1 บันทึกการแจ้งซ่อม (migration 076)
	repairH := handlers.NewRepairRequestHandler(db)
	repair := api.Group("/repair-requests", jwt)
	repair.Get("/", middleware.RequireMenuPermission(db, "MENU_REPAIR_REQUEST", "read"), repairH.List)
	// อุปกรณ์ dropdown = asset categories, readable with the repair menu's own permission (static path before /:id)
	repair.Get("/categories", middleware.RequireMenuPermission(db, "MENU_REPAIR_REQUEST", "read"), handlers.NewAssetHandler(db).Categories)
	repair.Post("/", middleware.RequireMenuPermission(db, "MENU_REPAIR_REQUEST", "write"), repairH.Create)
	repair.Get("/:id", middleware.RequireMenuPermission(db, "MENU_REPAIR_REQUEST", "read"), repairH.Get)
	repair.Put("/:id", middleware.RequireMenuPermission(db, "MENU_REPAIR_REQUEST", "write"), repairH.Update)

	// Memo PD (Production) — Memo > 1.2 (migration 086). No list yet.
	memoPDH := handlers.NewMemoPDHandler(db)
	memoPD := api.Group("/memo-pd", jwt)
	memoPD.Post("/", middleware.RequireMenuPermission(db, "MENU_MEMO_PD_CREATE", "write"), memoPDH.Create)
	memoPD.Get("/", middleware.RequireMenuPermission(db, "MENU_MEMO_PD_LIST", "read"), memoPDH.List)
	memoPD.Get("/for-pr", middleware.RequireMenuPermission(db, "MENU_PR_CREATE", "write"), memoPDH.ForPR)
	memoPD.Get("/:id/pr-lines", middleware.RequireMenuPermission(db, "MENU_PR_CREATE", "write"), memoPDH.PRLines)
	memoPD.Get("/product-status", middleware.RequireMenuPermission(db, "MENU_MEMO_PD_STATUS", "read"), memoPDH.ProductStatus)
	memoPD.Get("/approval", middleware.RequireMenuPermission(db, "MENU_MEMO_PD_APPROVAL", "read"), memoPDH.ListApproval)
	memoPD.Get("/:id", memoPDH.Get) // read right of 1.2 / 2.2 / 3.2 is checked inside the handler
	memoPD.Put("/scrap-sheet-printed", middleware.RequireMenuPermission(db, "MENU_MEMO_PD_LIST", "read"), memoPDH.ScrapSheetPrinted)
	memoPD.Put("/:id/approve", middleware.RequireMenuPermission(db, "MENU_MEMO_PD_APPROVAL", "write"), memoPDH.Approve)
	memoPD.Put("/:id/ic-record", middleware.RequireMenuPermission(db, "MENU_MEMO_PD_APPROVAL", "write"), memoPDH.IcRecord)
	memoPD.Put("/:id/check-printed", memoPDH.CheckPrinted) // visibility checked inside
	memoPD.Put("/:id/items/:itemId/reject", middleware.RequireMenuPermission(db, "MENU_PR_CREATE", "write"), memoPDH.RejectItem)
	memoPD.Delete("/:id/items/:itemId", memoPDH.RemoveRejectedItem) // creator / admin: checked inside
	memoPD.Put("/:id/reject", middleware.RequireMenuPermission(db, "MENU_MEMO_PD_APPROVAL", "write"), memoPDH.Reject)
	memoPD.Put("/:id", memoPDH.Update) // creator (1.2 write) / assigned approver while pending / admin: checked inside
	memoPD.Delete("/:id", middleware.RequireMenuPermission(db, "MENU_MEMO_PD_LIST", "delete"), memoPDH.Delete)

	// Asset register — IC > คลัง > คลัง Asset (migration 074). Static paths before /:id.
	assetH := handlers.NewAssetHandler(db)
	asset := api.Group("/asset", jwt)
	asset.Get("/categories", middleware.RequireMenuPermission(db, "MENU_IC_STOCK_ASSET", "read"), assetH.Categories)
	asset.Get("/materials", middleware.RequireMenuPermission(db, "MENU_IC_STOCK_ASSET", "read"), assetH.Materials)
	asset.Get("/", middleware.RequireMenuPermission(db, "MENU_IC_STOCK_ASSET", "read"), assetH.List)
	asset.Post("/", middleware.RequireMenuPermission(db, "MENU_IC_STOCK_ASSET", "write"), assetH.Create)
	asset.Post("/bulk", middleware.RequireMenuPermission(db, "MENU_IC_STOCK_ASSET", "write"), assetH.BulkCreate)
	asset.Get("/:id/movements", middleware.RequireMenuPermission(db, "MENU_IC_STOCK_ASSET", "read"), assetH.Movements)
	asset.Put("/:id", middleware.RequireMenuPermission(db, "MENU_IC_STOCK_ASSET", "update"), assetH.Update)

	stockByProjectH := handlers.NewStockByProjectHandler(db)
	stock.Get("/by-project", stockByProjectH.ListProjects)
	stock.Get("/by-project/:projectCode/balance", site.ProjectCode(), stockByProjectH.GetBalance)
	stock.Get("/warehouse-items", site.Warehouse(), stockByProjectH.ListWarehouseItems) // Master > คลังสินค้า: list of one warehouse
	stock.Get("/by-project/:projectCode/transactions", site.ProjectCode(), stockByProjectH.ListTransactions)

	// Item Master
	stock.Get("/categories", stockItemH.ListCategories)
	stock.Get("/items", stockItemH.List)
	stock.Get("/lookup", stockItemH.Lookup)
	stock.Post("/items", stockItemH.Create)
	stock.Post("/items/import", stockItemH.ImportExcel)
	stock.Post("/items/bulk/preview", stockItemH.PreviewImportExcel)
	// Master > คลังสินค้า: Excel upload into ONE warehouse, Update (overwrite qty) or Add (add on top)
	stock.Post("/warehouse-upload/preview", stockItemH.PreviewWarehouseUpload)
	stock.Post("/warehouse-upload/apply", stockItemH.ApplyWarehouseUpload)
	stock.Get("/items/:id", stockItemH.GetByID)
	stock.Put("/items/:id", stockItemH.Update)
	stock.Delete("/items/:id", stockItemH.SoftDelete)

	stock.Post("/items/:id/images", stockItemImgH.UploadImages)
	stock.Get("/items/:id/images", stockItemImgH.ListImages)
	stock.Put("/items/:id/images/:image_id/primary", stockItemImgH.SetPrimary)
	stock.Delete("/items/:id/images/:image_id", stockItemImgH.DeleteImage)

	// Inventory
	stock.Get("/inventory", stockInvH.List)
	stock.Post("/inventory/adjust", stockInvH.AdjustStock)
	stock.Post("/inventory/batch-lookup", stockInvH.BatchLookup)
	stock.Post("/inventory/transfer", stockInvH.Transfer)

	// Transactions
	stock.Get("/transactions", stockTxnH.List)
	stock.Post("/transactions", stockTxnH.Create)

	// Reservation
	stock.Get("/reservations", stockResH.List)
	stock.Post("/reservations", stockResH.Create)
	stock.Post("/reservations/:id/cancel", stockResH.Cancel)

	// Requisition (ใบเบิกของ)
	requisitionH := handlers.NewRequisitionHandler(db)
	requisition := api.Group("/requisition", jwt)
	requisition.Get("/", requisitionH.List)
	requisition.Get("/reserve-number", requisitionH.ReserveReqNumber)
	requisition.Post("/", requisitionH.Create)
	requisition.Get("/history", requisitionH.History)
	requisition.Get("/:id", requisitionH.Get)
	requisition.Post("/:id/confirm", middleware.RequireRole("STOCK", "ADMIN"), requisitionH.Confirm)
	requisition.Post("/:id/cancel", requisitionH.Cancel)

	// Customer Master
	customerH := handlers.NewCustomerHandler(db)
	customer := api.Group("/customer", jwt)
	customer.Get("/", customerH.List)
	customer.Post("/", customerH.Create)
	customer.Post("/import", customerH.Import)
	customer.Get("/import/template", customerH.ImportTemplate)
	customer.Get("/:id", customerH.Get)
	customer.Put("/:id", customerH.Update)
	customer.Delete("/:id", middleware.RequireMenuPermission(db, "MENU_MASTER_CUSTOMER", "delete"), customerH.Delete)

	// Customer master under /master (same handlers; JWT via the master group, like Supplier).
	// Permission = menu MENU_MASTER_CUSTOMER (user > role > dept precedence). /import is a static
	// route and is registered before every /:id route.
	const customerMenu = "MENU_MASTER_CUSTOMER"
	master.Get("/customer", customerH.List)
	master.Post("/customer", middleware.RequireMenuPermission(db, customerMenu, "write"), customerH.Create)
	master.Post("/customer/import", middleware.RequireMenuPermission(db, customerMenu, "write"), customerH.ImportRows)
	master.Get("/customer/:id", customerH.Get)
	master.Put("/customer/:id", middleware.RequireMenuPermission(db, customerMenu, "update"), customerH.Update)
	master.Delete("/customer/:id", middleware.RequireMenuPermission(db, customerMenu, "delete"), customerH.Delete)

	// Work Order (หนังสือสั่งจ้าง) — approve/reject goes through the generic engine
	// (PUT /approval/WO/:id/approve|reject), not a route here.
	workOrderH := handlers.NewWorkOrderHandler(db)
	workOrder := api.Group("/work-order", jwt)
	workOrder.Get("/", workOrderH.List)
	workOrder.Get("/reserve-number", workOrderH.ReserveWONumber)
	workOrder.Get("/wht-defaults", workOrderH.WhtDefaults)
	workOrder.Get("/available-prs", workOrderH.AvailablePRs)
	workOrder.Post("/", workOrderH.Create)
	workOrder.Get("/:id", site.WO("id"), workOrderH.Get)
	workOrder.Put("/:id", site.WO("id"), workOrderH.Update)
	workOrder.Put("/:id/edit-approved", site.WO("id"), workOrderH.EditApproved)
	workOrder.Post("/:id/submit", site.WO("id"), workOrderH.Submit)
	workOrder.Put("/:id/lines", site.WO("id"), workOrderH.UpdateLines)
	workOrder.Get("/:woId/payment-conditions", site.WO("woId"), workOrderH.GetPaymentConditions)
	workOrder.Get("/:id/attachments", site.WO("id"), workOrderH.ListAttachments)
	workOrder.Post("/:id/attachments", site.WO("id"), workOrderH.AddAttachment)
	workOrder.Delete("/:id/attachments/:attId", site.WO("id"), workOrderH.DeleteAttachment)
	workOrder.Post("/:woId/payment-conditions", site.WO("woId"), workOrderH.UpdatePaymentConditions)

	poReportH := handlers.NewPOReportHandler(db)
	poReport := api.Group("/po-report", jwt)
	poReport.Get("/history", poReportH.History)
	poReport.Get("/pending-receipt", poReportH.PendingReceipt)

	woContractorLogH := handlers.NewWOContractorLogHandler(db)
	woContractorLog := api.Group("/wo-contractor-log", jwt)
	woContractorLog.Post("/", woContractorLogH.Create)
	woContractorLog.Get("/by-wo/:woId", woContractorLogH.FindByWO)
	woContractorLog.Get("/summary/:woId", woContractorLogH.SummaryByWO)
	woContractorLog.Get("/by-po/:poId", woContractorLogH.FindByPO)
	woContractorLog.Get("/summary-po/:poId", woContractorLogH.SummaryByPO)
	woContractorLog.Get("/by-pc/:pcId", woContractorLogH.FindByPC)
	woContractorLog.Get("/summary-pc/:pcId", woContractorLogH.SummaryByPC)
	woContractorLog.Get("/lock/:kind/:docId", woContractorLogH.GetLock)
	woContractorLog.Get("/bills/:billId", woContractorLogH.GetBill)
	woContractorLog.Put("/bills/:billId", woContractorLogH.UpdateBill)
	woContractorLog.Get("/:id/bills", woContractorLogH.ListBills)
	woContractorLog.Get("/:id/invoices", woContractorLogH.ListInvoices)
	woContractorLog.Post("/:id/bills", woContractorLogH.CreateBill)
	woContractorLog.Get("/:id/attachments", woContractorLogH.ListAttachments)
	woContractorLog.Post("/:id/attachments", woContractorLogH.AddAttachment)
	woContractorLog.Delete("/:id/attachments/:attId", woContractorLogH.DeleteAttachment)
	woContractorLog.Get("/:id", woContractorLogH.Get)
	woContractorLog.Put("/:id", woContractorLogH.Update)

	financeH := handlers.NewFinanceHandler(db)
	finance := api.Group("/finance", jwt)
	finance.Get("/payments", financeH.ListPayableDocs)
	finance.Post("/payments", financeH.RecordPayment)
	finance.Post("/payments/:id/cancel", financeH.CancelPayment)
	finance.Get("/payments/:doc_type/:doc_id/log", financeH.GetPaymentLog)
	finance.Get("/payments/:doc_type/:doc_id/installments", financeH.GetInstallments)
	finance.Put("/payments/:doc_type/:doc_id/installments", financeH.SaveInstallments)
	finance.Get("/payments/:doc_type/:doc_id", financeH.GetPayableDoc)
	// Petty cash cover pages (ใบปะหน้า) on the finance payment tab: list, history, and pay a whole cover as one payment.
	finance.Get("/pc-covers", pettyCashH.ListCovers)
	finance.Get("/pc-covers/:id/payments", pettyCashH.ListCoverPayments)
	finance.Post("/pc-covers/:id/pay", pettyCashH.PayCover)

	// Stock Transfer (ย้ายคลัง)
	stockTransferH := handlers.NewStockTransferHandler(db)
	stockTransfer := api.Group("/stock-transfer", jwt)
	stockTransfer.Get("/history", stockTransferH.History)                      // static route before :id
	stockTransfer.Get("/reserve-number", stockTransferH.ReserveTransferNumber) // static route before :id
	stockTransfer.Get("/", stockTransferH.List)
	stockTransfer.Post("/", stockTransferH.Create)
	stockTransfer.Get("/:id", stockTransferH.Get)
	stockTransfer.Post("/:id/confirm", middleware.RequireRole("STOCK", "ADMIN"), stockTransferH.Confirm)
	stockTransfer.Post("/:id/cancel", stockTransferH.Cancel)

	// Role-Menu Permissions
	roleMenuH := handlers.NewRoleMenuPermissionHandler(db)
	roleMenu := api.Group("/role-menu-permissions")
	roleMenu.Get("/", roleMenuH.List)
	roleMenu.Post("/batch", roleMenuH.BatchUpsert)

	menusRoute := api.Group("/menus")
	menusRoute.Get("/", roleMenuH.ListMenus)

	// How To use (tutorial videos). Viewer: MENU_HOWTO_VIDEOS read + per-section menu permission (checked in the
	// handler). Manage: MENU_HOWTO_UPLOAD write/update/delete. The stream route is signed instead of JWT (a
	// <video> tag cannot send Authorization) and is registered on `api` directly, outside the jwt groups.
	howToH := handlers.NewHowToHandler(db, cfg)
	api.Get("/howto/videos/:id/stream", howToH.Stream)
	howTo := api.Group("/howto", jwt)
	howTo.Get("/sections", middleware.RequireMenuPermission(db, "MENU_HOWTO_VIDEOS", "read"), howToH.ListSections)
	howTo.Get("/videos/:id/stream-url", howToH.StreamURL)
	howTo.Get("/manage/sections", middleware.RequireMenuPermission(db, "MENU_HOWTO_UPLOAD", "read"), howToH.ManageSections)
	howTo.Post("/sections", middleware.RequireMenuPermission(db, "MENU_HOWTO_UPLOAD", "write"), howToH.CreateSection)
	howTo.Put("/sections/:id", middleware.RequireMenuPermission(db, "MENU_HOWTO_UPLOAD", "update"), howToH.UpdateSection)
	howTo.Delete("/sections/:id", middleware.RequireMenuPermission(db, "MENU_HOWTO_UPLOAD", "delete"), howToH.DeleteSection)
	howTo.Post("/sections/:id/videos", middleware.RequireMenuPermission(db, "MENU_HOWTO_UPLOAD", "write"), howToH.UploadVideo)
	howTo.Put("/videos/:id", middleware.RequireMenuPermission(db, "MENU_HOWTO_UPLOAD", "update"), howToH.UpdateVideo)
	howTo.Delete("/videos/:id", middleware.RequireMenuPermission(db, "MENU_HOWTO_UPLOAD", "delete"), howToH.DeleteVideo)

	// ใบแจ้งปัญหาการใช้งาน ERP. Reporter side = MENU_ERP_ISSUE (How To use: read = own tickets, write = create);
	// admin side = MENU_ERP_ISSUE_ADMIN (Administration: read = all tickets, update = status/reply/files).
	// NEW_MODULE approval goes through the generic PUT /approval/ERP_ISSUE/:id/approve|reject.
	erpIssueH := handlers.NewERPIssueHandler(db)
	erpIssues := api.Group("/erp-issues", jwt)
	erpIssues.Get("/me", erpIssueH.Me) // static, before /:id; only reports the caller's own rights
	// list: the handler checks MENU_ERP_ISSUE_ADMIN read for scope=all, MENU_ERP_ISSUE read otherwise
	erpIssues.Get("/", erpIssueH.List)
	erpIssues.Post("/", middleware.RequireMenuPermission(db, "MENU_ERP_ISSUE", "write"), erpIssueH.Create)
	// detail: no menu guard — the handler allows reporter / assigned approver / admin (an approver may lack the menu)
	erpIssues.Get("/:id", erpIssueH.Get)
	erpIssues.Put("/:id/status", middleware.RequireMenuPermission(db, "MENU_ERP_ISSUE_ADMIN", "update"), erpIssueH.UpdateStatus)

	// Approval Doc Types
	docTypeH := handlers.NewApprovalDocTypeHandler(db)
	docTypes := api.Group("/approval-doc-types")
	docTypes.Get("/", docTypeH.List)
	docTypes.Post("/", docTypeH.Create)
	docTypes.Patch("/:id", docTypeH.Toggle)

	// Approval Roles
	approvalRoleH := handlers.NewApprovalRoleHandler(db)
	approvalRoles := api.Group("/roles")
	approvalRoles.Get("/", approvalRoleH.List)
	approvalRoles.Post("/", approvalRoleH.Create)
	approvalRoles.Patch("/:id", approvalRoleH.Toggle)
	approvalRoles.Delete("/:id", approvalRoleH.Delete)

	// Approval Config
	approvalCfgH := handlers.NewApprovalConfigHandler(db)
	approvalCfg := api.Group("/approval-config")
	approvalCfg.Get("/", approvalCfgH.List)
	approvalCfg.Patch("/:id", approvalCfgH.Toggle)
	approvalCfg.Delete("/:id", approvalCfgH.Delete)
	approvalCfg.Post("/batch", approvalCfgH.BatchUpdate)

	// Approval Delegation (extra approvers, additive on top of role-based approval_config)
	approvalDelegationH := handlers.NewApprovalDelegationHandler(db)
	approvalDelegation := api.Group("/approval-delegation")
	approvalDelegation.Get("/", approvalDelegationH.List)
	approvalDelegation.Post("/", approvalDelegationH.Create)
	approvalDelegation.Delete("/:id", approvalDelegationH.Delete)

	// Departments
	// Department master. Reading needs only a login (dropdowns everywhere use it); changes are gated by the menu
	// permission MENU_ADMIN_DEPARTMENTS (user > role > dept precedence). No static sub-routes exist, and all
	// /:id routes come after the collection routes.
	deptH := handlers.NewDepartmentHandler(db)
	const deptMenu = "MENU_ADMIN_DEPARTMENTS"
	departments := api.Group("/departments", jwt)
	departments.Get("/", deptH.List)
	departments.Post("/", middleware.RequireMenuPermission(db, deptMenu, "write"), deptH.Create)
	departments.Put("/:id", middleware.RequireMenuPermission(db, deptMenu, "update"), deptH.Update)
	departments.Delete("/:id", middleware.RequireMenuPermission(db, deptMenu, "delete"), deptH.Delete)

	// Dept-Menu Permissions
	deptPermH := handlers.NewDeptMenuPermissionHandler(db)
	deptPerm := api.Group("/dept-menu-permissions")
	deptPerm.Get("/", deptPermH.List)
	deptPerm.Post("/batch", deptPermH.BatchUpsert)

	// User-Menu Permissions
	userPermH := handlers.NewUserMenuPermissionHandler(db)
	userPerm := api.Group("/user-menu-permissions")
	userPerm.Post("/batch", userPermH.BatchUpsert)
	userPerm.Delete("/", userPermH.DeleteByUser)

	// Effective Permissions
	effectiveH := handlers.NewEffectivePermissionHandler(db)
	api.Get("/permissions/effective", effectiveH.GetEffective)

	// Inventory Control (IC)
	icH := handlers.NewICHandler(db)
	ic := api.Group("/ic", jwt)
	ic.Get("/preparers", icH.ListPreparers)
	ic.Get("/projects", icH.ListProjects)
	icMoveH := handlers.NewIcProjectMovementHandler(db)
	ic.Get("/projects/by-code/:projectCode", site.ProjectCode(), icMoveH.GetProjectByCode)
	ic.Get("/projects/:projectId", site.ProjectID(), icH.GetProject)
	ic.Get("/projects/:projectId/pos", site.ProjectID(), icH.ListProjectPOs)
	ic.Get("/projects/:projectId/po-search-options", site.ProjectID(), icH.POSearchOptions)
	ic.Get("/pos/:poId/header", site.ICPO(), icH.RequireICPO, icH.GetPOHeader)
	ic.Get("/pos/:poId/documents", site.ICPO(), icH.RequireICPO, icH.ListPODocuments)
	ic.Get("/pos/:poId/receive-document", site.ICPO(), icH.RequireICPO, icH.GetReceiveDocument)
	ic.Post("/pos/:poId/receive-document", site.ICPO(), icH.RequireICPO, icH.SubmitReceiveDocument)
	ic.Get("/pos/:poId/receive-documents", site.ICPO(), icH.RequireICPO, icH.ListReceiveDocuments)
	ic.Get("/pos/:poId/receive-documents/:docId", site.ICPO(), icH.RequireICPO, icH.GetReceiveDocumentByID)
	ic.Delete("/pos/:poId/receive-documents/:docId", site.ICPO(), icH.RequireICPO, icH.DeleteReceiveDocument)
	ic.Put("/pos/:poId/receive-documents/:docId/rating", site.ICPO(), icH.RequireICPO, icH.RateReceiveDocument)
	ic.Get("/pos/:poId/receive-documents/:docId/lines", site.ICPO(), icH.RequireICPO, icH.GetReceiveDocumentLines)
	ic.Get("/pos/:poId/receive-lines", site.ICPO(), icH.RequireICPO, icH.ListReceiveLines)
	ic.Post("/pos/:poId/receive-lines/submit", site.ICPO(), icH.RequireICPO, icH.SubmitReceiveLines)
	ic.Get("/returns/:id", site.ICReturn(), icH.GetReturnDocument)
	ic.Get("/pos/:poId/returns", site.ICPO(), icH.RequireICPO, icH.ListReturnDocuments)
	ic.Post("/pos/:poId/return-lines", site.ICPO(), icH.RequireICPO, icH.SubmitReturnLines)
	ic.Get("/projects/:projectId/return-pos", site.ProjectID(), icH.ListReturnPOs)
	ic.Get("/pos/:poId/return-lines", site.ICPO(), icH.RequireICPO, icH.ListReturnLines)
	ic.Post("/pos/:poId/return-lines/submit", site.ICPO(), icH.RequireICPO, icH.SubmitReturnLines)

	// IC Project Movement (Issue/Transfer)
	ic.Get("/projects/:projectCode/job-codes", site.ProjectCode(), icMoveH.ListProjectJobCodes)
	ic.Get("/projects/:projectCode/movements", site.ProjectCode(), icMoveH.ListMovements)
	ic.Post("/projects/:projectCode/movements", site.ProjectCode(), icMoveH.CreateMovement)
	// Single-save flow (no movement id yet) — static paths MUST precede the /:id routes below.
	ic.Get("/projects/:projectCode/movements/available-materials", site.ProjectCode(), icMoveH.ListAvailableMaterialsNoMovement)
	ic.Post("/projects/:projectCode/movements/submit", site.ProjectCode(), icMoveH.SubmitMovementNew)
	ic.Get("/projects/:projectCode/movements/:id", site.Movement(), icMoveH.GetMovement)
	ic.Get("/projects/:projectCode/movements/:id/available-materials", site.Movement(), icMoveH.ListAvailableMaterials)
	ic.Get("/projects/:projectCode/cost-codes", site.ProjectCode(), icMoveH.ListProjectCostCodes)
	ic.Post("/projects/:projectCode/movements/:id/lines", site.Movement(), icMoveH.AddMovementLine)
	ic.Get("/projects/:projectCode/movements/:id/lines", site.Movement(), icMoveH.ListMovementLines)
	ic.Post("/projects/:projectCode/movements/:id/submit", site.Movement(), icMoveH.SubmitMovement)
	ic.Get("/projects/:projectCode/cost-transactions", site.ProjectCode(), icMoveH.ListCostTransactions)
	ic.Get("/projects/:projectCode/stock", site.ProjectCode(), icMoveH.ListProjectStock)

	// Health check
	app.Get("/health", func(c *fiber.Ctx) error {
		return c.JSON(fiber.Map{"status": "ok", "service": "erp-api"})
	})
}
