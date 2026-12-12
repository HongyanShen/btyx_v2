package handler

import "testing"

func TestTaskSelectionDuringMiniappRelease(t *testing.T) {
	for _, tc := range []struct {
		current string
		legacy  string
		want    string
		invalid bool
	}{
		{"B", "", "B", false},
		{"", "B", "B", false},
		{"B", "B", "B", false},
		{"B", "A", "", true},
	} {
		id, err := selectedTaskID(tc.current, tc.legacy)
		if id != tc.want || (err != nil) != tc.invalid {
			t.Fatalf("selection %q / %q: %q, %v", tc.current, tc.legacy, id, err)
		}
	}
}
