package enum

// LedgerKind defines the allowed wire values for this business concept.
type LedgerKind string

const (
	LedgerInviteReward      LedgerKind = "invite_reward"
	LedgerInviteCommission  LedgerKind = "invite_commission"
	LedgerCreatorReward     LedgerKind = "creator_reward"
	LedgerSettlementCredit  LedgerKind = "settlement_credit"
	LedgerWithdrawalFreeze  LedgerKind = "withdrawal_freeze"
	LedgerWithdrawalSuccess LedgerKind = "withdrawal_success"
	LedgerWithdrawalRefund  LedgerKind = "withdrawal_refund"
	LedgerManualCredit      LedgerKind = "manual_credit"
	LedgerAdjustment        LedgerKind = "adjustment"
)

func (LedgerKind) Values() []string {
	return []string{
		string(LedgerInviteReward), string(LedgerInviteCommission), string(LedgerCreatorReward),
		string(LedgerSettlementCredit),
		string(LedgerWithdrawalFreeze),
		string(LedgerWithdrawalSuccess),
		string(LedgerWithdrawalRefund),
		string(LedgerManualCredit),
		string(LedgerAdjustment),
	}
}

func (value LedgerKind) Valid() bool {
	return valid(string(value), value.Values())
}

func (value *LedgerKind) UnmarshalJSON(data []byte) error {
	return decode(data, value, (LedgerKind("")).Values())
}
