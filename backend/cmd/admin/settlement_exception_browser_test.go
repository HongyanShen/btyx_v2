package main

import (
	"baituber.cn/yanxuan/v2/internal/domain/enum"
	"baituber.cn/yanxuan/v2/internal/integrations/okdata"
	"baituber.cn/yanxuan/v2/internal/modules/submission"
	"baituber.cn/yanxuan/v2/internal/testkit"
	"context"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func TestSettlementExceptionBrowser(t *testing.T) {
	if os.Getenv("BTYX_ADMIN_BROWSER") != "1" {
		t.Skip("需要本机 Edge")
	}

	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}

	s := testkit.Service(t, root)
	ctx := t.Context()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	const name = "exception-reviewer"
	const password = "exception-browser-test-only"
	must(s.BootstrapAdmin(ctx, name, password))
	operator, err := s.LoginAdmin(ctx, name, password)
	must(err)
	must(s.PublishAgreement(ctx, operator.UserID, "结算验收", "浏览器测试协议"))
	work := browserAssignment(t, ctx, s, operator.UserID, "版权下架申诉验收", []enum.Platform{enum.PlatformXiaohongshu, enum.PlatformDouyin})
	for _, platform := range []enum.Platform{enum.PlatformDouyin, enum.PlatformXiaohongshu} {
		if err := s.ReviewAtRevision(ctx, operator.UserID, work.ID, submission.ReviewInput{
			Platform: platform,
			Revision: 1,
			Approved: true,
		}); err != nil {
			t.Fatal(err)
		}
	}

	now := s.Now().AddDate(0, 0, 14)
	s.Now = func() time.Time { return now }
	s.LookupPost = func(context.Context, enum.Platform, string) (okdata.Post, error) {
		return okdata.Post{}, okdata.ErrPostNotFound
	}
	must(s.CheckDueLinks(ctx, s.Day()))
	records, err := s.Client.Submission.Query().All(ctx)
	must(err)
	if len(records) != 2 {
		t.Fatal("应有两条异常")
	}

	fixture := filepath.Join(root, "backend", "cmd", "admin", "tests", "browser", "fixtures", "creative-xhs.png")
	info, err := os.Stat(fixture)
	must(err)
	evidence, err := s.Client.FileObject.Create().
		SetOwnerID(work.UserID).
		SetName("notice.png").
		SetPath(fixture).
		SetMediaType(enum.FilePNG).
		SetSize(info.Size()).
		Save(ctx)
	must(err)
	must(s.SubmitAppeal(ctx, work.UserID, records[0].ID, submission.AppealInput{
		Explanation: "平台通知因版权原因下架",
		Files:       []string{evidence.ID},
	}))
	router, err := newAdminRouter(s, false)
	must(err)
	server := httptest.NewServer(router)
	defer server.Close()
	command := exec.CommandContext(ctx, "node", "browser/verify-settlement-exception.mjs")
	command.Dir = filepath.Join(root, "backend", "cmd", "admin", "tests")
	command.Env = append(os.Environ(), "BTYX_BROWSER_URL="+server.URL, "BTYX_BROWSER_USER="+name, "BTYX_BROWSER_PASSWORD="+password)
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, output)
	}

	rows, err := s.Appeals(ctx, work.UserID, records[0].ID)
	must(err)
	if len(rows) != 1 || rows[0].Status != enum.AppealApproved {
		t.Fatal("处理结果没有回显")
	}
}
