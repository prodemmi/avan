package router

import (
	"avan/internal/db/sqlc"
	"avan/internal/handlers"
	"avan/internal/middlewares"
	"avan/internal/services"
	"avan/views"
	"avan/views/developer"
	"avan/views/layout"
	"errors"
	"fmt"
	"net/http"
	"strings"

	errlog "avan/internal/errorlog"
	"github.com/gin-gonic/gin"
)

func (r Router) GenerateDashboardRoutes() {
	authMiddleware := middlewares.AuthMiddleware(r.AuthHandler.AuthService, r.WorkspaceHandler.WorkspaceService)
	dashboard := r.Server.Engine.Group("/dashboard", authMiddleware)
	{
		dashboard.GET("/", func(c *gin.Context) {
			// مقدار پیش‌فرض برای محتوای صفحه‌ی داشبورد
			nodes, healthy, unhealthy := r.AnalysisHandler.AnalysisService.GetNodeAnalysis()
			consumers := r.AnalysisHandler.AnalysisService.AnalysisRepository.Base.Config.RedisConsumerCount
			defaultContent := views.Home(views.HomeStatus{Nodes: nodes, Healthy: healthy, Unhealthy: unhealthy, Consumers: consumers})
			var items []layout.MenuItem
			base := layout.Layout(defaultContent, "", items)
			err := base.Render(c.Request.Context(), c.Writer)
			if err != nil {
				errlog.Error(err)
				c.AbortWithError(http.StatusInternalServerError, err)
			}
		})

	}
	developerRoutes := dashboard.Group("/developer", middlewares.PermissionMiddleware(r.UserHandler.UserService, "developer.read"))
	developerRoutes.GET("", r.developerIndex)
	developerRoutes.GET("/openapi.json", r.developerOpenAPI)
	dashboard.GET("/switch-workspace", func(c *gin.Context) {
		id, err := handlers.ConvertToInt64(c.Query("workspace-id"))
		workspaceValue, ok := c.Get("workspaces")
		workspaces, valid := workspaceValue.([]sqlc.Workspace)
		if err != nil || id <= 0 || !ok || !valid {
			errlog.Error(err)
			c.AbortWithStatus(http.StatusBadRequest)
			return
		}
		if !workspaceAllowed(workspaces, id) {
			c.AbortWithStatus(http.StatusForbidden)
			return
		}
		c.SetSameSite(http.SameSiteLaxMode)
		c.SetCookie("workspace_id", fmt.Sprint(id), 365*24*60*60, "/dashboard", "", c.Request.TLS != nil, true)
		c.Redirect(http.StatusSeeOther, "/dashboard/")
	})

	r.GenerateAuthRoutes(r.Server.Engine)
	r.GenerateApiRoutes(r.Server.Engine)
	r.GenerateApiKeyRoutes(dashboard)
	r.GenerateUserRoutes(dashboard)
	r.GenerateProviderRoutes(dashboard)
	r.GenerateWorkspaceRoutes(dashboard)
	r.GenerateLoadBalancingRoutes(dashboard)
	r.GenerateMessageRoutes(dashboard)
	r.GenerateAnalysisRoutes(dashboard)
	r.GenerateSettingsRoutes(dashboard)
}

func workspaceAllowed(workspaces []sqlc.Workspace, id int64) bool {
	for _, workspace := range workspaces {
		if workspace.ID == id {
			return true
		}
	}
	return false
}

func (r Router) selectedDeveloperWorkspace(c *gin.Context) ([]sqlc.Workspace, sqlc.Workspace, error) {
	userID := handlers.GetUserIDFromContext(c)
	workspaces, err := r.WorkspaceHandler.WorkspaceService.GetWorkspaces(c.Request.Context(), userID)
	if err != nil {
		errlog.Error(err)
		return nil, sqlc.Workspace{}, err
	}
	selectedID := handlers.GetWorkspaceIDFromContext(c)
	if requested := c.Query("workspace-id"); requested != "" {
		selectedID, err = handlers.ConvertToInt64(requested)
		if err != nil {
			errlog.Error(err)
			return nil, sqlc.Workspace{}, err
		}
	}
	for _, workspace := range workspaces {
		if workspace.ID == selectedID {
			return workspaces, workspace, nil
		}
	}
	return nil, sqlc.Workspace{}, errors.New("workspace not found")
}

func (r Router) selectedDeveloperProvider(c *gin.Context, workspace sqlc.Workspace) ([]sqlc.Provider, sqlc.Provider, error) {
	providers, err := r.ProviderHandler.ProviderService.GetProviders(workspace.ID, handlers.GetUserIDFromContext(c))
	if err != nil {
		errlog.Error(err)
		return nil, sqlc.Provider{}, err
	}
	if len(providers) == 0 {
		return providers, sqlc.Provider{}, nil
	}
	selected := providers[0]
	if requested := c.Query("provider-id"); requested != "" {
		id, err := handlers.ConvertToInt64(requested)
		if err != nil {
			errlog.Error(err)
			return nil, sqlc.Provider{}, err
		}
		for _, provider := range providers {
			if provider.ID == id {
				return providers, provider, nil
			}
		}
		return nil, sqlc.Provider{}, errors.New("provider not found")
	}
	return providers, selected, nil
}

func (r Router) developerOrigin(c *gin.Context) string {
	domain := r.AnalysisHandler.AnalysisService.AnalysisRepository.Base.Config.ServerDomain
	if domain == "" {
		domain = c.Request.Host
	}
	domain = strings.TrimSpace(domain)
	if domain == "" {
		return ""
	}
	if strings.HasPrefix(domain, "http://") || strings.HasPrefix(domain, "https://") {
		return strings.TrimRight(domain, "/")
	}
	scheme := "https"
	if c.Request.TLS == nil && !strings.Contains(domain, ".") {
		scheme = "http"
	}
	if forwarded := c.GetHeader("X-Forwarded-Proto"); forwarded != "" {
		scheme = strings.TrimSpace(strings.Split(forwarded, ",")[0])
	}
	return scheme + "://" + strings.TrimRight(domain, "/")
}

func (r Router) developerIndex(c *gin.Context) {
	workspaces, selected, err := r.selectedDeveloperWorkspace(c)
	if err != nil {
		errlog.Error(err)
		c.AbortWithStatus(http.StatusForbidden)
		return
	}
	providers, selectedProvider, err := r.selectedDeveloperProvider(c, selected)
	if err != nil {
		errlog.Error(err)
		c.AbortWithStatus(http.StatusNotFound)
		return
	}
	base := layout.Layout(developer.Index(workspaces, selected, providers, selectedProvider, r.developerOrigin(c)), "", nil)
	if err := base.Render(c.Request.Context(), c.Writer); err != nil {
		errlog.Error(err)
		c.AbortWithError(http.StatusInternalServerError, err)
	}
}

func (r Router) developerOpenAPI(c *gin.Context) {
	_, selected, err := r.selectedDeveloperWorkspace(c)
	if err != nil {
		errlog.Error(err)
		c.AbortWithStatus(http.StatusForbidden)
		return
	}
	_, selectedProvider, err := r.selectedDeveloperProvider(c, selected)
	if err != nil {
		errlog.Error(err)
		c.AbortWithStatus(http.StatusNotFound)
		return
	}
	providerType := services.ProviderTypeName(int32(selectedProvider.ConfigType))
	response := func(description string, schema, example any) gin.H {
		return gin.H{"description": description, "content": gin.H{"application/json": gin.H{"schema": schema, "example": example}}}
	}
	success := gin.H{"$ref": "#/components/schemas/Success"}
	failure := gin.H{"$ref": "#/components/schemas/Error"}
	nullableString := gin.H{"type": "string", "nullable": true}

	stringField := func(description, example string) gin.H {
		return gin.H{"type": "string", "description": description, "example": example}
	}
	boolField := func(description string) gin.H {
		return gin.H{"type": "boolean", "description": description, "default": false}
	}
	scheduleField := gin.H{"type": "string", "format": "date-time", "description": "Optional future RFC 3339 send time. Scheduled messages are queued for dispatch when due."}
	providerIDParam := gin.H{"name": "id", "in": "path", "required": true, "schema": gin.H{"type": "integer", "format": "int64"}, "description": "Enabled provider ID in the workspace authorized by the API key.", "example": selectedProvider.ID}
	messageIDParam := gin.H{"name": "messageId", "in": "path", "required": true, "schema": gin.H{"type": "integer", "format": "int64"}, "description": "Message ID."}
	retryField := boolField("Retry provider delivery and use the provider's load-balancing fallback chain.")
	quickField := boolField("When true the message is sent synchronously during this request and the response contains the final delivery result. When false the message is queued.")
	payloadField := gin.H{"type": "object", "additionalProperties": true, "description": "Opaque provider-specific metadata stored with the message."}

	requestSchemas := gin.H{
		"SendSMS": gin.H{
			"type": "object", "required": []string{"recipient", "text"},
			"properties": gin.H{
				"recipient":   stringField("Destination phone number in E.164 format.", "+989120000000"),
				"text":        stringField("SMS body.", "سلام از آوان"),
				"description": stringField("Alias for text.", ""),
				"retry":       retryField, "quick_send": quickField, "schedule_at": scheduleField, "payload": payloadField,
			},
		},
		"SendEmail": gin.H{
			"type": "object", "required": []string{"title", "description"},
			"properties": gin.H{
				"recipient":   stringField("Single email recipient.", "user@example.com"),
				"recipients":  gin.H{"type": "array", "items": gin.H{"type": "string", "format": "email"}, "description": "One or more recipients. Use instead of or together with recipient."},
				"title":       stringField("Email subject.", "فاکتور شما"),
				"description": stringField("Email body (plain text or HTML).", "<p>سلام</p>"),
				"cc":          gin.H{"type": "array", "items": gin.H{"type": "string", "format": "email"}},
				"bcc":         gin.H{"type": "array", "items": gin.H{"type": "string", "format": "email"}},
				"reply_to":    stringField("Reply-To address.", "support@example.com"),
				"attachments": gin.H{"type": "array", "items": gin.H{"type": "object", "required": []string{"filename"}, "properties": gin.H{"filename": stringField("Attachment file name.", "invoice.pdf"), "content_type": stringField("MIME type.", "application/pdf"), "data": stringField("Optional base64 content; only attachment metadata is stored.", "")}}},
				"retry":       retryField, "quick_send": quickField, "schedule_at": scheduleField, "payload": payloadField,
			},
		},
		"SendTelegram": gin.H{
			"type": "object", "required": []string{"recipient_id", "description"},
			"properties": gin.H{
				"recipient_id": stringField("Telegram chat ID.", "123456789"),
				"description":  stringField("Message text.", "سلام از آوان"),
				"text":         stringField("Alias for description.", ""),
				"keyboards":    gin.H{"type": "object", "additionalProperties": true, "description": "Optional inline keyboard definition stored with the message."},
				"retry":        retryField, "quick_send": quickField, "schedule_at": scheduleField, "payload": payloadField,
			},
		},
		"SendSlack": gin.H{
			"type": "object", "required": []string{"text"},
			"properties": gin.H{
				"text":        stringField("Message text.", "سلام از آوان"),
				"description": stringField("Alias for text.", ""),
				"payload":     payloadField,
				"retry":       retryField, "quick_send": quickField, "schedule_at": scheduleField,
			},
		},
		"SendWebhook": gin.H{
			"type": "object",
			"properties": gin.H{
				"text":        stringField("Message text; alias for description.", "سلام از آوان"),
				"description": stringField("Message text; alias for text.", ""),
				"recipient":   stringField("Optional destination identifier.", ""),
				"payload":     payloadField,
				"retry":       retryField, "quick_send": quickField, "schedule_at": scheduleField,
			},
		},
		"SendTest": gin.H{
			"type": "object", "required": []string{"text"},
			"properties": gin.H{
				"text":        stringField("Message text saved for review without external delivery.", "کد ورود شما ۱۲۳۴۵۶ است"),
				"description": stringField("Alias for text.", ""),
				"recipient":   stringField("Optional recipient identifier shown in the dashboard.", "+989120000000"),
				"payload":     payloadField,
				"retry":       retryField, "quick_send": quickField, "schedule_at": scheduleField,
			},
		},
	}
	requestExamples := gin.H{
		"sms":      gin.H{"summary": "SMS", "value": gin.H{"recipient": "+989120000000", "text": "سلام از آوان", "quick_send": true}},
		"email":    gin.H{"summary": "Email", "value": gin.H{"recipients": []string{"user@example.com"}, "title": "فاکتور شما", "description": "<p>سلام</p>", "reply_to": "support@example.com"}},
		"telegram": gin.H{"summary": "Telegram", "value": gin.H{"recipient_id": "123456789", "description": "سلام از آوان", "keyboards": gin.H{"inline_keyboard": []any{}}}},
		"slack":    gin.H{"summary": "Slack", "value": gin.H{"text": "سلام از آوان"}},
		"webhook":  gin.H{"summary": "Webhook", "value": gin.H{"text": "سلام از آوان", "payload": gin.H{"event": "welcome"}}},
		"test":     gin.H{"summary": "آزمایشی", "value": gin.H{"recipient": "+989120000000", "text": "کد ورود شما ۱۲۳۴۵۶ است", "quick_send": true}},
	}
	sendOperation := gin.H{
		"summary":     "Send a message through a workspace provider",
		"description": fmt.Sprintf("The API key authorizes workspace %s. The provider is selected by the URL path; Avan validates its payload and applies its load-balancing retries and fallbacks. Example provider: %s (%s, ID %d). Schema variants: SMS, Email, Telegram, Slack, Webhook, Test.", selected.Name, selectedProvider.Name, providerType, selectedProvider.ID),
		"security":    []gin.H{{"ApiKey": []string{}}},
		"parameters":  []gin.H{providerIDParam, {"name": "Idempotency-Key", "in": "header", "required": true, "schema": gin.H{"type": "string", "maxLength": 255}, "description": "Unique per logical send within the workspace. Reuse it only for retries of the same request."}},
		"requestBody": gin.H{"required": true, "content": gin.H{"application/json": gin.H{
			"schema":   gin.H{"oneOf": []gin.H{gin.H{"$ref": "#/components/schemas/SendSMS"}, gin.H{"$ref": "#/components/schemas/SendEmail"}, gin.H{"$ref": "#/components/schemas/SendTelegram"}, gin.H{"$ref": "#/components/schemas/SendSlack"}, gin.H{"$ref": "#/components/schemas/SendWebhook"}, gin.H{"$ref": "#/components/schemas/SendTest"}}},
			"examples": requestExamples,
		}}},
		"responses": gin.H{
			"200": response("Send completed synchronously (quick_send) or the idempotent message was already processed.", success, gin.H{"data": gin.H{"message_id": 123, "status": "sent", "duplicate": false, "error_count": 0, "fallback_provider_count": 0}}),
			"202": response("Message is pending or scheduled. Replaying an Idempotency-Key returns the existing state without sending again.", success, gin.H{"data": gin.H{"message_id": 123, "status": "pending", "duplicate": false}}),
			"400": response("Malformed JSON, a missing/invalid provider-specific field, a past schedule_at, or a missing Idempotency-Key.", failure, gin.H{"error": "email payload requires `title` (subject)"}),
			"401": response("Missing, invalid, or expired API key.", failure, gin.H{"error": "invalid or expired API key"}),
			"403": response("The provider is disabled or its provider/workspace security policy denied the request.", failure, gin.H{"error": "request rejected by provider security policy"}),
			"404": response("The requested provider is not in the API key's workspace.", failure, gin.H{"error": "provider not found in API key workspace"}),
			"409": response("The Idempotency-Key was already used with a different request.", failure, gin.H{"error": "idempotency key was already used with a different request"}),
			"502": response("Synchronous send failed on every eligible provider. The message is marked failed.", success, gin.H{"data": gin.H{"message_id": 123, "status": "failed", "duplicate": false, "error_count": 4, "fallback_provider_count": 1}}),
			"500": response("Provider, database, or queue failure.", failure, gin.H{"error": "description"}),
		},
	}
	deleteScheduledOperation := gin.H{
		"summary":     "Remove a future scheduled message",
		"description": "Deletes a scheduled message before dispatch. Messages that are due, queued, or already sent cannot be removed with this endpoint.",
		"security":    []gin.H{{"ApiKey": []string{}}},
		"parameters":  []gin.H{providerIDParam, messageIDParam},
		"responses": gin.H{
			"200": response("Scheduled message removed.", success, gin.H{"data": gin.H{"message_id": 123, "deleted": true}}),
			"400": response("Invalid provider or message ID.", failure, gin.H{"error": "invalid message ID"}),
			"401": response("Missing, invalid, or expired API key.", failure, gin.H{"error": "invalid or expired API key"}),
			"403": response("Provider security policy denied the request.", failure, gin.H{"error": "request rejected by provider security policy"}),
			"404": response("Message does not exist for this provider in the API key's workspace.", failure, gin.H{"error": "message not found"}),
			"409": response("Message is no longer scheduled for a future time.", failure, gin.H{"error": "message is no longer scheduled and cannot be removed"}),
		},
	}
	attemptSchema := gin.H{
		"type": "object",
		"properties": gin.H{
			"attempt_number":    gin.H{"type": "integer"},
			"provider_id":       gin.H{"type": "integer", "format": "int64"},
			"provider_name":     gin.H{"type": "string"},
			"provider_type":     gin.H{"type": "string"},
			"outcome":           gin.H{"type": "string", "enum": []string{"started", "success", "error"}},
			"error_code":        nullableString,
			"error_message":     nullableString,
			"provider_response": nullableString,
			"is_retry":          gin.H{"type": "boolean"},
			"is_fallback":       gin.H{"type": "boolean"},
			"started_at":        gin.H{"type": "string", "format": "date-time"},
			"finished_at":       gin.H{"type": "string", "format": "date-time", "nullable": true},
		},
	}
	detailSchema := gin.H{
		"type": "object", "required": []string{"data"},
		"properties": gin.H{"data": gin.H{"type": "object", "properties": gin.H{
			"id":                      gin.H{"type": "integer", "format": "int64"},
			"provider_id":             gin.H{"type": "integer", "format": "int64"},
			"provider_name":           gin.H{"type": "string"},
			"provider_type":           gin.H{"type": "string", "enum": []string{"sms", "email", "telegram", "slack", "webhook", "test"}},
			"recipient":               gin.H{"type": "string"},
			"title":                   gin.H{"type": "string"},
			"content":                 gin.H{"type": "string"},
			"payload":                 gin.H{"type": "object", "additionalProperties": true, "nullable": true},
			"status":                  gin.H{"type": "string", "enum": []string{"pending", "scheduled", "sent", "delivered", "failed", "read"}},
			"error":                   nullableString,
			"quick_send":              gin.H{"type": "boolean"},
			"error_count":             gin.H{"type": "integer"},
			"fallback_provider_count": gin.H{"type": "integer"},
			"api_key":                 gin.H{"type": "object", "properties": gin.H{"id": gin.H{"type": "integer", "format": "int64", "nullable": true}, "prefix": nullableString, "last4": nullableString}, "description": "API key reference only; the secret is never returned."},
			"created_at":              gin.H{"type": "string", "format": "date-time"},
			"queued_at":               gin.H{"type": "string", "format": "date-time", "nullable": true},
			"scheduled_at":            gin.H{"type": "string", "format": "date-time", "nullable": true},
			"sent_at":                 gin.H{"type": "string", "format": "date-time", "nullable": true},
			"delivered_at":            gin.H{"type": "string", "format": "date-time", "nullable": true},
			"failed_at":               gin.H{"type": "string", "format": "date-time", "nullable": true},
			"updated_at":              gin.H{"type": "string", "format": "date-time", "nullable": true},
			"attempts":                gin.H{"type": "array", "items": attemptSchema},
		}}},
	}
	inquiryOperation := gin.H{
		"summary":     "Get everything about a message",
		"description": "Returns the normalized request, provider, timestamps, counters, API key prefix (never the secret), and the full delivery-attempt history with saved errors.",
		"security":    []gin.H{{"ApiKey": []string{}}},
		"parameters":  []gin.H{providerIDParam, messageIDParam},
		"responses": gin.H{
			"200": response("Workspace-scoped message detail with attempt history.", detailSchema, gin.H{"data": gin.H{
				"id": 123, "provider_id": selectedProvider.ID, "provider_name": selectedProvider.Name, "provider_type": providerType,
				"recipient": "+989120000000", "title": "فاکتور شما", "content": "سلام", "payload": gin.H{"campaign": "welcome"},
				"status": "sent", "error": nil, "quick_send": true, "error_count": 1, "fallback_provider_count": 1,
				"api_key":    gin.H{"id": 7, "prefix": "avn_", "last4": "1a2b"},
				"created_at": "2026-12-01T09:30:00Z", "sent_at": "2026-12-01T09:30:02Z", "attempts": []gin.H{{
					"attempt_number": 1, "provider_id": selectedProvider.ID, "provider_name": selectedProvider.Name, "provider_type": providerType,
					"outcome": "error", "error_message": "provider unavailable", "is_retry": false, "is_fallback": false,
					"started_at": "2026-12-01T09:30:00Z", "finished_at": "2026-12-01T09:30:01Z",
				}},
			}}),
			"400": response("Invalid provider or message ID.", failure, gin.H{"error": "invalid message ID"}),
			"401": response("Missing, invalid, or expired API key.", failure, gin.H{"error": "invalid or expired API key"}),
			"403": response("Provider security policy denied the request.", failure, gin.H{"error": "request rejected by provider security policy"}),
			"404": response("Message does not exist for this provider in the API key's workspace.", failure, gin.H{"error": "message not found"}),
		},
	}
	c.JSON(http.StatusOK, gin.H{
		"openapi": "3.0.3",
		"info": gin.H{
			"title":       "Avan API",
			"version":     "2.0.0",
			"description": fmt.Sprintf("Workspace-scoped messaging API for %s. A valid API key authorizes its workspace; the provider is selected by the URL path (/api/providers/{id}/...). Example provider: %s (%s, ID %d). Supported provider payloads: SMS, Email, Telegram, Slack, Webhook.", selected.Name, selectedProvider.Name, providerType, selectedProvider.ID),
		},
		"servers": []gin.H{{"url": "/"}},
		"paths": gin.H{
			"/api/providers/{id}/send":              gin.H{"post": sendOperation},
			"/api/providers/{id}/messages/{messageId}": gin.H{"get": inquiryOperation, "delete": deleteScheduledOperation},
			"/health":                               gin.H{"get": gin.H{"summary": "Service health", "responses": gin.H{"200": response("Service is running.", gin.H{"type": "object", "properties": gin.H{"status": gin.H{"type": "string"}}}, gin.H{"status": "ok"})}}},
		},
		"components": gin.H{
			"securitySchemes": gin.H{"ApiKey": gin.H{"type": "apiKey", "in": "header", "name": "X-API-KEY"}},
			"schemas": gin.H{
				"Success":      gin.H{"type": "object", "required": []string{"data"}, "properties": gin.H{"data": gin.H{"type": "object", "additionalProperties": true}}},
				"Error":        gin.H{"type": "object", "required": []string{"error"}, "properties": gin.H{"error": gin.H{"type": "string"}}},
				"SendSMS":      requestSchemas["SendSMS"],
				"SendEmail":    requestSchemas["SendEmail"],
				"SendTelegram": requestSchemas["SendTelegram"],
				"SendSlack":    requestSchemas["SendSlack"],
				"SendWebhook":  requestSchemas["SendWebhook"],
			},
		},
	})
}
