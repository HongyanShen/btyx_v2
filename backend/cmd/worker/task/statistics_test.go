package task

import (
	"testing"
	"time"
)

func TestStatisticsScheduleUsesBeijing0317(t *testing.T) {
	for _, sample := range []struct{ now, want string }{
		{"2026-12-03T19:16:59Z", "2026-12-03T19:17:00Z"},
		{"2026-12-03T19:17:00Z", "2026-12-04T19:17:00Z"},
	} {
		now, err := time.Parse(time.RFC3339, sample.now)
		if err != nil {
			t.Fatal(err)
		}

		if got := (statisticsSchedule{}).Next(now).UTC().Format(time.RFC3339); got != sample.want {
			t.Errorf("next after %s = %s, want %s", sample.now, got, sample.want)
		}
	}
}
