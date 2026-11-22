package ratelimit

import (
	"context"
	"sync"
	"time"
)

type MemoryRateLimiter struct {
	mu   sync.Mutex
	hits map[string][]time.Time
	cfg  Config
}

func NewMemory(cfg Config) *MemoryRateLimiter {
	m := &MemoryRateLimiter{hits: make(map[string][]time.Time), cfg: cfg}
	go m.cleanupLoop()
	return m
}

func (m *MemoryRateLimiter) Allow(ctx context.Context, scope, identifier string) (bool, error) {
	c := m.cfg.For(scope)
	key := scope + ":" + identifier
	now := time.Now()

	m.mu.Lock()
	defer m.mu.Unlock()

	// Prune + count (sliding window)
	hits := m.hits[key]
	kept := hits[:0]
	for _, t := range hits {
		if now.Sub(t) < c.Window {
			kept = append(kept, t)
		}
	}

	if len(kept) >= c.Max {
		m.hits[key] = kept
		return false, nil
	}
	m.hits[key] = append(kept, now)
	return true, nil
}

func (m *MemoryRateLimiter) Close() error { return nil }

func (m *MemoryRateLimiter) cleanupLoop() {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for range ticker.C {
		m.mu.Lock()
		now := time.Now()
		for k, hits := range m.hits {
			kept := hits[:0]
			for _, t := range hits {
				if now.Sub(t) < time.Minute {
					kept = append(kept, t)
				}
			}
			if len(kept) == 0 {
				delete(m.hits, k)
			} else {
				m.hits[k] = kept
			}
		}
		m.mu.Unlock()
	}
}