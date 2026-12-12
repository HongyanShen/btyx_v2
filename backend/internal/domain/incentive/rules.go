package incentive

// Monetary values are decimal strings in fen.
type Rules struct {
	VolumeDescription  string       `json:"volume_description"`
	QualityDescription string       `json:"quality_description"`
	HotDescription     string       `json:"hot_description"`
	HotPrizes          []Prize      `json:"hot_prizes"`
	QualityPrizes      []Prize      `json:"quality_prizes"`
	TenPrize           Prize        `json:"ten_prize"`
	ThirtyPrize        Prize        `json:"thirty_prize"`
	VolumeTiers        []VolumeTier `json:"volume_tiers"`
	InviteFen          string       `json:"invite_fen"`
	EnrollmentFen      string       `json:"enrollment_fen"`
	FirstOrderFen      string       `json:"first_order_fen"`
	HotName            string       `json:"hot_name"`
	VolumeName         string       `json:"volume_name"`
	QualityName        string       `json:"quality_name"`
	Hot                bool         `json:"hot"`
	Volume             bool         `json:"volume"`
	Quality            bool         `json:"quality"`
	TopN               int          `json:"top_n"`
	HotFen             [3]string    `json:"hot_fen"`
	QualityFen         [3]string    `json:"quality_fen"`
	TenFen             string       `json:"ten_fen"`
	ThirtyFen          string       `json:"thirty_fen"`
}

type VolumeTier struct {
	Threshold int   `json:"threshold"`
	Prize     Prize `json:"prize"`
}

func (r Rules) VolumeAward(n int) string {
	return r.VolumePrize(n).CashFen()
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
	MaskedName  string `json:"masked_name,omitempty"`
	MaskedPhone string `json:"masked_phone,omitempty"`
	Prize       Prize  `json:"prize"`
	UserID      string `json:"user_id"`
	Nickname    string `json:"nickname"`
	Count       int    `json:"count"`
	AwardFen    string `json:"award_fen"`
}
type Board struct {
	Hot     []Rank `json:"hot"`
	Volume  []Rank `json:"volume"`
	Quality []Rank `json:"quality"`
}
