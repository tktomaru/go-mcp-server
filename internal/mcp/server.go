package mcp

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

// Server は MCP サーバのラッパー。
type Server struct {
	mcpServer *server.MCPServer
	baseDir   string // ベースディレクトリ（パスマッピング用）
	mu        sync.RWMutex
}

// NewServer は新しい MCP サーバを生成する。
// baseDir: Claudeからのパスを解決するベースディレクトリ
func NewServer(baseDir string) *Server {
	mcpServer := server.NewMCPServer(
		"go-mcp-fs",
		"0.1.0",
		server.WithResourceCapabilities(true, true),
		server.WithToolCapabilities(true),
	)

	// baseDirを絶対パスに変換
	absBaseDir, err := filepath.Abs(baseDir)
	if err != nil {
		absBaseDir = baseDir
	}

	s := &Server{
		mcpServer: mcpServer,
		baseDir:   absBaseDir,
	}

	s.registerTools()

	return s
}

// registerTools はファイル操作ツールを登録する。
func (s *Server) registerTools() {
	// fs_stat ツール
	statTool := mcp.NewTool("fs_stat",
		mcp.WithDescription("ファイルまたはディレクトリのメタデータを取得する"),
		mcp.WithString("uri",
			mcp.Required(),
			mcp.Description("対象のURI（file:///path/to/file 形式）"),
		),
	)
	s.mcpServer.AddTool(statTool, s.handleFsStat)

	// fs_read ツール
	readTool := mcp.NewTool("fs_read",
		mcp.WithDescription("ファイルの内容を読み取る"),
		mcp.WithString("uri",
			mcp.Required(),
			mcp.Description("対象のURI（file:///path/to/file 形式）"),
		),
		mcp.WithString("encoding",
			mcp.Description("エンコーディング（utf-8 または base64、デフォルト: utf-8）"),
		),
	)
	s.mcpServer.AddTool(readTool, s.handleFsRead)

	// fs_write ツール
	writeTool := mcp.NewTool("fs_write",
		mcp.WithDescription("ファイルに内容を書き込む（作成・更新）"),
		mcp.WithString("uri",
			mcp.Required(),
			mcp.Description("対象のURI（file:///path/to/file 形式）"),
		),
		mcp.WithString("content",
			mcp.Required(),
			mcp.Description("書き込む内容"),
		),
		mcp.WithString("encoding",
			mcp.Description("エンコーディング（utf-8 または base64、デフォルト: utf-8）"),
		),
		mcp.WithString("mode",
			mcp.Description("書き込みモード（create: 新規作成のみ, overwrite: 上書き, append: 追記、デフォルト: overwrite）"),
		),
	)
	s.mcpServer.AddTool(writeTool, s.handleFsWrite)

	// fs_delete ツール
	deleteTool := mcp.NewTool("fs_delete",
		mcp.WithDescription("ファイルまたはディレクトリを削除する"),
		mcp.WithString("uri",
			mcp.Required(),
			mcp.Description("対象のURI（file:///path/to/file 形式）"),
		),
		mcp.WithBoolean("recursive",
			mcp.Description("ディレクトリの場合に再帰的に削除する（デフォルト: false）"),
		),
	)
	s.mcpServer.AddTool(deleteTool, s.handleFsDelete)

	// fs_list ツール
	listTool := mcp.NewTool("fs_list",
		mcp.WithDescription("ディレクトリ内のファイル一覧を取得する"),
		mcp.WithString("uri",
			mcp.Required(),
			mcp.Description("対象ディレクトリのURI"),
		),
		mcp.WithNumber("limit",
			mcp.Description("取得件数上限（デフォルト: 200）"),
		),
	)
	s.mcpServer.AddTool(listTool, s.handleFsList)

	// fs_mkdir ツール
	mkdirTool := mcp.NewTool("fs_mkdir",
		mcp.WithDescription("ディレクトリを作成する"),
		mcp.WithString("uri",
			mcp.Required(),
			mcp.Description("作成するディレクトリのURI（file:///path/to/dir 形式）"),
		),
		mcp.WithBoolean("parents",
			mcp.Description("親ディレクトリも作成する（デフォルト: true）"),
		),
	)
	s.mcpServer.AddTool(mkdirTool, s.handleFsMkdir)

	// fs_move ツール
	moveTool := mcp.NewTool("fs_move",
		mcp.WithDescription("ファイルまたはディレクトリを移動する"),
		mcp.WithString("source",
			mcp.Required(),
			mcp.Description("移動元のURI"),
		),
		mcp.WithString("destination",
			mcp.Required(),
			mcp.Description("移動先のURI"),
		),
		mcp.WithBoolean("overwrite",
			mcp.Description("移動先が存在する場合に上書きする（デフォルト: false）"),
		),
	)
	s.mcpServer.AddTool(moveTool, s.handleFsMove)

	// fs_copy ツール
	copyTool := mcp.NewTool("fs_copy",
		mcp.WithDescription("ファイルまたはディレクトリをコピーする"),
		mcp.WithString("source",
			mcp.Required(),
			mcp.Description("コピー元のURI"),
		),
		mcp.WithString("destination",
			mcp.Required(),
			mcp.Description("コピー先のURI"),
		),
		mcp.WithBoolean("overwrite",
			mcp.Description("コピー先が存在する場合に上書きする（デフォルト: false）"),
		),
		mcp.WithBoolean("recursive",
			mcp.Description("ディレクトリの場合に再帰的にコピーする（デフォルト: true）"),
		),
	)
	s.mcpServer.AddTool(copyTool, s.handleFsCopy)
}

// parseFileURI は file:/// URI をローカルパスに変換する。
// baseDirが設定されている場合、Claudeからのパスをベースディレクトリ配下に解決する。
func parseFileURI(uri string, baseDir string) (string, error) {
	// file:/// で始まるか確認
	if !strings.HasPrefix(uri, "file://") {
		return "", fmt.Errorf("無効な URI スキーム: %s (file:// が必要)", uri)
	}

	parsed, err := url.Parse(uri)
	if err != nil {
		return "", fmt.Errorf("URI パースエラー: %w", err)
	}

	path := parsed.Path

	// Windows の場合、/C:/path のようなパスを C:/path に変換
	if runtime.GOOS == "windows" && len(path) >= 3 {
		if path[0] == '/' && path[2] == ':' {
			path = path[1:]
			// Windowsの絶対パスの場合はそのまま返す
			return filepath.Clean(path), nil
		}
	}

	// baseDirが設定されている場合、パスマッピングを適用
	if baseDir != "" {
		// Claudeからのパス（例: /mnt/user-data/outputs/test.txt）から
		// 先頭の / を除去してbaseDirに結合する
		// フォルダ構造はそのまま保持される
		relativePath := strings.TrimPrefix(path, "/")

		// 相対パスをbaseDirに結合
		fullPath := filepath.Join(baseDir, relativePath)

		// パストラバーサル防止: 結果がbaseDir配下であることを確認
		cleanPath := filepath.Clean(fullPath)
		if !strings.HasPrefix(cleanPath, baseDir) {
			return "", fmt.Errorf("パストラバーサルが検出されました: %s", uri)
		}

		return cleanPath, nil
	}

	return filepath.Clean(path), nil
}

// pathToFileURI はローカルパスを file:/// URI に変換する。
func pathToFileURI(path string) string {
	absPath, err := filepath.Abs(path)
	if err != nil {
		absPath = path
	}

	// Windows の場合、C:\path を /C:/path に変換
	if runtime.GOOS == "windows" {
		absPath = "/" + filepath.ToSlash(absPath)
	}

	return "file://" + absPath
}

// getStringArg は引数マップから文字列を取得する。
func getStringArg(args map[string]any, key string) (string, bool) {
	v, ok := args[key]
	if !ok {
		return "", false
	}
	s, ok := v.(string)
	return s, ok
}

// getBoolArg は引数マップからブール値を取得する。
func getBoolArg(args map[string]any, key string, defaultVal bool) bool {
	v, ok := args[key]
	if !ok {
		return defaultVal
	}
	b, ok := v.(bool)
	if !ok {
		return defaultVal
	}
	return b
}

// getNumberArg は引数マップから数値を取得する。
func getNumberArg(args map[string]any, key string, defaultVal int) int {
	v, ok := args[key]
	if !ok {
		return defaultVal
	}
	switch n := v.(type) {
	case float64:
		return int(n)
	case int:
		return n
	default:
		return defaultVal
	}
}

// EntryMeta はファイル情報のJSON表現。
type EntryMeta struct {
	URI      string `json:"uri"`
	Name     string `json:"name"`
	IsDir    bool   `json:"isDir"`
	Size     int64  `json:"size"`
	MimeType string `json:"mimeType,omitempty"`
	MTime    string `json:"mtime"`
}

// buildEntryMeta は os.FileInfo から EntryMeta を構築する。
func buildEntryMeta(info os.FileInfo, path string) EntryMeta {
	return EntryMeta{
		URI:   pathToFileURI(path),
		Name:  info.Name(),
		IsDir: info.IsDir(),
		Size:  info.Size(),
		MTime: info.ModTime().Format("2006-01-02T15:04:05Z07:00"),
	}
}

// handleFsStat は fs_stat ツールのハンドラ。
func (s *Server) handleFsStat(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args, ok := req.Params.Arguments.(map[string]any)
	if !ok {
		return mcp.NewToolResultError("引数の形式が不正です"), nil
	}
	uri, ok := getStringArg(args, "uri")
	if !ok {
		return mcp.NewToolResultError("uri パラメータが必要です"), nil
	}

	path, err := parseFileURI(uri, s.GetBaseDir())
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	info, err := os.Stat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return mcp.NewToolResultError(fmt.Sprintf("ファイルが見つかりません: %s", uri)), nil
		}
		return mcp.NewToolResultError(fmt.Sprintf("stat エラー: %v", err)), nil
	}

	meta := buildEntryMeta(info, path)
	result, _ := json.Marshal(meta)
	return mcp.NewToolResultText(string(result)), nil
}

// handleFsRead は fs_read ツールのハンドラ。
func (s *Server) handleFsRead(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args, ok := req.Params.Arguments.(map[string]any)
	if !ok {
		return mcp.NewToolResultError("引数の形式が不正です"), nil
	}
	uri, ok := getStringArg(args, "uri")
	if !ok {
		return mcp.NewToolResultError("uri パラメータが必要です"), nil
	}

	path, err := parseFileURI(uri, s.GetBaseDir())
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	encoding, _ := getStringArg(args, "encoding")
	if encoding == "" {
		encoding = "utf-8"
	}

	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return mcp.NewToolResultError(fmt.Sprintf("ファイルが見つかりません: %s", uri)), nil
		}
		return mcp.NewToolResultError(fmt.Sprintf("読み取りエラー: %v", err)), nil
	}

	var content string
	if encoding == "base64" {
		content = base64.StdEncoding.EncodeToString(data)
	} else {
		content = string(data)
	}

	return mcp.NewToolResultText(content), nil
}

// handleFsWrite は fs_write ツールのハンドラ。
func (s *Server) handleFsWrite(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args, ok := req.Params.Arguments.(map[string]any)
	if !ok {
		return mcp.NewToolResultError("引数の形式が不正です"), nil
	}
	uri, ok := getStringArg(args, "uri")
	if !ok {
		return mcp.NewToolResultError("uri パラメータが必要です"), nil
	}
	content, ok := getStringArg(args, "content")
	if !ok {
		return mcp.NewToolResultError("content パラメータが必要です"), nil
	}

	path, err := parseFileURI(uri, s.GetBaseDir())
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	encoding, _ := getStringArg(args, "encoding")
	if encoding == "" {
		encoding = "utf-8"
	}

	mode, _ := getStringArg(args, "mode")
	if mode == "" {
		mode = "overwrite"
	}

	// コンテンツをバイト列に変換
	var data []byte
	if encoding == "base64" {
		var err error
		data, err = base64.StdEncoding.DecodeString(content)
		if err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("base64 デコードエラー: %v", err)), nil
		}
	} else {
		data = []byte(content)
	}

	// 親ディレクトリを作成
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return mcp.NewToolResultError(fmt.Sprintf("ディレクトリ作成エラー: %v", err)), nil
	}

	// モードに応じて書き込み
	switch mode {
	case "create":
		// ファイルが存在しない場合のみ作成
		if _, err := os.Stat(path); err == nil {
			return mcp.NewToolResultError(fmt.Sprintf("ファイルは既に存在します: %s", uri)), nil
		}
		if err := os.WriteFile(path, data, 0644); err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("書き込みエラー: %v", err)), nil
		}

	case "append":
		f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0644)
		if err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("ファイルオープンエラー: %v", err)), nil
		}
		_, writeErr := f.Write(data)
		f.Close()
		if writeErr != nil {
			return mcp.NewToolResultError(fmt.Sprintf("追記エラー: %v", writeErr)), nil
		}

	default: // overwrite
		if err := os.WriteFile(path, data, 0644); err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("書き込みエラー: %v", err)), nil
		}
	}

	info, err := os.Stat(path)
	if err != nil {
		return mcp.NewToolResultError(fmt.Sprintf("stat エラー: %v", err)), nil
	}

	meta := buildEntryMeta(info, path)
	result, _ := json.Marshal(meta)
	return mcp.NewToolResultText(string(result)), nil
}

// handleFsDelete は fs_delete ツールのハンドラ。
func (s *Server) handleFsDelete(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args, ok := req.Params.Arguments.(map[string]any)
	if !ok {
		return mcp.NewToolResultError("引数の形式が不正です"), nil
	}
	uri, ok := getStringArg(args, "uri")
	if !ok {
		return mcp.NewToolResultError("uri パラメータが必要です"), nil
	}

	path, err := parseFileURI(uri, s.GetBaseDir())
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	recursive := getBoolArg(args, "recursive", false)

	info, err := os.Stat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return mcp.NewToolResultError(fmt.Sprintf("ファイルが見つかりません: %s", uri)), nil
		}
		return mcp.NewToolResultError(fmt.Sprintf("stat エラー: %v", err)), nil
	}

	if info.IsDir() {
		if recursive {
			if err := os.RemoveAll(path); err != nil {
				return mcp.NewToolResultError(fmt.Sprintf("削除エラー: %v", err)), nil
			}
		} else {
			if err := os.Remove(path); err != nil {
				return mcp.NewToolResultError(fmt.Sprintf("削除エラー（ディレクトリが空でない場合は recursive=true を指定）: %v", err)), nil
			}
		}
	} else {
		if err := os.Remove(path); err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("削除エラー: %v", err)), nil
		}
	}

	return mcp.NewToolResultText(fmt.Sprintf(`{"deleted": true, "uri": "%s"}`, uri)), nil
}

// handleFsList は fs_list ツールのハンドラ。
func (s *Server) handleFsList(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args, ok := req.Params.Arguments.(map[string]any)
	if !ok {
		return mcp.NewToolResultError("引数の形式が不正です"), nil
	}
	uri, ok := getStringArg(args, "uri")
	if !ok {
		return mcp.NewToolResultError("uri パラメータが必要です"), nil
	}

	path, err := parseFileURI(uri, s.GetBaseDir())
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	limit := getNumberArg(args, "limit", 200)
	if limit <= 0 {
		limit = 200
	}
	if limit > 2000 {
		limit = 2000
	}

	entries, err := os.ReadDir(path)
	if err != nil {
		if os.IsNotExist(err) {
			return mcp.NewToolResultError(fmt.Sprintf("ディレクトリが見つかりません: %s", uri)), nil
		}
		return mcp.NewToolResultError(fmt.Sprintf("読み取りエラー: %v", err)), nil
	}

	var items []EntryMeta
	for i, entry := range entries {
		if i >= limit {
			break
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		entryPath := filepath.Join(path, entry.Name())
		items = append(items, buildEntryMeta(info, entryPath))
	}

	result, _ := json.Marshal(map[string]any{
		"items": items,
		"total": len(entries),
	})
	return mcp.NewToolResultText(string(result)), nil
}

// handleFsMkdir は fs_mkdir ツールのハンドラ。
func (s *Server) handleFsMkdir(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args, ok := req.Params.Arguments.(map[string]any)
	if !ok {
		return mcp.NewToolResultError("引数の形式が不正です"), nil
	}
	uri, ok := getStringArg(args, "uri")
	if !ok {
		return mcp.NewToolResultError("uri パラメータが必要です"), nil
	}

	path, err := parseFileURI(uri, s.GetBaseDir())
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	parents := getBoolArg(args, "parents", true)

	if parents {
		if err := os.MkdirAll(path, 0755); err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("ディレクトリ作成エラー: %v", err)), nil
		}
	} else {
		if err := os.Mkdir(path, 0755); err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("ディレクトリ作成エラー: %v", err)), nil
		}
	}

	info, err := os.Stat(path)
	if err != nil {
		return mcp.NewToolResultError(fmt.Sprintf("stat エラー: %v", err)), nil
	}

	meta := buildEntryMeta(info, path)
	result, _ := json.Marshal(meta)
	return mcp.NewToolResultText(string(result)), nil
}

// handleFsMove は fs_move ツールのハンドラ。
func (s *Server) handleFsMove(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args, ok := req.Params.Arguments.(map[string]any)
	if !ok {
		return mcp.NewToolResultError("引数の形式が不正です"), nil
	}
	source, ok := getStringArg(args, "source")
	if !ok {
		return mcp.NewToolResultError("source パラメータが必要です"), nil
	}
	destination, ok := getStringArg(args, "destination")
	if !ok {
		return mcp.NewToolResultError("destination パラメータが必要です"), nil
	}

	srcPath, err := parseFileURI(source, s.GetBaseDir())
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	dstPath, err := parseFileURI(destination, s.GetBaseDir())
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	overwrite := getBoolArg(args, "overwrite", false)

	// ソースの存在確認
	if _, err := os.Stat(srcPath); err != nil {
		if os.IsNotExist(err) {
			return mcp.NewToolResultError(fmt.Sprintf("移動元が見つかりません: %s", source)), nil
		}
		return mcp.NewToolResultError(fmt.Sprintf("stat エラー: %v", err)), nil
	}

	// 上書き制御
	if !overwrite {
		if _, err := os.Stat(dstPath); err == nil {
			return mcp.NewToolResultError(fmt.Sprintf("移動先が既に存在します: %s", destination)), nil
		}
	}

	// 移動先の親ディレクトリを作成
	if err := os.MkdirAll(filepath.Dir(dstPath), 0755); err != nil {
		return mcp.NewToolResultError(fmt.Sprintf("ディレクトリ作成エラー: %v", err)), nil
	}

	if err := os.Rename(srcPath, dstPath); err != nil {
		return mcp.NewToolResultError(fmt.Sprintf("移動エラー: %v", err)), nil
	}

	info, err := os.Stat(dstPath)
	if err != nil {
		return mcp.NewToolResultError(fmt.Sprintf("stat エラー: %v", err)), nil
	}

	meta := buildEntryMeta(info, dstPath)
	result, _ := json.Marshal(meta)
	return mcp.NewToolResultText(string(result)), nil
}

// handleFsCopy は fs_copy ツールのハンドラ。
func (s *Server) handleFsCopy(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args, ok := req.Params.Arguments.(map[string]any)
	if !ok {
		return mcp.NewToolResultError("引数の形式が不正です"), nil
	}
	source, ok := getStringArg(args, "source")
	if !ok {
		return mcp.NewToolResultError("source パラメータが必要です"), nil
	}
	destination, ok := getStringArg(args, "destination")
	if !ok {
		return mcp.NewToolResultError("destination パラメータが必要です"), nil
	}

	srcPath, err := parseFileURI(source, s.GetBaseDir())
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	dstPath, err := parseFileURI(destination, s.GetBaseDir())
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	overwrite := getBoolArg(args, "overwrite", false)
	recursive := getBoolArg(args, "recursive", true)

	srcInfo, err := os.Stat(srcPath)
	if err != nil {
		if os.IsNotExist(err) {
			return mcp.NewToolResultError(fmt.Sprintf("コピー元が見つかりません: %s", source)), nil
		}
		return mcp.NewToolResultError(fmt.Sprintf("stat エラー: %v", err)), nil
	}

	// 上書き制御
	if !overwrite {
		if _, err := os.Stat(dstPath); err == nil {
			return mcp.NewToolResultError(fmt.Sprintf("コピー先が既に存在します: %s", destination)), nil
		}
	}

	if srcInfo.IsDir() {
		if !recursive {
			return mcp.NewToolResultError("ディレクトリのコピーには recursive=true が必要です"), nil
		}
		if err := copyDirRecursive(srcPath, dstPath); err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("コピーエラー: %v", err)), nil
		}
	} else {
		if err := copyFile(srcPath, dstPath); err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("コピーエラー: %v", err)), nil
		}
	}

	info, err := os.Stat(dstPath)
	if err != nil {
		return mcp.NewToolResultError(fmt.Sprintf("stat エラー: %v", err)), nil
	}

	meta := buildEntryMeta(info, dstPath)
	result, _ := json.Marshal(meta)
	return mcp.NewToolResultText(string(result)), nil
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
	return nil
}

// copyDirRecursive はディレクトリを再帰的にコピーする。
func copyDirRecursive(src, dst string) error {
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
			if err := copyDirRecursive(srcChild, dstChild); err != nil {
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

// MCPServer は内部の MCPServer を返す。
func (s *Server) MCPServer() *server.MCPServer {
	return s.mcpServer
}

// SetBaseDir はベースディレクトリを設定する。
func (s *Server) SetBaseDir(baseDir string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if baseDir != "" {
		absPath, err := filepath.Abs(baseDir)
		if err == nil {
			s.baseDir = absPath
		} else {
			s.baseDir = baseDir
		}
	}
}

// GetBaseDir はベースディレクトリを取得する。
func (s *Server) GetBaseDir() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.baseDir
}
