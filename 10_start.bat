@echo off
chcp 65001 >nul
setlocal enabledelayedexpansion
cd /d "%~dp0"

set SSE_ADDR=localhost:3000
set CERT_DIR=certs
set CERT_FILE=%CERT_DIR%\server.crt
set KEY_FILE=%CERT_DIR%\server.key
set SCRIPT_DIR=%cd%

echo.
echo ============================================
echo   MCP Server (SSE + HTTPS)
echo ============================================
echo.

:: 証明書が存在しな�?場合�?�生�??
if not exist "%CERT_FILE%" (
    echo Generating certificates...
    go run ./cmd/gencert %CERT_DIR%
    if errorlevel 1 (
        echo Failed to generate certificates
        exit /b 1
    )
    echo.
)

:: SSE クライアントをビル�?
echo Building SSE client...
go build -o sse-client.exe ./cmd/sse-client
if errorlevel 1 (
    echo Failed to build SSE client
    exit /b 1
)
echo.

echo SSE Address  : %SSE_ADDR%
echo Endpoint     : https://%SSE_ADDR%/sse
echo Certificate  : %CERT_FILE%
echo.
echo --- Claude Desktop Config (claude_desktop_config.json) ---
echo {
echo   "mcpServers": {
echo     "filesystem": {
echo       "command": "%SCRIPT_DIR:\=/%/sse-client.exe",
echo       "args": [
echo         "https://%SSE_ADDR%/sse",
echo         "D:/your/project/folder"
echo       ]
echo     }
echo   }
echo }
echo ------------------------------------------------------------
echo.
echo Usage:
echo   sse-client.exe ^<sse-url^> [base-dir]
echo.
echo   base-dir: Claude paths will be resolved relative to this folder
echo.
echo Path Mapping tktomaru (base-dir = D:/projects):
echo   Claude: /mnt/user-data/outputs/test.txt
echo   Local:  D:\projects\outputs\test.txt
echo.
echo Press Ctrl+C to stop the server.
echo.

go run ./cmd/server --transport sse --sse-addr %SSE_ADDR% --tls-cert %CERT_FILE% --tls-key %KEY_FILE% %*
