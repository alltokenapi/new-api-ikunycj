package router

import (
	"github.com/QuantumNous/new-api/controller"
	"github.com/QuantumNous/new-api/middleware"

	"github.com/gin-gonic/gin"
)

// registerSupplyRoutes 挂载供应商中心（api-supply-hub 能力）的 /api/supply/* 接口。
// 一期统一使用 AdminAuth（管理员及以上），见设计文档 §8。
func registerSupplyRoutes(apiRouter *gin.RouterGroup) {
	supplyRoute := apiRouter.Group("/supply")
	supplyRoute.Use(middleware.AdminAuth())

	// 上游连接（端点/站点信息）
	upstreamRoute := supplyRoute.Group("/upstreams")
	{
		upstreamRoute.GET("", controller.GetSupplyUpstreams)
		upstreamRoute.POST("", controller.CreateSupplyUpstream)
		upstreamRoute.GET("/:id", controller.GetSupplyUpstream)
		upstreamRoute.PUT("/:id", controller.UpdateSupplyUpstream)
		upstreamRoute.DELETE("/:id", controller.DeleteSupplyUpstream)
		upstreamRoute.POST("/:id/test", controller.TestSupplyUpstream)
		upstreamRoute.POST("/test", controller.TestSupplyUpstream)
		upstreamRoute.POST("/:id/sync", controller.SyncSupplyUpstream)
		upstreamRoute.GET("/:id/catalog", controller.GetSupplyUpstreamCatalog)
	}

	// 同步任务
	supplyRoute.GET("/sync-jobs", controller.GetSupplySyncJobs)

	// 渠道绑定
	bindingRoute := supplyRoute.Group("/bindings")
	{
		bindingRoute.GET("", controller.GetSupplyBindings)
		bindingRoute.POST("", controller.CreateSupplyBinding)
		bindingRoute.POST("/provision", controller.ProvisionSupplyBinding)
		bindingRoute.POST("/:id/switch", controller.SwitchSupplyBinding)
		bindingRoute.POST("/:id/assign", controller.AssignSupplyBindingSupplier)
		bindingRoute.POST("/:id/archive", controller.ArchiveSupplyBinding)
		bindingRoute.POST("/:id/restore", controller.RestoreSupplyBinding)
		bindingRoute.POST("/:id/reconcile", controller.ReconcileSupplyBinding)
	}

	// 用量账本
	usageRoute := supplyRoute.Group("/usage")
	{
		usageRoute.GET("/summary", controller.GetSupplyUsageSummary)
		usageRoute.GET("/deltas", controller.GetSupplyUsageDeltas)
		usageRoute.GET("/readings", controller.GetSupplyUsageReadings)
		usageRoute.GET("/issues", controller.GetSupplyUsageIssues)
		usageRoute.POST("/issues/:id/resolve", controller.ResolveSupplyUsageIssue)
	}

	// 供应商标记
	supplyRoute.GET("/suppliers", controller.GetSupplySuppliers)
	supplyRoute.POST("/suppliers", controller.UpsertSupplySupplier)
	supplyRoute.DELETE("/suppliers", controller.DeleteSupplySupplier)
	supplyRoute.DELETE("/suppliers/:id", controller.DeleteSupplySupplier)

	// 配置
	supplyRoute.GET("/settings", controller.GetSupplySettings)
	supplyRoute.PUT("/settings", controller.UpdateSupplySettings)

	// 模型缺口与审计
	supplyRoute.GET("/model-gaps", controller.GetSupplyModelGaps)
	supplyRoute.GET("/audit-logs", controller.GetSupplyAuditLogs)
}
