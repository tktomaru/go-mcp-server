package main

import (
	"bufio"
	"bytes"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
)

// SSE クライアント: stdio <-> SSE サーバー間のプロキシ
// Claude Desktop から stdio で起動され、SSE サーバーと通信する

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintf(os.Stderr, "使用法: sse-client <sse-url> [base-dir]\n")
		fmt.Fprintf(os.Stderr, "例: sse-client https://localhost:3000/sse D:/projects\n")
		os.Exit(1)
	}

	sseURL := os.Args[1]

	// base-dirが指定されている場合、クエリパラメータに追加
	if len(os.Args) >= 3 {
		baseDir := os.Args[2]
		if strings.Contains(sseURL, "?") {
			sseURL = sseURL + "&baseDir=" + url.QueryEscape(baseDir)
		} else {
			sseURL = sseURL + "?baseDir=" + url.QueryEscape(baseDir)
		}
	}

	fmt.Fprintf(os.Stderr, "SSE クライアント起動: %s\n", sseURL)

	client := &http.Client{
		Transport: &http.Transport{
			TLSClientConfig: &tls.Config{
				InsecureSkipVerify: true, // 自己署名証明書を許可
			},
		},
	}

	// SSE 接続を開始
	resp, err := client.Get(sseURL)
	if err != nil {
		fmt.Fprintf(os.Stderr, "SSE 接続エラー: %v\n", err)
		os.Exit(1)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		fmt.Fprintf(os.Stderr, "SSE 接続失敗: %s\n", resp.Status)
		os.Exit(1)
	}

	// endpoint イベントからメッセージ送信先を取得
	messageURL, err := waitForEndpoint(resp.Body, sseURL)
	if err != nil {
		fmt.Fprintf(os.Stderr, "エンドポイント取得エラー: %v\n", err)
		os.Exit(1)
	}
	fmt.Fprintf(os.Stderr, "メッセージエンドポイント: %s\n", messageURL)

	var wg sync.WaitGroup

	// SSE -> stdout (サーバーからのメッセージ)
	wg.Add(1)
	go func() {
		defer wg.Done()
		readSSEMessages(resp.Body)
	}()

	// stdin -> HTTP POST (クライアントからのメッセージ)
	wg.Add(1)
	go func() {
		defer wg.Done()
		sendStdinMessages(client, messageURL)
	}()

	wg.Wait()
}

// waitForEndpoint は SSE から endpoint イベントを待ち、メッセージ URL を返す
func waitForEndpoint(r io.Reader, baseURL string) (string, error) {
	scanner := bufio.NewScanner(r)
	var eventType string

	for scanner.Scan() {
		line := scanner.Text()

		if strings.HasPrefix(line, "event:") {
			eventType = strings.TrimSpace(strings.TrimPrefix(line, "event:"))
		} else if strings.HasPrefix(line, "data:") {
			data := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
			if eventType == "endpoint" {
				// baseURL から message URL を構築
				// baseURL: https://localhost:3000/sse?baseDir=...
				// data: /message?sessionId=xxx
				// 結果: https://localhost:3000/message?sessionId=xxx
				parsed, err := url.Parse(baseURL)
				if err != nil {
					return "", fmt.Errorf("URL パースエラー: %w", err)
				}
				// パスとクエリを data の値で置き換え
				parsed.Path = ""
				parsed.RawQuery = ""
				return parsed.String() + data, nil
			}
		}
	}

	return "", fmt.Errorf("endpoint イベントが見つかりませんでした")
}

// readSSEMessages は SSE メッセージを読み取り stdout に出力する
func readSSEMessages(r io.Reader) {
	scanner := bufio.NewScanner(r)
	var eventType string

	for scanner.Scan() {
		line := scanner.Text()

		if strings.HasPrefix(line, "event:") {
			eventType = strings.TrimSpace(strings.TrimPrefix(line, "event:"))
		} else if strings.HasPrefix(line, "data:") {
			data := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
			if eventType == "message" && data != "" {
				// JSON-RPC メッセージを stdout に出力
				fmt.Println(data)
			}
		} else if line == "" {
			eventType = ""
		}
	}

	if err := scanner.Err(); err != nil {
		fmt.Fprintf(os.Stderr, "SSE 読み取りエラー: %v\n", err)
	}
}

// sendStdinMessages は stdin から JSON-RPC メッセージを読み取り、HTTP POST で送信する
func sendStdinMessages(client *http.Client, messageURL string) {
	scanner := bufio.NewScanner(os.Stdin)
	// バッファサイズを増やす（大きな JSON に対応）
	buf := make([]byte, 1024*1024)
	scanner.Buffer(buf, len(buf))

	for scanner.Scan() {
		line := scanner.Text()
		if line == "" {
			continue
		}

		// JSON として有効か確認
		var msg json.RawMessage
		if err := json.Unmarshal([]byte(line), &msg); err != nil {
			fmt.Fprintf(os.Stderr, "無効な JSON: %v\n", err)
			continue
		}

		// HTTP POST で送信
		resp, err := client.Post(messageURL, "application/json", bytes.NewReader([]byte(line)))
		if err != nil {
			fmt.Fprintf(os.Stderr, "メッセージ送信エラー: %v\n", err)
			continue
		}
		resp.Body.Close()

		if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusAccepted {
			fmt.Fprintf(os.Stderr, "メッセージ送信失敗: %s\n", resp.Status)
		}
	}

	if err := scanner.Err(); err != nil {
		fmt.Fprintf(os.Stderr, "stdin 読み取りエラー: %v\n", err)
	}
}
