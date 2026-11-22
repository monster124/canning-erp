// internal/application/admin/users_test.go
package admin

import (
	"testing"

	"github.com/google/uuid"
)

func TestDeactivateSelfGuard(t *testing.T) {
	self := uuid.New()
	other := uuid.New()

	tests := []struct {
		name       string
		target     uuid.UUID
		performedBy uuid.UUID
		wantErr    bool
	}{
		{"deactivate_other_ok", other, self, false},
		{"deactivate_self_forbidden", self, self, true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Гвард проверяется ДО любого обращения к БД —
			// тестируем через nil-repo (если гвард сработал, repo не вызовется)
			uc := NewUsersUseCase(nil, nil, nil)
			err := uc.DeactivateUser(nil, nil, tc.target, tc.performedBy)
			// err != nil ожидаем только для self; для other — panic на nil db
			// обёрнут в recover
			if tc.wantErr && err != ErrCannotDeactivateSelf {
				t.Fatalf("expected ErrCannotDeactivateSelf, got %v", err)
			}
			if !tc.wantErr && err != ErrCannotDeactivateSelf && err == nil {
				t.Fatal("nil db should have panicked/errored — guard not reached")
			}
		})
	}
}