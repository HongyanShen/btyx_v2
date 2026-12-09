package rewards

import (
	"baituber.cn/yanxuan/v2/ent"
	"baituber.cn/yanxuan/v2/ent/invitation"
	"baituber.cn/yanxuan/v2/ent/ledgerentry"
	"baituber.cn/yanxuan/v2/ent/user"
	"baituber.cn/yanxuan/v2/ent/wallet"
	"baituber.cn/yanxuan/v2/internal/domain/enum"
	"baituber.cn/yanxuan/v2/internal/domain/incentive"
	"context"
	"github.com/shopspring/decimal"
)

func post(ctx context.Context, tx *ent.Tx, uid, key, ref, reason string, kind enum.LedgerKind, amount decimal.Decimal) error {
	if amount.IsZero() {
		return nil
	}

	account, err := tx.Wallet.Query().Where(wallet.UserIDEQ(uid)).ForUpdate().Only(ctx)
	if err != nil {
		return err
	}

	if err := tx.LedgerEntry.Create().SetUserID(uid).SetBusinessKey(key).SetReferenceID(ref).SetReason(reason).SetKind(kind).SetAmountFen(amount).Exec(ctx); err != nil {
		return err
	}

	return tx.Wallet.UpdateOne(account).SetAvailableFen(account.AvailableFen.Add(amount)).Exec(ctx)
}

func Register(ctx context.Context, tx *ent.Tx, uid, inviter string) error {
	if inviter == "" || inviter == uid {
		return nil
	}

	exists, err := tx.User.Query().Where(user.IDEQ(inviter)).Exist(ctx)
	if err != nil || !exists {
		return err
	}

	if err := tx.Invitation.Create().SetInviteeID(uid).SetInviterID(inviter).Exec(ctx); err != nil {
		return err
	}

	rules, err := Policy(ctx, tx.Client())
	if err != nil {
		return err
	}

	return post(ctx, tx, inviter, "invite:register:"+uid, uid, "邀请新用户", enum.LedgerInviteReward, decimal.RequireFromString(rules.InviteFen))
}

func Enroll(ctx context.Context, tx *ent.Tx, uid string) error {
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

	return post(ctx, tx, row.InviterID, "invite:enroll:"+uid, uid, "好友报名通过", enum.LedgerInviteReward, decimal.RequireFromString(rules.EnrollmentFen))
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

func Commission(ctx context.Context, tx *ent.Tx, uid, work, line string, gross decimal.Decimal) (decimal.Decimal, error) {
	row, err := tx.Invitation.Query().Where(invitation.InviteeIDEQ(uid)).Only(ctx)
	if ent.IsNotFound(err) {
		return decimal.Zero, nil
	}

	if err != nil {
		return decimal.Zero, err
	}

	state, ok := row.Commissions[work]
	if !ok {
		r, err := Policy(ctx, tx.Client())
		if err != nil {
			return decimal.Zero, err
		}

		if len(row.Commissions) >= r.Videos {
			return decimal.Zero, nil
		}

		state = incentive.Commission{
			FixedFen:    r.FixedFen,
			Percent:     r.Percent,
			BasisPoints: r.BasisPoints,
			InviteePays: r.InviteePays,
			GrossFen:    "0",
			PaidFen:     "0",
		}
	}

	total := decimal.RequireFromString(state.GrossFen).Add(gross)
	target := decimal.RequireFromString(state.FixedFen)
	if state.Percent {
		target = total.Mul(decimal.NewFromInt(int64(state.BasisPoints))).Shift(-4).Round(0)
	}

	if state.InviteePays {
		target = decimal.Min(target, total)
	}

	due := target.Sub(decimal.RequireFromString(state.PaidFen))
	state.GrossFen = total.String()
	state.PaidFen = target.String()
	if row.Commissions == nil {
		row.Commissions = make(map[string]incentive.Commission)
	}

	row.Commissions[work] = state
	if err := tx.Invitation.UpdateOne(row).SetCommissions(row.Commissions).Exec(ctx); err != nil {
		return decimal.Zero, err
	}

	if err := post(ctx, tx, row.InviterID, "invite:video:"+line, uid, "好友视频结算奖励", enum.LedgerInviteReward, due); err != nil {
		return decimal.Zero, err
	}

	if !state.InviteePays {
		return decimal.Zero, nil
	}

	return due, post(ctx, tx, uid, "commission:"+line, work, "视频结算支付邀请佣金", enum.LedgerInviteCommission, due.Neg())
}

type Friend struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Enrolled bool   `json:"enrolled"`
}
type Receipt struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Reason string `json:"reason"`
	Amount string `json:"amount_fen"`
}
type Overview struct {
	Code     string          `json:"code"`
	Friends  []Friend        `json:"friends"`
	Receipts []Receipt       `json:"receipts"`
	Enrolled int             `json:"enrolled"`
	Total    string          `json:"total_fen"`
	Rules    incentive.Rules `json:"rules"`
}

func Invitations(ctx context.Context, db *ent.Client, uid string) (Overview, error) {
	out := Overview{Code: uid}
	var err error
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
	return out, nil
}
