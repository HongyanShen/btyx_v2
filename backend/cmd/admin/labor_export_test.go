package main

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"baituber.cn/yanxuan/v2/internal/domain/enum"
	"github.com/shopspring/decimal"
	"github.com/xuri/excelize/v2"
)

func TestLaborDownloadUsesSelectedWeekForAllMembers(t *testing.T) {
	services, operator, assigned := newReviewAssignment(t)
	ctx := t.Context()
	second, err := services.Client.Assignment.Create().
		SetUserID("second-member").
		SetTaskID(assigned.TaskID).
		SetVersionID(assigned.VersionID).
		SetPriceFen(decimal.NewFromInt(750)).
		SetSource(enum.SourceAssigned).
		SetBusinessDate(assigned.Date).
		SetDueDate(assigned.DueDate).
		SetRequestKey("weekly-payee").
		SetActorID(operator.UserID).
		Save(ctx)
	if err != nil {
		t.Fatal(err)
	}

	for id, day := range map[string]int{
		assigned.ID: 10,
		second.ID:   12,
	} {
		published := time.Date(2026, 12, day, 12, 0, 0, 0, beijing)
		err := services.Client.Submission.Create().
			SetAssignmentID(id).
			SetPlatform(enum.PlatformDouyin).
			SetURL("https://v.douyin.com/" + id + "/").
			SetWorkKey(id).
			SetStatus(enum.SubmissionApproved).
			SetScreenshot("test-screenshot").
			SetVisibility(enum.VisibilityManualVerified).
			SetPublishedAt(published).
			SetEligibleDate(published.Format(time.DateOnly)).
			Exec(ctx)
		if err != nil {
			t.Fatal(err)
		}
	}

	router := testAdminRouter(t, services)
	for _, date := range []string{"2026-12-10", "2026-12-12"} {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/reports/labor/export?date="+date, nil)
		setAdminSession(req, operator.Token)
		res := httptest.NewRecorder()
		router.ServeHTTP(res, req)
		if res.Code != http.StatusOK || !strings.Contains(res.Header().Get("Content-Disposition"), "2026-12-07_2026-12-13") {
			t.Fatalf("%s: 下载响应或文件名与所选周不符，HTTP %d", date, res.Code)
		}

		book, err := excelize.OpenReader(bytes.NewReader(res.Body.Bytes()))
		if err != nil {
			t.Fatal(err)
		}

		for _, cell := range []string{"AC2", "AC3"} {
			period, err := book.GetCellValue(book.GetSheetName(0), cell)
			if err != nil || period != "20261207-20261213" {
				t.Errorf("%s %s: 导出账期 %q, %v", date, cell, period, err)
			}
		}

		if err := book.Close(); err != nil {
			t.Fatal(err)
		}
	}
}
