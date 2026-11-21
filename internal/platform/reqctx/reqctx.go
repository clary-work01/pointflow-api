package reqctx

import (
	"context"
)

// 用未匯出的型別當 key，避免和其他套件撞 key
type requestIDKey struct{}

func WithRequestID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, requestIDKey{}, id)
}
