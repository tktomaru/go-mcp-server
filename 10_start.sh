#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"

BINARY="mcp-server"
SCRIPT_DIR="$(pwd)"

echo "=== ビルド ==="
go build -o "${BINARY}" ./cmd/server
echo "ビルド完了: ${SCRIPT_DIR}/${BINARY}"

echo ""
echo "=== サーバ情報 ==="
echo "バイナリ     : ${SCRIPT_DIR}/${BINARY}"
echo "引数         : $*"
echo ""
echo "--- Claude Desktop 設定例 (claude_desktop_config.json) ---"
cat <<EOF
{
  "mcpServers": {
    "filesystem": {
      "command": "${SCRIPT_DIR}/${BINARY}",
      "args": [
        "--root", "file:///home/user/projects",
        "--root", "file:///home/user/documents"
      ]
    }
  }
}
EOF
echo "-----------------------------------------------------------"
echo ""

echo "=== 起動 ==="
exec ./"${BINARY}" "$@"
