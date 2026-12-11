package enum

type CreativeReminder string

const (
	RemindSubmit    CreativeReminder = "submit"
	RemindRevise    CreativeReminder = "revise"
	RemindPublish   CreativeReminder = "publish"
	RemindLinks     CreativeReminder = "links"
	RemindVisible   CreativeReminder = "visible"
	RemindException CreativeReminder = "exception"
	RemindCustom    CreativeReminder = "custom"
)

func (CreativeReminder) Values() []string {
	return []string{string(RemindSubmit), string(RemindRevise), string(RemindPublish), string(RemindLinks),
		string(RemindVisible), string(RemindException), string(RemindCustom)}
}

func (value *CreativeReminder) UnmarshalJSON(data []byte) error {
	return decode(data, value, (CreativeReminder("")).Values())
}
