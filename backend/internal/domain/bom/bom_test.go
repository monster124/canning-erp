package bom

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
)

// ================================================================
// TestValidateLineInput — table-driven
// ================================================================

func TestValidateLineInput(t *testing.T) {
	headerProduct := uuid.New()
	component := uuid.New()
	uom := uuid.New()
	op := "preparation"

	tests := []struct {
		name    string
		header  uuid.UUID
		input   LineInput
		wantErr error
	}{
		{
			name:   "valid_line",
			header: headerProduct,
			input:  LineInput{ComponentProductID: component, Quantity: 0.35, UOMID: uom, ScrapFactor: 1.05, OperationType: &op},
			wantErr: nil,
		},
		{
			name:   "valid_line_default_scrap_zero",
			header: headerProduct,
			input:  LineInput{ComponentProductID: component, Quantity: 10, UOMID: uom, ScrapFactor: 0}, // 0 → default
			wantErr: nil,
		},
		{
			name:   "zero_quantity",
			header: headerProduct,
			input:  LineInput{ComponentProductID: component, Quantity: 0, UOMID: uom},
			wantErr: ErrInvalidQuantity,
		},
		{
			name:   "negative_quantity",
			header: headerProduct,
			input:  LineInput{ComponentProductID: component, Quantity: -5, UOMID: uom},
			wantErr: ErrInvalidQuantity,
		},
		{
			name:   "scrap_below_one",
			header: headerProduct,
			input:  LineInput{ComponentProductID: component, Quantity: 1, UOMID: uom, ScrapFactor: 0.9},
			wantErr: ErrInvalidScrapFactor,
		},
		{
			name:   "scrap_too_high",
			header: headerProduct,
			input:  LineInput{ComponentProductID: component, Quantity: 1, UOMID: uom, ScrapFactor: 15.0},
			wantErr: ErrInvalidScrapFactor,
		},
		{
			name:   "self_reference",
			header: headerProduct,
			input:  LineInput{ComponentProductID: headerProduct, Quantity: 1, UOMID: uom},
			wantErr: ErrComponentIsSelf,
		},
		{
			name:   "nil_component",
			header: headerProduct,
			input:  LineInput{ComponentProductID: uuid.Nil, Quantity: 1, UOMID: uom},
			wantErr: ErrComponentRequired,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidateLineInput(tc.header, tc.input)
			if tc.wantErr == nil {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}
			if err != tc.wantErr {
				t.Fatalf("got error %v, want %v", err, tc.wantErr)
			}
		})
	}
}

// ================================================================
// TestFindDuplicateLines — дубли компонентов
// ================================================================

func TestFindDuplicateLines(t *testing.T) {
	compA := uuid.New()
	compB := uuid.New()
	opPrep := "preparation"
	opFill := "filling"

	mkLine := func(id uuid.UUID, comp uuid.UUID, op *string) Line {
		return Line{ID: id, ComponentProductID: comp, OperationType: op}
	}

	tests := []struct {
		name      string
		lines     []Line
		wantDup   bool
	}{
		{
			name: "no_duplicates_distinct_components",
			lines: []Line{
				mkLine(uuid.New(), compA, &opPrep),
				mkLine(uuid.New(), compB, &opPrep),
			},
			wantDup: false,
		},
		{
			name: "no_duplicates_same_component_different_ops",
			lines: []Line{
				mkLine(uuid.New(), compA, &opPrep),
				mkLine(uuid.New(), compA, &opFill),
			},
			wantDup: false,
		},
		{
			name: "duplicate_same_component_same_op",
			lines: []Line{
				mkLine(uuid.New(), compA, &opPrep),
				mkLine(uuid.New(), compA, &opPrep),
			},
			wantDup: true,
		},
		{
			name: "duplicate_same_component_both_null_op",
			lines: []Line{
				mkLine(uuid.New(), compA, nil),
				mkLine(uuid.New(), compA, nil),
			},
			wantDup: true,
		},
		{
			name: "no_duplicate_null_vs_set_op",
			lines: []Line{
				mkLine(uuid.New(), compA, nil),
				mkLine(uuid.New(), compA, &opPrep),
			},
			wantDup: false,
		},
		{
			name:    "empty_list",
			lines:   []Line{},
			wantDup: false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, dup := FindDuplicateLines(tc.lines)
			if dup != tc.wantDup {
				t.Fatalf("got dup=%v, want %v", dup, tc.wantDup)
			}
		})
	}
}

// ================================================================
// TestValidateVersionPeriod — валидация SCD-периодов
// ================================================================

func TestValidateVersionPeriod(t *testing.T) {
	now := time.Now()
	later := now.Add(24 * time.Hour)
	earlier := now.Add(-24 * time.Hour)

	tests := []struct {
		name    string
		from    *time.Time
		to      *time.Time
		wantErr bool
	}{
		{"valid_period", &now, &later, false},
		{"open_ended_to_null", &now, nil, false},
		{"from_null", nil, &later, false},
		{"both_null", nil, nil, false},
		{"reversed_period", &later, &now, true},
		{"equal_dates", &now, &now, true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidateVersionPeriod(tc.from, tc.to)
			if tc.wantErr && err == nil {
				t.Fatal("expected error, got nil")
			}
			if !tc.wantErr && err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}

// ================================================================
// TestSnapshotJSONCompatibility — КОНТРАКТ с production.
//
// Воспроизводит парсинг production.getComponentsForOperation (Prompt 7):
// тип-ассертации БЕЗ ok-check на operation_type → ключ обязан присутствовать.
// Если этот тест падает после рефакторинга Snapshot — production сломается.
// ================================================================

func TestSnapshotJSONCompatibility(t *testing.T) {
	snap := &Snapshot{
		VersionID:  "11111111-1111-1111-1111-111111111111",
		VersionNo:  2,
		ApprovedAt: "2026-10-16T10:00:00Z",
		ProductID:  "22222222-2222-2222-2222-222222222222",
		Lines: []SnapshotLine{
			{
				ProductID:     "33333333-3333-3333-3333-333333333333",
				ProductSKU:    "TOM-001",
				ProductName:   "Tomatoes",
				Quantity:      0.35,
				UOMID:         "44444444-4444-4444-4444-444444444444",
				ScrapFactor:   1.05,
				OperationType: "preparation",
			},
			{
				// Строка БЕЗ привязки к операции — operation_type всё равно
				// обязан присутствовать в JSON (пустая строка)
				ProductID:   "55555555-5555-5555-5555-555555555555",
				ProductSKU:  "SALT-001",
				ProductName: "Salt",
				Quantity:    0.015,
				UOMID:       "44444444-4444-4444-4444-444444444444",
				ScrapFactor: 1.0,
				OperationType: "",
			},
		},
	}

	data, err := json.Marshal(snap)
	if err != nil {
		t.Fatalf("marshal snapshot: %v", err)
	}

	// JSON round-trip — как это увидит production при чтении JSONB
	var m map[string]any
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatalf("unmarshal snapshot: %v", err)
	}

	// production: bomSnapshot["lines"] → []any
	linesRaw, ok := m["lines"].([]any)
	if !ok {
		t.Fatal("snapshot.lines must unmarshal to []any")
	}
	if len(linesRaw) != 2 {
		t.Fatalf("expected 2 lines, got %d", len(linesRaw))
	}

	for i, raw := range linesRaw {
		line, ok := raw.(map[string]any)
		if !ok {
			t.Fatalf("line[%d] must be map[string]any", i)
		}

		// Тип-ассертации в стиле production (без ok-check — panic при отсутствии)
		productID := line["product_id"].(string)
		quantity := line["quantity"].(float64)
		uomID := line["uom_id"].(string)
		scrapFactor := line["scrap_factor"].(float64)
		operationType := line["operation_type"].(string)

		if productID == "" {
			t.Errorf("line[%d]: product_id is empty", i)
		}
		if quantity <= 0 {
			t.Errorf("line[%d]: quantity must be positive, got %v", i, quantity)
		}
		if uomID == "" {
			t.Errorf("line[%d]: uom_id is empty", i)
		}
		if scrapFactor < 1.0 {
			t.Errorf("line[%d]: scrap_factor must be >= 1.0, got %v", i, scrapFactor)
		}
		if operationType == "" && i == 0 {
			t.Errorf("line[0]: operation_type expected 'preparation'")
		}
	}
}

// ================================================================
// TestScrapOrDefault
// ================================================================

func TestScrapOrDefault(t *testing.T) {
	tests := []struct {
		name  string
		input float64
		want  float64
	}{
		{"zero_becomes_one", 0, 1.0},
		{"explicit_value_kept", 1.05, 1.05},
		{"one_kept", 1.0, 1.0},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := ScrapOrDefault(tc.input); got != tc.want {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}