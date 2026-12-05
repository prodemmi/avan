package router

import (
	"avan/internal/middlewares"
	"github.com/gin-gonic/gin"
)

func (r Router) GenerateApiRoutes(engine *gin.Engine) {
	apiKeyMiddleware := middlewares.ApiKeyMiddleware(r.ApiKeyHandler.ApiKeyService, r.ProviderHandler.ProviderService, r.WorkspaceHandler.WorkspaceService)

	api := engine.Group("/api", apiKeyMiddleware)
	{
		api.POST("/providers/:id/send", r.ApiHandler.Send)
		api.GET("/providers/:id/messages/:messageId", r.ApiHandler.Inquiry)
		api.DELETE("/providers/:id/messages/:messageId", r.ApiHandler.DeleteScheduledMessage)
	}
}
