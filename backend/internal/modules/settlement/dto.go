package settlement

type LineDecision struct {
	ID        string `json:"id"`
	AmountFen string `json:"amount_fen,omitempty"`
	Reject    bool   `json:"reject,omitempty"`
	Reason    string `json:"reason,omitempty"`
}

type SettlementInput struct {
	Decisions   []LineDecision `json:"decisions"`
	Through     string         `json:"through"`
	ReviewToken string         `json:"review_token"`
	Key         string         `json:"key"`
}

type BatchDTO struct {
	ID        string `json:"id"`
	Through   string `json:"through"`
	AmountFen string `json:"amount_fen"`
	Count     int64  `json:"count"`
	CreatorID string `json:"creator_id"`
}
