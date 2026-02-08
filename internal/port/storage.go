package port

import (
	"context"

	"github.com/tktomaru/go-mcp-server/internal/domain"
)

// Storage はストレージ操作の抽象インターフェース。
// LocalFS, S3, Git 等のアダプタが実装する。
type Storage interface {
	Stat(ctx context.Context, uri domain.ResourceURI) (domain.EntryMeta, error)
	Read(ctx context.Context, uri domain.ResourceURI, opts ReadOpts) ([]byte, domain.EntryMeta, error)
	Write(ctx context.Context, uri domain.ResourceURI, data []byte, opts WriteOpts) (domain.EntryMeta, error)
	Delete(ctx context.Context, uri domain.ResourceURI, opts DeleteOpts) error
	List(ctx context.Context, uri domain.ResourceURI, opts ListOpts) ([]domain.EntryMeta, string, error)
	Mkdir(ctx context.Context, uri domain.ResourceURI, opts MkdirOpts) error
	Move(ctx context.Context, src, dst domain.ResourceURI, opts MoveOpts) error
	Copy(ctx context.Context, src, dst domain.ResourceURI, opts CopyOpts) error
}

// WriteMode は書き込みモードを表す。
type WriteMode string

const (
	WriteModeCreate    WriteMode = "create"
	WriteModeOverwrite WriteMode = "overwrite"
	WriteModeAppend    WriteMode = "append"
)

// ReadOpts は Read 操作のオプション。
type ReadOpts struct {
	Offset *int64 // range 読み取りのオフセット
	Length *int64 // range 読み取りの長さ
}

// WriteOpts は Write 操作のオプション。
type WriteOpts struct {
	Mode        WriteMode
	IfMatchETag string // 指定 ETag と一致する場合のみ書き込み
	IfNoneMatch bool   // 既存ファイルが存在しない場合のみ書き込み
}

// DeleteOpts は Delete 操作のオプション。
type DeleteOpts struct {
	Recursive bool
}

// ListOpts は List 操作のオプション。
type ListOpts struct {
	Glob      string
	Limit     int
	Cursor    string
	Recursive bool
}

// MkdirOpts は Mkdir 操作のオプション。
type MkdirOpts struct{}

// MoveOpts は Move 操作のオプション。
type MoveOpts struct {
	Overwrite bool
}

// CopyOpts は Copy 操作のオプション。
type CopyOpts struct {
	Overwrite bool
	Recursive bool
}
