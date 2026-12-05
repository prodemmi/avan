package router

import (
	"avan/internal/middlewares"
	"github.com/gin-gonic/gin"
)

func (r Router) GenerateApiRoutes(engine *gin.Engine) {
	apiKeyMiddleware := middlewares.ApiKeyMiddleware(r.ApiKeyHandler.ApiKeyService, r.ProviderHandler.ProviderService, r.WorkspaceHandler.WorkspaceService)

	api := engine.Group("/api", apiKeyMiddleware)
	{
		api.POST("/messages/send", r.ApiHandler.Send)
		api.GET("/messages/:id", r.ApiHandler.Inquiry)
		api.DELETE("/messages/:id", r.ApiHandler.DeleteScheduledMessage)
	}
}
