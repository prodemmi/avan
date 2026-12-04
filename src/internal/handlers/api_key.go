package handlers

import (
	"avan/internal/services"
	"avan/views/api_keys"
	"avan/views/components"
	"avan/views/layout"
	"fmt"
	"net/http"
	"strings"
	"time"

	errlog "avan/internal/errorlog"
	"github.com/gin-gonic/gin"
)

type ApiKeyHandler struct {
	ApiKeyService   services.ApiKeyService
	ProviderService services.ProviderService
}

func (h ApiKeyHandler) provider(c *gin.Context) (int64, string, bool) {
	providerID, err := ConvertToInt64(c.Param("providerID"))
	if err != nil || providerID <= 0 {
		errlog.Error(err)
		c.AbortWithStatus(http.StatusNotFound)
		return 0, "", false
	}
	provider, err := h.ProviderService.GetProvider(providerID)
	if err != nil || provider.WorkspaceID != GetWorkspaceIDFromContext(c) {
		errlog.Error(err)
		c.AbortWithStatus(http.StatusNotFound)
		return 0, "", false
	}
	return provider.ID, provider.Name, true
}

func (h ApiKeyHandler) Index(c *gin.Context) {
	providerID, providerName, ok := h.provider(c)
	if !ok {
		return
	}
	keys, err := h.ApiKeyService.GetApiKeys(providerID)
	if err != nil {
		errlog.Error(err)
		c.AbortWithError(http.StatusInternalServerError, err)
		return
	}
	page := components.PageData{Route: "providers", MaxResults: int32(len(keys)), Bucket: 10}
	base := layout.Layout(api_keys.Index(keys, providerID, providerName, page), "", nil)
	if err := base.Render(c.Request.Context(), c.Writer); err != nil {
		errlog.Error(err)
		c.AbortWithError(http.StatusInternalServerError, err)
	}
}

func (h ApiKeyHandler) Create(c *gin.Context) {
	providerID, providerName, ok := h.provider(c)
	if !ok {
		return
	}
	base := layout.Layout(api_keys.Create(providerID, providerName), "", nil)
	if err := base.Render(c.Request.Context(), c.Writer); err != nil {
		errlog.Error(err)
		c.AbortWithError(http.StatusInternalServerError, err)
	}
}

func (h ApiKeyHandler) Store(c *gin.Context) {
	providerID, providerName, ok := h.provider(c)
	if !ok {
		return
	}
	name := strings.TrimSpace(c.PostForm("name"))
	if name == "" {
		c = ContextWithError(c, "نام کلید الزامی است")
		h.Create(c)
		return
	}
	expireAt := expiryFromOption(c.PostForm("expire_at"))
	token, err := h.ApiKeyService.CreateToken()
	if err != nil {
		errlog.Error(err)
		c.AbortWithError(http.StatusInternalServerError, err)
		return
	}
	created, err := h.ApiKeyService.CreateApiKey(providerID, GetUserIDFromContext(c), name, token, expireAt)
	if err != nil || !created {
		errlog.Error(err)
		if err == nil {
			err = fmt.Errorf("could not create API key")
		}
		c = ContextWithError(c, err.Error())
		h.Create(c)
		return
	}
	base := layout.Layout(api_keys.Created(providerID, providerName, name, token), "", nil)
	if err := base.Render(c.Request.Context(), c.Writer); err != nil {
		errlog.Error(err)
		c.AbortWithError(http.StatusInternalServerError, err)
	}
}

func (h ApiKeyHandler) Delete(c *gin.Context) {
	providerID, _, ok := h.provider(c)
	if !ok {
		return
	}
	keyID, err := ConvertToInt64(c.Param("id"))
	if err != nil {
		errlog.Error(err)
		c.AbortWithStatus(http.StatusNotFound)
		return
	}
	if err := h.ApiKeyService.DeleteApiKey(keyID, providerID); err != nil {
		errlog.Error(err)
		c.AbortWithError(http.StatusInternalServerError, err)
		return
	}
	c.Redirect(http.StatusFound, fmt.Sprintf("/dashboard/providers/%d/api-keys", providerID))
}

func expiryFromOption(option string) *time.Time {
	var duration time.Duration
	switch option {
	case "0":
		duration = time.Hour
	case "1":
		duration = 4 * time.Hour
	case "2":
		duration = 24 * time.Hour
	case "3":
		duration = 7 * 24 * time.Hour
	case "4":
		duration = 30 * 24 * time.Hour
	case "5":
		duration = 90 * 24 * time.Hour
	default:
		return nil
	}
	value := time.Now().Add(duration)
	return &value
}

func NewApiKeyHandler(apiKeyService services.ApiKeyService, providerService services.ProviderService) ApiKeyHandler {
	return ApiKeyHandler{ApiKeyService: apiKeyService, ProviderService: providerService}
}
