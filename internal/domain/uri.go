package domain

import (
	"fmt"
	"strings"
)

const uriScheme = "mcpfs"

// ResourceURI は mcpfs://{rootId}/path 形式のリソース識別子を表す。
type ResourceURI struct {
	RootID string `json:"rootId"`
	Path   string `json:"path"`
}

// ParseResourceURI は "mcpfs://{rootId}/path" 形式の文字列をパースする。
func ParseResourceURI(raw string) (ResourceURI, error) {
	prefix := uriScheme + "://"
	if !strings.HasPrefix(raw, prefix) {
		return ResourceURI{}, fmt.Errorf("無効な URI スキーム: %q (mcpfs:// が必要)", raw)
	}

	rest := raw[len(prefix):]
	if rest == "" {
		return ResourceURI{}, fmt.Errorf("無効な URI: rootId が空です: %q", raw)
	}

	// rootId/path に分割（path は任意）
	idx := strings.IndexByte(rest, '/')
	if idx < 0 {
		// rootId のみ（ルートディレクトリを指す）
		return ResourceURI{RootID: rest, Path: ""}, nil
	}

	rootID := rest[:idx]
	path := rest[idx+1:]

	if rootID == "" {
		return ResourceURI{}, fmt.Errorf("無効な URI: rootId が空です: %q", raw)
	}

	return ResourceURI{RootID: rootID, Path: path}, nil
}

// String は URI を "mcpfs://{rootId}/path" 形式に変換する。
func (u ResourceURI) String() string {
	if u.Path == "" {
		return fmt.Sprintf("%s://%s", uriScheme, u.RootID)
	}
	return fmt.Sprintf("%s://%s/%s", uriScheme, u.RootID, u.Path)
}

// IsRoot は URI がルートディレクトリを指すかどうかを返す。
func (u ResourceURI) IsRoot() bool {
	return u.Path == ""
}

// MarshalText は JSON シリアライズ用。
func (u ResourceURI) MarshalText() ([]byte, error) {
	return []byte(u.String()), nil
}

// UnmarshalText は JSON デシリアライズ用。
func (u *ResourceURI) UnmarshalText(data []byte) error {
	parsed, err := ParseResourceURI(string(data))
	if err != nil {
		return err
	}
	*u = parsed
	return nil
}
