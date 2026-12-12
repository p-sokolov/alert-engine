package rule

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

type Controller struct {
	service *Service
	daily   DailyDataSource
	events  *EventProcessor
}

func (c *Controller) SetEvents(p *EventProcessor) { c.events = p }

func (c *Controller) EvalTicks(ctx *gin.Context) {
	if c.events == nil {
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": "event processor is unavailable"})
		return
	}
	var body struct {
		Ticks []Tick `json:"ticks"`
	}
	if err := ctx.ShouldBindJSON(&body); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "invalid JSON: " + err.Error()})
		return
	}
	last := map[string]time.Time{}
	for i, t := range body.Ticks {
		if t.Symbol == "" || t.Timestamp.IsZero() {
			ctx.JSON(http.StatusBadRequest, gin.H{"error": fmt.Sprintf("ticks[%d]: invalid tick", i)})
			return
		}
		if prev, ok := last[t.Symbol]; ok && t.Timestamp.Before(prev) {
			ctx.JSON(http.StatusBadRequest, gin.H{"error": fmt.Sprintf("ticks[%d]: %s timestamp %s is before the previous tick", i, t.Symbol, t.Timestamp.Format(time.RFC3339Nano))})
			return
		}
		last[t.Symbol] = t.Timestamp
	}
	if err := c.events.Process(ctx.Request.Context(), body.Ticks); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	ctx.JSON(http.StatusOK, gin.H{"accepted": len(body.Ticks)})
}

func (c *Controller) Alerts(ctx *gin.Context) {
	if c.events == nil {
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": "event processor is unavailable"})
		return
	}
	var since *time.Time
	if raw := ctx.Query("since"); raw != "" {
		t, err := time.Parse(time.RFC3339, raw)
		if err != nil {
			ctx.JSON(http.StatusBadRequest, gin.H{"error": "since must be RFC3339"})
			return
		}
		since = &t
	}
	a, err := c.events.Alerts(ctx.Request.Context(), ctx.Param("userID"), since)
	if err != nil {
		ctx.Error(err)
		return
	}
	ctx.JSON(http.StatusOK, gin.H{"alerts": a})
}

func NewController(service *Service, daily ...DailyDataSource) *Controller {
	c := &Controller{service: service}
	if len(daily) > 0 {
		c.daily = daily[0]
	}
	return c
}

func (c *Controller) Backtest(ctx *gin.Context) {
	if c.daily == nil {
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": "daily data is unavailable"})
		return
	}
	days := 30
	if raw := ctx.Query("days"); raw != "" {
		if _, err := fmt.Sscanf(raw, "%d", &days); err != nil {
			ctx.JSON(http.StatusBadRequest, gin.H{"error": "days must be an integer"})
			return
		}
	}
	alerts, err := c.service.Backtest(ctx.Request.Context(), ctx.Param("userID"), ctx.Param("ruleID"), days, c.daily)
	if err != nil {
		if errors.As(err, new(*ValidationError)) {
			ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		if err.Error() == "rule not found" {
			ctx.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
			return
		}
		ctx.Error(err)
		return
	}
	ctx.JSON(http.StatusOK, gin.H{"alerts": alerts})
}

func (c *Controller) Create(ctx *gin.Context) {
	body, err := io.ReadAll(ctx.Request.Body)
	if err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "cannot read request body"})
		return
	}
	item, err := c.service.Create(ctx.Request.Context(), ctx.Param("userID"), body)
	if err != nil {
		if !errors.As(err, new(*ValidationError)) {
			ctx.Error(err)
			return
		}
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	ctx.JSON(http.StatusCreated, gin.H{"rule_id": item.ID})
}

func (c *Controller) List(ctx *gin.Context) {
	items, err := c.service.List(ctx.Request.Context(), ctx.Param("userID"))
	if err != nil {
		ctx.Error(err)
		return
	}
	response := make([]gin.H, 0, len(items))
	for _, item := range items {
		response = append(response, gin.H{"rule_id": item.ID, "name": item.Name, "symbols": item.Symbols, "condition": item.ConditionJSON})
	}
	ctx.JSON(http.StatusOK, gin.H{"rules": response})
}

func (c *Controller) Delete(ctx *gin.Context) {
	deleted, err := c.service.Delete(ctx.Request.Context(), ctx.Param("userID"), ctx.Param("ruleID"))
	if err != nil {
		ctx.Error(err)
		return
	}
	if !deleted {
		ctx.JSON(http.StatusNotFound, gin.H{"error": "rule not found"})
		return
	}
	ctx.Status(http.StatusNoContent)
}
