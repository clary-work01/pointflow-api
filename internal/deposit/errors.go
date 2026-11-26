package deposit

import "errors"

var (
	ErrDuplicateOrderNo     = errors.New("duplicate order no")
	ErrOrderNotFound        = errors.New("order not found")
	ErrInvalidStatus        = errors.New("invalid status")
	ErrAmountMismatch       = errors.New("amount mismatch")
	ErrInvalidAmount        = errors.New("invalid amount")
	ErrCurrencyNotSupported = errors.New("currency not supported")
	ErrCallbackConflict     = errors.New("callback conflicts with confirmed order")
)
