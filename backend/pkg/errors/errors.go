// Package errors — общий слой ошибок приложения (module canning-erp).
//
// Назначение: единообразные sentinel'ы и обёртки для application-слоя,
// чтобы infrastructure/interfaces маппили их в HTTP/SQL без знания
// конкретных доменных пакетов.
//
// Не путать с stdlib errors: этот пакет — canning-erp/pkg/errors
// (импорт: pkgerr "canning-erp/pkg/errors").
package errors

import (
	"errors"
	"fmt"
)

// ErrNotFound — sentinel «сущность не найдена».
// Сравнивать через errors.Is / pkgerr.IsNotFound, не через ==.
var ErrNotFound = errors.New("not found")

// ErrConflict — sentinel «конфликт состояния» (уже существует / уже обработано).
var ErrConflict = errors.New("conflict")

// New — обёртка над stdlib errors.New.
func New(msg string) error {
	return errors.New(msg)
}

// Wrap — добавляет контекст, сохраняя цепочку %w (errors.Is/As работают).
// Если err == nil, возвращает nil (идемпотентно).
func Wrap(err error, msg string) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("%s: %w", msg, err)
}

// IsNotFound — true, если err (или любой wrapped) равен ErrNotFound.
func IsNotFound(err error) bool {
	return errors.Is(err, ErrNotFound)
}

// IsConflict — true, если err (или любой wrapped) равен ErrConflict.
func IsConflict(err error) bool {
	return errors.Is(err, ErrConflict)
}

// Conflict — форматированная ошибка конфликта, wrapping ErrConflict.
// Пример: Conflict("tenant %s already exists", slug)
func Conflict(format string, args ...any) error {
	return fmt.Errorf("%s: %w", fmt.Sprintf(format, args...), ErrConflict)
}

// NotFound — форматированная ошибка «не найдено», wrapping ErrNotFound.
func NotFound(format string, args ...any) error {
	return fmt.Errorf("%s: %w", fmt.Sprintf(format, args...), ErrNotFound)
}