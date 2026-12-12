package handler_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	minihandler "baituber.cn/yanxuan/v2/cmd/miniapi/handler"
	"baituber.cn/yanxuan/v2/ent/auditevent"
	"baituber.cn/yanxuan/v2/internal/domain/enum"
	"baituber.cn/yanxuan/v2/internal/modules/task"
	"baituber.cn/yanxuan/v2/internal/platform/database"
	"baituber.cn/yanxuan/v2/internal/testkit"
	"github.com/lib/pq"
	"github.com/shopspring/decimal"
)

func TestCancelAssignmentAfterAuditConstraintUpgrade(t *testing.T) {
	services := testkit.Service(t, "../../../..")
	ctx := t.Context()
	login, err := services.DemoLogin(ctx, "cancel-after-upgrade")
	if err != nil {
		t.Fatal(err)
	}

	cancelPoint := enum.CancelBeforeLink
	_, err = services.UpdateMarketingSettings(ctx, "operator", task.MarketingSettingsInput{DistributionCancel: &cancelPoint})
	if err != nil {
		t.Fatal(err)
	}

	assignment, err := services.Client.Assignment.Create().
		SetActorID(login.UserID).
		SetUserID(login.UserID).
		SetTaskID("claimed-task").
		SetVersionID("first-version").
		SetPriceFen(decimal.RequireFromString("750")).
		SetSource(enum.SourceClaim).
		SetBusinessDate(services.Day()).
		SetDueDate(services.Day()).
		SetQuotaKey("daily-quota").
		SetAllocationKey("claimed-task").
		SetRequestKey("original-claim").
		Save(ctx)
	if err != nil {
		t.Fatal(err)
	}

	_, err = services.DB.ExecContext(ctx, `
		ALTER TABLE audit_events DROP CONSTRAINT audit_action_enum_v10;
		ALTER TABLE audit_events ADD CONSTRAINT audit_action_enum_v7
			CHECK (action <> 'task.member_cancel');
	`)
	if err != nil {
		t.Fatal(err)
	}

	for range 2 {
		if err := database.Migrate(ctx, services.Config); err != nil {
			t.Fatal(err)
		}
	}

	router := minihandler.NewRouter(services)
	for range 2 {
		request := httptest.NewRequest(http.MethodPost, "/api/v1/assignments/"+assignment.ID+"/cancel", nil)
		request.Header.Set("Authorization", "Bearer "+login.Token)
		response := httptest.NewRecorder()
		router.ServeHTTP(response, request)
		if response.Code != http.StatusOK {
			t.Fatalf("cancel returned %d: %s", response.Code, response.Body)
		}
	}

	saved, err := services.Client.Assignment.Get(ctx, assignment.ID)
	if err != nil {
		t.Fatal(err)
	}

	if !saved.MemberCancelled || saved.Status != enum.AssignmentRevoked || saved.QuotaKey != nil || saved.AllocationKey != nil {
		t.Fatal("放弃应释放素材和原领取名额")
	}

	count, err := services.Client.AuditEvent.Query().
		Where(auditevent.ActionEQ(enum.AuditMemberCancel), auditevent.ReferenceIDEQ(assignment.ID)).
		Count(ctx)
	if err != nil || count != 1 {
		t.Fatalf("expected one cancellation audit, got %d: %v", count, err)
	}
}

func TestCancelCreativeWorkAfterStatusConstraintUpgrade(t *testing.T) {
	services := testkit.Service(t, "../../../..")
	ctx := t.Context()
	login, err := services.DemoLogin(ctx, "creative-cancel-after-upgrade")
	if err != nil {
		t.Fatal(err)
	}

	_, err = services.DB.ExecContext(ctx, `
		ALTER TABLE creative_works DROP CONSTRAINT IF EXISTS creative_work_status_enum_v3;
		ALTER TABLE creative_works DROP CONSTRAINT IF EXISTS creative_work_status_enum_v2;
		ALTER TABLE creative_works DROP CONSTRAINT IF EXISTS status_enum;
		ALTER TABLE creative_works ADD CONSTRAINT status_enum
			CHECK (status IN ('draft', 'pending', 'rejected', 'approved', 'linked', 'rewarded'));
	`)
	if err != nil {
		t.Fatal(err)
	}

	work, err := services.Client.CreativeWork.Create().
		SetUserID(login.UserID).
		SetTaskID("creative-task").
		SetStatus(enum.CreativePending).
		SetBusinessDate(services.Day()).
		SetPublishFen(decimal.RequireFromString("750")).
		SetRequestKey("creative-claim").
		Save(ctx)
	if err != nil {
		t.Fatal(err)
	}

	for range 2 {
		if err := database.Migrate(ctx, services.Config); err != nil {
			t.Fatal(err)
		}
	}

	router := minihandler.NewRouter(services)
	for range 2 {
		request := httptest.NewRequest(http.MethodPost, "/api/v1/creative/works/"+work.ID+"/cancel", nil)
		request.Header.Set("Authorization", "Bearer "+login.Token)
		response := httptest.NewRecorder()
		router.ServeHTTP(response, request)
		if response.Code != http.StatusOK {
			t.Fatalf("放弃创作任务返回 %d：%s", response.Code, response.Body)
		}
	}

	saved, err := services.Client.CreativeWork.Get(ctx, work.ID)
	if err != nil || saved.Status != enum.CreativeCancelled {
		t.Fatalf("旧任务未成功放弃：%v", err)
	}

	_, err = services.DB.ExecContext(ctx, "UPDATE creative_works SET status = 'unknown' WHERE id = $1", work.ID)
	var constraintError *pq.Error
	if !errors.As(err, &constraintError) || constraintError.Code != "23514" {
		t.Fatalf("数据库应继续拒绝未知创作状态：%v", err)
	}

	count, err := services.Client.AuditEvent.Query().
		Where(auditevent.ActionEQ(enum.AuditMemberCancel), auditevent.ReferenceIDEQ(work.ID)).
		Count(ctx)
	if err != nil || count != 1 {
		t.Fatalf("放弃创作任务应只记一条审计，实际 %d：%v", count, err)
	}
}

func TestCreativeLinkReviewUpgradePreservesPendingIncome(t *testing.T) {
	s := testkit.Service(t, "../../../..")
	ctx := t.Context()
	member, err := s.DemoLogin(ctx, "legacy-creative-link")
	if err != nil {
		t.Fatal(err)
	}

	work, err := s.Client.CreativeWork.Create().
		SetUserID(member.UserID).
		SetTaskID("historical-task").
		SetStatus(enum.CreativeLinked).
		SetBusinessDate(s.Day()).
		SetPublishFen(decimal.Zero).
		SetRequestKey("historical-claim").
		Save(ctx)
	if err != nil {
		t.Fatal(err)
	}

	link, err := s.Client.CreativeLink.Create().
		SetWorkID(work.ID).
		SetURL("https://v.douyin.com/historical/").
		SetPlatform(enum.PlatformDouyin).
		Save(ctx)
	if err != nil {
		t.Fatal(err)
	}

	earning, err := s.Client.CreativeEarning.Create().
		SetUserID(member.UserID).
		SetWorkID(work.ID).
		SetAmountFen(decimal.NewFromInt(789)).
		SetLikesReward(false).
		SetEligibleAt(s.Now()).
		Save(ctx)
	if err != nil {
		t.Fatal(err)
	}

	_, err = s.DB.ExecContext(ctx, `
 ALTER TABLE creative_links DROP COLUMN review_status, DROP COLUMN review_reason, DROP COLUMN review_revision;
 ALTER TABLE creative_works DROP CONSTRAINT creative_work_status_enum_v3;
 ALTER TABLE creative_works ADD CONSTRAINT creative_work_status_enum_v2 CHECK
 (status IN ('cancelled','draft','pending','rejected','approved','linked','rewarded'));`)
	if err != nil {
		t.Fatal(err)
	}

	for range 2 {
		if err := database.Migrate(ctx, s.Config); err != nil {
			t.Fatal(err)
		}
	}

	link, err = s.Client.CreativeLink.Get(ctx, link.ID)
	if err != nil || link.ReviewStatus != enum.SubmissionApproved {
		t.Fatalf("旧链接应保留通过资格：%v %v", link, err)
	}

	wallet, err := s.Wallet(ctx, member.UserID)
	if err != nil || wallet.PendingFen != "789" || len(wallet.PendingItems) != 1 || wallet.PendingItems[0].ID != earning.ID {
		t.Fatalf("旧任务待结算条目发生变化：%+v %v", wallet, err)
	}

	if err := s.Client.CreativeWork.UpdateOne(work).SetStatus(enum.CreativeLinksReview).Exec(ctx); err != nil {
		t.Fatal("升级后仍受旧状态约束", err)
	}
}
