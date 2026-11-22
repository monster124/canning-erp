package http

import (
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"canning-erp/internal/domain/inventory"
)

func TestRespondError(t *testing.T) {
	logger := slog.New(slog.DiscardHandler) // Go 1.24+; иначе — io.Discard writer

	t.Run("domain_error_mapped_with_message", func(t *testing.T) {
		req := httptest.NewRequest("POST", "/api/inventory/issues/x/confirm", nil)
		rec := httptest.NewRecorder()

		RespondError(rec, req, logger, inventory.ErrInsufficientStock)

		if rec.Code != http.StatusUnprocessableEntity {
			t.Fatalf("expected 422, got %d", rec.Code)
		}
		body := rec.Body.String()
		if !strings.Contains(body, "insufficient stock") {
			t.Fatalf("domain message expected in body, got: %s", body)
		}
	})

	t.Run("wrapped_domain_error_mapped", func(t *testing.T) {
		req := httptest.NewRequest("POST", "/x", nil)
		rec := httptest.NewRecorder()

		wrapped := errors.Join(
			errors.New("context: product X"),
			inventory.ErrDocAlreadyConfirmed,
		)

		RespondError(rec, req, logger, wrapped)

		if rec.Code != http.StatusConflict {
			t.Fatalf("wrapped error must map to 409, got %d", rec.Code)
		}
	})

	t.Run("unknown_error_500_generic_no_leak", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/api/products", nil)
		rec := httptest.NewRecorder()

		// Симуляция SQL-утечки: pq error с деталями
		leaky := errors.New(`pq: duplicate key value violates unique constraint
			"uk_products_sku" DETAIL: Key (sku)=(TOM-001) already exists.`)

		RespondError(rec, req, logger, leaky)

		if rec.Code != http.StatusInternalServerError {
			t.Fatalf("expected 500, got %d", rec.Code)
		}
		body := rec.Body.String()
		if strings.Contains(body, "pq:") ||
			strings.Contains(body, "uk_products_sku") ||
			strings.Contains(body, "TOM-001") {
			t.Fatalf("INTERNAL DETAILS LEAKED to client: %s", body)
		}
		if !strings.Contains(body, "internal error") {
			t.Fatalf("generic message expected, got: %s", body)
		}
		if !strings.Contains(body, "request_id") {
			t.Fatal("request_id expected in error response")
		}
	})
}