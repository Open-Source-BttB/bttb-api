package jobs

import (
	"context"
	"fmt"
	"log"

	"bttb/db"
)

// WithPgAdvisoryLock runs fn only if this process can acquire the given Postgres
// advisory lock. This prevents multiple app instances from executing the same
// scheduled job simultaneously.
//
// Important: advisory locks are held per DB connection. We keep one connection
// checked out for the duration of fn to ensure the lock is held while fn runs.
func WithPgAdvisoryLock(ctx context.Context, lockID int64, fn func() error) error {
	if db.DB == nil {
		return fmt.Errorf("db not initialized")
	}

	conn, err := db.DB.Conn(ctx)
	if err != nil {
		return fmt.Errorf("get db conn: %w", err)
	}
	defer conn.Close()

	var got bool
	if err := conn.QueryRowContext(ctx, "SELECT pg_try_advisory_lock($1)", lockID).Scan(&got); err != nil {
		return fmt.Errorf("try advisory lock (%d): %w", lockID, err)
	}
	if !got {
		log.Printf("[JOBS] advisory lock %d is held by another instance; skipping", lockID)
		return nil
	}

	defer func() {
		// Best-effort unlock. If the connection dies, Postgres will release the lock anyway.
		if _, err := conn.ExecContext(ctx, "SELECT pg_advisory_unlock($1)", lockID); err != nil {
			log.Printf("[JOBS] failed to unlock advisory lock %d: %v", lockID, err)
		}
	}()

	return fn()
}


