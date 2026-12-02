package payment

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"time"
)

const (
	maxRespBody  = 1 << 20  // 最多讀 1MB，防止對方回超大 body
	maxTraceBody = 16 << 10 // 存進 log 最多 16KB
)

// Trace 記錄一次對外呼叫。
// Service 在呼叫 adapter 前塞進 ctx，
// 呼叫完不管成功失敗都寫進 gateway_logs，adapter 完全不用管 log。
// （如果某家要先拿 token 再下單、會打兩次，這裡只會留最後一次）
type Trace struct {
	URL        string
	ReqBody    []byte
	Duration   time.Duration
	HTTPStatus int
	RespBody   []byte
}

type traceKey struct{}

func withTrace(ctx context.Context) (context.Context, *Trace) {
	t := &Trace{}
	return context.WithValue(ctx, traceKey{}, t), t
}

func NewHTTPClient(timeout time.Duration) *http.Client {
	return &http.Client{
		Timeout: timeout,
		Transport: &tracingTransport{
			base: http.DefaultTransport.(*http.Transport).Clone()},
	}
}

type tracingTransport struct {
	base http.RoundTripper
}

func (t *tracingTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	tr, _ := req.Context().Value(traceKey{}).(*Trace)
	if tr == nil {
		return t.base.RoundTrip(req)
	}

	tr.URL = req.URL.String()
	if req.GetBody != nil {
		if b, err := req.GetBody(); err == nil {
			tr.ReqBody, _ = io.ReadAll(io.LimitReader(b, maxTraceBody))
			b.Close()
		}
	}

	start := time.Now()
	resp, err := t.base.RoundTrip(req)
	tr.Duration = time.Since(start)
	if err != nil {
		return nil, err
	}

	tr.HTTPStatus = resp.StatusCode
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxRespBody))
	resp.Body.Close()
	if err != nil {
		return nil, err
	}
	tr.RespBody = body[:min(len(body), maxTraceBody)]
	resp.Body = io.NopCloser(bytes.NewReader(body)) // 放回去給 adapter 讀
	return resp, nil
}
