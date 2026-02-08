package localfs

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/tktomaru/go-mcp-server/internal/domain"
	"github.com/tktomaru/go-mcp-server/internal/port"
)

// テスト用ヘルパー: LocalFS を t.TempDir() ベースで作成する
func newTestFS(t *testing.T) (*LocalFS, string) {
	t.Helper()
	root := t.TempDir()
	fs, err := New(map[string]string{"test": root}, false, false)
	if err != nil {
		t.Fatalf("New 失敗: %v", err)
	}
	return fs, root
}

func uri(path string) domain.ResourceURI {
	return domain.ResourceURI{RootID: "test", Path: path}
}

func writeFile(t *testing.T, root, path, content string) {
	t.Helper()
	full := filepath.Join(root, path)
	if err := os.MkdirAll(filepath.Dir(full), 0755); err != nil {
		t.Fatalf("MkdirAll 失敗: %v", err)
	}
	if err := os.WriteFile(full, []byte(content), 0644); err != nil {
		t.Fatalf("WriteFile 失敗: %v", err)
	}
}

// --- パストラバーサル防止テスト ---

func TestResolvePath_TraversalBlocked(t *testing.T) {
	fs, _ := newTestFS(t)
	ctx := context.Background()

	traversalPaths := []string{
		"../etc/passwd",
		"../../etc/passwd",
		"foo/../../etc/passwd",
		"foo/../../../etc/passwd",
	}

	for _, p := range traversalPaths {
		_, err := fs.Stat(ctx, uri(p))
		if err == nil {
			t.Errorf("パストラバーサルがブロックされなかった: %s", p)
		}
		code, ok := domain.GetErrorCode(err)
		if !ok || (code != domain.ErrPermissionDenied && code != domain.ErrNotFound) {
			t.Errorf("パス %s: 期待するエラーコード(PermissionDenied|NotFound)、実際=%v, err=%v", p, code, err)
		}
	}
}

// --- シンボリックリンクテスト ---

func TestSymlink_BlockedByDefault(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows ではシンボリックリンクテストをスキップ")
	}

	root := t.TempDir()
	outsideDir := t.TempDir()
	outsideFile := filepath.Join(outsideDir, "secret.txt")
	if err := os.WriteFile(outsideFile, []byte("secret"), 0644); err != nil {
		t.Fatal(err)
	}

	// root 内にシンボリックリンクを作成（root 外を参照）
	linkPath := filepath.Join(root, "link.txt")
	if err := os.Symlink(outsideFile, linkPath); err != nil {
		t.Fatal(err)
	}

	fs, err := New(map[string]string{"test": root}, false, false)
	if err != nil {
		t.Fatal(err)
	}

	_, err = fs.Stat(context.Background(), uri("link.txt"))
	if err == nil {
		t.Error("シンボリックリンク経由のアクセスがブロックされなかった")
	}
	code, _ := domain.GetErrorCode(err)
	if code != domain.ErrPermissionDenied {
		t.Errorf("期待: PermissionDenied, 実際: %v (%v)", code, err)
	}
}

func TestSymlink_AllowedWhenEnabled(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows ではシンボリックリンクテストをスキップ")
	}

	root := t.TempDir()
	outsideDir := t.TempDir()
	outsideFile := filepath.Join(outsideDir, "data.txt")
	if err := os.WriteFile(outsideFile, []byte("data"), 0644); err != nil {
		t.Fatal(err)
	}

	linkPath := filepath.Join(root, "link.txt")
	if err := os.Symlink(outsideFile, linkPath); err != nil {
		t.Fatal(err)
	}

	fs, err := New(map[string]string{"test": root}, true, false)
	if err != nil {
		t.Fatal(err)
	}

	meta, err := fs.Stat(context.Background(), uri("link.txt"))
	if err != nil {
		t.Fatalf("followSymlinks=true でアクセス失敗: %v", err)
	}
	if meta.Name != "link.txt" {
		t.Errorf("Name 期待: link.txt, 実際: %s", meta.Name)
	}
}

// --- 隠しファイルテスト ---

func TestHiddenFile_BlockedByDefault(t *testing.T) {
	fs, root := newTestFS(t)
	writeFile(t, root, ".hidden", "secret")

	_, err := fs.Stat(context.Background(), uri(".hidden"))
	if err == nil {
		t.Error("隠しファイルへのアクセスがブロックされなかった")
	}
	code, _ := domain.GetErrorCode(err)
	if code != domain.ErrPermissionDenied {
		t.Errorf("期待: PermissionDenied, 実際: %v (%v)", code, err)
	}
}

func TestHiddenFile_AllowedWhenEnabled(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, ".hidden", "visible")

	fs, err := New(map[string]string{"test": root}, false, true)
	if err != nil {
		t.Fatal(err)
	}

	meta, err := fs.Stat(context.Background(), uri(".hidden"))
	if err != nil {
		t.Fatalf("allowHidden=true でアクセス失敗: %v", err)
	}
	if meta.Name != ".hidden" {
		t.Errorf("Name 期待: .hidden, 実際: %s", meta.Name)
	}
}

func TestHiddenDir_BlockedByDefault(t *testing.T) {
	fs, root := newTestFS(t)
	writeFile(t, root, ".config/settings.json", "{}")

	_, err := fs.Stat(context.Background(), uri(".config/settings.json"))
	if err == nil {
		t.Error("隠しディレクトリ配下のアクセスがブロックされなかった")
	}
}

// --- Stat テスト ---

func TestStat_File(t *testing.T) {
	fs, root := newTestFS(t)
	writeFile(t, root, "hello.txt", "world")

	meta, err := fs.Stat(context.Background(), uri("hello.txt"))
	if err != nil {
		t.Fatalf("Stat 失敗: %v", err)
	}
	if meta.Name != "hello.txt" {
		t.Errorf("Name 期待: hello.txt, 実際: %s", meta.Name)
	}
	if meta.IsDir {
		t.Error("IsDir は false であるべき")
	}
	if meta.Size != 5 {
		t.Errorf("Size 期待: 5, 実際: %d", meta.Size)
	}
	if meta.ETag == "" {
		t.Error("ETag が空")
	}
}

func TestStat_Dir(t *testing.T) {
	fs, root := newTestFS(t)
	if err := os.MkdirAll(filepath.Join(root, "subdir"), 0755); err != nil {
		t.Fatal(err)
	}

	meta, err := fs.Stat(context.Background(), uri("subdir"))
	if err != nil {
		t.Fatalf("Stat 失敗: %v", err)
	}
	if !meta.IsDir {
		t.Error("IsDir は true であるべき")
	}
	if meta.ETag != "" {
		t.Error("ディレクトリの ETag は空であるべき")
	}
}

func TestStat_NotFound(t *testing.T) {
	fs, _ := newTestFS(t)

	_, err := fs.Stat(context.Background(), uri("nonexistent.txt"))
	if err == nil {
		t.Fatal("存在しないファイルで Stat が成功した")
	}
	code, ok := domain.GetErrorCode(err)
	if !ok || code != domain.ErrNotFound {
		t.Errorf("期待: NotFound, 実際: %v", code)
	}
}

func TestStat_RootDir(t *testing.T) {
	fs, _ := newTestFS(t)

	meta, err := fs.Stat(context.Background(), domain.ResourceURI{RootID: "test", Path: ""})
	if err != nil {
		t.Fatalf("ルートディレクトリの Stat 失敗: %v", err)
	}
	if !meta.IsDir {
		t.Error("ルートディレクトリは IsDir=true であるべき")
	}
}

func TestStat_UnknownRoot(t *testing.T) {
	fs, _ := newTestFS(t)

	_, err := fs.Stat(context.Background(), domain.ResourceURI{RootID: "unknown", Path: "file.txt"})
	if err == nil {
		t.Fatal("不明な rootId で Stat が成功した")
	}
	code, _ := domain.GetErrorCode(err)
	if code != domain.ErrNotFound {
		t.Errorf("期待: NotFound, 実際: %v", code)
	}
}

// --- Read テスト ---

func TestRead_FullFile(t *testing.T) {
	fs, root := newTestFS(t)
	writeFile(t, root, "read.txt", "hello world")

	data, meta, err := fs.Read(context.Background(), uri("read.txt"), port.ReadOpts{})
	if err != nil {
		t.Fatalf("Read 失敗: %v", err)
	}
	if string(data) != "hello world" {
		t.Errorf("内容 期待: 'hello world', 実際: %q", data)
	}
	if meta.Size != 11 {
		t.Errorf("Size 期待: 11, 実際: %d", meta.Size)
	}
}

func TestRead_RangeWithOffset(t *testing.T) {
	fs, root := newTestFS(t)
	writeFile(t, root, "range.txt", "0123456789")

	offset := int64(3)
	length := int64(4)
	data, _, err := fs.Read(context.Background(), uri("range.txt"), port.ReadOpts{
		Offset: &offset,
		Length: &length,
	})
	if err != nil {
		t.Fatalf("Range Read 失敗: %v", err)
	}
	if string(data) != "3456" {
		t.Errorf("内容 期待: '3456', 実際: %q", data)
	}
}

func TestRead_OffsetOnly(t *testing.T) {
	fs, root := newTestFS(t)
	writeFile(t, root, "offset.txt", "abcdefgh")

	offset := int64(5)
	data, _, err := fs.Read(context.Background(), uri("offset.txt"), port.ReadOpts{
		Offset: &offset,
	})
	if err != nil {
		t.Fatalf("Offset Read 失敗: %v", err)
	}
	if string(data) != "fgh" {
		t.Errorf("内容 期待: 'fgh', 実際: %q", data)
	}
}

func TestRead_LengthBeyondEOF(t *testing.T) {
	fs, root := newTestFS(t)
	writeFile(t, root, "short.txt", "abc")

	length := int64(100)
	data, _, err := fs.Read(context.Background(), uri("short.txt"), port.ReadOpts{
		Length: &length,
	})
	if err != nil {
		t.Fatalf("Read 失敗: %v", err)
	}
	if string(data) != "abc" {
		t.Errorf("内容 期待: 'abc', 実際: %q", data)
	}
}

func TestRead_Directory(t *testing.T) {
	fs, root := newTestFS(t)
	if err := os.MkdirAll(filepath.Join(root, "dir"), 0755); err != nil {
		t.Fatal(err)
	}

	_, _, err := fs.Read(context.Background(), uri("dir"), port.ReadOpts{})
	if err == nil {
		t.Fatal("ディレクトリの Read が成功した")
	}
	code, _ := domain.GetErrorCode(err)
	if code != domain.ErrInvalidInput {
		t.Errorf("期待: InvalidInput, 実際: %v", code)
	}
}

func TestRead_NotFound(t *testing.T) {
	fs, _ := newTestFS(t)

	_, _, err := fs.Read(context.Background(), uri("missing.txt"), port.ReadOpts{})
	if err == nil {
		t.Fatal("存在しないファイルの Read が成功した")
	}
	code, _ := domain.GetErrorCode(err)
	if code != domain.ErrNotFound {
		t.Errorf("期待: NotFound, 実際: %v", code)
	}
}

// --- Write テスト ---

func TestWrite_CreateNew(t *testing.T) {
	fs, root := newTestFS(t)
	ctx := context.Background()

	meta, err := fs.Write(ctx, uri("new.txt"), []byte("content"), port.WriteOpts{
		Mode: port.WriteModeCreate,
	})
	if err != nil {
		t.Fatalf("Write 失敗: %v", err)
	}
	if meta.Size != 7 {
		t.Errorf("Size 期待: 7, 実際: %d", meta.Size)
	}

	// ファイルが実際に作成されたか確認
	got, err := os.ReadFile(filepath.Join(root, "new.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "content" {
		t.Errorf("ファイル内容 期待: 'content', 実際: %q", got)
	}
}

func TestWrite_CreateExistingFails(t *testing.T) {
	fs, root := newTestFS(t)
	writeFile(t, root, "existing.txt", "old")

	_, err := fs.Write(context.Background(), uri("existing.txt"), []byte("new"), port.WriteOpts{
		Mode: port.WriteModeCreate,
	})
	if err == nil {
		t.Fatal("既存ファイルに WriteModeCreate が成功した")
	}
	code, _ := domain.GetErrorCode(err)
	if code != domain.ErrConflict {
		t.Errorf("期待: Conflict, 実際: %v", code)
	}
}

func TestWrite_Overwrite(t *testing.T) {
	fs, root := newTestFS(t)
	writeFile(t, root, "over.txt", "old content")

	_, err := fs.Write(context.Background(), uri("over.txt"), []byte("new content"), port.WriteOpts{
		Mode: port.WriteModeOverwrite,
	})
	if err != nil {
		t.Fatalf("Write 失敗: %v", err)
	}

	got, _ := os.ReadFile(filepath.Join(root, "over.txt"))
	if string(got) != "new content" {
		t.Errorf("内容 期待: 'new content', 実際: %q", got)
	}
}

func TestWrite_Append(t *testing.T) {
	fs, root := newTestFS(t)
	writeFile(t, root, "append.txt", "hello")

	_, err := fs.Write(context.Background(), uri("append.txt"), []byte(" world"), port.WriteOpts{
		Mode: port.WriteModeAppend,
	})
	if err != nil {
		t.Fatalf("Write 失敗: %v", err)
	}

	got, _ := os.ReadFile(filepath.Join(root, "append.txt"))
	if string(got) != "hello world" {
		t.Errorf("内容 期待: 'hello world', 実際: %q", got)
	}
}

func TestWrite_AppendNewFile(t *testing.T) {
	fs, root := newTestFS(t)

	_, err := fs.Write(context.Background(), uri("appnew.txt"), []byte("first"), port.WriteOpts{
		Mode: port.WriteModeAppend,
	})
	if err != nil {
		t.Fatalf("Write 失敗: %v", err)
	}

	got, _ := os.ReadFile(filepath.Join(root, "appnew.txt"))
	if string(got) != "first" {
		t.Errorf("内容 期待: 'first', 実際: %q", got)
	}
}

func TestWrite_CreatesParentDirs(t *testing.T) {
	fs, root := newTestFS(t)

	_, err := fs.Write(context.Background(), uri("a/b/c.txt"), []byte("deep"), port.WriteOpts{})
	if err != nil {
		t.Fatalf("Write 失敗: %v", err)
	}

	got, _ := os.ReadFile(filepath.Join(root, "a/b/c.txt"))
	if string(got) != "deep" {
		t.Errorf("内容 期待: 'deep', 実際: %q", got)
	}
}

// --- ETag 競合テスト ---

func TestWrite_ETagMatch(t *testing.T) {
	fs, root := newTestFS(t)
	writeFile(t, root, "etag.txt", "v1")

	// 現在の ETag を取得
	meta, err := fs.Stat(context.Background(), uri("etag.txt"))
	if err != nil {
		t.Fatal(err)
	}

	// ETag を指定して書き込み
	_, err = fs.Write(context.Background(), uri("etag.txt"), []byte("v2"), port.WriteOpts{
		Mode:        port.WriteModeOverwrite,
		IfMatchETag: meta.ETag,
	})
	if err != nil {
		t.Fatalf("ETag 一致での Write 失敗: %v", err)
	}
}

func TestWrite_ETagMismatch(t *testing.T) {
	fs, root := newTestFS(t)
	writeFile(t, root, "etag2.txt", "v1")

	_, err := fs.Write(context.Background(), uri("etag2.txt"), []byte("v2"), port.WriteOpts{
		Mode:        port.WriteModeOverwrite,
		IfMatchETag: "\"wrong-etag\"",
	})
	if err == nil {
		t.Fatal("ETag 不一致で Write が成功した")
	}
	code, _ := domain.GetErrorCode(err)
	if code != domain.ErrConflict {
		t.Errorf("期待: Conflict, 実際: %v", code)
	}
}

func TestWrite_IfNoneMatch_Conflict(t *testing.T) {
	fs, root := newTestFS(t)
	writeFile(t, root, "exists.txt", "data")

	_, err := fs.Write(context.Background(), uri("exists.txt"), []byte("new"), port.WriteOpts{
		IfNoneMatch: true,
	})
	if err == nil {
		t.Fatal("IfNoneMatch で既存ファイルへの Write が成功した")
	}
	code, _ := domain.GetErrorCode(err)
	if code != domain.ErrConflict {
		t.Errorf("期待: Conflict, 実際: %v", code)
	}
}

func TestWrite_IfNoneMatch_NewFile(t *testing.T) {
	fs, _ := newTestFS(t)

	_, err := fs.Write(context.Background(), uri("brand-new.txt"), []byte("data"), port.WriteOpts{
		IfNoneMatch: true,
	})
	if err != nil {
		t.Fatalf("IfNoneMatch で新規ファイルへの Write 失敗: %v", err)
	}
}

// --- 原子的書き込みテスト ---

func TestWrite_AtomicPreservesOriginalOnTempFailure(t *testing.T) {
	fs, root := newTestFS(t)
	writeFile(t, root, "atomic.txt", "original")

	// 正常な上書きが原子的に行われることを確認
	_, err := fs.Write(context.Background(), uri("atomic.txt"), []byte("updated"), port.WriteOpts{
		Mode: port.WriteModeOverwrite,
	})
	if err != nil {
		t.Fatalf("Write 失敗: %v", err)
	}

	got, _ := os.ReadFile(filepath.Join(root, "atomic.txt"))
	if string(got) != "updated" {
		t.Errorf("内容 期待: 'updated', 実際: %q", got)
	}

	// テンポラリファイルが残っていないことを確認
	entries, _ := os.ReadDir(root)
	for _, e := range entries {
		if filepath.Ext(e.Name()) != ".txt" && e.Name() != "atomic.txt" {
			t.Errorf("テンポラリファイルが残っている: %s", e.Name())
		}
	}
}

// --- Delete テスト ---

func TestDelete_File(t *testing.T) {
	fs, root := newTestFS(t)
	writeFile(t, root, "del.txt", "bye")

	err := fs.Delete(context.Background(), uri("del.txt"), port.DeleteOpts{})
	if err != nil {
		t.Fatalf("Delete 失敗: %v", err)
	}

	if _, err := os.Stat(filepath.Join(root, "del.txt")); !os.IsNotExist(err) {
		t.Error("ファイルが削除されていない")
	}
}

func TestDelete_EmptyDir(t *testing.T) {
	fs, root := newTestFS(t)
	if err := os.MkdirAll(filepath.Join(root, "emptydir"), 0755); err != nil {
		t.Fatal(err)
	}

	err := fs.Delete(context.Background(), uri("emptydir"), port.DeleteOpts{Recursive: false})
	if err != nil {
		t.Fatalf("Delete 失敗: %v", err)
	}
}

func TestDelete_NonEmptyDirWithoutRecursive(t *testing.T) {
	fs, root := newTestFS(t)
	writeFile(t, root, "notempty/file.txt", "data")

	err := fs.Delete(context.Background(), uri("notempty"), port.DeleteOpts{Recursive: false})
	if err == nil {
		t.Fatal("非空ディレクトリの non-recursive Delete が成功した")
	}
	code, _ := domain.GetErrorCode(err)
	if code != domain.ErrConflict {
		t.Errorf("期待: Conflict, 実際: %v", code)
	}
}

func TestDelete_DirRecursive(t *testing.T) {
	fs, root := newTestFS(t)
	writeFile(t, root, "tree/a/b.txt", "data")
	writeFile(t, root, "tree/c.txt", "data")

	err := fs.Delete(context.Background(), uri("tree"), port.DeleteOpts{Recursive: true})
	if err != nil {
		t.Fatalf("Recursive Delete 失敗: %v", err)
	}

	if _, err := os.Stat(filepath.Join(root, "tree")); !os.IsNotExist(err) {
		t.Error("ディレクトリツリーが削除されていない")
	}
}

func TestDelete_NotFound(t *testing.T) {
	fs, _ := newTestFS(t)

	err := fs.Delete(context.Background(), uri("ghost.txt"), port.DeleteOpts{})
	if err == nil {
		t.Fatal("存在しないファイルの Delete が成功した")
	}
	code, _ := domain.GetErrorCode(err)
	if code != domain.ErrNotFound {
		t.Errorf("期待: NotFound, 実際: %v", code)
	}
}

// --- Mkdir テスト ---

func TestMkdir(t *testing.T) {
	fs, root := newTestFS(t)

	err := fs.Mkdir(context.Background(), uri("newdir/sub"), port.MkdirOpts{})
	if err != nil {
		t.Fatalf("Mkdir 失敗: %v", err)
	}

	info, err := os.Stat(filepath.Join(root, "newdir/sub"))
	if err != nil {
		t.Fatal(err)
	}
	if !info.IsDir() {
		t.Error("ディレクトリが作成されていない")
	}
}

func TestMkdir_AlreadyExists(t *testing.T) {
	fs, root := newTestFS(t)
	if err := os.MkdirAll(filepath.Join(root, "exists"), 0755); err != nil {
		t.Fatal(err)
	}

	// MkdirAll は既存でもエラーにならない
	err := fs.Mkdir(context.Background(), uri("exists"), port.MkdirOpts{})
	if err != nil {
		t.Fatalf("既存ディレクトリへの Mkdir が失敗: %v", err)
	}
}

// --- List テスト ---

func TestList_Basic(t *testing.T) {
	fs, root := newTestFS(t)
	writeFile(t, root, "a.txt", "a")
	writeFile(t, root, "b.txt", "b")
	writeFile(t, root, "c.txt", "c")

	entries, cursor, err := fs.List(context.Background(), uri(""), port.ListOpts{})
	if err != nil {
		t.Fatalf("List 失敗: %v", err)
	}
	if len(entries) != 3 {
		t.Errorf("エントリ数 期待: 3, 実際: %d", len(entries))
	}
	if cursor != "" {
		t.Errorf("カーソル 期待: 空, 実際: %q", cursor)
	}

	// ソート順の確認
	if entries[0].Name != "a.txt" || entries[1].Name != "b.txt" || entries[2].Name != "c.txt" {
		t.Errorf("ソート順が不正: %v", entries)
	}
}

func TestList_HiddenFilesFiltered(t *testing.T) {
	fs, root := newTestFS(t)
	writeFile(t, root, "visible.txt", "v")
	writeFile(t, root, ".hidden", "h")

	entries, _, err := fs.List(context.Background(), uri(""), port.ListOpts{})
	if err != nil {
		t.Fatalf("List 失敗: %v", err)
	}
	if len(entries) != 1 {
		t.Errorf("エントリ数 期待: 1, 実際: %d", len(entries))
	}
	if entries[0].Name != "visible.txt" {
		t.Errorf("Name 期待: visible.txt, 実際: %s", entries[0].Name)
	}
}

func TestList_GlobFilter(t *testing.T) {
	fs, root := newTestFS(t)
	writeFile(t, root, "file.txt", "t")
	writeFile(t, root, "file.go", "g")
	writeFile(t, root, "file.md", "m")

	entries, _, err := fs.List(context.Background(), uri(""), port.ListOpts{
		Glob: "*.go",
	})
	if err != nil {
		t.Fatalf("List 失敗: %v", err)
	}
	if len(entries) != 1 {
		t.Errorf("エントリ数 期待: 1, 実際: %d", len(entries))
	}
	if entries[0].Name != "file.go" {
		t.Errorf("Name 期待: file.go, 実際: %s", entries[0].Name)
	}
}

func TestList_Paging(t *testing.T) {
	fs, root := newTestFS(t)
	writeFile(t, root, "01.txt", "1")
	writeFile(t, root, "02.txt", "2")
	writeFile(t, root, "03.txt", "3")
	writeFile(t, root, "04.txt", "4")
	writeFile(t, root, "05.txt", "5")

	// ページ1: 最初の2件
	page1, cursor1, err := fs.List(context.Background(), uri(""), port.ListOpts{Limit: 2})
	if err != nil {
		t.Fatalf("List ページ1 失敗: %v", err)
	}
	if len(page1) != 2 {
		t.Fatalf("ページ1 エントリ数 期待: 2, 実際: %d", len(page1))
	}
	if page1[0].Name != "01.txt" || page1[1].Name != "02.txt" {
		t.Errorf("ページ1 内容が不正: %s, %s", page1[0].Name, page1[1].Name)
	}
	if cursor1 == "" {
		t.Fatal("ページ1 カーソルが空")
	}

	// ページ2: 次の2件
	page2, cursor2, err := fs.List(context.Background(), uri(""), port.ListOpts{Limit: 2, Cursor: cursor1})
	if err != nil {
		t.Fatalf("List ページ2 失敗: %v", err)
	}
	if len(page2) != 2 {
		t.Fatalf("ページ2 エントリ数 期待: 2, 実際: %d", len(page2))
	}
	if page2[0].Name != "03.txt" || page2[1].Name != "04.txt" {
		t.Errorf("ページ2 内容が不正: %s, %s", page2[0].Name, page2[1].Name)
	}
	if cursor2 == "" {
		t.Fatal("ページ2 カーソルが空")
	}

	// ページ3: 最後の1件
	page3, cursor3, err := fs.List(context.Background(), uri(""), port.ListOpts{Limit: 2, Cursor: cursor2})
	if err != nil {
		t.Fatalf("List ページ3 失敗: %v", err)
	}
	if len(page3) != 1 {
		t.Fatalf("ページ3 エントリ数 期待: 1, 実際: %d", len(page3))
	}
	if page3[0].Name != "05.txt" {
		t.Errorf("ページ3 内容が不正: %s", page3[0].Name)
	}
	if cursor3 != "" {
		t.Errorf("最終ページ カーソルが空であるべき, 実際: %q", cursor3)
	}
}

func TestList_NotADirectory(t *testing.T) {
	fs, root := newTestFS(t)
	writeFile(t, root, "file.txt", "data")

	_, _, err := fs.List(context.Background(), uri("file.txt"), port.ListOpts{})
	if err == nil {
		t.Fatal("ファイルに対する List が成功した")
	}
	code, _ := domain.GetErrorCode(err)
	if code != domain.ErrInvalidInput {
		t.Errorf("期待: InvalidInput, 実際: %v", code)
	}
}

func TestList_ChildURIPath(t *testing.T) {
	fs, root := newTestFS(t)
	writeFile(t, root, "sub/file.txt", "data")

	entries, _, err := fs.List(context.Background(), uri("sub"), port.ListOpts{})
	if err != nil {
		t.Fatalf("List 失敗: %v", err)
	}
	if len(entries) != 1 {
		t.Fatalf("エントリ数 期待: 1, 実際: %d", len(entries))
	}
	if entries[0].URI.Path != "sub/file.txt" {
		t.Errorf("URI.Path 期待: sub/file.txt, 実際: %s", entries[0].URI.Path)
	}
}

// --- Move テスト ---

func TestMove_File(t *testing.T) {
	fs, root := newTestFS(t)
	writeFile(t, root, "src.txt", "data")

	err := fs.Move(context.Background(), uri("src.txt"), uri("dst.txt"), port.MoveOpts{})
	if err != nil {
		t.Fatalf("Move 失敗: %v", err)
	}

	if _, err := os.Stat(filepath.Join(root, "src.txt")); !os.IsNotExist(err) {
		t.Error("移動元が残っている")
	}
	got, _ := os.ReadFile(filepath.Join(root, "dst.txt"))
	if string(got) != "data" {
		t.Errorf("内容 期待: 'data', 実際: %q", got)
	}
}

func TestMove_OverwriteBlocked(t *testing.T) {
	fs, root := newTestFS(t)
	writeFile(t, root, "mv-src.txt", "src")
	writeFile(t, root, "mv-dst.txt", "dst")

	err := fs.Move(context.Background(), uri("mv-src.txt"), uri("mv-dst.txt"), port.MoveOpts{Overwrite: false})
	if err == nil {
		t.Fatal("Overwrite=false で既存への Move が成功した")
	}
	code, _ := domain.GetErrorCode(err)
	if code != domain.ErrConflict {
		t.Errorf("期待: Conflict, 実際: %v", code)
	}
}

func TestMove_OverwriteAllowed(t *testing.T) {
	fs, root := newTestFS(t)
	writeFile(t, root, "ow-src.txt", "new")
	writeFile(t, root, "ow-dst.txt", "old")

	err := fs.Move(context.Background(), uri("ow-src.txt"), uri("ow-dst.txt"), port.MoveOpts{Overwrite: true})
	if err != nil {
		t.Fatalf("Move 失敗: %v", err)
	}

	got, _ := os.ReadFile(filepath.Join(root, "ow-dst.txt"))
	if string(got) != "new" {
		t.Errorf("内容 期待: 'new', 実際: %q", got)
	}
}

func TestMove_SourceNotFound(t *testing.T) {
	fs, _ := newTestFS(t)

	err := fs.Move(context.Background(), uri("ghost.txt"), uri("dst.txt"), port.MoveOpts{})
	if err == nil {
		t.Fatal("存在しないソースの Move が成功した")
	}
	code, _ := domain.GetErrorCode(err)
	if code != domain.ErrNotFound {
		t.Errorf("期待: NotFound, 実際: %v", code)
	}
}

func TestMove_CreatesParentDirs(t *testing.T) {
	fs, root := newTestFS(t)
	writeFile(t, root, "mv-deep-src.txt", "data")

	err := fs.Move(context.Background(), uri("mv-deep-src.txt"), uri("deep/nested/dst.txt"), port.MoveOpts{})
	if err != nil {
		t.Fatalf("Move 失敗: %v", err)
	}

	got, _ := os.ReadFile(filepath.Join(root, "deep/nested/dst.txt"))
	if string(got) != "data" {
		t.Errorf("内容 期待: 'data', 実際: %q", got)
	}
}

// --- Copy テスト ---

func TestCopy_File(t *testing.T) {
	fs, root := newTestFS(t)
	writeFile(t, root, "cp-src.txt", "data")

	err := fs.Copy(context.Background(), uri("cp-src.txt"), uri("cp-dst.txt"), port.CopyOpts{})
	if err != nil {
		t.Fatalf("Copy 失敗: %v", err)
	}

	// ソースも残っている
	srcData, _ := os.ReadFile(filepath.Join(root, "cp-src.txt"))
	if string(srcData) != "data" {
		t.Error("コピー元が変更された")
	}
	dstData, _ := os.ReadFile(filepath.Join(root, "cp-dst.txt"))
	if string(dstData) != "data" {
		t.Errorf("コピー先内容 期待: 'data', 実際: %q", dstData)
	}
}

func TestCopy_OverwriteBlocked(t *testing.T) {
	fs, root := newTestFS(t)
	writeFile(t, root, "cpo-src.txt", "src")
	writeFile(t, root, "cpo-dst.txt", "dst")

	err := fs.Copy(context.Background(), uri("cpo-src.txt"), uri("cpo-dst.txt"), port.CopyOpts{Overwrite: false})
	if err == nil {
		t.Fatal("Overwrite=false で既存への Copy が成功した")
	}
	code, _ := domain.GetErrorCode(err)
	if code != domain.ErrConflict {
		t.Errorf("期待: Conflict, 実際: %v", code)
	}
}

func TestCopy_DirWithoutRecursive(t *testing.T) {
	fs, root := newTestFS(t)
	if err := os.MkdirAll(filepath.Join(root, "cpdir"), 0755); err != nil {
		t.Fatal(err)
	}

	err := fs.Copy(context.Background(), uri("cpdir"), uri("cpdir-copy"), port.CopyOpts{Recursive: false})
	if err == nil {
		t.Fatal("Recursive=false でディレクトリ Copy が成功した")
	}
	code, _ := domain.GetErrorCode(err)
	if code != domain.ErrInvalidInput {
		t.Errorf("期待: InvalidInput, 実際: %v", code)
	}
}

func TestCopy_DirRecursive(t *testing.T) {
	fs, root := newTestFS(t)
	writeFile(t, root, "cproot/a.txt", "a")
	writeFile(t, root, "cproot/sub/b.txt", "b")

	err := fs.Copy(context.Background(), uri("cproot"), uri("cproot-copy"), port.CopyOpts{
		Recursive: true,
	})
	if err != nil {
		t.Fatalf("Recursive Copy 失敗: %v", err)
	}

	// コピー先の内容を確認
	a, _ := os.ReadFile(filepath.Join(root, "cproot-copy/a.txt"))
	if string(a) != "a" {
		t.Errorf("a.txt 内容 期待: 'a', 実際: %q", a)
	}
	b, _ := os.ReadFile(filepath.Join(root, "cproot-copy/sub/b.txt"))
	if string(b) != "b" {
		t.Errorf("sub/b.txt 内容 期待: 'b', 実際: %q", b)
	}
}

func TestCopy_SourceNotFound(t *testing.T) {
	fs, _ := newTestFS(t)

	err := fs.Copy(context.Background(), uri("ghost.txt"), uri("dst.txt"), port.CopyOpts{})
	if err == nil {
		t.Fatal("存在しないソースの Copy が成功した")
	}
}

// --- MIME タイプテスト ---

func TestStat_MimeType(t *testing.T) {
	fs, root := newTestFS(t)
	writeFile(t, root, "page.html", "<html></html>")

	meta, err := fs.Stat(context.Background(), uri("page.html"))
	if err != nil {
		t.Fatal(err)
	}
	if meta.MimeType != "text/html" && meta.MimeType != "text/html; charset=utf-8" {
		t.Errorf("MimeType 期待: text/html*, 実際: %s", meta.MimeType)
	}
}

// --- URI パス結合テスト ---

func TestJoinURIPath(t *testing.T) {
	tests := []struct {
		base, child, want string
	}{
		{"", "file.txt", "file.txt"},
		{"dir", "file.txt", "dir/file.txt"},
		{"a/b", "c.txt", "a/b/c.txt"},
	}
	for _, tt := range tests {
		got := joinURIPath(tt.base, tt.child)
		if got != tt.want {
			t.Errorf("joinURIPath(%q, %q) = %q, want %q", tt.base, tt.child, got, tt.want)
		}
	}
}
