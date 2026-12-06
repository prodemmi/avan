package handlers

import (
	"avan/internal/db/sqlc"
	"avan/internal/dto"
	errlog "avan/internal/errorlog"
	"avan/internal/notifiers"
	"avan/internal/services"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"github.com/gin-gonic/gin"
	"net/http"
	"strings"
	"time"
)

type ApiHandler struct {
	MessageService  services.MessageService
	ProviderService services.ProviderService
	Notifier        notifiers.Notifier
}

func (a ApiHandler) Send(c *gin.Context) {
	idempotencyKey, ok := requestIdempotencyKey(c)
	if !ok {
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "a valid Idempotency-Key header is required"})
		return
	}
	providerID, err := ConvertToInt64(c.Param("id"))
	if err != nil || providerID <= 0 {
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "invalid provider ID"})
		return
	}
	var body dto.SendRequest
	if err := c.ShouldBindJSON(&body); err != nil {
		errlog.Error(err)
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if body.ScheduleAt != nil && !body.ScheduleAt.After(time.Now()) {
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "schedule_at must be in the future"})
		return
	}

	apiKey, ok := apiKeyFromContext(c)
	if !ok {
		c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "invalid or expired API key"})
		return
	}
	workspaceID := GetWorkspaceIDFromContext(c)
	apiKeyProvider, err := a.ProviderService.GetProvider(apiKey.ProviderID)
	if err != nil || apiKeyProvider.WorkspaceID != workspaceID {
		errlog.Error(err)
		c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "API key provider is not available"})
		return
	}
	provider, err := a.ProviderService.GetProvider(providerID)
	if err != nil || provider.WorkspaceID != workspaceID {
		c.AbortWithStatusJSON(http.StatusNotFound, gin.H{"error": "provider not found in API key workspace"})
		return
	}
	if provider.ID != apiKey.ProviderID {
		c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "API key is not valid for this provider"})
		return
	}
	if !provider.Enabled {
		c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "provider is disabled"})
		return
	}
	if !a.providerPolicyAllows(c, provider.ID) {
		return
	}

	normalized, err := services.NormalizeSend(int32(provider.ConfigType), body)
	if err != nil {
		errlog.Error(err)
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	requestHash := sendRequestHash(provider.ID, body, normalized)
	input := dto.CreateMessageInput{
		WorkspaceID:    provider.WorkspaceID,
		ProviderID:     provider.ID,
		ApiKeyID:       &apiKey.ID,
		Recipient:      normalized.Recipient,
		Title:          normalized.Title,
		Content:        normalized.Content,
		Payload:        normalized.Payload,
		Retry:          body.Retry,
		QuickSend:      body.QuickSend,
		ScheduleAt:     body.ScheduleAt,
		IdempotencyKey: idempotencyKey,
		RequestHash:    requestHash,
	}
	message, created, err := a.MessageService.CreateIdempotentMessage(input)
	if errors.Is(err, services.ErrIdempotencyKeyConflict) {
		c.AbortWithStatusJSON(http.StatusConflict, gin.H{"error": err.Error()})
		return
	}
	if err != nil {
		errlog.Error(err)
		SendError(c, err)
		return
	}
	if !created {
		writeSendResult(c, message, true)
		return
	}
	if message.ScheduleAt != nil {
		writeSendResult(c, message, false)
		return
	}

	if body.QuickSend {
		err = a.Notifier.SendWithFailover(provider, message, body.Retry)
		if err != nil {
			errlog.Error(err)
			_ = a.MessageService.MarkMessageAsFailed(message.ID, err.Error())
			writeSendResult(c, failedMessage(message, err), false)
			return
		}
		if err := a.MessageService.MarkMessageAsSuccess(message.ID); err != nil {
			errlog.Error(err)
			SendError(c, err)
			return
		}
		message.Status = 0
		sentAt := time.Now()
		message.SentAt = &sentAt
		writeSendResult(c, message, false)
		return
	}

	if err := a.MessageService.EnqueueMessage(message); err != nil {
		errlog.Error(err)
		_ = a.MessageService.MarkMessageAsError(message.ID)
		SendError(c, err)
		return
	}
	writeSendResult(c, message, false)
}

func (a ApiHandler) Inquiry(c *gin.Context) {
	providerID, err := ConvertToInt64(c.Param("id"))
	if err != nil || providerID <= 0 {
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "invalid provider ID"})
		return
	}
	messageID, err := ConvertToInt64(c.Param("messageId"))
	if err != nil || messageID <= 0 {
		errlog.Error(err)
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "invalid message ID"})
		return
	}
	message, attempts, err := a.MessageService.GetMessageDetail(messageID, GetWorkspaceIDFromContext(c))
	if errors.Is(err, sql.ErrNoRows) || message.ProviderID != providerID {
		c.AbortWithStatusJSON(http.StatusNotFound, gin.H{"error": "message not found"})
		return
	}
	if err != nil {
		errlog.Error(err)
		SendError(c, err)
		return
	}
	apiKey, ok := apiKeyFromContext(c)
	if !ok || apiKey.ProviderID != providerID {
		c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "API key is not valid for this provider"})
		return
	}
	if !a.providerPolicyAllows(c, message.ProviderID) {
		return
	}

	history := make([]gin.H, 0, len(attempts))
	for _, attempt := range attempts {
		history = append(history, gin.H{
			"attempt_number":    attempt.AttemptNumber,
			"provider_id":       attempt.ProviderID,
			"provider_name":     attempt.ProviderName,
			"provider_type":     services.ProviderTypeName(int32(attempt.ProviderConfigType)),
			"outcome":           attempt.Outcome,
			"error_code":        attempt.ErrorCode,
			"error_message":     nullableString(attempt.ErrorMessage),
			"provider_response": nullableString(attempt.ProviderResponse),
			"is_retry":          attempt.IsRetry,
			"is_fallback":       attempt.IsFallback,
			"started_at":        attempt.StartedAt,
			"finished_at":       attempt.FinishedAt,
		})
	}

	c.JSON(http.StatusOK, gin.H{"data": gin.H{
		"id":                      message.ID,
		"provider_id":             message.ProviderID,
		"provider_name":           message.ProviderName,
		"provider_type":           services.ProviderTypeName(int32(message.ProviderConfigType)),
		"recipient":               message.Recipient,
		"title":                   message.Title,
		"content":                 message.Content,
		"payload":                 rawPayload(message.Payload),
		"status":                  messageStatusName(message.Status, message.ScheduleAt),
		"error":                   message.Error,
		"quick_send":              message.QuickSend,
		"error_count":             message.ErrorCount,
		"fallback_provider_count": message.FallbackProviderCount,
		"api_key": gin.H{
			"id":     nullableInt64(message.ApiKeyID),
			"prefix": nullableStringPtr(message.ApiKeyPrefix),
			"last4":  nullableStringPtr(message.ApiKeyLast4),
		},
		"created_at":   message.CreatedAt,
		"queued_at":    message.QueuedAt,
		"scheduled_at": message.ScheduleAt,
		"sent_at":      message.SentAt,
		"delivered_at": message.DeliveredAt,
		"failed_at":    message.FailedAt,
		"updated_at":   message.UpdatedAt,
		"attempts":     history,
	}})
}

func (a ApiHandler) DeleteScheduledMessage(c *gin.Context) {
	providerID, err := ConvertToInt64(c.Param("id"))
	if err != nil || providerID <= 0 {
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "invalid provider ID"})
		return
	}
	messageID, err := ConvertToInt64(c.Param("messageId"))
	if err != nil || messageID <= 0 {
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "invalid message ID"})
		return
	}
	workspaceID := GetWorkspaceIDFromContext(c)
	message, _, err := a.MessageService.GetMessageDetail(messageID, workspaceID)
	if errors.Is(err, sql.ErrNoRows) || message.ProviderID != providerID {
		c.AbortWithStatusJSON(http.StatusNotFound, gin.H{"error": "message not found"})
		return
	}
	if err != nil {
		errlog.Error(err)
		SendError(c, err)
		return
	}
	apiKey, ok := apiKeyFromContext(c)
	if !ok || apiKey.ProviderID != providerID {
		c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "API key is not valid for this provider"})
		return
	}
	if !a.providerPolicyAllows(c, message.ProviderID) {
		return
	}

	deleted, err := a.MessageService.DeleteScheduledMessage(messageID, workspaceID)
	if err != nil {
		errlog.Error(err)
		SendError(c, err)
		return
	}
	if !deleted {
		c.AbortWithStatusJSON(http.StatusConflict, gin.H{"error": "message is no longer scheduled and cannot be removed"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": gin.H{"message_id": messageID, "deleted": true}})
}

func (a ApiHandler) providerPolicyAllows(c *gin.Context, providerID int64) bool {
	policy, err := a.ProviderService.GetProviderSecurityPolicy(providerID)
	if err != nil {
		errlog.Error(err)
		c.AbortWithStatusJSON(http.StatusServiceUnavailable, gin.H{"error": "provider security policy is invalid or unavailable"})
		return false
	}
	value, exists := c.Get("api_key")
	apiKey, ok := value.(sqlc.ApiKey)
	if !exists || !ok {
		c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "invalid or expired API key"})
		return false
	}
	if !policy.Allows(c.ClientIP(), apiKey.ID) {
		c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "request rejected by provider security policy"})
		return false
	}
	return true
}

func apiKeyFromContext(c *gin.Context) (sqlc.ApiKey, bool) {
	value, exists := c.Get("api_key")
	apiKey, ok := value.(sqlc.ApiKey)
	return apiKey, exists && ok
}

func requestIdempotencyKey(c *gin.Context) (string, bool) {
	key := strings.TrimSpace(c.GetHeader("Idempotency-Key"))
	return key, key != "" && len(key) <= 255
}

func sendRequestHash(providerID int64, body dto.SendRequest, normalized dto.NormalizedSend) string {
	request, _ := json.Marshal(struct {
		ProviderID int64      `json:"provider_id"`
		Recipient  string     `json:"recipient"`
		Title      string     `json:"title"`
		Content    string     `json:"content"`
		Payload    string     `json:"payload"`
		QuickSend  bool       `json:"quick_send"`
		Retry      bool       `json:"retry"`
		ScheduleAt *time.Time `json:"schedule_at"`
	}{providerID, normalized.Recipient, normalized.Title, normalized.Content, normalized.Payload, body.QuickSend, body.Retry, body.ScheduleAt})
	hash := sha256.Sum256(request)
	return hex.EncodeToString(hash[:])
}

func writeSendResult(c *gin.Context, message sqlc.Message, duplicate bool) {
	status := messageStatusName(message.Status, message.ScheduleAt)
	statusCode := http.StatusAccepted
	if status == "sent" || status == "delivered" || status == "read" {
		statusCode = http.StatusOK
	} else if status == "failed" {
		statusCode = http.StatusBadGateway
	}
	c.JSON(statusCode, gin.H{"data": gin.H{
		"message_id":              message.ID,
		"status":                  status,
		"duplicate":               duplicate,
		"error":                   message.Error,
		"error_count":             message.ErrorCount,
		"fallback_provider_count": message.FallbackProviderCount,
		"scheduled_at":            message.ScheduleAt,
		"sent_at":                 message.SentAt,
	}})
}

func failedMessage(message sqlc.Message, err error) sqlc.Message {
	message.Status = 2
	reason := err.Error()
	message.Error = &reason
	return message
}

func messageStatusName(status int64, scheduleAt *time.Time) string {
	switch status {
	case 0:
		return "sent"
	case 1:
		if scheduleAt != nil {
			return "scheduled"
		}
		return "pending"
	case 2:
		return "failed"
	case 3:
		return "delivered"
	case 4:
		return "read"
	default:
		return "unknown"
	}
}

func nullableString(value sql.NullString) any {
	if !value.Valid {
		return nil
	}
	return value.String
}

func nullableStringPtr(value *string) any {
	if value == nil {
		return nil
	}
	return *value
}

func nullableInt64(value sql.NullInt64) any {
	if !value.Valid {
		return nil
	}
	return value.Int64
}

func rawPayload(value sql.NullString) any {
	if !value.Valid || value.String == "" {
		return nil
	}
	var payload any
	if err := json.Unmarshal([]byte(value.String), &payload); err != nil {
		errlog.Error(err)
		return value.String
	}
	return payload
}

func NewApiHandler(messageService services.MessageService, notifier notifiers.Notifier, providerService services.ProviderService) ApiHandler {
	return ApiHandler{MessageService: messageService, Notifier: notifier, ProviderService: providerService}
}
