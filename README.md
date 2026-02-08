# go-mcp-server

Go言語で実装したMCP（Model Context Protocol）ファイルシステムサーバー。Claude Desktopからローカルファイルの読み書きが可能になります。

## 機能

| ツール | 説明 |
|--------|------|
| `fs_stat` | ファイル/ディレクトリのメタデータ取得 |
| `fs_read` | ファイル読み取り（utf-8/base64） |
| `fs_write` | ファイル書き込み（create/overwrite/append） |
| `fs_delete` | 削除（recursive対応） |
| `fs_list` | ディレクトリ一覧 |
| `fs_mkdir` | ディレクトリ作成 |
| `fs_move` | 移動/リネーム |
| `fs_copy` | コピー |

## アーキテクチャ

```
┌─────────────────┐     stdio      ┌─────────────────┐
│ Claude Desktop  │◄──────────────►│  sse-client.exe │
└─────────────────┘                └────────┬────────┘
                                            │ HTTPS/SSE
                                   ┌────────▼────────┐
                                   │   MCP Server    │
                                   │  (go run ...)   │
                                   └────────┬────────┘
                                            │
                                   ┌────────▼────────┐
                                   │ Local Filesystem│
                                   └─────────────────┘
```

## 必要条件

- Go 1.23以上
- Windows（他OSでも動作可能だが未検証）

## クイックスタート

### 1. サーバー起動

```bash
# バッチファイルで起動（証明書自動生成）
10_start.bat

# または手動で起動
go run ./cmd/gencert certs
go run ./cmd/server --transport sse --sse-addr localhost:3000 \
    --tls-cert certs/server.crt --tls-key certs/server.key
```

### 2. SSEクライアントをビルド

```bash
go build -o sse-client.exe ./cmd/sse-client
```

### 3. Claude Desktop設定

`claude_desktop_config.json` に以下を追加：

```json
{
  "mcpServers": {
    "filesystem": {
      "command": "D:/tech/go-mcp-server/sse-client.exe",
      "args": [
        "https://localhost:3000/sse",
        "D:/your/project/folder"
      ]
    }
  }
}
```

### 4. Claude Desktopを再起動

MCPサーバーが接続され、ファイル操作ツールが利用可能になります。

## パスマッピング

Claudeからのパスは、指定したベースディレクトリ配下に解決されます。

**例**: ベースディレクトリ = `D:/projects`

| Claudeからのパス | ローカルパス |
|------------------|--------------|
| `/mnt/user-data/outputs/test.txt` | `D:\projects\mnt\user-data\outputs\test.txt` |
| `/tmp/data.json` | `D:\projects\tmp\data.json` |

## コマンドラインオプション

```
--transport       トランスポート (stdio|sse) [default: stdio]
--sse-addr        SSEリッスンアドレス [default: :8080]
--tls-cert        TLS証明書ファイルパス
--tls-key         TLS秘密鍵ファイルパス
--base-dir        ベースディレクトリ [default: .]
--read-only       読み取り専用モード
--max-read-bytes  最大読み取りバイト数 [default: 10MB]
--max-write-bytes 最大書き込みバイト数 [default: 10MB]
```

## ビルド

```bash
# 全体ビルド
go build ./...

# サーバーのみ
go build -o mcp-server.exe ./cmd/server

# SSEクライアントのみ
go build -o sse-client.exe ./cmd/sse-client

# 証明書生成ツール
go build -o gencert.exe ./cmd/gencert
```

## テスト

```bash
go test ./...
```

## プロジェクト構成

```
.
├── cmd/
│   ├── server/      # MCPサーバー
│   ├── sse-client/  # SSEクライアント（stdio↔SSE中継）
│   └── gencert/     # 自己署名証明書生成ツール
├── internal/
│   ├── config/      # 設定管理
│   ├── domain/      # ドメインモデル
│   ├── mcp/         # MCPハンドラ
│   ├── port/        # ストレージインターフェース
│   └── storage/     # ストレージ実装
│       └── localfs/ # ローカルファイルシステムアダプタ
├── certs/           # 証明書（自動生成、gitignore対象）
├── 10_start.bat     # 起動スクリプト
└── README.md
```

## ライセンス

MIT

## 参考

- [Model Context Protocol](https://modelcontextprotocol.io/)
- [mark3labs/mcp-go](https://github.com/mark3labs/mcp-go)
