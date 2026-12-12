package main

import (
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"baituber.cn/yanxuan/v2/internal/business"
	"baituber.cn/yanxuan/v2/internal/domain/enum"
	"baituber.cn/yanxuan/v2/internal/modules/creative"
	"baituber.cn/yanxuan/v2/internal/modules/identity"
	"baituber.cn/yanxuan/v2/internal/testkit"
	"github.com/shopspring/decimal"
)

func TestCreativeWorkReviewBrowser(t *testing.T) {
	if os.Getenv("BTYX_ADMIN_BROWSER") != "1" {
		t.Skip("设置 BTYX_ADMIN_BROWSER=1 运行 Edge 验收")
	}

	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}

	s := testkit.Service(t, root)
	ctx := t.Context()
	const name = "work-review-qc"
	const password = "work-review-browser-only"
	if err := s.BootstrapAdmin(ctx, name, password); err != nil {
		t.Fatal(err)
	}

	operator, err := s.LoginAdmin(ctx, name, password)
	if err != nil {
		t.Fatal(err)
	}

	const reader = "work-review-reader"
	_, err = s.CreateOperator(ctx, operator.UserID, identity.CreateOperatorInput{
		Username: reader,
		Password: password,
		OperatorGrants: identity.OperatorGrants{
			Pages:     []string{"/creative/works"},
			Endpoints: []string{"GET /creative/works"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	now := s.Now()
	task := creative.TaskInput{
		Title:        "冬日氛围感 · 穿搭图文",
		Requirements: "拍摄自己的冬日穿搭",
		MediaType:    enum.FilePNG,
		Platforms:    []enum.Platform{enum.PlatformDouyin},
		CreationFen:  "5000",
		StartsAt:     now.Add(-time.Hour),
		EndsAt:       now.Add(24 * time.Hour),
		RewardAt:     now.Add(7 * 24 * time.Hour),
		PublishDays:  1,
		Tiers: []creative.Tier{{
			Likes:     100,
			RewardFen: "1000",
		}},
	}
	imageTask, err := s.Creative.Create(ctx, operator.UserID, task)
	if err != nil {
		t.Fatal(err)
	}

	task.Title = "冬日氛围感 · 用指定 BGM 发一条视频"
	task.MediaType = enum.FileMP4
	task.Platforms = []enum.Platform{enum.PlatformDouyin, enum.PlatformXiaohongshu}
	videoTask, err := s.Creative.Create(ctx, operator.UserID, task)
	if err != nil {
		t.Fatal(err)
	}

	var videoWork string
	for _, nick := range []string{"小八好物", "林林的日常", "未交作品"} {
		taskID := imageTask
		fileNames := []string{"creative-dy.png", "creative-xhs.png"}
		mediaType := enum.FilePNG
		if nick == "小八好物" {
			taskID = videoTask
			fileNames = []string{"creative-work.mp4"}
			mediaType = enum.FileMP4
		}

		uid := browserIdentityMember(t, ctx, s, nick)
		err := s.Client.UserVerification.Create().
			SetUserID(uid).
			SetNameCipher(browserCipher(t, s, nick)).
			SetVerifiedAt(s.Now()).
			OnConflictColumns("user_id").
			UpdateNewValues().
			Exec(ctx)
		if err != nil {
			t.Fatal(err)
		}

		work, err := s.Client.CreativeWork.Create().
			SetUserID(uid).
			SetTaskID(taskID).
			SetRequestKey(business.NewID()).
			SetBusinessDate("2026-01-01").
			SetPublishFen(decimal.NewFromInt(500)).
			Save(ctx)
		if err != nil {
			t.Fatal(err)
		}

		if nick == "小八好物" {
			videoWork = work.ID
		}

		if nick == "未交作品" {
			continue
		}

		var files []string
		for _, fileName := range fileNames {
			path := filepath.Join(root, "backend", "cmd", "admin", "tests", "browser", "fixtures", fileName)
			info, err := os.Stat(path)
			if err != nil {
				t.Fatal(err)
			}

			name := fileName
			if mediaType == enum.FileMP4 {
				name = "冬日vlog.mp4"
			}

			file, err := s.Client.FileObject.Create().
				SetName(name).
				SetOwnerID(uid).
				SetPath(path).
				SetSize(info.Size()).
				SetMediaType(mediaType).
				Save(ctx)
			if err != nil {
				t.Fatal(err)
			}

			files = append(files, file.ID)
		}

		submit := creative.SubmitInput{
			Files:    files,
			CopyText: "下雪那天的小区 #冬日氛围感",
		}
		if err := s.Creative.Submit(ctx, uid, work.ID, submit); err != nil {
			t.Fatal(err)
		}

		if nick == "林林的日常" {
			previous := creative.ReviewInput{
				Revision: 1,
				Reason:   "请补充发布文案",
			}
			if err := s.Creative.Review(ctx, operator.UserID, work.ID, previous); err != nil {
				t.Fatal(err)
			}

			submit.Revision = 1
			submit.CopyText = "小个子通勤穿搭 #冬日氛围感"
			if err := s.Creative.Submit(ctx, uid, work.ID, submit); err != nil {
				t.Fatal(err)
			}
		}
	}

	router, err := newAdminRouter(s, false)
	if err != nil {
		t.Fatal(err)
	}

	server := httptest.NewServer(router)
	defer server.Close()

	command := exec.CommandContext(ctx, "node", "browser/creative-work-review.mjs")
	command.Dir = filepath.Join(root, "backend", "cmd", "admin", "tests")
	command.Env = append(os.Environ(),
		"BTYX_BROWSER_URL="+server.URL,
		"BTYX_BROWSER_USER="+name,
		"BTYX_BROWSER_PASSWORD="+password,
		"BTYX_BROWSER_READER="+reader,
	)
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("Edge: %v\n%s", err, output)
	}

	if err := s.Client.CreativeWork.UpdateOneID(videoWork).SetStatus(enum.CreativeLinksReview).Exec(ctx); err != nil {
		t.Fatal(err)
	}

	for platform, url := range map[enum.Platform]string{
		enum.PlatformDouyin:      "https://v.douyin.com/fixture/",
		enum.PlatformXiaohongshu: "https://xhslink.cn/o/fixture",
	} {
		if err := s.Client.CreativeLink.Create().SetWorkID(videoWork).SetPlatform(platform).SetURL(url).SetReviewStatus(enum.SubmissionPending).Exec(ctx); err != nil {
			t.Fatal(err)
		}
	}

	linkCheck := exec.CommandContext(ctx, "node", "browser/creative-link-review.mjs")
	linkCheck.Dir = command.Dir
	linkCheck.Env = command.Env
	if output, err := linkCheck.CombinedOutput(); err != nil {
		t.Fatalf("Edge 链接审核: %v\n%s", err, output)
	}

}
