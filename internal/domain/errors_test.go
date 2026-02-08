package domain

import (
	"errors"
	"fmt"
	"testing"
)

func TestDomainError_Error(t *testing.T) {
	// Cause なし
	err := NewNotFound("ファイルがありません", nil)
	want := "FS_NOT_FOUND: ファイルがありません"
	if err.Error() != want {
		t.Errorf("got %q, want %q", err.Error(), want)
	}

	// Cause あり
	cause := fmt.Errorf("open /tmp/x: no such file or directory")
	err2 := NewNotFound("ファイルがありません", cause)
	if got := err2.Error(); got != "FS_NOT_FOUND: ファイルがありません: open /tmp/x: no such file or directory" {
		t.Errorf("got %q", got)
	}
}

func TestDomainError_Unwrap(t *testing.T) {
	cause := fmt.Errorf("underlying error")
	err := NewConflict("ETag 不一致", cause)

	if !errors.Is(err, cause) {
		t.Error("errors.Is で Cause を取得できるべき")
	}
}

func TestDomainError_Is(t *testing.T) {
	err1 := NewNotFound("a", nil)
	err2 := NewNotFound("b", nil)
	err3 := NewConflict("c", nil)

	// 同じ ErrorCode は Is=true
	if !errors.Is(err1, err2) {
		t.Error("同じ ErrorCode の DomainError は Is=true であるべき")
	}

	// 異なる ErrorCode は Is=false
	if errors.Is(err1, err3) {
		t.Error("異なる ErrorCode の DomainError は Is=false であるべき")
	}
}

func TestDomainError_As(t *testing.T) {
	err := fmt.Errorf("wrapped: %w", NewPermissionDenied("アクセス拒否", nil))

	var de *DomainError
	if !errors.As(err, &de) {
		t.Fatal("errors.As で DomainError を取得できるべき")
	}
	if de.Code != ErrPermissionDenied {
		t.Errorf("got code %v, want %v", de.Code, ErrPermissionDenied)
	}
}

func TestIsDomainError(t *testing.T) {
	if !IsDomainError(NewTooLarge("大きすぎ", nil)) {
		t.Error("DomainError に対して true を返すべき")
	}
	if IsDomainError(fmt.Errorf("通常のエラー")) {
		t.Error("非 DomainError に対して false を返すべき")
	}
}

func TestGetErrorCode(t *testing.T) {
	code, ok := GetErrorCode(NewInvalidInput("不正な入力", nil))
	if !ok || code != ErrInvalidInput {
		t.Errorf("got code=%v ok=%v", code, ok)
	}

	_, ok = GetErrorCode(fmt.Errorf("通常のエラー"))
	if ok {
		t.Error("非 DomainError は ok=false であるべき")
	}
}

func TestAllErrorConstructors(t *testing.T) {
	tests := []struct {
		name string
		err  *DomainError
		code ErrorCode
	}{
		{"NotFound", NewNotFound("", nil), ErrNotFound},
		{"PermissionDenied", NewPermissionDenied("", nil), ErrPermissionDenied},
		{"Conflict", NewConflict("", nil), ErrConflict},
		{"TooLarge", NewTooLarge("", nil), ErrTooLarge},
		{"InvalidInput", NewInvalidInput("", nil), ErrInvalidInput},
		{"ReadOnly", NewReadOnly(""), ErrReadOnly},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.err.Code != tt.code {
				t.Errorf("got %v, want %v", tt.err.Code, tt.code)
			}
		})
	}
}
