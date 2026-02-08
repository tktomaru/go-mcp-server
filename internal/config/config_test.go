package config

import (
	"os"
	"testing"

	"github.com/spf13/viper"
)

func resetViper() {
	viper.Reset()
	SetupViper()
}

func TestDefaultConfig(t *testing.T) {
	cfg := DefaultConfig()

	if cfg.Transport != "stdio" {
		t.Errorf("デフォルト transport: got %q, want %q", cfg.Transport, "stdio")
	}
	if cfg.ReadOnly != false {
		t.Error("デフォルト read-only は false であるべき")
	}
	if cfg.MaxReadBytes != 10*1024*1024 {
		t.Errorf("デフォルト max-read-bytes: got %d", cfg.MaxReadBytes)
	}
	if cfg.FollowSymlinks != false {
		t.Error("デフォルト follow-symlinks は false であるべき")
	}
	if cfg.AllowHidden != false {
		t.Error("デフォルト allow-hidden は false であるべき")
	}
	if cfg.LogFormat != "text" {
		t.Errorf("デフォルト log-format: got %q", cfg.LogFormat)
	}
}

func TestLoadConfig_Defaults(t *testing.T) {
	resetViper()

	cfg, err := LoadConfig()
	if err != nil {
		t.Fatal(err)
	}

	if cfg.Transport != "stdio" {
		t.Errorf("got transport=%q, want %q", cfg.Transport, "stdio")
	}
	if cfg.ReadOnly != false {
		t.Error("デフォルト read-only は false であるべき")
	}
}

func TestLoadConfig_EnvOverride(t *testing.T) {
	resetViper()

	os.Setenv("MCPFS_TRANSPORT", "sse")
	os.Setenv("MCPFS_READ_ONLY", "true")
	os.Setenv("MCPFS_MAX_READ_BYTES", "5242880")
	defer func() {
		os.Unsetenv("MCPFS_TRANSPORT")
		os.Unsetenv("MCPFS_READ_ONLY")
		os.Unsetenv("MCPFS_MAX_READ_BYTES")
	}()

	cfg, err := LoadConfig()
	if err != nil {
		t.Fatal(err)
	}

	if cfg.Transport != "sse" {
		t.Errorf("ENV transport: got %q, want %q", cfg.Transport, "sse")
	}
	if cfg.ReadOnly != true {
		t.Error("ENV read-only=true が反映されるべき")
	}
	if cfg.MaxReadBytes != 5242880 {
		t.Errorf("ENV max-read-bytes: got %d, want %d", cfg.MaxReadBytes, 5242880)
	}
}

func TestConfig_Validate(t *testing.T) {
	tests := []struct {
		name    string
		modify  func(*Config)
		wantErr bool
	}{
		{
			name:    "有効なデフォルト",
			modify:  func(c *Config) {},
			wantErr: false,
		},
		{
			name:    "無効な transport",
			modify:  func(c *Config) { c.Transport = "grpc" },
			wantErr: true,
		},
		{
			name:    "無効な log-format",
			modify:  func(c *Config) { c.LogFormat = "xml" },
			wantErr: true,
		},
		{
			name:    "max-read-bytes が 0",
			modify:  func(c *Config) { c.MaxReadBytes = 0 },
			wantErr: true,
		},
		{
			name:    "max-write-bytes が負",
			modify:  func(c *Config) { c.MaxWriteBytes = -1 },
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := DefaultConfig()
			tt.modify(&cfg)
			err := cfg.Validate()
			if tt.wantErr && err == nil {
				t.Error("エラーを期待したが nil")
			}
			if !tt.wantErr && err != nil {
				t.Errorf("予期しないエラー: %v", err)
			}
		})
	}
}

func TestNewRootCommand_FlagParsing(t *testing.T) {
	resetViper()

	var captured Config
	cmd := NewRootCommand(func(cfg Config) error {
		captured = cfg
		return nil
	})

	cmd.SetArgs([]string{
		"--transport=sse",
		"--read-only",
		"--root=file:///tmp/test",
		"--max-read-bytes=1048576",
	})

	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}

	if captured.Transport != "sse" {
		t.Errorf("flag transport: got %q", captured.Transport)
	}
	if !captured.ReadOnly {
		t.Error("flag --read-only は true であるべき")
	}
	if captured.MaxReadBytes != 1048576 {
		t.Errorf("flag max-read-bytes: got %d", captured.MaxReadBytes)
	}
}
