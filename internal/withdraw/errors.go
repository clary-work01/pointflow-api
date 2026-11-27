package withdraw

import "errors"

var (
	ErrInvalidAmount        = errors.New("invalid amount")
	ErrInvalidPayee         = errors.New("invalid payee")
	ErrCurrencyNotSupported = errors.New("currency not supported")
	ErrWithdrawInProgress   = errors.New("withdraw in progress")
	ErrDuplicateOrderNo     = errors.New("duplicate withdraw order no")
	ErrOrderNotFound        = errors.New("withdraw order not found")
	ErrInvalidStatus        = errors.New("invalid withdraw status")
	ErrNotOperator          = errors.New("not operator")
)
