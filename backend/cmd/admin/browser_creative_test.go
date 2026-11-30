package main

import (
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"baituber.cn/yanxuan/v2/internal/domain/enum"
	"baituber.cn/yanxuan/v2/internal/modules/task"
	"baituber.cn/yanxuan/v2/internal/testkit"
)

func TestCreativeTaskPageBrowser(t *testing.T) {
	if os.Getenv("BTYX_ADMIN_BROWSER") != "1" {
		t.Skip("设置 BTYX_ADMIN_BROWSER=1 运行 Edge 验收")
	}

	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}

	s := testkit.Service(t, root)
	ctx := t.Context()
	const name = "creative-editor-test"
	const password = "creative-browser-only"
	if err := s.BootstrapAdmin(ctx, name, password); err != nil {
		t.Fatal(err)
	}

	account, err := s.LoginAdmin(ctx, name, password)
	if err != nil {
		t.Fatal(err)
	}

	price := "815"
	_, err = s.UpdateMarketingSettings(ctx, account.UserID, task.MarketingSettingsInput{PriceFen: &price})
	if err != nil {
		t.Fatal(err)
	}

	file, err := s.Client.FileObject.Create().
		SetOwnerID(account.UserID).
		SetName("冬日参考.png").
		SetStorage(enum.FileStorageTOS).
		SetStatus(enum.FileReady).
		SetMediaType(enum.FilePNG).
		SetSize(7).
		SetVerifiedAt(s.Now()).
		Save(ctx)
	if err != nil {
		t.Fatal(err)
	}

	router, err := newAdminRouter(s, false)
	if err != nil {
		t.Fatal(err)
	}

	server := httptest.NewServer(router)
	defer server.Close()

	command := exec.CommandContext(ctx, "node", "browser/creative-task-page.mjs")
	command.Dir = filepath.Join(root, "backend", "cmd", "admin", "tests")
	command.Env = append(os.Environ(),
		"BTYX_BROWSER_URL="+server.URL,
		"BTYX_BROWSER_USER="+name,
		"BTYX_BROWSER_PASSWORD="+password,
		"BTYX_BROWSER_FILE="+file.ID,
	)
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("Edge: %v\n%s", err, output)
	}
}
