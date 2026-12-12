package main

import (
	"fmt"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"baituber.cn/yanxuan/v2/internal/domain/enum"
	"baituber.cn/yanxuan/v2/internal/modules/settlement"
	"baituber.cn/yanxuan/v2/internal/testkit"
)

func TestSettlementSelectionBrowser(t *testing.T) {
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
	const name = "review-operator"
	const password = "review-browser-test-only"
	must(s.BootstrapAdmin(ctx, name, password))
	member, err := s.DemoLogin(ctx, "review-browser-member")
	must(err)
	must(s.Client.UserEnrollment.Create().SetUserID(member.UserID).SetStatus(enum.EnrollmentApproved).Exec(ctx))
	for i, reason := range []string{"补发一", "补发二"} {
		must(s.AddManualEntry(ctx, name, settlement.ManualEntry{
			UserID:    member.UserID,
			Through:   s.Day(),
			AmountFen: "1000",
			Reason:    reason,
			Key:       fmt.Sprintf("browser-review-%d", i),
		}))
	}

	router, err := newAdminRouter(s, false)
	must(err)
	server := httptest.NewServer(router)
	defer server.Close()
	command := exec.CommandContext(ctx, "node", "browser/verify-settlement-review.mjs")
	command.Dir = filepath.Join(root, "backend", "cmd", "admin", "tests")
	command.Env = append(os.Environ(), "BTYX_BROWSER_URL="+server.URL, "BTYX_BROWSER_USER="+name, "BTYX_BROWSER_PASSWORD="+password)
	if raw, err := command.CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, raw)
	}

	if balance := s.Client.Wallet.Query().OnlyX(ctx).AvailableFen.String(); balance != "850" {
		t.Fatalf("实际入账 %s 分", balance)
	}
}
