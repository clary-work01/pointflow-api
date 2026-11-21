package api

import (
	"log/slog"
	"net/http"

	"github.com/clary-work01/pointflow-api/internal/api/middleware"
	"github.com/gin-gonic/gin"
)

func NewRouter(logger *slog.Logger) *gin.Engine {
	r := gin.New()

	r.GET("/health", health)

	r.Use(
		middleware.RequestID(),
		middleware.AccessLog(logger),
		middleware.Recovery(logger),
	)

	return r
}

func health(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"message": "ok"})
}
