package payment

import (
	"crypto/md5"
	"encoding/hex"
	"slices"
	"strings"
)

// SortedParams：key 依 ASCII 排序，組成 k1=v1&k2=v2，空值和 skip 裡的 key 不參與。
// 這是四方最常見的簽名原文格式，但「空值要不要簽」每家都不一樣，以對方文件為準。
func SortedParams(params map[string]string, skip ...string) string {
	keys := make([]string, 0, len(params))
	for k, v := range params {
		if v == "" || slices.Contains(skip, k) {
			continue
		}
		keys = append(keys, k)
	}
	slices.Sort(keys)

	var b strings.Builder
	for i, k := range keys {
		if i > 0 {
			b.WriteByte('&')
		}
		b.WriteString(k)
		b.WriteByte('=')
		b.WriteString(params[k])
	}
	return b.String()
}

func MD5Upper(s string) string {
	sum := md5.Sum([]byte(s))
	return strings.ToUpper(hex.EncodeToString(sum[:]))
}
