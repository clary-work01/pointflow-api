package middleware

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/clary-work01/pointflow-api/internal/platform/httpx"
	"github.com/gin-gonic/gin"
)

// ErrorHandler 必須掛在 AccessLog 裡面（AccessLog 之後才 Use），
// 這樣 AccessLog 在 c.Next() 回來時就讀得到 err_code
func ErrorHandler(logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Next()

		if len(c.Errors) == 0 || c.Writer.Written() {
			return
		}
		err := c.Errors.Last().Err

		var he *httpx.Error
		if !errors.As(err, &he) {
			// 沒被 feature 對應過的錯誤一律當成非預期錯誤
			he = &httpx.Error{
				Status: http.StatusInternalServerError,
				Code:   "internal_error",
				Msg:    "internal server error",
				Err:    err,
			}
		}

		c.Set(httpx.CtxKeyErrCode, he.Code)

		// 4xx 是 client 的問題，access log 已經記了 err_code，這裡不再 log
		// 5xx 才 log ERROR，而且只在這裡 log 一次，帶上完整的 %w 鏈
		if he.Status >= http.StatusInternalServerError {
			logger.LogAttrs(c.Request.Context(), slog.LevelError, "request failed",
				slog.String("err_code", he.Code),
				slog.String("route", c.FullPath()),
				slog.Any("error", err),
			)
		}

		c.AbortWithStatusJSON(he.Status, gin.H{
			"code":    he.Code,
			"message": he.Msg,
		})
	}
}
