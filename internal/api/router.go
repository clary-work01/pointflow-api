package api

import (
	"log/slog"
	"net/http"

	"github.com/clary-work01/pointflow-api/internal/api/middleware"
	"github.com/clary-work01/pointflow-api/internal/deposit"
	"github.com/gin-gonic/gin"
)

func NewRouter(isProd bool, logger *slog.Logger, depositH *deposit.Handler) *gin.Engine {
	if isProd {
		gin.SetMode(gin.ReleaseMode)
	}
	r := gin.New()

	r.GET("/health", health)

	r.Use(
		middleware.RequestID(),
		middleware.AccessLog(logger),
		middleware.Recovery(logger),
		middleware.ErrorHandler(logger),
	)

	member := r.Group("/api/v1", middleware.DevMemberID())
	depositH.RegisterRoutes(member)

	// TODO(payment_channels): 改成 /callback/deposits/:channel，由各家 adapter 驗簽。
	// 在那之前回調沒有驗簽，只能在 dev 開放。
	if !isProd {
		depositH.RegisterCallbackRoutes(r.Group("/callback"))
	}

	return r
}

func health(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"message": "ok"})
}
