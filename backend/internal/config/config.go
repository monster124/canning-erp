package config

import (
	"time"
)

type TenantCacheSettings struct {
	Size int
	TTL  time.Duration
}

type RateLimiterSettings struct {
	Type           string
	RequestsPerMin int
	LoginPerMin    int
}

