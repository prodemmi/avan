package handlers

import (
	errlog "avan/internal/errorlog"
	"avan/internal/services"
	"avan/views/layout"
	"avan/views/settings"
	"encoding/json"
	"github.com/gin-gonic/gin"
	"net/http"
	"strconv"
	"strings"
)

type SettingHandler struct {
	SettingService services.SettingService
}

func (w SettingHandler) Index(c *gin.Context) {
	workspaceID := GetWorkspaceIDFromContext(c)
	list, err := w.SettingService.GetSettings(workspaceID)

	if err != nil {
		errlog.Error(err)
		c = ContextWithError(c, err.Error())
	}

	defaultContent := settings.Index(list)
	var items []layout.MenuItem
	base := layout.Layout(defaultContent, "", items)
	err = base.Render(c.Request.Context(), c.Writer)
	if err != nil {
		errlog.Error(err)
		c.AbortWithError(http.StatusInternalServerError, err)
	}
}

func (w SettingHandler) Update(c *gin.Context) {
	var body struct {
		Key             string  `form:"key"`
		Value           *string `form:"value"`
		IPAllowlist     string  `form:"ip_allowlist"`
		APIKeyAllowlist string  `form:"api_key_allowlist"`
	}

	sendError := func(err error) {
		if err != nil {
			errlog.Error(err)
			c = ContextWithError(c, err.Error())
			w.Index(c)
		}
	}

	if err := c.Bind(&body); err != nil {
		errlog.Error(err)
		sendError(err)
		return
	}
	if body.Key == services.APISecurityPolicySettingKey {
		ips := splitSettingsList(body.IPAllowlist)
		keyValues := splitSettingsList(body.APIKeyAllowlist)
		keys := make([]int64, 0, len(keyValues))
		for _, raw := range keyValues {
			id, err := strconv.ParseInt(raw, 10, 64)
			if err != nil || id <= 0 {
				errlog.Error(err)
				c = ContextWithError(c, "شناسه کلید API باید عددی مثبت باشد")
				w.Index(c)
				return
			}
			keys = append(keys, id)
		}
		encoded, err := json.Marshal(services.SecurityPolicy{IPAllowlist: ips, APIKeyAllowlist: keys})
		if err != nil {
			errlog.Error(err)
			c = ContextWithError(c, "سیاست امنیتی معتبر نیست")
			w.Index(c)
			return
		}
		value := string(encoded)
		if _, err := services.ParseSecurityPolicy(value); err != nil {
			errlog.Error(err)
			c = ContextWithError(c, err.Error())
			w.Index(c)
			return
		}
		body.Value = &value
	} else {
		switch body.Key {
		case "theme":
			if body.Value == nil || (*body.Value != "auto" && *body.Value != "light" && *body.Value != "dark") {
				c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "پوسته انتخاب‌شده معتبر نیست"})
				return
			}
		case "primary-color":
			if body.Value == nil {
				c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "رنگ اصلی لازم است"})
				return
			}
		default:
			c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "این تنظیم پشتیبانی نمی‌شود"})
			return
		}
	}

	workspaceID := GetWorkspaceIDFromContext(c)
	err := w.SettingService.UpdateSetting(workspaceID, body.Key, body.Value)
	if err != nil {
		errlog.Error(err)
		sendError(err)
		return
	}

	message := "تنظیمات ذخیره شد"
	c = ContextWithMessage(c, message)

	c.Redirect(http.StatusFound, c.Request.URL.String())
}

func splitSettingsList(value string) []string {
	entries := strings.FieldsFunc(value, func(r rune) bool { return r == '\n' || r == '\r' || r == ',' })
	result := make([]string, 0, len(entries))
	for _, entry := range entries {
		if entry = strings.TrimSpace(entry); entry != "" {
			result = append(result, entry)
		}
	}
	return result
}

func NewSettingHandler(settingService services.SettingService) SettingHandler {
	return SettingHandler{SettingService: settingService}
}
