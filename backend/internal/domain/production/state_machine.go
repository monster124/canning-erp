package production

import "fmt"

// ================================================================
// State Machine — допустимые переходы статусов
// ================================================================

var validTransitions = map[OrderStatus][]OrderStatus{
	StatusDraft:        {StatusPlanned, StatusCancelled},
	StatusPlanned:      {StatusInProgress, StatusCancelled},
	StatusInProgress:   {StatusQualityCheck, StatusCompleted, StatusCancelled},
	StatusQualityCheck: {StatusCompleted, StatusRejected},
	StatusRejected:     {StatusDraft, StatusCancelled}, // rework → draft, или cancel
	StatusCompleted:    {},                              // терминальный
	StatusCancelled:    {},                              // терминальный
}

// CanTransition — проверяет допустимость перехода
func CanTransition(from, to OrderStatus) bool {
	allowed, ok := validTransitions[from]
	if !ok {
		return false
	}
	for _, s := range allowed {
		if s == to {
			return true
		}
	}
	return false
}

// ValidateTransition — возвращает ошибку при недопустимом переходе
func ValidateTransition(from, to OrderStatus) error {
	if !CanTransition(from, to) {
		return fmt.Errorf(
			"%w: %s → %s (allowed: %v)",
			ErrInvalidTransition, from, to, validTransitions[from],
		)
	}
	return nil
}

// IsTerminal — проверяет, является ли статус терминальным
func IsTerminal(status OrderStatus) bool {
	return status == StatusCompleted || status == StatusCancelled
}