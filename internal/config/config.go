package config

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

// Config はアプリケーション全体の設定を保持する。
type Config struct {
	Transport      string   `mapstructure:"transport"`
	Roots          []string `mapstructure:"root"`
	BaseDir        string   `mapstructure:"base-dir"`
	ReadOnly       bool     `mapstructure:"read-only"`
	MaxReadBytes   int64    `mapstructure:"max-read-bytes"`
	MaxWriteBytes  int64    `mapstructure:"max-write-bytes"`
	FollowSymlinks bool     `mapstructure:"follow-symlinks"`
	AllowHidden    bool     `mapstructure:"allow-hidden"`
	LogFormat      string   `mapstructure:"log-format"`
	SSEAddr        string   `mapstructure:"sse-addr"`
	TLSCert        string   `mapstructure:"tls-cert"`
	TLSKey         string   `mapstructure:"tls-key"`
}

// DefaultConfig はデフォルト設定を返す。
func DefaultConfig() Config {
	return Config{
		Transport:      "stdio",
		BaseDir:        ".",
		ReadOnly:       false,
		MaxReadBytes:   10 * 1024 * 1024, // 10MB
		MaxWriteBytes:  10 * 1024 * 1024, // 10MB
		FollowSymlinks: false,
		AllowHidden:    false,
		LogFormat:      "text",
		SSEAddr:        ":8080",
		TLSCert:        "",
		TLSKey:         "",
	}
}

// NewRootCommand は cobra のルートコマンドを生成する。
// runFn はコマンド実行時に呼ばれるコールバック。
func NewRootCommand(runFn func(cfg Config) error) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "mcp-server",
		Short: "MCP ファイル CRUD サーバ",
		Long:  "ローカルファイルの CRUD を提供する MCP (Model Context Protocol) サーバ",
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := LoadConfig()
			if err != nil {
				return fmt.Errorf("設定の読み込みに失敗: %w", err)
			}
			return runFn(cfg)
		},
	}

	defaults := DefaultConfig()

	cmd.Flags().String("transport", defaults.Transport, "トランスポート (stdio|sse)")
	cmd.Flags().StringSlice("root", nil, "許可ルート (file:///path 形式、複数指定可)")
	cmd.Flags().String("base-dir", defaults.BaseDir, "ベースディレクトリ（Claudeからのパスはここを基準に解決）")
	cmd.Flags().Bool("read-only", defaults.ReadOnly, "読み取り専用モード")
	cmd.Flags().Int64("max-read-bytes", defaults.MaxReadBytes, "最大読み取りバイト数")
	cmd.Flags().Int64("max-write-bytes", defaults.MaxWriteBytes, "最大書き込みバイト数")
	cmd.Flags().Bool("follow-symlinks", defaults.FollowSymlinks, "シンボリックリンクを追跡する")
	cmd.Flags().Bool("allow-hidden", defaults.AllowHidden, "隠しファイルへのアクセスを許可する")
	cmd.Flags().String("log-format", defaults.LogFormat, "ログ形式 (json|text)")
	cmd.Flags().String("sse-addr", defaults.SSEAddr, "SSE リッスンアドレス")
	cmd.Flags().String("tls-cert", defaults.TLSCert, "TLS 証明書ファイルパス")
	cmd.Flags().String("tls-key", defaults.TLSKey, "TLS 秘密鍵ファイルパス")

	// viper にフラグをバインド
	viper.BindPFlags(cmd.Flags())

	return cmd
}

// SetupViper は viper の ENV / config file バインディングを設定する。
func SetupViper() {
	viper.SetEnvPrefix("MCPFS")
	viper.SetEnvKeyReplacer(strings.NewReplacer("-", "_"))
	viper.AutomaticEnv()

	viper.SetConfigName("config")
	viper.SetConfigType("yaml")
	viper.AddConfigPath("$HOME/.config/mcpfs")
	viper.AddConfigPath(".")

	// デフォルト値を設定
	defaults := DefaultConfig()
	viper.SetDefault("transport", defaults.Transport)
	viper.SetDefault("base-dir", defaults.BaseDir)
	viper.SetDefault("read-only", defaults.ReadOnly)
	viper.SetDefault("max-read-bytes", defaults.MaxReadBytes)
	viper.SetDefault("max-write-bytes", defaults.MaxWriteBytes)
	viper.SetDefault("follow-symlinks", defaults.FollowSymlinks)
	viper.SetDefault("allow-hidden", defaults.AllowHidden)
	viper.SetDefault("log-format", defaults.LogFormat)
	viper.SetDefault("sse-addr", defaults.SSEAddr)
	viper.SetDefault("tls-cert", defaults.TLSCert)
	viper.SetDefault("tls-key", defaults.TLSKey)
}

// LoadConfig は viper から Config を読み込む。
func LoadConfig() (Config, error) {
	// config file は任意（なくてもOK）
	_ = viper.ReadInConfig()

	var cfg Config
	if err := viper.Unmarshal(&cfg); err != nil {
		return Config{}, fmt.Errorf("設定のアンマーシャルに失敗: %w", err)
	}

	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}

	return cfg, nil
}

// Validate は設定値の妥当性を検証する。
func (c Config) Validate() error {
	switch c.Transport {
	case "stdio", "sse":
	default:
		return fmt.Errorf("無効な transport: %q (stdio または sse を指定)", c.Transport)
	}

	switch c.LogFormat {
	case "json", "text":
	default:
		return fmt.Errorf("無効な log-format: %q (json または text を指定)", c.LogFormat)
	}

	if c.MaxReadBytes <= 0 {
		return fmt.Errorf("max-read-bytes は正の値が必要: %d", c.MaxReadBytes)
	}

	if c.MaxWriteBytes <= 0 {
		return fmt.Errorf("max-write-bytes は正の値が必要: %d", c.MaxWriteBytes)
	}

	return nil
}
