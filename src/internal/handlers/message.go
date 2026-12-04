package handlers

import (
	"avan/internal/dto"
	"avan/internal/services"
	"avan/views/components"
	"avan/views/layout"
	"avan/views/messages"
	"database/sql"
	"errors"
	"net/http"
	"strconv"
	"time"

	errlog "avan/internal/errorlog"
	"github.com/gin-gonic/gin"
)

type MessageHandler struct {
	MessageService  services.MessageService
	ProviderService services.ProviderService
}

type messageListQuery struct {
	Page         int32   `form:"page"`
	Provider     *int64  `form:"provider"`
	Recipient    *string `form:"recipient"`
	Content      *string `form:"content"`
	Status       *int16  `form:"status"`
	HasErrors    string  `form:"has_errors"`
	UsedFallback string  `form:"used_fallback"`
	StartDate    string  `form:"start_date"`
	EndDate      string  `form:"end_date"`
}

func (q messageListQuery) filters(workspaceID int64) dto.MessageListFilters {
	return dto.MessageListFilters{
		WorkspaceID:  workspaceID,
		ProviderID:   q.Provider,
		Recipient:    q.Recipient,
		Content:      q.Content,
		Status:       q.Status,
		HasErrors:    queryFlag(q.HasErrors),
		UsedFallback: queryFlag(q.UsedFallback),
		From:         queryTime(q.StartDate),
		To:           queryTime(q.EndDate),
		Bucket:       10,
	}
}

func queryFlag(value string) *bool {
	if value == "" {
		return nil
	}
	enabled := value == "1" || value == "true" || value == "on"
	return &enabled
}

func queryTime(value string) *time.Time {
	if value == "" {
		return nil
	}
	if parsed, err := time.Parse(time.RFC3339, value); err == nil {
		return &parsed
	}
	if parsed, err := time.Parse("2006-01-02", value); err == nil {
		return &parsed
	}
	return nil
}

func (w MessageHandler) Index(c *gin.Context) {
	var query messageListQuery
	if err := c.ShouldBindQuery(&query); err != nil {
		errlog.Error(err)
		c = ContextWithError(c, err.Error())
	}
	filters := query.filters(GetWorkspaceIDFromContext(c))
	if query.Page > 0 {
		filters.Page = query.Page
	}

	messagesList, err := w.MessageService.GetMessages(filters)
	if err != nil {
		errlog.Error(err)
		c.AbortWithError(http.StatusInternalServerError, err)
		return
	}
	providersList, err := w.ProviderService.GetProviders(filters.WorkspaceID, GetUserIDFromContext(c))
	if err != nil {
		errlog.Error(err)
		c.AbortWithError(http.StatusInternalServerError, err)
		return
	}
	count, err := w.MessageService.MessageCount(filters)
	if err != nil {
		errlog.Error(err)
		c.AbortWithError(http.StatusInternalServerError, err)
		return
	}

	page := components.PageData{
		Route:       "messages",
		CurrentPage: filters.Page,
		MaxResults:  int32(count),
		Bucket:      filters.Bucket,
	}
	viewData := messages.FilterData{
		Provider:     query.Provider,
		Recipient:    query.Recipient,
		Content:      query.Content,
		Status:       query.Status,
		HasErrors:    query.HasErrors != "",
		UsedFallback: query.UsedFallback != "",
		StartDate:    query.StartDate,
		EndDate:      query.EndDate,
	}

	defaultContent := messages.Index(messagesList, providersList, viewData, page)
	base := layout.Layout(defaultContent, "", nil)
	if err := base.Render(c.Request.Context(), c.Writer); err != nil {
		errlog.Error(err)
		c.AbortWithError(http.StatusInternalServerError, err)
	}
}

func (w MessageHandler) Detail(c *gin.Context) {
	messageID, err := ConvertToInt64(c.Param("id"))
	if err != nil {
		errlog.Error(err)
		c.AbortWithStatus(http.StatusNotFound)
		return
	}
	message, attempts, err := w.MessageService.GetMessageDetail(messageID, GetWorkspaceIDFromContext(c))
	if errors.Is(err, sql.ErrNoRows) {
		c.AbortWithStatus(http.StatusNotFound)
		return
	}
	if err != nil {
		errlog.Error(err)
		c.AbortWithError(http.StatusInternalServerError, err)
		return
	}
	if err := messages.Detail(message, attempts).Render(c.Request.Context(), c.Writer); err != nil {
		errlog.Error(err)
		c.AbortWithError(http.StatusInternalServerError, err)
	}
}

func NewMessageHandler(messageService services.MessageService, providerService services.ProviderService) MessageHandler {
	return MessageHandler{MessageService: messageService, ProviderService: providerService}
}

func messageStatusLabel(status int64) string {
	switch status {
	case 0:
		return "ارسال شد"
	case 1:
		return "در صف"
	case 2:
		return "ناموفق"
	case 3:
		return "تحویل شد"
	case 4:
		return "خوانده شد"
	}
	return "نامشخص"
}

func messageProviderTypeLabel(configType int64) string {
	switch configType {
	case 0:
		return "پیامک"
	case 1:
		return "ایمیل"
	case 2:
		return "تلگرام"
	case 3:
		return "اسلک"
	case 4:
		return "وب‌هوک"
	case 5:
		return "آزمایشی"
	}
	return "نامشخص"
}

func int64Value(value sql.NullInt64) string {
	if !value.Valid {
		return "-"
	}
	return strconv.FormatInt(value.Int64, 10)
}
