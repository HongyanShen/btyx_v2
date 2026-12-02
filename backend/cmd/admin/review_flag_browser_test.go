package main

import (
	"net/http/httptest"
	"os"
	"os/exec"
	"testing"

	"baituber.cn/yanxuan/v2/internal/domain/enum"
	"baituber.cn/yanxuan/v2/internal/modules/submission"
	"baituber.cn/yanxuan/v2/internal/modules/task"
	"baituber.cn/yanxuan/v2/internal/testkit/okdatafixture"
)

func TestReviewFlagBrowser(t *testing.T) {
	if os.Getenv("BTYX_ADMIN_BROWSER") != "1" {
		t.Skip("需要本机 Edge")
	}

	service, actor, work := newReviewAssignment(t)
	ctx := t.Context()
	makeImage := func(name string) string {
		t.Helper()
		image, err := service.Client.FileObject.Create().
			SetOwnerID(actor.UserID).
			SetName(name).
			SetMediaType(enum.FilePNG).
			SetSize(8).
			Save(ctx)
		if err != nil {
			t.Fatal(err)
		}

		return image.ID
	}
	replacement := makeImage("replacement.png")
	latest, err := service.PublishVersion(ctx, actor.UserID, work.TaskID, task.TaskInput{
		Title:     work.Title,
		Body:      "当前分发语\nTAG：#原话题\n@账号：@原账号\n话题至少带满 2 个（含必带 TAG）",
		Files:     []string{makeImage("original.png")},
		Platforms: work.Platforms,
	})
	if err != nil {
		t.Fatal(err)
	}

	for platform, link := range map[enum.Platform]string{
		enum.PlatformDouyin:      "https://v.douyin.com/test-work/",
		enum.PlatformXiaohongshu: "https://xhslink.cn/o/test-work",
	} {
		err := okdatafixture.Submit(ctx, service.SubmissionService, work.UserID, work.ID, submission.SubmitInput{
			Platform: platform,
			URL:      link,
		})
		if err != nil {
			t.Fatal(err)
		}

		if err := service.ReviewAtRevision(ctx, actor.UserID, work.ID, submission.ReviewInput{
			Platform: platform,
			Approved: true,
			Revision: 1,
		}); err != nil {
			t.Fatal(err)
		}
	}

	server := httptest.NewServer(testAdminRouter(t, service))
	defer server.Close()
	command := exec.CommandContext(ctx, "node", "browser/verify-review-flag.mjs")
	command.Dir = "tests"
	command.Env = append(os.Environ(), "BTYX_BROWSER_URL="+server.URL, "BTYX_BROWSER_USER="+testAdminUsername, "BTYX_BROWSER_PASSWORD="+testAdminPassword, "BTYX_FLAG_IMAGE="+replacement)
	if out, err := command.CombinedOutput(); err != nil {
		t.Fatalf("Edge: %v\n%s", err, out)
	}

	assignments, err := service.Client.Assignment.Query().All(ctx)
	if err != nil || len(assignments) != 2 {
		t.Fatalf("重派应只新增一条任务：%v", err)
	}

	for _, row := range assignments {
		if row.Source != enum.SourceReissued {
			continue
		}

		reissued, err := service.AdminAssignment(ctx, row.ID)
		if err != nil || reissued.Body != "重派新文案\nTAG：#新话题\n@账号：@新账号\n话题至少带满 2 个（含必带 TAG）" || reissued.UserID != work.UserID || len(reissued.Platforms) != 1 || reissued.Platforms[0] != enum.PlatformXiaohongshu || len(reissued.Files) != 1 || reissued.Files[0] != replacement {
			t.Fatalf("重派版本、平台或分发员有误：%+v %v", reissued, err)
		}
	}

	pool, err := service.Client.Task.Get(ctx, work.TaskID)
	if err != nil || pool.CurrentVersionID != latest.ID {
		t.Fatal("重派改动不应覆盖内容池版本", err)
	}
}
