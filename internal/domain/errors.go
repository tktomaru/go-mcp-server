package domain

import (
	"errors"
	"fmt"
)

// ErrorCode はドメインエラーの種別を表す。
type ErrorCode string

const (
	ErrNotFound         ErrorCode = "FS_NOT_FOUND"
	ErrPermissionDenied ErrorCode = "FS_PERMISSION_DENIED"
	ErrConflict         ErrorCode = "FS_CONFLICT"
	ErrTooLarge         ErrorCode = "FS_TOO_LARGE"
	ErrInvalidInput     ErrorCode = "FS_INVALID_INPUT"
	ErrReadOnly         ErrorCode = "FS_READ_ONLY"
)

// DomainError はドメイン層で発生するエラーを表す。
type DomainError struct {
	Code    ErrorCode
	Message string
	Cause   error
}

func (e *DomainError) Error() string {
	if e.Cause != nil {
		return fmt.Sprintf("%s: %s: %v", e.Code, e.Message, e.Cause)
	}
	return fmt.Sprintf("%s: %s", e.Code, e.Message)
}

func (e *DomainError) Unwrap() error {
	return e.Cause
}

// Is は errors.Is で ErrorCode ベースの比較を可能にする。
func (e *DomainError) Is(target error) bool {
	var t *DomainError
	if errors.As(target, &t) {
		return e.Code == t.Code
	}
	return false
}

// NewNotFound は NotFound エラーを生成する。
func NewNotFound(msg string, cause error) *DomainError {
	return &DomainError{Code: ErrNotFound, Message: msg, Cause: cause}
}

// NewPermissionDenied は PermissionDenied エラーを生成する。
func NewPermissionDenied(msg string, cause error) *DomainError {
	return &DomainError{Code: ErrPermissionDenied, Message: msg, Cause: cause}
}

// NewConflict は Conflict エラーを生成する。
func NewConflict(msg string, cause error) *DomainError {
	return &DomainError{Code: ErrConflict, Message: msg, Cause: cause}
}

// NewTooLarge は TooLarge エラーを生成する。
func NewTooLarge(msg string, cause error) *DomainError {
	return &DomainError{Code: ErrTooLarge, Message: msg, Cause: cause}
}

// NewInvalidInput は InvalidInput エラーを生成する。
func NewInvalidInput(msg string, cause error) *DomainError {
	return &DomainError{Code: ErrInvalidInput, Message: msg, Cause: cause}
}

// NewReadOnly は ReadOnly エラーを生成する。
func NewReadOnly(msg string) *DomainError {
	return &DomainError{Code: ErrReadOnly, Message: msg}
}

// IsDomainError は err が DomainError かどうかを返す。
func IsDomainError(err error) bool {
	var de *DomainError
	return errors.As(err, &de)
}

// GetErrorCode は err が DomainError の場合にその ErrorCode を返す。
func GetErrorCode(err error) (ErrorCode, bool) {
	var de *DomainError
	if errors.As(err, &de) {
		return de.Code, true
	}
	return "", false
}
