package rewards

import (
	"baituber.cn/yanxuan/v2/ent"
	"baituber.cn/yanxuan/v2/ent/invitation"
	"baituber.cn/yanxuan/v2/ent/ledgerentry"
	"baituber.cn/yanxuan/v2/ent/rewardearning"
	"baituber.cn/yanxuan/v2/ent/user"
	"baituber.cn/yanxuan/v2/ent/userinvitecode"
	"baituber.cn/yanxuan/v2/internal/domain/enrollmentstate"
	"baituber.cn/yanxuan/v2/internal/domain/enum"
	"baituber.cn/yanxuan/v2/internal/domain/incentive"
	"baituber.cn/yanxuan/v2/internal/modules/task"
	"baituber.cn/yanxuan/v2/internal/platform/invitecode"
	"baituber.cn/yanxuan/v2/internal/platform/logging"
	"context"
	"database/sql"
	"github.com/shopspring/decimal"
	"time"
)

func accrue(ctx context.Context, tx *ent.Tx, uid, key, ref, reason string, kind enum.LedgerKind, amount decimal.Decimal, now time.Time) error {
	if amount.IsZero() {
		return nil
	}

	if err := task.LockSettlementSchedule(ctx, tx); err != nil {
		return err
	}

	policy, err := task.LoadMarketingPolicy(ctx, tx.Client())
	if err != nil {
		return err
	}

	return tx.RewardEarning.Create().
		SetUserID(uid).
		SetBusinessKey(key).
		SetReferenceID(ref).
		SetReason(reason).
		SetKind(kind).
		SetCreatedAt(now).
		SetEligibleAt(policy.Schedule.CreativeEligibleAt(now, now)).
		SetAmountFen(amount).
		Exec(ctx)
}

func Register(ctx context.Context, tx *ent.Tx, uid, inviter string, now time.Time) error {
	if len(inviter) == 4 {
		owner, err := tx.UserInviteCode.Query().Where(userinvitecode.CodeEQ(inviter)).OnlyID(ctx)
		if ent.IsNotFound(err) {
			logging.Info(ctx).Str("outcome", "unknown_code").Msg("invitation lookup")
			return nil
		}

		if err != nil {
			return err
		}

		inviter = owner
	}

	if inviter == "" || inviter == uid {
		logging.Info(ctx).Str("outcome", "missing_or_self").Msg("invitation lookup")
		return nil
	}

	exists, err := tx.User.Query().Where(user.IDEQ(inviter)).Exist(ctx)
	if err != nil || !exists {
		return err
	}

	if err := tx.Invitation.Create().SetInviteeID(uid).SetInviterID(inviter).Exec(ctx); err != nil {
		return err
	}

	logging.Info(ctx).Str("outcome", "matched").Msg("invitation lookup")

	rules, err := Policy(ctx, tx.Client())
	if err != nil {
		return err
	}

	return accrue(ctx, tx, inviter, "invite:register:"+uid, uid, "邀请新用户", enum.LedgerInviteReward, decimal.RequireFromString(rules.InviteFen), now)
}

func Enroll(ctx context.Context, tx *ent.Tx, uid string, now time.Time) error {
	row, err := tx.Invitation.Query().Where(invitation.InviteeIDEQ(uid)).ForUpdate().Only(ctx)
	if ent.IsNotFound(err) {
		return nil
	}

	if err != nil {
		return err
	}

	if row.Enrolled {
		return nil
	}

	rules, err := Policy(ctx, tx.Client())
	if err != nil {
		return err
	}

	if err := tx.Invitation.UpdateOne(row).SetEnrolled(true).Exec(ctx); err != nil {
		return err
	}

	return accrue(ctx, tx, row.InviterID, "invite:enroll:"+uid, uid, "好友报名通过", enum.LedgerInviteReward, decimal.RequireFromString(rules.EnrollmentFen), now)
}

// Lock invitees before wallets so two batches sharing an inviter take the same lock order.
func LockRecipients(ctx context.Context, tx *ent.Tx, ids []string) ([]string, error) {
	rows, err := tx.Invitation.Query().Where(invitation.InviteeIDIn(ids...)).Order(ent.Asc(invitation.FieldID)).ForUpdate().All(ctx)
	if err != nil {
		return nil, err
	}

	for _, row := range rows {
		ids = append(ids, row.InviterID)
	}

	return ids, nil
}

func FirstOrder(ctx context.Context, tx *ent.Tx, uid string, now time.Time) error {
	row, err := tx.Invitation.Query().Where(invitation.InviteeIDEQ(uid)).ForUpdate().Only(ctx)
	if ent.IsNotFound(err) {
		return nil
	}

	if err != nil || row.FirstOrderCompleted {
		return err
	}

	if err := tx.Invitation.UpdateOne(row).SetFirstOrderCompleted(true).Exec(ctx); err != nil {
		return err
	}

	rules, err := Policy(ctx, tx.Client())
	if err != nil {
		return err
	}

	return accrue(ctx, tx, row.InviterID, "invite:first:"+uid, uid, "好友完成首单", enum.LedgerInviteReward, decimal.RequireFromString(rules.FirstOrderFen), now)
}

type Friend struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Enrolled bool   `json:"enrolled"`
}
type Receipt struct {
	Pending bool   `json:"pending"`
	ID      string `json:"id"`
	Name    string `json:"name"`
	Reason  string `json:"reason"`
	Amount  string `json:"amount_fen"`
}
type Overview struct {
	Pending  string          `json:"pending_fen"`
	Code     string          `json:"code"`
	Friends  []Friend        `json:"friends"`
	Receipts []Receipt       `json:"receipts"`
	Enrolled int             `json:"enrolled"`
	Total    string          `json:"total_fen"`
	Rules    incentive.Rules `json:"rules"`
}

func CanShare(ctx context.Context, db *ent.Client, uid string) (bool, error) {
	member, err := db.User.Query().Where(user.IDEQ(uid)).WithVerification().WithEnrollment(enrollmentstate.LoadCurrent).Only(ctx)
	if err != nil {
		return false, err
	}

	return enrollmentstate.IsVerified(member), nil
}

func Invitations(ctx context.Context, db *ent.Client, uid string) (Overview, error) {
	var out Overview
	verified, err := CanShare(ctx, db, uid)
	if err != nil {
		return out, err
	}

	if verified {
		out.Code, err = invitecode.Ensure(ctx, db, uid)
		if err != nil {
			return out, err
		}
	}

	tx, err := db.BeginTx(ctx, &sql.TxOptions{
		Isolation: sql.LevelRepeatableRead,
		ReadOnly:  true,
	})
	if err != nil {
		return out, err
	}

	defer tx.Rollback()
	db = tx.Client()
	out.Rules, err = Policy(ctx, db)
	if err != nil {
		return out, err
	}

	rows, err := db.Invitation.Query().Where(invitation.InviterIDEQ(uid)).Order(ent.Desc(invitation.FieldCreatedAt)).All(ctx)
	if err != nil {
		return out, err
	}

	ids := make([]string, 0, len(rows))
	for _, r := range rows {
		ids = append(ids, r.InviteeID)
	}

	people, err := db.User.Query().Where(user.IDIn(ids...)).All(ctx)
	if err != nil {
		return out, err
	}

	names := make(map[string]string, len(people))
	for _, u := range people {
		names[u.ID] = u.Nickname
	}

	for _, r := range rows {
		out.Friends = append(out.Friends, Friend{
			ID:       r.InviteeID,
			Name:     names[r.InviteeID],
			Enrolled: r.Enrolled,
		})
		if r.Enrolled {
			out.Enrolled++
		}
	}

	pending, err := db.RewardEarning.Query().Where(rewardearning.UserIDEQ(uid), rewardearning.KindEQ(enum.LedgerInviteReward), rewardearning.SettlementRejectionEQ(""), rewardearning.BatchIDEQ("")).Order(ent.Desc(rewardearning.FieldCreatedAt)).All(ctx)
	if err != nil {
		return out, err
	}

	sumPending := decimal.Zero
	for _, row := range pending {
		sumPending = sumPending.Add(row.AmountFen)
		out.Receipts = append(out.Receipts, Receipt{
			ID:      row.ID,
			Name:    names[row.ReferenceID],
			Reason:  row.Reason,
			Amount:  row.AmountFen.String(),
			Pending: true,
		})
	}

	out.Pending = sumPending.String()
	entries, err := db.LedgerEntry.Query().Where(ledgerentry.UserIDEQ(uid), ledgerentry.KindEQ(enum.LedgerInviteReward)).Order(ent.Desc(ledgerentry.FieldCreatedAt)).All(ctx)
	if err != nil {
		return out, err
	}

	sum := decimal.Zero
	for _, e := range entries {
		sum = sum.Add(e.AmountFen)
		out.Receipts = append(out.Receipts, Receipt{
			ID:     e.ID,
			Name:   names[e.ReferenceID],
			Reason: e.Reason,
			Amount: e.AmountFen.String(),
		})
	}

	out.Total = sum.String()
	return out, tx.Commit()
}
