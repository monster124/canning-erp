package postgres

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/lib/pq"
)

func generateDocNumber(prefix string, db *sql.DB, ctx context.Context) string {
	var n int64
	err := db.QueryRowContext(ctx, `SELECT nextval('doc_number_seq')`).Scan(&n)
	if err != nil {
		return fmt.Sprintf("%s-%s-%04d", prefix, time.Now().Format("20060102"), time.Now().UnixNano()%10000)
	}
	return fmt.Sprintf("%s-%s-%06d", prefix, time.Now().Format("20060102"), n)
}

type rowScanner interface {
	Scan(dest ...any) error
}

func nullableString(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func nullableUUID(id *uuid.UUID) any {
	if id == nil {
		return nil
	}
	return *id
}

func isUniqueViolation(err error) bool {
	pqErr, ok := err.(*pq.Error)
	return ok && pqErr.Code == "23505"
}

func normalizePage(limit, offset int) (int, int) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	if offset < 0 {
		offset = 0
	}
	return limit, offset
}

func parseUUID(s string) (uuid.UUID, error) {
	return uuid.Parse(s)
}

func jsonbOrNull(v any) any {
	if v == nil {
		return nil
	}
	switch t := v.(type) {
	case []byte:
		if len(t) == 0 {
			return nil
		}
		return t
	case string:
		if t == "" {
			return nil
		}
		return t
	default:
		return v
	}
}
