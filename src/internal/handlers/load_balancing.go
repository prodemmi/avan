package handlers

import (
	"avan/internal/db/sqlc"
	"avan/internal/services"
	"avan/views/components"
	"avan/views/layout"
	"avan/views/providers"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"

	errlog "avan/internal/errorlog"
	"github.com/gin-gonic/gin"
)

type LoadBalancingHandler struct {
	LoadBalancingService services.LoadBalancingService
	ProviderService      services.ProviderService
}

func (h LoadBalancingHandler) Index(c *gin.Context) {
	workspaceID := GetWorkspaceIDFromContext(c)
	groups, err := h.LoadBalancingService.List(workspaceID)
	if err != nil {
		errlog.Error(err)
		c.AbortWithError(http.StatusInternalServerError, err)
		return
	}
	providerList, err := h.ProviderService.GetProviders(workspaceID, GetUserIDFromContext(c))
	if err != nil {
		errlog.Error(err)
		c.AbortWithError(http.StatusInternalServerError, err)
		return
	}
	health, err := h.LoadBalancingService.Health()
	if err != nil {
		errlog.Error(err)
		c.AbortWithError(http.StatusInternalServerError, err)
		return
	}
	page := components.PageData{Route: "providers", MaxResults: int32(len(groups)), Bucket: 10}
	consumerCount := h.LoadBalancingService.Repo.Base.Config.RedisConsumerCount
	base := layout.Layout(providers.LoadBalancing(groups, providerList, health, consumerCount, page), "", nil)
	if err := base.Render(c.Request.Context(), c.Writer); err != nil {
		errlog.Error(err)
		c.AbortWithError(http.StatusInternalServerError, err)
	}
}

func (h LoadBalancingHandler) Live(c *gin.Context) {
	workspaceID := GetWorkspaceIDFromContext(c)
	events, err := h.LoadBalancingService.LiveEvents(workspaceID)
	if err != nil {
		errlog.Error(err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "live delivery data is unavailable"})
		return
	}
	stats, err := h.LoadBalancingService.LiveStats(workspaceID)
	if err != nil {
		errlog.Error(err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "live delivery data is unavailable"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"events": events, "stats": stats})
}

func (h LoadBalancingHandler) Create(c *gin.Context) {
	providerList, ok := h.providers(c)
	if !ok {
		return
	}
	group := services.LoadBalancingGroupInput{
		MaxRetries:            3,
		RetryDelayMs:          500,
		BackoffMultiplier:     "2",
		MaxFallbacks:          10,
		OverallTimeoutSeconds: 60,
		Enabled:               true,
	}
	base := layout.Layout(providers.LoadBalancingForm(nil, group, providerList, h.LoadBalancingService.Repo.Base.Config.RedisConsumerCount), "", nil)
	if err := base.Render(c.Request.Context(), c.Writer); err != nil {
		errlog.Error(err)
		c.AbortWithError(http.StatusInternalServerError, err)
	}
}

func (h LoadBalancingHandler) Edit(c *gin.Context) {
	workspaceID := GetWorkspaceIDFromContext(c)
	id, err := ConvertToInt64(c.Param("id"))
	if err != nil {
		errlog.Error(err)
		c.AbortWithStatus(http.StatusNotFound)
		return
	}
	group, err := h.LoadBalancingService.Get(workspaceID, id)
	if err != nil {
		errlog.Error(err)
		c.AbortWithStatus(http.StatusNotFound)
		return
	}
	providerList, ok := h.providers(c)
	if !ok {
		return
	}
	input := services.LoadBalancingGroupInput{
		Name:                  group.Group.Name,
		ConfigType:            int32(group.Group.ConfigType),
		MaxRetries:            group.Group.MaxRetries,
		RetryDelayMs:          group.Group.RetryDelayMs,
		BackoffMultiplier:     group.Group.BackoffMultiplier,
		MaxFallbacks:          group.Group.MaxFallbacks,
		OverallTimeoutSeconds: group.Group.OverallTimeoutSeconds,
		Enabled:               group.Group.Enabled,
	}
	if len(group.Blueprint) > 0 {
		if err := json.Unmarshal(group.Blueprint, &input.RouteBlueprint); err != nil {
			errlog.Error(err)
			c.AbortWithStatus(http.StatusInternalServerError)
			return
		}
	}
	for _, member := range group.Members {
		input.Members = append(input.Members, services.LoadBalancingMemberInput{
			ProviderID:    member.ProviderID,
			Weight:        member.Weight,
			FallbackOrder: member.FallbackOrder,
			Enabled:       member.Enabled,
			CanvasX:       member.CanvasX,
			CanvasY:       member.CanvasY,
		})
	}
	base := layout.Layout(providers.LoadBalancingForm(&group, input, providerList, h.LoadBalancingService.Repo.Base.Config.RedisConsumerCount), "", nil)
	if err := base.Render(c.Request.Context(), c.Writer); err != nil {
		errlog.Error(err)
		c.AbortWithError(http.StatusInternalServerError, err)
	}
}

func (h LoadBalancingHandler) Store(c *gin.Context) {
	workspaceID := GetWorkspaceIDFromContext(c)
	input, ok := h.input(c, workspaceID)
	if !ok {
		h.Create(c)
		return
	}
	if _, err := h.LoadBalancingService.Create(workspaceID, input.AppID, input); err != nil {
		errlog.Error(err)
		c = ContextWithError(c, err.Error())
		h.Create(c)
		return
	}
	c.Redirect(http.StatusFound, "/dashboard/providers/load-balancing")
}

func (h LoadBalancingHandler) Update(c *gin.Context) {
	workspaceID := GetWorkspaceIDFromContext(c)
	id, err := ConvertToInt64(c.Param("id"))
	if err != nil {
		errlog.Error(err)
		c.AbortWithStatus(http.StatusNotFound)
		return
	}
	input, ok := h.input(c, workspaceID)
	if !ok {
		h.Edit(c)
		return
	}
	if _, err := h.LoadBalancingService.Update(workspaceID, id, input); err != nil {
		errlog.Error(err)
		c = ContextWithError(c, err.Error())
		h.Edit(c)
		return
	}
	c.Redirect(http.StatusFound, "/dashboard/providers/load-balancing")
}

func (h LoadBalancingHandler) Delete(c *gin.Context) {
	workspaceID := GetWorkspaceIDFromContext(c)
	id, err := ConvertToInt64(c.Param("id"))
	if err != nil {
		errlog.Error(err)
		c.AbortWithStatus(http.StatusNotFound)
		return
	}
	if err := h.LoadBalancingService.Delete(workspaceID, id); err != nil {
		errlog.Error(err)
		c.AbortWithError(http.StatusInternalServerError, err)
		return
	}
	c.Redirect(http.StatusFound, "/dashboard/providers/load-balancing")
}

func (h LoadBalancingHandler) providers(c *gin.Context) ([]sqlc.Provider, bool) {
	providerList, err := h.ProviderService.GetProviders(GetWorkspaceIDFromContext(c), GetUserIDFromContext(c))
	if err != nil {
		errlog.Error(err)
		c.AbortWithError(http.StatusInternalServerError, err)
		return nil, false
	}
	return providerList, true
}

func (h LoadBalancingHandler) input(c *gin.Context, workspaceID int64) (services.LoadBalancingGroupInput, bool) {
	configType, _ := strconv.ParseInt(c.PostForm("config_type"), 10, 32)
	if configType < 0 || configType > 5 {
		c = ContextWithError(c, "نوع گروه معتبر نیست")
		return services.LoadBalancingGroupInput{}, false
	}
	maxRetries, _ := strconv.ParseInt(c.PostForm("max_retries"), 10, 64)
	retryDelay, _ := strconv.ParseInt(c.PostForm("retry_delay_ms"), 10, 64)
	maxFallbacks, _ := strconv.ParseInt(c.PostForm("max_fallbacks"), 10, 64)
	overallTimeout, _ := strconv.ParseInt(c.PostForm("overall_timeout_seconds"), 10, 64)
	input := services.LoadBalancingGroupInput{
		Name:                  c.PostForm("name"),
		ConfigType:            int32(configType),
		MaxRetries:            maxRetries,
		RetryDelayMs:          retryDelay,
		BackoffMultiplier:     c.PostForm("backoff_multiplier"),
		MaxFallbacks:          maxFallbacks,
		OverallTimeoutSeconds: overallTimeout,
		Enabled:               c.PostForm("enabled") != "",
	}
	providerList, err := h.ProviderService.GetProviders(workspaceID, GetUserIDFromContext(c))
	if err != nil {
		errlog.Error(err)
		c.AbortWithError(http.StatusInternalServerError, err)
		return services.LoadBalancingGroupInput{}, false
	}
	for _, provider := range providerList {
		if provider.ConfigType != int64(configType) || c.PostForm(fmt.Sprintf("member_%d", provider.ID)) == "" {
			continue
		}
		if input.AppID == 0 {
			input.AppID = provider.AppID
		}
		weight, _ := strconv.ParseInt(c.PostForm(fmt.Sprintf("weight_%d", provider.ID)), 10, 64)
		order, _ := strconv.ParseInt(c.PostForm(fmt.Sprintf("order_%d", provider.ID)), 10, 64)
		x, _ := strconv.ParseInt(c.PostForm(fmt.Sprintf("canvas_x_%d", provider.ID)), 10, 64)
		y, _ := strconv.ParseInt(c.PostForm(fmt.Sprintf("canvas_y_%d", provider.ID)), 10, 64)
		input.Members = append(input.Members, services.LoadBalancingMemberInput{
			ProviderID:    provider.ID,
			Weight:        weight,
			FallbackOrder: order,
			Enabled:       c.PostForm(fmt.Sprintf("enabled_%d", provider.ID)) != "",
			CanvasX:       x,
			CanvasY:       y,
		})
	}
	if len(input.Members) == 0 {
		c = ContextWithError(c, "حداقل یک سرویس‌دهنده از نوع انتخاب‌شده را به گروه اضافه کنید")
		return services.LoadBalancingGroupInput{}, false
	}
	if blueprintJSON := c.PostForm("route_blueprint_json"); blueprintJSON != "" {
		if len(blueprintJSON) > 128*1024 || json.Unmarshal([]byte(blueprintJSON), &input.RouteBlueprint) != nil {
			c = ContextWithError(c, "نقشهٔ مسیر قابل خواندن نیست")
			return services.LoadBalancingGroupInput{}, false
		}
	}
	var postedEdges []struct {
		FromProviderID *int64 `json:"fromProviderId"`
		ToProviderID   int64  `json:"toProviderId"`
		Condition      string `json:"condition"`
	}
	if edgeJSON := c.PostForm("edges_json"); edgeJSON != "" {
		if err := json.Unmarshal([]byte(edgeJSON), &postedEdges); err != nil {
			c = ContextWithError(c, "اتصال‌های نمودار قابل خواندن نیستند")
			return services.LoadBalancingGroupInput{}, false
		}
	}
	for _, edge := range postedEdges {
		from := int64(0)
		if edge.FromProviderID != nil {
			from = *edge.FromProviderID
		}
		input.Edges = append(input.Edges, services.LoadBalancingFallbackEdgeInput{
			FromProviderID: from,
			ToProviderID:   edge.ToProviderID,
			Condition:      edge.Condition,
		})
	}
	return input, true
}

func NewLoadBalancingHandler(loadBalancingService services.LoadBalancingService, providerService services.ProviderService) LoadBalancingHandler {
	return LoadBalancingHandler{LoadBalancingService: loadBalancingService, ProviderService: providerService}
}
