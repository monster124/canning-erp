package realtime

import (
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
)

// ================================================================
// TestTicketStore — TTL, одноразовость, привязка, race
// ================================================================

func TestTicketStore(t *testing.T) {
	userID := uuid.New()
	tenantID := uuid.New()

	t.Run("issue_and_redeem_success", func(t *testing.T) {
		store := NewInMemoryTicketStore(30 * time.Second)

		raw, err := store.Issue(userID, tenantID)
		if err != nil {
			t.Fatalf("issue: %v", err)
		}
		if len(raw) < 32 {
			t.Fatalf("ticket too short: %d chars", len(raw))
		}

		info, err := store.Redeem(raw)
		if err != nil {
			t.Fatalf("redeem: %v", err)
		}
		// Привязка: identity из ticket совпадает с выданным
		if info.UserID != userID {
			t.Fatalf("user_id: got %s, want %s", info.UserID, userID)
		}
		if info.TenantID != tenantID {
			t.Fatalf("tenant_id: got %s, want %s", info.TenantID, tenantID)
		}
	})

	t.Run("single_use_second_redeem_fails", func(t *testing.T) {
		store := NewInMemoryTicketStore(30 * time.Second)

		raw, _ := store.Issue(userID, tenantID)

		if _, err := store.Redeem(raw); err != nil {
			t.Fatalf("first redeem should succeed: %v", err)
		}
		if _, err := store.Redeem(raw); err == nil {
			t.Fatal("second redeem must fail (single-use violated)")
		}
	})

	t.Run("expired_ticket_rejected", func(t *testing.T) {
		// TTL = 50ms — истекает мгновенно
		store := NewInMemoryTicketStore(50 * time.Millisecond)

		raw, _ := store.Issue(userID, tenantID)
		time.Sleep(80 * time.Millisecond)

		_, err := store.Redeem(raw)
		if err == nil {
			t.Fatal("expired ticket must be rejected")
		}
	})

	t.Run("unknown_ticket_rejected", func(t *testing.T) {
		store := NewInMemoryTicketStore(30 * time.Second)
		if _, err := store.Redeem("nonexistent-ticket-value"); err == nil {
			t.Fatal("unknown ticket must be rejected")
		}
	})

	t.Run("concurrent_redeem_exactly_one_success", func(t *testing.T) {
		store := NewInMemoryTicketStore(30 * time.Second)
		raw, _ := store.Issue(userID, tenantID)

		const goroutines = 10
		results := make(chan bool, goroutines)

		var wg sync.WaitGroup
		for i := 0; i < goroutines; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				_, err := store.Redeem(raw)
				results <- err == nil
			}()
		}
		wg.Wait()
		close(results)

		successes := 0
		for ok := range results {
			if ok {
				successes++
			}
		}
		if successes != 1 {
			t.Fatalf("exactly 1 redeem must succeed under race, got %d", successes)
		}
	})

	t.Run("distinct_tickets_are_independent", func(t *testing.T) {
		store := NewInMemoryTicketStore(30 * time.Second)

		raw1, _ := store.Issue(userID, tenantID)
		raw2, _ := store.Issue(userID, tenantID)

		if raw1 == raw2 {
			t.Fatal("two issued tickets must differ (CSPRNG)")
		}

		if _, err := store.Redeem(raw1); err != nil {
			t.Fatalf("redeem 1: %v", err)
		}
		// Redeem первого не влияет на второй
		if _, err := store.Redeem(raw2); err != nil {
			t.Fatalf("redeem 2 must succeed after redeem 1: %v", err)
		}
	})

	t.Run("tickets_bound_to_different_identities", func(t *testing.T) {
		store := NewInMemoryTicketStore(30 * time.Second)
		userA, userB := uuid.New(), uuid.New()
		tenantA, tenantB := uuid.New(), uuid.New()

		rawA, _ := store.Issue(userA, tenantA)
		rawB, _ := store.Issue(userB, tenantB)

		infoA, _ := store.Redeem(rawA)
		infoB, _ := store.Redeem(rawB)

		if infoA.UserID == infoB.UserID || infoA.TenantID == infoB.TenantID {
			t.Fatal("identities must not mix between tickets")
		}
	})
}