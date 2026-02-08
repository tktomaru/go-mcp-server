package domain

import (
	"encoding/json"
	"testing"
)

func TestParseResourceURI(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    ResourceURI
		wantErr bool
	}{
		{
			name:  "rootId とパスの両方あり",
			input: "mcpfs://abc123/docs/readme.md",
			want:  ResourceURI{RootID: "abc123", Path: "docs/readme.md"},
		},
		{
			name:  "rootId のみ（ルートディレクトリ）",
			input: "mcpfs://abc123",
			want:  ResourceURI{RootID: "abc123", Path: ""},
		},
		{
			name:  "rootId + 末尾スラッシュ（空パス）",
			input: "mcpfs://abc123/",
			want:  ResourceURI{RootID: "abc123", Path: ""},
		},
		{
			name:  "深いパス",
			input: "mcpfs://root1/a/b/c/d.txt",
			want:  ResourceURI{RootID: "root1", Path: "a/b/c/d.txt"},
		},
		{
			name:  "パスにスペース含む",
			input: "mcpfs://root1/my file.txt",
			want:  ResourceURI{RootID: "root1", Path: "my file.txt"},
		},
		{
			name:    "スキームが違う",
			input:   "file:///tmp/test",
			wantErr: true,
		},
		{
			name:    "空文字列",
			input:   "",
			wantErr: true,
		},
		{
			name:    "スキームだけ",
			input:   "mcpfs://",
			wantErr: true,
		},
		{
			name:    "rootId が空でパスあり",
			input:   "mcpfs:///path",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseResourceURI(tt.input)
			if tt.wantErr {
				if err == nil {
					t.Errorf("エラーを期待したが nil: input=%q", tt.input)
				}
				return
			}
			if err != nil {
				t.Fatalf("予期しないエラー: %v", err)
			}
			if got.RootID != tt.want.RootID || got.Path != tt.want.Path {
				t.Errorf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestResourceURI_String(t *testing.T) {
	tests := []struct {
		name string
		uri  ResourceURI
		want string
	}{
		{
			name: "パスあり",
			uri:  ResourceURI{RootID: "abc", Path: "dir/file.txt"},
			want: "mcpfs://abc/dir/file.txt",
		},
		{
			name: "パスなし",
			uri:  ResourceURI{RootID: "abc", Path: ""},
			want: "mcpfs://abc",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.uri.String(); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestResourceURI_IsRoot(t *testing.T) {
	root := ResourceURI{RootID: "abc", Path: ""}
	if !root.IsRoot() {
		t.Error("空パスは IsRoot=true であるべき")
	}

	nonRoot := ResourceURI{RootID: "abc", Path: "file.txt"}
	if nonRoot.IsRoot() {
		t.Error("パスありは IsRoot=false であるべき")
	}
}

func TestResourceURI_Roundtrip(t *testing.T) {
	original := "mcpfs://root123/path/to/file.md"
	parsed, err := ParseResourceURI(original)
	if err != nil {
		t.Fatal(err)
	}
	if got := parsed.String(); got != original {
		t.Errorf("ラウンドトリップ失敗: got %q, want %q", got, original)
	}
}

func TestResourceURI_JSON(t *testing.T) {
	uri := ResourceURI{RootID: "abc123", Path: "docs/readme.md"}

	data, err := json.Marshal(uri)
	if err != nil {
		t.Fatal(err)
	}

	var decoded ResourceURI
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatal(err)
	}

	if decoded.RootID != uri.RootID || decoded.Path != uri.Path {
		t.Errorf("JSON ラウンドトリップ失敗: got %+v, want %+v", decoded, uri)
	}
}
