package settlement

import "testing"

func TestReviewedLinesValidateAmountsAndReasons(t *testing.T) {
	lines := []SettlementPreviewLine{{
		SubmissionID: "a",
		AmountFen:    "100",
	}, {
		SubmissionID: "b",
		AmountFen:    "200",
	}}
	for _, d := range []LineDecision{{ID: "x"}, {
		ID:     "a",
		Reject: true,
	}, {
		ID:        "a",
		AmountFen: "1.5",
		Reason:    "调整",
	}, {
		ID:        "a",
		AmountFen: "50",
	}} {
		if _, err := reviewLines(lines, []LineDecision{d}); err == nil {
			t.Fatalf("accepted invalid decision: %v", d)
		}
	}

	result, err := reviewLines(lines, []LineDecision{{
		ID:        "b",
		AmountFen: "150",
		Reason:    "调整",
	}})
	if err != nil || len(result) != 1 || result["b"].AmountFen != "150" {
		t.Fatalf("review: %v %v", result, err)
	}
}
