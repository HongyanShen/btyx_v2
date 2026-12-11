package main

import (
	"context"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"baituber.cn/yanxuan/v2/internal/business"
	"baituber.cn/yanxuan/v2/internal/domain/enum"
	"baituber.cn/yanxuan/v2/internal/modules/creative"
	"baituber.cn/yanxuan/v2/internal/modules/identity"
	"baituber.cn/yanxuan/v2/internal/modules/submission"
	"baituber.cn/yanxuan/v2/internal/platform/listfilter"
	"baituber.cn/yanxuan/v2/internal/testkit/okdatafixture"
	"github.com/shopspring/decimal"
)

func TestCreativeReviewProjectTaskAndCancelledStatus(t *testing.T) {
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}

	service, operator, assigned := newReviewAssignment(t)
	ctx := context.Background()
	var target string
	for _, project := range []string{"筛选项目甲", "筛选项目乙"} {
		id, err := service.Creative.Create(ctx, "operator", creative.TaskInput{
			Title:        "同名任务 · 冬季新品发布会现场拍摄及跨平台图文与短视频交付验收",
			Project:      project,
			Requirements: "发布",
			MediaType:    enum.FilePNG,
			CreationFen:  "200",
			Platforms:    []enum.Platform{enum.PlatformDouyin},
			StartsAt:     service.Now(),
			EndsAt:       service.Now().Add(time.Hour),
		})
		if err != nil {
			t.Fatal(err)
		}

		if target == "" {
			target = id
		}

		for _, status := range []enum.CreativeWorkStatus{enum.CreativeCancelled, enum.CreativeApproved} {
			err = service.Client.CreativeWork.Create().SetUserID(business.NewID()).SetTaskID(id).SetStatus(status).SetBusinessDate(service.Day()).SetRequestKey(business.NewID()).SetCreationFen(decimal.Zero).SetPublishFen(decimal.Zero).Exec(ctx)
			if err != nil {
				t.Fatal(err)
			}
		}
	}

	handler := admin{services: service}
	page := creativePage{
		ProjectFilter: listfilter.Set{Values: []string{"筛选项目甲"}},
		TaskFilter:    listfilter.Set{Values: []string{target}},
	}
	if err := handler.loadCreativeFilterChoices(ctx, &page); err != nil {
		t.Fatal(err)
	}

	if err := handler.loadCreativeReviews(ctx, &page, "cancelled"); err != nil {
		t.Fatal(err)
	}

	if len(page.ReviewRows) != 1 || page.ReviewRows[0].Status != enum.CreativeCancelled || page.Counts["approved"] != 1 || page.Counts["all"] != 2 {
		t.Fatalf("筛选结果：%d，计数 %v", len(page.ReviewRows), page.Counts)
	}

	if !strings.Contains(page.ReviewRows[0].TaskTitle, "同名") {
		t.Fatal("未显示筛选任务")
	}

	workID := page.ReviewRows[0].ID
	for _, hour := range []int{15, 16} {
		submitted := time.Date(2026, 12, 1, hour, 0, 0, 0, time.UTC)
		err := service.Client.AuditEvent.Create().
			SetCreatedAt(submitted).
			SetActorID("operator").
			SetAction(enum.AuditCreativeSubmit).
			SetReferenceID(workID).
			Exec(ctx)
		if err != nil {
			t.Fatal(err)
		}
	}

	for date, want := range map[string]int{
		"2026-12-01": 0,
		"2026-12-02": 1,
	} {
		filtered := creativePage{
			SubmittedFrom: date,
			SubmittedTo:   date,
		}
		if err := handler.loadCreativeReviews(ctx, &filtered, "all"); err != nil {
			t.Fatal(err)
		}

		if len(filtered.ReviewRows) != want || filtered.Counts["all"] != want {
			t.Fatalf("latest submission on %s: rows %d counts %v", date, len(filtered.ReviewRows), filtered.Counts)
		}
	}

	if os.Getenv("BTYX_ADMIN_BROWSER") == "1" {
		err := okdatafixture.Submit(ctx, service.SubmissionService, assigned.UserID, assigned.ID, submission.SubmitInput{
			Platform: enum.PlatformXiaohongshu,
			URL:      "https://xhslink.com/a/filter-review",
		})
		if err != nil {
			t.Fatal(err)
		}

		_, err = service.CreateOperator(ctx, operator.UserID, identity.CreateOperatorInput{
			Username: "other-reviewer",
			Password: "other-local-password",
			OperatorGrants: identity.OperatorGrants{
				Pages:     []string{creativeWorksRoute.Path, creativeTasksRoute.Path},
				Endpoints: []string{creativeWorksRoute.Endpoint, creativeTasksRoute.Endpoint},
			},
		})
		if err != nil {
			t.Fatal(err)
		}

		for range 12 {
			err := service.Client.Assignment.Create().
				SetUserID(assigned.UserID).
				SetActorID(operator.UserID).
				SetTaskID(assigned.TaskID).
				SetVersionID(assigned.VersionID).
				SetPriceFen(decimal.Zero).
				SetSource(enum.SourceAssigned).
				SetBusinessDate(assigned.Date).
				SetDueDate(assigned.DueDate).
				SetRequestKey(business.NewID()).
				Exec(ctx)
			if err != nil {
				t.Fatal(err)
			}
		}

		router, err := newAdminRouter(service, false)
		if err != nil {
			t.Fatal(err)
		}

		server := httptest.NewServer(router)
		defer server.Close()
		command := exec.CommandContext(t.Context(), "node", "browser/verify-creative-filters.mjs")
		command.Dir = filepath.Join(root, "backend", "cmd", "admin", "tests")
		command.Env = append(os.Environ(), "BTYX_BROWSER_URL="+server.URL, "BTYX_BROWSER_USER="+testAdminUsername, "BTYX_BROWSER_PASSWORD="+testAdminPassword, "BTYX_PUBLISH_TASK="+assigned.TaskID, "BTYX_FILTER_TASK="+target)
		if output, err := command.CombinedOutput(); err != nil {
			t.Fatalf("Edge: %v %s", err, output)
		}
	}

}
