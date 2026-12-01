package enum

type CancelPoint string

const (
	CancelOff              CancelPoint = "off"
	CancelBeforeDraft      CancelPoint = "before_draft"
	CancelBeforeLink       CancelPoint = "before_link"
	CancelBeforeScreenshot CancelPoint = "before_screenshot"
)

func (CancelPoint) Values() []string {
	return []string{string(CancelOff), string(CancelBeforeDraft), string(CancelBeforeLink), string(CancelBeforeScreenshot)}
}

func (value CancelPoint) Valid() bool {
	return valid(string(value), value.Values())
}

func (value *CancelPoint) UnmarshalJSON(data []byte) error {
	return decode(data, value, (CancelPoint("")).Values())
}
