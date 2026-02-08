package domain

import "time"

// EntryMeta はファイル/ディレクトリのメタデータを表す。
type EntryMeta struct {
	URI      ResourceURI `json:"uri"`
	Name     string      `json:"name"`
	IsDir    bool        `json:"isDir"`
	Size     int64       `json:"size"`
	MimeType string      `json:"mimeType,omitempty"`
	MTime    time.Time   `json:"mtime"`
	ETag     string      `json:"etag,omitempty"`
}
