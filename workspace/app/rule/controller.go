package rule

import (
	"errors"
	"io"
	"net/http"

	"github.com/gin-gonic/gin"
)

type Controller struct{ service *Service }

func NewController(service *Service) *Controller { return &Controller{service: service} }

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
