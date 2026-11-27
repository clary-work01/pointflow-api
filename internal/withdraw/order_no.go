package withdraw

import (
	"crypto/rand"
	"encoding/base32"
	"time"
)

const orderNoPrefix = "W"

// Crockford Base32：去掉 I L O U，避免人工抄寫時看錯
var orderNoEncoding = base32.
	NewEncoding("0123456789ABCDEFGHJKMNPQRSTVWXYZ").
	WithPadding(base32.NoPadding)

// newOrderNo 產生提現單號，例：W 20261125033812 7K3QX9MZ（23 字元）
func newOrderNo(now time.Time) string {
	var b [5]byte   // 40 bits → 剛好 8 碼 base32
	rand.Read(b[:]) // Go 1.24 起 crypto/rand.Read 不會回傳 error
	return orderNoPrefix + now.UTC().Format("20060102150405") + orderNoEncoding.EncodeToString(b[:])
}
