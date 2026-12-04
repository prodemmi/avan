package router

import (
	"avan/internal/middlewares"
	"github.com/gin-gonic/gin"
)

func (r Router) GenerateProviderRoutes(group *gin.RouterGroup) {
	providers := group.Group("/providers", middlewares.PermissionMiddleware(r.UserHandler.UserService, "providers.manage"))
	{
		providers.GET("/", r.ProviderHandler.Index)
		providers.GET("/create/:type", r.ProviderHandler.Create)
		providers.GET("/:providerID/edit", r.ProviderHandler.Edit)

		providers.POST("/:providerID/edit", r.ProviderHandler.Update)
		providers.POST("/create/:type", r.ProviderHandler.Store)
		providers.POST("/:providerID/delete", r.ProviderHandler.Delete)
	}
}
