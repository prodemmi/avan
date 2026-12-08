package handlers

import (
	"avan/internal/db/sqlc"
	errlog "avan/internal/errorlog"
	"context"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"net/http"
	"strconv"
	"strings"
)

// RequestIsHTTPS reports whether the client connected over HTTPS. When TLS is
// terminated by a reverse proxy, Go only sees plain HTTP, so the proxy's
// X-Forwarded-Proto header is used as well.
func RequestIsHTTPS(c *gin.Context) bool {
	if c.Request.TLS != nil {
		return true
	}
	proto := c.GetHeader("X-Forwarded-Proto")
	if i := strings.Index(proto, ","); i >= 0 {
		proto = proto[:i]
	}
	return strings.EqualFold(strings.TrimSpace(proto), "https")
}

func GetUserIDFromContext(c *gin.Context) int64 {
	return int64(c.MustGet("user_id").(float64))
}

func GetWorkspaceFromContext(c *gin.Context) int64 {
	workspaceIDQuery, _ := c.GetQuery("workspace-id")
	workspaceID, _ := strconv.ParseInt(workspaceIDQuery, 10, 64)
	return workspaceID
}

func GetWorkspaceIDFromContext(c *gin.Context) int64 {
	_workspace, _ := c.Get("workspace")
	workspace := _workspace.(sqlc.Workspace)
	return workspace.ID
}

func ContextWithError(c *gin.Context, errors ...string) *gin.Context {
	c.Request = c.Request.WithContext(context.WithValue(c.Request.Context(), "errors", errors))
	return c
}

func ContextWithMessage(c *gin.Context, messages ...string) *gin.Context {
	c.Request = c.Request.WithContext(context.WithValue(c.Request.Context(), "messages", messages))
	return c
}

func ToTitle(s string) string {
	return strings.ToUpper(s[:1]) + strings.ToLower(s[1:])
}

func GetConfigTypeLabel(configType int64) string {
	switch configType {
	case 0:
		return "sms"
	case 1:
		return "email"
	case 2:
		return "telegram"
	case 3:
		return "slack"
	case 4:
		return "webhook"
	case 5:
		return "test"
	}
	return ""
}

func ConvertToInt64(input string) (int64, error) {
	i, err := strconv.ParseInt(input, 10, 64)
	if err != nil {
		errlog.Error(err)
		return 0, err
	}
	return i, nil
}

func ConvertToInt32(input string) (int32, error) {
	if strings.TrimSpace(input) == "" {
		return 0, nil
	}
	i, err := strconv.ParseInt(input, 10, 32)
	if err != nil {
		errlog.Error(err)
		return 0, err
	}
	return int32(i), nil
}

func SendUnprocessable(c *gin.Context, err error) {
	//c.AbortWithStatusJSON(http.StatusUnprocessableEntity, gin.H{"error": err.(string)})
}

func SendError(c *gin.Context, err error) {
	route := c.FullPath()
	if route == "" {
		route = c.Request.URL.Path
	}
	errlog.ErrorWith(err, "request failed",
		zap.String("method", c.Request.Method),
		zap.String("route", route),
		zap.Int("status", http.StatusInternalServerError),
	)
	c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{
		"error": err.Error(),
	})
}

func SendSuccess(c *gin.Context, data interface{}) {
	c.AbortWithStatusJSON(http.StatusOK, gin.H{
		"data": data,
	})
}
