package router

import (
	"avan/internal/middlewares"
	"github.com/gin-gonic/gin"
)

func (r Router) GenerateLoadBalancingRoutes(group *gin.RouterGroup) {
	loadBalancing := group.Group("/providers/load-balancing", middlewares.PermissionMiddleware(r.UserHandler.UserService, "providers.manage"))
	{
		loadBalancing.GET("", r.LoadBalancingHandler.Index)
		loadBalancing.GET("/create", r.LoadBalancingHandler.Create)
		loadBalancing.GET("/:id/edit", r.LoadBalancingHandler.Edit)
		loadBalancing.GET("/live", r.LoadBalancingHandler.Live)

		loadBalancing.POST("", r.LoadBalancingHandler.Store)
		loadBalancing.POST("/:id/edit", r.LoadBalancingHandler.Update)
		loadBalancing.POST("/:id/delete", r.LoadBalancingHandler.Delete)
	}
}
