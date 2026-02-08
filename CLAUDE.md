# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## プロジェクト概要

ローカルファイルの CRUD（作成・読取・更新・削除）を提供する **MCP（Model Context Protocol）サーバ**を Go で実装するプロジェクト。ストレージ層をプラガブルに設計し、将来的にローカルFS以外（S3 / Git / DB / WebDAV等）に差し替え可能にする。

## アーキテクチャ

```
[MCP Transport: stdio/SSE]
        │
[MCP Handler層]  … initialize / tools/* / resources/*
        │
[Usecase層]      … 入力検証・権限・ETag整合・ページング
        │
[Storage Port(IF)]───(差替可能)───[LocalFS Adapter] / [S3 Adapter] ...
        │
[Domain Model]   … ResourceURI, Metadata, Errors
```

- **MCP Handler層**: JSON-RPC 2.0 ベースの MCP プロトコル処理。SDK依存はここに閉じ込める
- **Usecase層**: ビジネスロジック（パス安全化、権限チェック、ETag競合制御、ページング）
- **Storage Port**: `type Storage interface { Stat, Read, Write, Delete, List, Mkdir, Move, Copy }` — アダプタ共通のインターフェース
- **Domain Model**: ResourceURI (`mcpfs://{rootId}/path`)、EntryMeta、ドメインエラー（NotFound / PermissionDenied / Conflict / TooLarge）

## 主要な設計制約

- ツール名は `fs.*` 名前空間で統一（`fs.read`, `fs.write`, `fs.delete`, `fs.list`, `fs.mkdir`, `fs.move`, `fs.copy`, `fs.stat`）
- パストラバーサル防止必須（clean + root prefix 検証）
- シンボリックリンクはデフォルト追跡しない
- 書き込みは原子的（テンポラリ→rename）
- ETag による競合制御（`ifMatchEtag` / `ifNoneMatch`）
- 設定優先順位: CLI flags > ENV > config file
- デフォルトトランスポートは stdio

## ビルド・開発コマンド

```bash
# モジュール初期化（未実施の場合）
go mod init github.com/<owner>/go-mcp-server
go mod tidy

# ビルド
go build -o mcp-server ./cmd/server

# テスト
go test ./...                    # 全テスト実行
go test ./internal/storage/...   # 特定パッケージのテスト
go test -run TestPathSafety ./...  # 特定テスト実行
go test -v -race ./...           # レース検出付き

# リント（golangci-lint 使用時）
golangci-lint run ./...
```

## 言語

コードのコメント、コミットメッセージ、ドキュメントは日本語を基本とする。
