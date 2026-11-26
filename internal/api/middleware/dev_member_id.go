package middleware

import (
	"errors"
	"strconv"

	"github.com/clary-work01/pointflow-api/internal/platform/httpx"
	"github.com/clary-work01/pointflow-api/internal/platform/reqctx"
	"github.com/gin-gonic/gin"
)

// DevMemberID 只給開發期用：從 X-Member-ID 讀會員。
// 之後做 auth 時換成 JWT middleware，只要一樣呼叫 reqctx.WithMemberID，handler 完全不用改。
// 不要在 production 掛這個。

func DevMemberID() gin.HandlerFunc {
	return func(c *gin.Context) {
		id, err := strconv.ParseInt(c.GetHeader("X-Member-ID"), 10, 64)
		if err != nil || id <= 0 {
			c.Error(httpx.Unauthorized(errors.New("missing or invalid X-Member-ID")))
			c.Abort()
			return
		}

		c.Request = c.Request.WithContext(reqctx.WithMemberID(c.Request.Context(), id))
		c.Next()
	}
}
