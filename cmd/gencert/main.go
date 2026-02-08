package main

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"fmt"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"time"
)

func main() {
	certDir := "certs"
	if len(os.Args) > 1 {
		certDir = os.Args[1]
	}

	if err := os.MkdirAll(certDir, 0755); err != nil {
		fmt.Fprintf(os.Stderr, "ディレクトリ作成エラー: %v\n", err)
		os.Exit(1)
	}

	certPath := filepath.Join(certDir, "server.crt")
	keyPath := filepath.Join(certDir, "server.key")

	// 秘密鍵を生成
	privateKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		fmt.Fprintf(os.Stderr, "秘密鍵生成エラー: %v\n", err)
		os.Exit(1)
	}

	// シリアル番号を生成
	serialNumber, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	if err != nil {
		fmt.Fprintf(os.Stderr, "シリアル番号生成エラー: %v\n", err)
		os.Exit(1)
	}

	// 証明書テンプレート
	template := x509.Certificate{
		SerialNumber: serialNumber,
		Subject: pkix.Name{
			Organization: []string{"MCP Server (Self-Signed)"},
			CommonName:   "localhost",
		},
		NotBefore:             time.Now(),
		NotAfter:              time.Now().AddDate(1, 0, 0), // 1年間有効
		KeyUsage:              x509.KeyUsageKeyEncipherment | x509.KeyUsageDigitalSignature,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
		IPAddresses:           []net.IP{net.ParseIP("127.0.0.1"), net.ParseIP("::1")},
		DNSNames:              []string{"localhost"},
	}

	// 自己署名証明書を生成
	certDER, err := x509.CreateCertificate(rand.Reader, &template, &template, &privateKey.PublicKey, privateKey)
	if err != nil {
		fmt.Fprintf(os.Stderr, "証明書生成エラー: %v\n", err)
		os.Exit(1)
	}

	// 証明書をファイルに書き込み
	certFile, err := os.Create(certPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "証明書ファイル作成エラー: %v\n", err)
		os.Exit(1)
	}
	defer certFile.Close()
	pem.Encode(certFile, &pem.Block{Type: "CERTIFICATE", Bytes: certDER})

	// 秘密鍵をファイルに書き込み
	keyFile, err := os.Create(keyPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "秘密鍵ファイル作成エラー: %v\n", err)
		os.Exit(1)
	}
	defer keyFile.Close()
	keyBytes, err := x509.MarshalECPrivateKey(privateKey)
	if err != nil {
		fmt.Fprintf(os.Stderr, "秘密鍵エンコードエラー: %v\n", err)
		os.Exit(1)
	}
	pem.Encode(keyFile, &pem.Block{Type: "EC PRIVATE KEY", Bytes: keyBytes})

	fmt.Printf("証明書を生成しました:\n")
	fmt.Printf("  証明書: %s\n", certPath)
	fmt.Printf("  秘密鍵: %s\n", keyPath)
	fmt.Printf("\n")
	fmt.Printf("※ ブラウザで警告が出る場合は、証明書を信頼済みとして登録してください\n")
}
