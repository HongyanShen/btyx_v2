package enum

type EnrollmentGender string

const (
	GenderMale   EnrollmentGender = "male"
	GenderFemale EnrollmentGender = "female"
)

func (EnrollmentGender) Values() []string {
	return []string{string(GenderMale), string(GenderFemale)}
}

func (value EnrollmentGender) Valid() bool {
	return value == GenderMale || value == GenderFemale
}

func (value *EnrollmentGender) UnmarshalJSON(data []byte) error {
	return decode(data, value, (EnrollmentGender("")).Values())
}
