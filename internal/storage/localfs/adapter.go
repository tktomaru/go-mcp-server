package localfs

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"mime"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/tktomaru/go-mcp-server/internal/domain"
	"github.com/tktomaru/go-mcp-server/internal/port"
)

// LocalFS はローカルファイルシステムの Storage アダプタ。
type LocalFS struct {
	roots          map[string]string // rootId → 絶対パス
	followSymlinks bool
	allowHidden    bool
}

// インターフェース準拠をコンパイル時に検証
var _ port.Storage = (*LocalFS)(nil)

// New は LocalFS アダプタを生成する。
// roots の各パスは filepath.Abs + Clean で正規化される。
func New(roots map[string]string, followSymlinks, allowHidden bool) (*LocalFS, error) {
	normalized := make(map[string]string, len(roots))
	for id, p := range roots {
		abs, err := filepath.Abs(p)
		if err != nil {
			return nil, fmt.Errorf("ルート %q のパス正規化に失敗: %w", id, err)
		}
		normalized[id] = filepath.Clean(abs)
	}
	return &LocalFS{
		roots:          normalized,
		followSymlinks: followSymlinks,
		allowHidden:    allowHidden,
	}, nil
}

// resolvePath は ResourceURI をローカルファイルシステムの絶対パスに解決する。
// パストラバーサル、シンボリックリンク、隠しファイルの検証を含む。
func (l *LocalFS) resolvePath(uri domain.ResourceURI) (string, error) {
	rootDir, ok := l.roots[uri.RootID]
	if !ok {
		return "", domain.NewNotFound(
			fmt.Sprintf("ルート %q が見つかりません", uri.RootID), nil)
	}

	// ルートディレクトリ自体を指す場合
	if uri.Path == "" {
		return rootDir, nil
	}

	// 隠しファイル検証
	if !l.allowHidden {
		for _, component := range strings.Split(uri.Path, "/") {
			if component != "" && strings.HasPrefix(component, ".") {
				return "", domain.NewPermissionDenied(
					fmt.Sprintf("隠しファイルへのアクセスは許可されていません: %s", uri.Path), nil)
			}
		}
	}

	// 安全なパス結合
	joined := filepath.Join(rootDir, filepath.Clean("/"+uri.Path))

	// パストラバーサル防止
	if !strings.HasPrefix(joined, rootDir+string(filepath.Separator)) && joined != rootDir {
		return "", domain.NewPermissionDenied(
			fmt.Sprintf("パストラバーサルが検出されました: %s", uri.Path), nil)
	}

	// シンボリックリンク検証
	if !l.followSymlinks {
		real, err := filepath.EvalSymlinks(joined)
		if err != nil {
			// ファイルが存在しない場合はシンボリックリンク検証をスキップ
			// （Write 等で新規作成する場合を考慮）
			if !errors.Is(err, os.ErrNotExist) {
				return "", normalizeError(err, uri)
			}
			// 存在しない場合は親ディレクトリまでの検証を行う
			parentDir := filepath.Dir(joined)
			if parentReal, pErr := filepath.EvalSymlinks(parentDir); pErr == nil {
				if !strings.HasPrefix(parentReal, rootDir) {
					return "", domain.NewPermissionDenied(
						fmt.Sprintf("シンボリックリンク経由のアクセスは許可されていません: %s", uri.Path), nil)
				}
			}
		} else if !strings.HasPrefix(real, rootDir) {
			return "", domain.NewPermissionDenied(
				fmt.Sprintf("シンボリックリンク経由のアクセスは許可されていません: %s", uri.Path), nil)
		}
	}

	return joined, nil
}

// normalizeError は OS エラーをドメインエラーに正規化する。
func normalizeError(err error, uri domain.ResourceURI) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, os.ErrNotExist) {
		return domain.NewNotFound(
			fmt.Sprintf("リソースが見つかりません: %s", uri.String()), err)
	}
	if errors.Is(err, os.ErrPermission) {
		return domain.NewPermissionDenied(
			fmt.Sprintf("アクセスが拒否されました: %s", uri.String()), err)
	}
	return err
}

// buildMeta は os.FileInfo から EntryMeta を構築する。
func buildMeta(info os.FileInfo, uri domain.ResourceURI) domain.EntryMeta {
	meta := domain.EntryMeta{
		URI:   uri,
		Name:  info.Name(),
		IsDir: info.IsDir(),
		Size:  info.Size(),
		MTime: info.ModTime(),
	}
	if !info.IsDir() {
		meta.ETag = computeETag(info)
		meta.MimeType = mime.TypeByExtension(filepath.Ext(info.Name()))
	}
	return meta
}

// computeETag は size + mtime ベースの ETag を計算する。
func computeETag(info os.FileInfo) string {
	return fmt.Sprintf("\"%x-%x\"", info.Size(), info.ModTime().UnixNano())
}

// Stat はリソースのメタデータを返す。
func (l *LocalFS) Stat(_ context.Context, uri domain.ResourceURI) (domain.EntryMeta, error) {
	path, err := l.resolvePath(uri)
	if err != nil {
		return domain.EntryMeta{}, err
	}

	info, err := os.Stat(path)
	if err != nil {
		return domain.EntryMeta{}, normalizeError(err, uri)
	}

	return buildMeta(info, uri), nil
}

// Read はリソースの内容を読み取る。Offset/Length による range 読み取りに対応。
func (l *LocalFS) Read(_ context.Context, uri domain.ResourceURI, opts port.ReadOpts) ([]byte, domain.EntryMeta, error) {
	path, err := l.resolvePath(uri)
	if err != nil {
		return nil, domain.EntryMeta{}, err
	}

	info, err := os.Stat(path)
	if err != nil {
		return nil, domain.EntryMeta{}, normalizeError(err, uri)
	}
	if info.IsDir() {
		return nil, domain.EntryMeta{}, domain.NewInvalidInput(
			fmt.Sprintf("ディレクトリは読み取れません: %s", uri.String()), nil)
	}

	f, err := os.Open(path)
	if err != nil {
		return nil, domain.EntryMeta{}, normalizeError(err, uri)
	}
	defer f.Close()

	meta := buildMeta(info, uri)

	// range 読み取り
	if opts.Offset != nil {
		if _, err := f.Seek(*opts.Offset, io.SeekStart); err != nil {
			return nil, domain.EntryMeta{}, fmt.Errorf("シーク失敗: %w", err)
		}
	}

	var data []byte
	if opts.Length != nil {
		data = make([]byte, *opts.Length)
		n, err := io.ReadFull(f, data)
		if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) && !errors.Is(err, io.EOF) {
			return nil, domain.EntryMeta{}, fmt.Errorf("読み取り失敗: %w", err)
		}
		data = data[:n]
	} else {
		data, err = io.ReadAll(f)
		if err != nil {
			return nil, domain.EntryMeta{}, fmt.Errorf("読み取り失敗: %w", err)
		}
	}

	return data, meta, nil
}

// Write はリソースに書き込む。原子的書き込み（tempfile → rename）と ETag 競合制御に対応。
func (l *LocalFS) Write(_ context.Context, uri domain.ResourceURI, data []byte, opts port.WriteOpts) (domain.EntryMeta, error) {
	path, err := l.resolvePath(uri)
	if err != nil {
		return domain.EntryMeta{}, err
	}

	// 既存ファイルの状態を確認
	existing, statErr := os.Stat(path)
	fileExists := statErr == nil

	// WriteMode チェック
	switch opts.Mode {
	case port.WriteModeCreate:
		if fileExists {
			return domain.EntryMeta{}, domain.NewConflict(
				fmt.Sprintf("ファイルは既に存在します: %s", uri.String()), nil)
		}
	case port.WriteModeOverwrite:
		// 既存がなくても OK
	case port.WriteModeAppend:
		// 既存がなくても OK（新規作成+追記として扱う）
	default:
		if opts.Mode != "" {
			return domain.EntryMeta{}, domain.NewInvalidInput(
				fmt.Sprintf("無効な書き込みモード: %s", opts.Mode), nil)
		}
	}

	// IfNoneMatch: ファイルが存在しない場合のみ書き込み
	if opts.IfNoneMatch && fileExists {
		return domain.EntryMeta{}, domain.NewConflict(
			fmt.Sprintf("ファイルは既に存在します (IfNoneMatch): %s", uri.String()), nil)
	}

	// IfMatchETag: ETag が一致する場合のみ書き込み
	if opts.IfMatchETag != "" {
		if !fileExists {
			return domain.EntryMeta{}, domain.NewConflict(
				fmt.Sprintf("ファイルが存在しません (IfMatchETag): %s", uri.String()), nil)
		}
		currentETag := computeETag(existing)
		if currentETag != opts.IfMatchETag {
			return domain.EntryMeta{}, domain.NewConflict(
				fmt.Sprintf("ETag が一致しません: expected=%s, actual=%s", opts.IfMatchETag, currentETag), nil)
		}
	}

	// 親ディレクトリが存在することを確認
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return domain.EntryMeta{}, normalizeError(err, uri)
	}

	// Append モード
	if opts.Mode == port.WriteModeAppend {
		f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0644)
		if err != nil {
			return domain.EntryMeta{}, normalizeError(err, uri)
		}
		if _, err := f.Write(data); err != nil {
			f.Close()
			return domain.EntryMeta{}, fmt.Errorf("追記失敗: %w", err)
		}
		if err := f.Close(); err != nil {
			return domain.EntryMeta{}, fmt.Errorf("ファイルクローズ失敗: %w", err)
		}

		info, err := os.Stat(path)
		if err != nil {
			return domain.EntryMeta{}, normalizeError(err, uri)
		}
		return buildMeta(info, uri), nil
	}

	// 原子的書き込み: 同ディレクトリに tempfile を作成して rename
	tmp, err := os.CreateTemp(dir, ".mcp-tmp-*")
	if err != nil {
		return domain.EntryMeta{}, fmt.Errorf("一時ファイル作成失敗: %w", err)
	}
	tmpPath := tmp.Name()

	// 失敗時にテンポラリを削除
	success := false
	defer func() {
		if !success {
			os.Remove(tmpPath)
		}
	}()

	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return domain.EntryMeta{}, fmt.Errorf("一時ファイル書き込み失敗: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return domain.EntryMeta{}, fmt.Errorf("一時ファイルクローズ失敗: %w", err)
	}

	// パーミッションを設定
	perm := os.FileMode(0644)
	if fileExists {
		perm = existing.Mode().Perm()
	}
	if err := os.Chmod(tmpPath, perm); err != nil {
		return domain.EntryMeta{}, fmt.Errorf("パーミッション設定失敗: %w", err)
	}

	// 原子的リネーム
	if err := os.Rename(tmpPath, path); err != nil {
		return domain.EntryMeta{}, fmt.Errorf("原子的リネーム失敗: %w", err)
	}
	success = true

	info, err := os.Stat(path)
	if err != nil {
		return domain.EntryMeta{}, normalizeError(err, uri)
	}
	return buildMeta(info, uri), nil
}

// Delete はリソースを削除する。
func (l *LocalFS) Delete(_ context.Context, uri domain.ResourceURI, opts port.DeleteOpts) error {
	path, err := l.resolvePath(uri)
	if err != nil {
		return err
	}

	info, err := os.Stat(path)
	if err != nil {
		return normalizeError(err, uri)
	}

	if info.IsDir() {
		if !opts.Recursive {
			// ディレクトリが空でなければエラー
			entries, err := os.ReadDir(path)
			if err != nil {
				return normalizeError(err, uri)
			}
			if len(entries) > 0 {
				return domain.NewConflict(
					fmt.Sprintf("ディレクトリが空ではありません: %s (recursive=false)", uri.String()), nil)
			}
			return normalizeError(os.Remove(path), uri)
		}
		return normalizeError(os.RemoveAll(path), uri)
	}

	return normalizeError(os.Remove(path), uri)
}

// List はディレクトリの内容を一覧する。cursor ベースのページングと glob フィルタに対応。
func (l *LocalFS) List(_ context.Context, uri domain.ResourceURI, opts port.ListOpts) ([]domain.EntryMeta, string, error) {
	path, err := l.resolvePath(uri)
	if err != nil {
		return nil, "", err
	}

	info, err := os.Stat(path)
	if err != nil {
		return nil, "", normalizeError(err, uri)
	}
	if !info.IsDir() {
		return nil, "", domain.NewInvalidInput(
			fmt.Sprintf("ディレクトリではありません: %s", uri.String()), nil)
	}

	dirEntries, err := os.ReadDir(path)
	if err != nil {
		return nil, "", normalizeError(err, uri)
	}

	// 名前でソート（os.ReadDir はソート済みだが明示的に保証）
	sort.Slice(dirEntries, func(i, j int) bool {
		return dirEntries[i].Name() < dirEntries[j].Name()
	})

	// カーソルデコード
	var cursorName string
	if opts.Cursor != "" {
		decoded, err := base64.StdEncoding.DecodeString(opts.Cursor)
		if err != nil {
			return nil, "", domain.NewInvalidInput("無効なカーソル", err)
		}
		cursorName = string(decoded)
	}

	var results []domain.EntryMeta
	pastCursor := cursorName == ""

	for _, entry := range dirEntries {
		name := entry.Name()

		// カーソル位置を超えたエントリのみ
		if !pastCursor {
			if name == cursorName {
				pastCursor = true
			}
			continue
		}

		// 隠しファイルフィルタ
		if !l.allowHidden && strings.HasPrefix(name, ".") {
			continue
		}

		// glob フィルタ
		if opts.Glob != "" {
			matched, err := filepath.Match(opts.Glob, name)
			if err != nil {
				return nil, "", domain.NewInvalidInput(
					fmt.Sprintf("無効な glob パターン: %s", opts.Glob), err)
			}
			if !matched {
				continue
			}
		}

		entryInfo, err := entry.Info()
		if err != nil {
			continue // 読み取れないエントリはスキップ
		}

		childURI := domain.ResourceURI{
			RootID: uri.RootID,
			Path:   joinURIPath(uri.Path, name),
		}
		results = append(results, buildMeta(entryInfo, childURI))

		// リミット到達
		if opts.Limit > 0 && len(results) >= opts.Limit {
			break
		}
	}

	// 次のカーソルを生成
	var nextCursor string
	if opts.Limit > 0 && len(results) >= opts.Limit {
		lastName := results[len(results)-1].Name
		nextCursor = base64.StdEncoding.EncodeToString([]byte(lastName))
	}

	return results, nextCursor, nil
}

// Mkdir はディレクトリを作成する。
func (l *LocalFS) Mkdir(_ context.Context, uri domain.ResourceURI, _ port.MkdirOpts) error {
	path, err := l.resolvePath(uri)
	if err != nil {
		return err
	}
	return normalizeError(os.MkdirAll(path, 0755), uri)
}

// Move はリソースを移動する。
func (l *LocalFS) Move(_ context.Context, src, dst domain.ResourceURI, opts port.MoveOpts) error {
	srcPath, err := l.resolvePath(src)
	if err != nil {
		return err
	}
	dstPath, err := l.resolvePath(dst)
	if err != nil {
		return err
	}

	// ソースの存在確認
	if _, err := os.Stat(srcPath); err != nil {
		return normalizeError(err, src)
	}

	// 上書き制御
	if !opts.Overwrite {
		if _, err := os.Stat(dstPath); err == nil {
			return domain.NewConflict(
				fmt.Sprintf("移動先が既に存在します: %s", dst.String()), nil)
		}
	}

	// 移動先の親ディレクトリを作成
	if err := os.MkdirAll(filepath.Dir(dstPath), 0755); err != nil {
		return normalizeError(err, dst)
	}

	return normalizeError(os.Rename(srcPath, dstPath), src)
}

// Copy はリソースをコピーする。
func (l *LocalFS) Copy(_ context.Context, src, dst domain.ResourceURI, opts port.CopyOpts) error {
	srcPath, err := l.resolvePath(src)
	if err != nil {
		return err
	}
	dstPath, err := l.resolvePath(dst)
	if err != nil {
		return err
	}

	srcInfo, err := os.Stat(srcPath)
	if err != nil {
		return normalizeError(err, src)
	}

	// 上書き制御
	if !opts.Overwrite {
		if _, err := os.Stat(dstPath); err == nil {
			return domain.NewConflict(
				fmt.Sprintf("コピー先が既に存在します: %s", dst.String()), nil)
		}
	}

	if srcInfo.IsDir() {
		if !opts.Recursive {
			return domain.NewInvalidInput(
				fmt.Sprintf("ディレクトリのコピーには recursive=true が必要です: %s", src.String()), nil)
		}
		return l.copyDirRecursive(srcPath, dstPath)
	}

	return copyFile(srcPath, dstPath)
}

// copyFile はファイルをコピーする。
func copyFile(src, dst string) error {
	// 親ディレクトリを作成
	if err := os.MkdirAll(filepath.Dir(dst), 0755); err != nil {
		return err
	}

	srcFile, err := os.Open(src)
	if err != nil {
		return err
	}
	defer srcFile.Close()

	srcInfo, err := srcFile.Stat()
	if err != nil {
		return err
	}

	dstFile, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, srcInfo.Mode().Perm())
	if err != nil {
		return err
	}
	defer dstFile.Close()

	if _, err := io.Copy(dstFile, srcFile); err != nil {
		return err
	}
	return dstFile.Close()
}

// copyDirRecursive はディレクトリを再帰的にコピーする。
func (l *LocalFS) copyDirRecursive(src, dst string) error {
	srcInfo, err := os.Stat(src)
	if err != nil {
		return err
	}

	if err := os.MkdirAll(dst, srcInfo.Mode().Perm()); err != nil {
		return err
	}

	entries, err := os.ReadDir(src)
	if err != nil {
		return err
	}

	for _, entry := range entries {
		srcChild := filepath.Join(src, entry.Name())
		dstChild := filepath.Join(dst, entry.Name())

		if entry.IsDir() {
			if err := l.copyDirRecursive(srcChild, dstChild); err != nil {
				return err
			}
		} else {
			if err := copyFile(srcChild, dstChild); err != nil {
				return err
			}
		}
	}
	return nil
}

// joinURIPath は URI パスを結合する。
func joinURIPath(base, child string) string {
	if base == "" {
		return child
	}
	return base + "/" + child
}
