package deposit

import (
	"strings"
	"testing"
	"time"
)

func TestNewOrderNo(t *testing.T) {
	now := time.Date(2026, 11, 25, 3, 38, 12, 0, time.UTC)

	seen := make(map[string]struct{}, 10000)
	for range 10000 {
		no := newOrderNo(now) // 故意用同一秒，測隨機碼的部分
		if len(no) != 23 || !strings.HasPrefix(no, "D20261125033812") {
			t.Fatalf("unexpected format: %q", no)
		}
		if _, dup := seen[no]; dup {
			t.Fatalf("duplicate: %q", no)
		}
		seen[no] = struct{}{}
	}
}
