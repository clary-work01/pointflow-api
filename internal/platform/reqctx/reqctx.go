package reqctx

import (
	"context"
)

// 用未匯出的型別當 key，避免和其他套件撞 key
type requestIDKey struct{}
type memberIDKey struct{}

func WithRequestID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, requestIDKey{}, id)
}

func RequestID(ctx context.Context) string {
	id, _ := ctx.Value(requestIDKey{}).(string)
	return id
}

func WithMemberID(ctx context.Context, id int64) context.Context {
	return context.WithValue(ctx, memberIDKey{}, id)
}

func MemberID(ctx context.Context) (int64, bool) {
	id, ok := ctx.Value(memberIDKey{}).(int64)
	return id, ok
}
