package production

import (
	"testing"
)

func TestStateTransitions(t *testing.T) {
	tests := []struct {
		name    string
		from    OrderStatus
		to      OrderStatus
		wantOK  bool
	}{
		// Валидные переходы
		{"draft_to_planned", StatusDraft, StatusPlanned, true},
		{"draft_to_cancelled", StatusDraft, StatusCancelled, true},
		{"planned_to_in_progress", StatusPlanned, StatusInProgress, true},
		{"planned_to_cancelled", StatusPlanned, StatusCancelled, true},
		{"in_progress_to_quality_check", StatusInProgress, StatusQualityCheck, true},
		{"in_progress_to_completed", StatusInProgress, StatusCompleted, true},
		{"in_progress_to_cancelled", StatusInProgress, StatusCancelled, true},
		{"quality_check_to_completed", StatusQualityCheck, StatusCompleted, true},
		{"quality_check_to_rejected", StatusQualityCheck, StatusRejected, true},
		{"rejected_to_draft", StatusRejected, StatusDraft, true},
		{"rejected_to_cancelled", StatusRejected, StatusCancelled, true},

		// Невалидные переходы
		{"draft_to_in_progress", StatusDraft, StatusInProgress, false},
		{"draft_to_completed", StatusDraft, StatusCompleted, false},
		{"planned_to_completed", StatusPlanned, StatusCompleted, false},
		{"completed_to_anything", StatusCompleted, StatusDraft, false},
		{"completed_to_in_progress", StatusCompleted, StatusInProgress, false},
		{"cancelled_to_anything", StatusCancelled, StatusDraft, false},
		{"cancelled_to_in_progress", StatusCancelled, StatusInProgress, false},
		{"in_progress_to_draft", StatusInProgress, StatusDraft, false},
		{"quality_check_to_draft", StatusQualityCheck, StatusDraft, false},
		{"quality_check_to_in_progress", StatusQualityCheck, StatusInProgress, false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidateTransition(tc.from, tc.to)
			if tc.wantOK && err != nil {
				t.Fatalf("expected valid transition %s→%s, got error: %v", tc.from, tc.to, err)
			}
			if !tc.wantOK && err == nil {
				t.Fatalf("expected invalid transition %s→%s, but it was allowed", tc.from, tc.to)
			}
		})
	}
}

func TestIsTerminal(t *testing.T) {
	if !IsTerminal(StatusCompleted) {
		t.Error("completed should be terminal")
	}
	if !IsTerminal(StatusCancelled) {
		t.Error("cancelled should be terminal")
	}
	if IsTerminal(StatusInProgress) {
		t.Error("in_progress should not be terminal")
	}
}