//go:build integration

package bom

import (
	"context"
	"database/sql"
	"testing"
	"time"

	domainBOM "canning-erp/internal/domain/bom"
	"canning-erp/internal/infrastructure/database/postgres"
	"github.com/google/uuid"
)

// ================================================================
// TestBOMLifecycle — полный цикл: create → lines → approve →
// v2 → approve v2 → v1 автоматически заархивирована (SCD Type 2)
// ================================================================

func TestBOMLifecycle(t *testing.T) {
	testDB := postgres.SetupTestDB(t)
	defer testDB.Teardown()

	ctx := context.Background()
	db := testDB.DB

	finished, compA, compB, uom := setupBOMProducts(t, ctx, db)
	repo := postgres.NewBOMRepository()
	createUC := NewCreateBOMUseCase(repo, nil)
	lineUC := NewLineUseCase(repo, nil)
	approveUC := NewApproveUseCase(repo, nil)
	queryUC := NewQueryUseCase(repo, nil)

	// 1. Создание BOM
	result, err := createUC.Execute(ctx, db, domainBOM.CreateBOMInput{
		ProductID: finished,
	}, "test-user")
	if err != nil {
		t.Fatalf("create bom: %v", err)
	}
	v1 := result.Version

	// 2. Добавление строк
	_, err = lineUC.AddLine(ctx, db, v1.ID, domainBOM.LineInput{
		ComponentProductID: compA, Quantity: 0.35, UOMID: uom, ScrapFactor: 1.05,
	}, "test-user")
	if err != nil {
		t.Fatalf("add line A: %v", err)
	}
	_, err = lineUC.AddLine(ctx, db, v1.ID, domainBOM.LineInput{
		ComponentProductID: compB, Quantity: 0.015, UOMID: uom,
	}, "test-user")
	if err != nil {
		t.Fatalf("add line B: %v", err)
	}

	// 3. Approval v1
	if err := approveUC.Execute(ctx, db, v1.ID, "approver"); err != nil {
		t.Fatalf("approve v1: %v", err)
	}

	// 4. GetApprovedVersion возвращает v1
	approved, err := queryUC.GetApprovedVersion(ctx, db, finished)
	if err != nil {
		t.Fatalf("get approved: %v", err)
	}
	if approved.Version.ID != v1.ID {
		t.Fatalf("expected v1 approved, got %s", approved.Version.ID)
	}
	if approved.Version.ValidFrom == nil {
		t.Fatal("approved version must have valid_from set")
	}
	if approved.Version.ValidTo != nil {
		t.Fatal("active approved version must have valid_to = NULL")
	}

	// 5. Snapshot совместим с production-контрактом
	snap, err := queryUC.GetSnapshot(ctx, db, v1.ID)
	if err != nil {
		t.Fatalf("get snapshot: %v", err)
	}
	if len(snap.Lines) != 2 {
		t.Fatalf("snapshot must have 2 lines, got %d", len(snap.Lines))
	}
	if snap.Lines[0].ScrapFactor != 1.05 {
		t.Fatalf("scrap factor: got %v, want 1.05", snap.Lines[0].ScrapFactor)
	}

	// 6. Создание v2 (клонирование строк из v1)
	versionUC := NewVersionUseCase(repo, nil)
	v2, err := versionUC.CreateDraft(ctx, db, domainBOM.CreateVersionInput{
		HeaderID:          result.Header.ID,
		CopyFromVersionID: &v1.ID,
	}, "test-user")
	if err != nil {
		t.Fatalf("create v2: %v", err)
	}
	if v2.VersionNo != 2 {
		t.Fatalf("expected version_no=2, got %d", v2.VersionNo)
	}

	// 7. Approval v2 → v1 автоматически заархивирована
	if err := approveUC.Execute(ctx, db, v2.ID, "approver"); err != nil {
		t.Fatalf("approve v2: %v", err)
	}

	oldV1, err := repo.GetVersionByID(ctx, db, v1.ID)
	if err != nil {
		t.Fatalf("get v1: %v", err)
	}
	if oldV1.Status != domainBOM.StatusArchived {
		t.Fatalf("v1 must be archived after v2 approval, got %s", oldV1.Status)
	}
	if oldV1.ValidTo == nil {
		t.Fatal("archived v1 must have valid_to set (SCD Type 2)")
	}

	// 8. GetApprovedVersion теперь возвращает v2
	approved2, err := queryUC.GetApprovedVersion(ctx, db, finished)
	if err != nil || approved2.Version.ID != v2.ID {
		t.Fatalf("expected v2 approved, got err=%v", err)
	}
}

// ================================================================
// TestBOMCycleDetection — table-driven: циклы через approved-цепочку
// ================================================================

func TestBOMCycleDetection(t *testing.T) {
	testDB := postgres.SetupTestDB(t)
	defer testDB.Teardown()

	ctx := context.Background()
	db := testDB.DB

	// Продукты: A (ГП), B, C, D (компоненты)
	prodA, prodB, prodC, prodD, uom := setupBOMProducts(t, ctx, db)
	repo := postgres.NewBOMRepository()

	// createApprovedBOM — хелпер: создаёт BOM продукта и утверждает с одной строкой
	createApprovedBOM := func(t *testing.T, product, component uuid.UUID) {
		t.Helper()
		header := &domainBOM.Header{ID: uuid.New(), ProductID: product, CreatedBy: "t", UpdatedBy: "t"}
		if err := repo.CreateHeader(ctx, db, header); err != nil {
			t.Fatalf("create header: %v", err)
		}
		version := &domainBOM.Version{
			ID: uuid.New(), HeaderID: header.ID, VersionNo: 1,
			Status: domainBOM.StatusDraft, CreatedBy: "t", UpdatedBy: "t",
		}
		if err := repo.CreateVersion(ctx, db, version); err != nil {
			t.Fatalf("create version: %v", err)
		}
		if err := repo.AddLine(ctx, db, &domainBOM.Line{
			ID: uuid.New(), VersionID: version.ID, ComponentProductID: component,
			Quantity: 1, UOMID: uom, ScrapFactor: 1.0, CreatedBy: "t", UpdatedBy: "t",
		}); err != nil {
			t.Fatalf("add line: %v", err)
		}
		if err := repo.ApproveVersionTx(ctx, db, version.ID, "t"); err != nil {
			t.Fatalf("approve: %v", err)
		}
	}

	tests := []struct {
		name       string
		setup      func(t *testing.T)
		product    uuid.UUID // Продукт, в чей BOM добавляем
		component  uuid.UUID // Добавляемый компонент
		wantCycle  bool
	}{
		{
			name:      "self_reference",
			setup:     func(t *testing.T) {},
			product:   prodA,
			component: prodA,
			wantCycle: true,
		},
		{
			name:      "no_cycle_simple_chain",
			setup:     func(t *testing.T) { createApprovedBOM(t, prodB, prodC) }, // B → C
			product:   prodA, // A → B? Цикл, только если A достижим из B. B→C, C без BOM → нет
			component: prodB,
			wantCycle: false,
		},
		{
			name: "direct_cycle",
			setup: func(t *testing.T) {
				createApprovedBOM(t, prodB, prodA) // B → A (approved)
			},
			product:   prodA, // Добавляем A → B: A достижим из B → ЦИКЛ
			component: prodB,
			wantCycle: true,
		},
		{
			name: "indirect_cycle_three_levels",
			setup: func(t *testing.T) {
				createApprovedBOM(t, prodB, prodC) // B → C
				createApprovedBOM(t, prodC, prodA) // C → A
			},
			product:   prodA, // Добавляем A → B: A достижим из B (B→C→A) → ЦИКЛ
			component: prodB,
			wantCycle: true,
		},
		{
			name: "draft_bom_does_not_count",
			setup: func(t *testing.T) {
				// B → A, но в DRAFT (не approved) — цикла нет
				header := &domainBOM.Header{ID: uuid.New(), ProductID: prodB, CreatedBy: "t", UpdatedBy: "t"}
				_ = repo.CreateHeader(ctx, db, header)
				version := &domainBOM.Version{
					ID: uuid.New(), HeaderID: header.ID, VersionNo: 1,
					Status: domainBOM.StatusDraft, CreatedBy: "t", UpdatedBy: "t",
				}
				_ = repo.CreateVersion(ctx, db, version)
				_ = repo.AddLine(ctx, db, &domainBOM.Line{
					ID: uuid.New(), VersionID: version.ID, ComponentProductID: prodA,
					Quantity: 1, UOMID: uom, ScrapFactor: 1.0, CreatedBy: "t", UpdatedBy: "t",
				})
			},
			product:   prodA,
			component: prodB,
			wantCycle: false,
		},
		{
			name:      "unrelated_component_no_cycle",
			setup:     func(t *testing.T) { createApprovedBOM(t, prodC, prodD) }, // C → D
			product:   prodA,
			component: prodB, // B без BOM → нет цикла
			wantCycle: false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			tc.setup(t)

			cycle, err := repo.WouldCreateCycle(ctx, db, tc.product, tc.component)
			if err != nil {
				t.Fatalf("cycle check: %v", err)
			}
			if cycle != tc.wantCycle {
				t.Fatalf("cycle: got %v, want %v", cycle, tc.wantCycle)
			}
		})
	}
}

// ================================================================
// TestApproveValidation — бизнес-правила approval
// ================================================================

func TestApproveValidation(t *testing.T) {
	testDB := postgres.SetupTestDB(t)
	defer testDB.Teardown()

	ctx := context.Background()
	db := testDB.DB

	finished, compA, _, uom := setupBOMProducts(t, ctx, db)
	repo := postgres.NewBOMRepository()
	createUC := NewCreateBOMUseCase(repo, nil)
	lineUC := NewLineUseCase(repo, nil)
	approveUC := NewApproveUseCase(repo, nil)

	t.Run("approve_without_lines_fails", func(t *testing.T) {
		result, _ := createUC.Execute(ctx, db, domainBOM.CreateBOMInput{ProductID: finished}, "t")
		err := approveUC.Execute(ctx, db, result.Version.ID, "approver")
		if err != domainBOM.ErrNoLines {
			t.Fatalf("expected ErrNoLines, got %v", err)
		}
	})

	t.Run("approve_inactive_component_fails", func(t *testing.T) {
		// Деактивируем компонент
		_, _ = db.ExecContext(ctx, `UPDATE products SET status = 'discontinued' WHERE id = $1`, compA)

		result, _ := createUC.Execute(ctx, db, domainBOM.CreateBOMInput{ProductID: finished}, "t")
		_, _ = lineUC.AddLine(ctx, db, result.Version.ID, domainBOM.LineInput{
			ComponentProductID: compA, Quantity: 1, UOMID: uom,
		}, "t")

		err := approveUC.Execute(ctx, db, result.Version.ID, "approver")
		if err == nil || err.Error() == "" || !containsErr(err, domainBOM.ErrComponentInactive) {
			t.Fatalf("expected ErrComponentInactive, got %v", err)
		}

		// Восстанавливаем для других тестов
		_, _ = db.ExecContext(ctx, `UPDATE products SET status = 'active' WHERE id = $1`, compA)
	})

	t.Run("duplicate_line_rejected_by_usecase", func(t *testing.T) {
		result, _ := createUC.Execute(ctx, db, domainBOM.CreateBOMInput{ProductID: finished}, "t")
		_, _ = lineUC.AddLine(ctx, db, result.Version.ID, domainBOM.LineInput{
			ComponentProductID: compA, Quantity: 1, UOMID: uom,
		}, "t")

		_, err := lineUC.AddLine(ctx, db, result.Version.ID, domainBOM.LineInput{
			ComponentProductID: compA, Quantity: 2, UOMID: uom,
		}, "t")
		if err != domainBOM.ErrDuplicateComponent {
			t.Fatalf("expected ErrDuplicateComponent, got %v", err)
		}
	})

	t.Run("modify_approved_version_fails", func(t *testing.T) {
		result, _ := createUC.Execute(ctx, db, domainBOM.CreateBOMInput{ProductID: finished}, "t")
		_, _ = lineUC.AddLine(ctx, db, result.Version.ID, domainBOM.LineInput{
			ComponentProductID: compA, Quantity: 1, UOMID: uom,
		}, "t")
		_ = approveUC.Execute(ctx, db, result.Version.ID, "approver")

		_, err := lineUC.AddLine(ctx, db, result.Version.ID, domainBOM.LineInput{
			ComponentProductID: compA, Quantity: 5, UOMID: uom,
		}, "t")
		if err != domainBOM.ErrVersionNotDraft {
			t.Fatalf("expected ErrVersionNotDraft, got %v", err)
		}
	})

	t.Run("double_approval_fails", func(t *testing.T) {
		result, _ := createUC.Execute(ctx, db, domainBOM.CreateBOMInput{ProductID: finished}, "t")
		_, _ = lineUC.AddLine(ctx, db, result.Version.ID, domainBOM.LineInput{
			ComponentProductID: compA, Quantity: 1, UOMID: uom,
		}, "t")
		_ = approveUC.Execute(ctx, db, result.Version.ID, "approver")

		err := approveUC.Execute(ctx, db, result.Version.ID, "approver")
		if err != domainBOM.ErrVersionNotDraft {
			t.Fatalf("expected ErrVersionNotDraft on double approval, got %v", err)
		}
	})
}

// ================================================================
// Хелперы
// ================================================================

func setupBOMProducts(t *testing.T, ctx context.Context, db *sql.DB) (finished, compA, compB, uom uuid.UUID) {
	t.Helper()

	// UoM
	catID := uuid.New()
	_, err := db.ExecContext(ctx, `
		INSERT INTO uom_categories (id, code, name, created_by, updated_by)
		VALUES ($1, 'mass', 'Масса', 't', 't')
	`, catID)
	if err != nil {
		t.Fatalf("insert uom category: %v", err)
	}
	uom = uuid.New()
	_, err = db.ExecContext(ctx, `
		INSERT INTO uom_units (id, category_id, code, name, symbol, is_base, factor_to_base, created_by, updated_by)
		VALUES ($1, $2, 'kg', 'Килограмм', 'кг', true, 1.0, 't', 't')
	`, uom, catID)
	if err != nil {
		t.Fatalf("insert uom: %v", err)
	}

	// Продукты
	mkProduct := func(sku, ptype string) uuid.UUID {
		id := uuid.New()
		_, err := db.ExecContext(ctx, `
			INSERT INTO products (id, sku, name, product_type, status, base_uom_id, inventory_uom_id,
			                      storage_temp_class, created_by, updated_by)
			VALUES ($1, $2, $3, $4, 'active', $5, $5, 'ambient', 't', 't')
		`, id, sku, "Product "+sku, ptype, uom)
		if err != nil {
			t.Fatalf("insert product %s: %v", sku, err)
		}
		return id
	}

	finished = mkProduct("FG-TEST-001", "finished_good")
	compA = mkProduct("RM-TOM-001", "raw_material")
	compB = mkProduct("RM-SALT-001", "raw_material")
	_ = mkProduct("RM-EXTRA-001", "raw_material") // prodD в тестах циклов

	return finished, compA, compB, uom
}

func containsErr(err, target error) bool {
	for err != nil {
		if err == target {
			return true
		}
		err = unwrap(err)
	}
	return false
}

func unwrap(err error) error {
	type unwrapper interface{ Unwrap() error }
	if u, ok := err.(unwrapper); ok {
		return u.Unwrap()
	}
	return nil
}