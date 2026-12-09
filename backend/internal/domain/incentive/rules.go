package incentive

// Monetary values are decimal strings in fen. Percent is expressed in basis points.
type Rules struct {
	InviteFen     string    `json:"invite_fen"`
	EnrollmentFen string    `json:"enrollment_fen"`
	Videos        int       `json:"videos"`
	FixedFen      string    `json:"fixed_fen"`
	Percent       bool      `json:"percent"`
	BasisPoints   int       `json:"basis_points"`
	InviteePays   bool      `json:"invitee_pays"`
	Hot           bool      `json:"hot"`
	Volume        bool      `json:"volume"`
	Quality       bool      `json:"quality"`
	HotThreshold  int       `json:"hot_threshold"`
	TopN          int       `json:"top_n"`
	HotFen        [3]string `json:"hot_fen"`
	QualityFen    [3]string `json:"quality_fen"`
	TenFen        string    `json:"ten_fen"`
	ThirtyFen     string    `json:"thirty_fen"`
}

func (r Rules) VolumeAward(n int) string {
	if n >= 30 {
		return r.ThirtyFen
	}

	if n >= 10 {
		return r.TenFen
	}

	return "0"
}

type Commission struct {
	FixedFen    string
	Percent     bool
	BasisPoints int
	InviteePays bool
	GrossFen    string
	PaidFen     string
}
type Rank struct {
	UserID   string `json:"user_id"`
	Nickname string `json:"nickname"`
	Count    int    `json:"count"`
	AwardFen string `json:"award_fen"`
}
type Board struct {
	Hot     []Rank `json:"hot"`
	Volume  []Rank `json:"volume"`
	Quality []Rank `json:"quality"`
}
