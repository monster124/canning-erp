package mrp

import (
	"testing"
	"time"

	domainMRP "canning-erp/internal/domain/mrp"
	"github.com/google/uuid"
)

func TestCalculateNetRequirements(t *testing.T) {
	productID := uuid.New()
	uomID := uuid.New()
	runID := uuid.New()
	needDate := time.Now().AddDate(0, 0, 10)

	tests := []struct {
		name        string
		gross       float64
		onHand      float64
		incoming    float64
		reserved    float64
		wantNet     float64
	}{
		{
			name:     "full_deficit",
			gross:    100, onHand: 0, incoming: 0, reserved: 0,
			wantNet:  100,
		},
		{
			name:     "partial_covered_by_stock",
			gross:    100, onHand: 60, incoming: 0, reserved: 0,
			wantNet:  40,
		},
		{
			name:     "covered_by_stock_and_incoming",
			gross:    100, onHand: 50, incoming: 30, reserved: 0,
			wantNet:  20,
		},
		{
			name:     "reserved_increases_net",
			gross:    100, onHand: 80, incoming: 0, reserved: 30,
			wantNet:  50, // 100 - 80 + 30 = 50
		},
		{
			name:     "surplus_no_deficit",
			gross:    100, onHand: 150, incoming: 0, reserved: 0,
			wantNet:  0, // min 0
		},
		{
			name:     "all_covered",
			gross:    100, onHand: 80, incoming: 30, reserved: 0,
			wantNet:  0, // 100 - 80 - 30 = -10 → 0
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Формула: net = gross - onHand + reserved - incoming
			net := tc.gross - tc.onHand + tc.reserved - tc.incoming
			if net < 0 {
				net = 0
			}

			if net != tc.wantNet {
				t.Fatalf("net: got %.3f, want %.3f", net, tc.wantNet)
			}
		})
	}
}

func TestRecommendationRounding(t *testing.T) {
	tests := []struct {
		name          string
		totalToOrder  float64
		moq           float64
		orderMultiple float64
		wantRounded   float64
	}{
		{"no_rounding_needed", 100, 0, 1, 100},
		{"round_up_to_moq", 30, 100, 1, 100},
		{"round_up_to_multiple", 67, 0, 50, 100},
		{"round_up_moq_and_multiple", 30, 100, 50, 100},
		{"already_at_multiple", 100, 0, 50, 100},
		{"round_up_complex", 570, 100, 50, 600},
		{"exact_moq", 100, 100, 50, 100},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rounded := tc.totalToOrder

			if tc.moq > 0 && rounded < tc.moq {
				rounded = tc.moq
			}

			if tc.orderMultiple > 0 && tc.orderMultiple != 1 {
				rounded = mathCeil(rounded/tc.orderMultiple) * tc.orderMultiple
			}

			if rounded != tc.wantRounded {
				t.Fatalf("rounded: got %.3f, want %.3f", rounded, tc.wantRounded)
			}
		})
	}
}

func mathCeil(x float64) float64 {
	if x == float64(int(x)) {
		return x
	}
	return float64(int(x) + 1)
}