package enum

type AppealStatus string

const (
	AppealPending  AppealStatus = "pending"
	AppealApproved AppealStatus = "approved"
	AppealRejected AppealStatus = "rejected"
)

func (AppealStatus) Values() []string {
	return []string{string(AppealPending), string(AppealApproved), string(AppealRejected)}
}

func (value AppealStatus) Valid() bool {
	return valid(string(value), value.Values())
}

func (value *AppealStatus) UnmarshalJSON(data []byte) error {
	return decode(data, value, (AppealStatus("")).Values())
}
