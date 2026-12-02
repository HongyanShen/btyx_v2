package handler_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	minihandler "baituber.cn/yanxuan/v2/cmd/miniapi/handler"
	"baituber.cn/yanxuan/v2/ent/auditevent"
	"baituber.cn/yanxuan/v2/internal/domain/enum"
	"baituber.cn/yanxuan/v2/internal/modules/task"
	"baituber.cn/yanxuan/v2/internal/platform/database"
	"baituber.cn/yanxuan/v2/internal/testkit"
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
		ALTER TABLE audit_events DROP CONSTRAINT audit_action_enum_v8;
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
		t.Fatal("cancellation did not release the assignment and its quota")
	}

	count, err := services.Client.AuditEvent.Query().
		Where(auditevent.ActionEQ(enum.AuditMemberCancel), auditevent.ReferenceIDEQ(assignment.ID)).
		Count(ctx)
	if err != nil || count != 1 {
		t.Fatalf("expected one cancellation audit, got %d: %v", count, err)
	}
}
