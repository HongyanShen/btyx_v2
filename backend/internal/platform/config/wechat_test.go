package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWechatMiniprogramState(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".env")
	content := "PGSCHEMA=btyx_test_config\nENCRYPTION_KEY=" + strings.Repeat("a", 64) + "\n"
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}

	for _, state := range []string{"", "formal", "trial", "developer"} {
		t.Setenv("WECHAT_MINIPROGRAM_STATE", state)
		settings, err := Load(path)
		expected := state
		if expected == "" {
			expected = "formal"
		}

		if err != nil || settings.WechatMiniprogramState != expected {
			t.Fatalf("state %q: got %q, err %v", state, settings.WechatMiniprogramState, err)
		}
	}

	t.Setenv("WECHAT_MINIPROGRAM_STATE", "develop")
	if _, err := Load(path); err == nil {
		t.Fatal("invalid WeChat subscription destination was accepted")
	}
}
