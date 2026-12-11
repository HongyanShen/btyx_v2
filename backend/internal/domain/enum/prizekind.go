package enum

type PrizeKind string

const (
	PrizeCash     PrizeKind = "cash"
	PrizePhysical PrizeKind = "physical"
)

func (PrizeKind) Values() []string {
	return []string{string(PrizeCash), string(PrizePhysical)}
}

func (kind PrizeKind) Valid() bool {
	return valid(string(kind), kind.Values())
}

func (kind *PrizeKind) UnmarshalJSON(data []byte) error {
	return decode(data, kind, PrizeKind("").Values())
}
