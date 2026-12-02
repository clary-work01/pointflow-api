package payment

import "errors"

var (
	ErrNoAvailableChannel = errors.New("no available channel")
	ErrNotSupported       = errors.New("operation not supported by provider")
	ErrMerchantNotFound   = errors.New("merchant not found")
	ErrProviderNotFound   = errors.New("provider not found")
	ErrAdapterNotFound    = errors.New("adapter not found")

	// ---- 以下是「確定失敗」：對方確定沒有建單 / 沒有出款 ----
	ErrProviderRejected = errors.New("provider rejected")               // 對方明確回業務錯誤碼
	ErrInvalidAmount    = errors.New("amount not accepted by provider") // 請求根本沒送出去
)

func IsDefinitiveFailure(err error) bool {
	return errors.Is(err, ErrProviderRejected) ||
		errors.Is(err, ErrInvalidAmount) ||
		errors.Is(err, ErrNotSupported)
}
