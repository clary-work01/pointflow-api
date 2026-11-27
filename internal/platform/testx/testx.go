package testx

import (
	"strings"
	"sync"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

func Uniq() string                 { return strings.ReplaceAll(uuid.NewString(), "-", "") }
func Dec(s string) decimal.Decimal { return decimal.RequireFromString(s) }

// 讓 n 個 goroutine 同時開跑，提高撞在一起的機率
func RunConcurrently(n int, fn func() error) []error {
	errs := make([]error, n)
	start := make(chan struct{})

	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() {
			<-start
			errs[i] = fn()
		})
	}

	close(start)
	wg.Wait()
	return errs
}
