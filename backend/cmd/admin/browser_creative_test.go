package main

import (
	"baituber.cn/yanxuan/v2/ent/notification"
	"baituber.cn/yanxuan/v2/internal/modules/creative"
	"github.com/shopspring/decimal"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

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

	video := task.TaskInput{
		Title:     "批量视频折叠验收",
		Project:   "批量视频验收项目",
		Body:      "第一条视频文案",
		PriceFen:  "750",
		Platforms: []enum.Platform{enum.PlatformDouyin},
	}
	next := video
	next.Body = "第二条视频文案"
	if _, err := s.CreateDistribution(ctx, account.UserID, []task.TaskInput{video, next}, "", "browser-video-group", nil); err != nil {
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

	briefID, err := s.Creative.Create(ctx, account.UserID, creative.TaskInput{
		Title:        "催办验收",
		ClaimLimit:   2,
		Project:      "样式验收",
		Requirements: "发布审核通过的作品",
		MediaType:    enum.FileMP4,
		Platforms:    []enum.Platform{enum.PlatformDouyin},
		CreationFen:  "800",
		StartsAt:     s.Now().Add(-time.Hour),
		EndsAt:       s.Now().Add(time.Hour),
	})
	if err != nil {
		t.Fatal(err)
	}

	var workIDs []string
	for _, status := range []enum.CreativeWorkStatus{enum.CreativeDraft, enum.CreativeApproved} {
		member, err := s.DemoLogin(ctx, "roster-member-"+string(status))
		if err != nil {
			t.Fatal(err)
		}

		work, err := s.Client.CreativeWork.Create().
			SetTaskID(briefID).
			SetUserID(member.UserID).
			SetBusinessDate(s.Day()).
			SetCreationFen(decimal.NewFromInt(800)).
			SetPublishFen(decimal.Zero).
			SetRequestKey("roster-" + string(status)).
			SetPublishingAccounts(map[enum.Platform]string{enum.PlatformDouyin: "douyin-test"}).
			SetStatus(status).
			Save(ctx)
		if err != nil {
			t.Fatal(err)
		}

		workIDs = append(workIDs, work.ID)
	}

	actions := exec.CommandContext(ctx, "node", "browser/verify-feedback-actions.mjs")
	actions.Dir = command.Dir
	actions.Env = command.Env
	if output, err := actions.CombinedOutput(); err != nil {
		t.Fatalf("Edge 操作验收：%v\n%s", err, output)
	}

	for _, id := range workIDs {
		count, err := s.Client.Notification.Query().Where(notification.ReferenceIDEQ(id), notification.TitleEQ("创作任务催办")).Count(ctx)
		if err != nil || count != 1 {
			t.Fatalf("作品 %s 的催办发送次数 %d, %v", id, count, err)
		}
	}
}
