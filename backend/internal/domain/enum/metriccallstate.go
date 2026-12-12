package enum

type MetricCallState string

const (
	MetricCallChecking  MetricCallState = "checking"
	MetricCallRetryable MetricCallState = "retryable"
	MetricCallReview    MetricCallState = "review"
	MetricCallCompleted MetricCallState = "completed"
	MetricCallStopped   MetricCallState = "stopped"
)

func (MetricCallState) Values() []string {
	return []string{string(MetricCallChecking), string(MetricCallRetryable), string(MetricCallReview), string(MetricCallCompleted), string(MetricCallStopped)}
}

func (v MetricCallState) Valid() bool {
	return valid(string(v), v.Values())
}

func (v *MetricCallState) UnmarshalJSON(data []byte) error {
	return decode(data, v, (MetricCallState("")).Values())
}
