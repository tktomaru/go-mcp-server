package main

import (
	"crypto/tls"
	"fmt"
	"net/http"
	"os"

	"github.com/mark3labs/mcp-go/server"
	"github.com/tktomaru/go-mcp-server/internal/config"
	"github.com/tktomaru/go-mcp-server/internal/mcp"
)

func main() {
	config.SetupViper()

	cmd := config.NewRootCommand(run)
	if err := cmd.Execute(); err != nil {
		fmt.Fprintf(os.Stderr, "エラー: %v\n", err)
		os.Exit(1)
	}
}

func run(cfg config.Config) error {
	mcpServer := mcp.NewServer(cfg.BaseDir)

	switch cfg.Transport {
	case "stdio":
		fmt.Fprintf(os.Stderr, "MCP サーバを起動します (transport=stdio, base-dir=%s)\n", cfg.BaseDir)
		return server.ServeStdio(mcpServer.MCPServer())

	case "sse":
		return runSSEServer(cfg, mcpServer)

	default:
		return fmt.Errorf("不明なトランスポート: %s", cfg.Transport)
	}
}

// baseDirHandler はリクエストからbaseDirを取得してサーバーに設定するミドルウェア
type baseDirHandler struct {
	mcpServer *mcp.Server
	sseServer http.Handler
}

func (h *baseDirHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// クエリパラメータからbaseDirを取得
	if baseDir := r.URL.Query().Get("baseDir"); baseDir != "" {
		h.mcpServer.SetBaseDir(baseDir)
		fmt.Fprintf(os.Stderr, "baseDir を設定: %s\n", baseDir)
	}
	h.sseServer.ServeHTTP(w, r)
}

func runSSEServer(cfg config.Config, mcpServer *mcp.Server) error {
	sseServer := server.NewSSEServer(mcpServer.MCPServer())

	// baseDirを動的に設定できるハンドラでラップ
	handler := &baseDirHandler{
		mcpServer: mcpServer,
		sseServer: sseServer,
	}

	// TLS証明書が指定されている場合はHTTPS
	if cfg.TLSCert != "" && cfg.TLSKey != "" {
		fmt.Fprintf(os.Stderr, "MCP サーバを起動します (transport=sse+tls, addr=%s, base-dir=%s)\n", cfg.SSEAddr, cfg.BaseDir)
		fmt.Fprintf(os.Stderr, "SSE エンドポイント: https://%s/sse\n", cfg.SSEAddr)

		cert, err := tls.LoadX509KeyPair(cfg.TLSCert, cfg.TLSKey)
		if err != nil {
			return fmt.Errorf("TLS 証明書の読み込みに失敗: %w", err)
		}

		tlsConfig := &tls.Config{
			Certificates: []tls.Certificate{cert},
			MinVersion:   tls.VersionTLS12,
		}

		httpServer := &http.Server{
			Addr:      cfg.SSEAddr,
			Handler:   handler,
			TLSConfig: tlsConfig,
		}

		return httpServer.ListenAndServeTLS("", "")
	}

	// TLS証明書がない場合はHTTP
	fmt.Fprintf(os.Stderr, "MCP サーバを起動します (transport=sse, addr=%s)\n", cfg.SSEAddr)
	fmt.Fprintf(os.Stderr, "SSE エンドポイント: http://%s/sse\n", cfg.SSEAddr)

	httpServer := &http.Server{
		Addr:    cfg.SSEAddr,
		Handler: handler,
	}
	return httpServer.ListenAndServe()
}
