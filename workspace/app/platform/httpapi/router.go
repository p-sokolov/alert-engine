package httpapi

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/twelve-data/alert-engine/app/rule"
)

func NewRouter(logger *slog.Logger, rules *rule.Controller) *gin.Engine {
	router := gin.New()
	router.Use(recovery(), requestLogger(logger), errorResponder())
	router.POST("/users/:userID/rules", rules.Create)
	router.GET("/users/:userID/rules", rules.List)
	router.DELETE("/users/:userID/rules/:ruleID", rules.Delete)
	router.GET("/users/:userID/rules/:ruleID/backtest", rules.Backtest)
	router.GET("/users/:userID/alerts", rules.Alerts)
	router.POST("/eval/ticks", rules.EvalTicks)
	return router
}

func recovery() gin.HandlerFunc {
	return gin.CustomRecovery(func(ctx *gin.Context, recovered any) {
		slog.Default().Error("http panic recovered", "method", ctx.Request.Method, "path", ctx.Request.URL.Path, "panic", recovered)
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": "internal server error"})
	})
}

func requestLogger(logger *slog.Logger) gin.HandlerFunc {
	return func(ctx *gin.Context) {
		started := time.Now()
		ctx.Next()
		logger.Info("http request", "method", ctx.Request.Method, "path", ctx.Request.URL.Path, "status", ctx.Writer.Status(), "duration", time.Since(started))
	}
}

func errorResponder() gin.HandlerFunc {
	return func(ctx *gin.Context) {
		ctx.Next()
		if len(ctx.Errors) > 0 && !ctx.IsAborted() {
			for _, item := range ctx.Errors {
				slog.Default().Error("http request failed", "method", ctx.Request.Method, "path", ctx.Request.URL.Path, "error", item.Err)
			}
			ctx.JSON(http.StatusInternalServerError, gin.H{"error": "internal server error"})
		}
	}
}
