package models

import (
	"bttb/db"
	"bttb/utils"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

type GuestSession struct {
	ID               string    `json:"id"`
	IPAddress        string    `json:"ip_address"`
	ExchangeCount    int       `json:"exchange_count"`     // daily quota (may reset)
	TokensUsed       int       `json:"tokens_used"`        // daily quota (may reset)
	TotalExchanges   int       `json:"total_exchanges"`    // lifetime for this session
	TotalTokensUsed  int       `json:"total_tokens_used"`  // lifetime for this session
	CreatedAt        time.Time `json:"created_at"`
	ExpiresAt        time.Time `json:"expires_at"`
	LastActiveAt     time.Time `json:"last_active_at"`
}

// GuestSessionUsageArchive is a snapshot kept after the live session row is removed.
type GuestSessionUsageArchive struct {
	SessionID        string    `json:"session_id"`
	IPAddress        string    `json:"ip_address"`
	ExchangeCount    int       `json:"exchange_count"`
	TokensUsed       int       `json:"tokens_used"`
	TotalExchanges   int       `json:"total_exchanges"`
	TotalTokensUsed  int       `json:"total_tokens_used"`
	CreatedAt        time.Time `json:"created_at"`
	ExpiresAt        time.Time `json:"expires_at"`
	LastActiveAt     time.Time `json:"last_active_at"`
	ArchivedAt       time.Time `json:"archived_at"`
	ArchivedReason   string    `json:"archived_reason"`
}

var ErrGuestIPSessionLimit = errors.New("guest ip session limit reached")

// CreateGuestSession inserts a new guest session after checking the IP cap.
func CreateGuestSession(ipAddress string) (*GuestSession, error) {
	ipAddress = normalizeGuestIP(ipAddress)
	maxPerIP := utils.GuestMaxSessionsPerIP()
	since := time.Now().UTC().Add(-24 * time.Hour)

	var count int
	if err := db.DB.QueryRow(`
		SELECT COUNT(*) FROM guest_sessions
		WHERE ip_address = $1 AND created_at >= $2
	`, ipAddress, since).Scan(&count); err != nil {
		return nil, err
	}
	if count >= maxPerIP {
		return nil, ErrGuestIPSessionLimit
	}

	ttl := utils.GuestSessionTTL()
	expiresAt := time.Now().UTC().Add(ttl)

	var gs GuestSession
	err := db.DB.QueryRow(`
		INSERT INTO guest_sessions (ip_address, expires_at)
		VALUES ($1, $2)
		RETURNING id, ip_address, exchange_count, tokens_used, total_exchanges, total_tokens_used,
		          created_at, expires_at, last_active_at
	`, ipAddress, expiresAt).Scan(
		&gs.ID, &gs.IPAddress, &gs.ExchangeCount, &gs.TokensUsed,
		&gs.TotalExchanges, &gs.TotalTokensUsed,
		&gs.CreatedAt, &gs.ExpiresAt, &gs.LastActiveAt,
	)
	if err != nil {
		return nil, err
	}
	return &gs, nil
}

// GetGuestSessionByID loads a guest session by id.
func GetGuestSessionByID(id string) (*GuestSession, error) {
	var gs GuestSession
	err := db.DB.QueryRow(`
		SELECT id, ip_address, exchange_count, tokens_used, total_exchanges, total_tokens_used,
		       created_at, expires_at, last_active_at
		FROM guest_sessions
		WHERE id = $1
	`, id).Scan(
		&gs.ID, &gs.IPAddress, &gs.ExchangeCount, &gs.TokensUsed,
		&gs.TotalExchanges, &gs.TotalTokensUsed,
		&gs.CreatedAt, &gs.ExpiresAt, &gs.LastActiveAt,
	)
	if err != nil {
		return nil, err
	}
	return &gs, nil
}

// IsGuestSessionExpired reports whether the session is past its expiry.
func (gs *GuestSession) IsExpired() bool {
	return time.Now().UTC().After(gs.ExpiresAt)
}

// RenewGuestSession slides expires_at forward and updates last_active_at (keeps the same row).
func RenewGuestSession(id string) (*GuestSession, error) {
	ttl := utils.GuestSessionTTL()
	expiresAt := time.Now().UTC().Add(ttl)
	_, err := db.DB.Exec(`
		UPDATE guest_sessions
		SET expires_at = $2, last_active_at = NOW()
		WHERE id = $1
	`, id, expiresAt)
	if err != nil {
		return nil, err
	}
	return GetGuestSessionByID(id)
}

// MaybeResetGuestDailyUsage zeros daily exchange/token quota when last activity was on a prior UTC day.
// Lifetime totals (total_exchanges, total_tokens_used) are not changed.
func MaybeResetGuestDailyUsage(id string) (*GuestSession, error) {
	gs, err := GetGuestSessionByID(id)
	if err != nil {
		return nil, err
	}

	today := time.Now().UTC().Truncate(24 * time.Hour)
	lastDay := gs.LastActiveAt.UTC().Truncate(24 * time.Hour)
	if !lastDay.Before(today) {
		return gs, nil
	}

	_, err = db.DB.Exec(`
		UPDATE guest_sessions
		SET exchange_count = 0,
		    tokens_used = 0,
		    last_active_at = NOW()
		WHERE id = $1
	`, id)
	if err != nil {
		return nil, err
	}
	return GetGuestSessionByID(id)
}

// TouchGuestSession updates last_active_at.
func TouchGuestSession(id string) error {
	_, err := db.DB.Exec(`
		UPDATE guest_sessions SET last_active_at = NOW() WHERE id = $1
	`, id)
	return err
}

// IncrementGuestSessionUsage adds one exchange and token usage after a chat turn.
func IncrementGuestSessionUsage(id string, tokens int) error {
	_, err := db.DB.Exec(`
		UPDATE guest_sessions
		SET exchange_count = exchange_count + 1,
		    tokens_used = tokens_used + $2,
		    total_exchanges = total_exchanges + 1,
		    total_tokens_used = total_tokens_used + $2,
		    last_active_at = NOW()
		WHERE id = $1
	`, id, tokens)
	return err
}

// ArchiveGuestSessionUsage snapshots session usage before the row is deleted.
func ArchiveGuestSessionUsage(sessionID, reason string) error {
	if sessionID == "" {
		return nil
	}
	reason = strings.TrimSpace(reason)
	if reason == "" {
		reason = "purge"
	}
	_, err := db.DB.Exec(`
		INSERT INTO guest_session_usage_archive (
			session_id, ip_address, exchange_count, tokens_used,
			total_exchanges, total_tokens_used,
			created_at, expires_at, last_active_at, archived_reason
		)
		SELECT id, ip_address, exchange_count, tokens_used,
		       total_exchanges, total_tokens_used,
		       created_at, expires_at, last_active_at, $2
		FROM guest_sessions
		WHERE id = $1
		ON CONFLICT (session_id) DO NOTHING
	`, sessionID, reason)
	return err
}

// DeleteGuestSession removes a guest session row. Call ArchiveGuestSessionUsage first when needed.
func DeleteGuestSession(id string) error {
	_, err := db.DB.Exec(`DELETE FROM guest_sessions WHERE id = $1`, id)
	return err
}

// ListGuestSessions returns active guest sessions for admin reporting.
func ListGuestSessions(limit, offset int) ([]GuestSession, error) {
	if limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}
	if offset < 0 {
		offset = 0
	}
	rows, err := db.DB.Query(`
		SELECT id, ip_address, exchange_count, tokens_used, total_exchanges, total_tokens_used,
		       created_at, expires_at, last_active_at
		FROM guest_sessions
		ORDER BY last_active_at DESC
		LIMIT $1 OFFSET $2
	`, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanGuestSessions(rows)
}

// ListArchivedGuestSessionUsage returns archived usage snapshots.
func ListArchivedGuestSessionUsage(limit, offset int) ([]GuestSessionUsageArchive, error) {
	if limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}
	if offset < 0 {
		offset = 0
	}
	rows, err := db.DB.Query(`
		SELECT session_id, ip_address, exchange_count, tokens_used,
		       total_exchanges, total_tokens_used,
		       created_at, expires_at, last_active_at, archived_at, archived_reason
		FROM guest_session_usage_archive
		ORDER BY archived_at DESC
		LIMIT $1 OFFSET $2
	`, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []GuestSessionUsageArchive
	for rows.Next() {
		var a GuestSessionUsageArchive
		if err := rows.Scan(
			&a.SessionID, &a.IPAddress, &a.ExchangeCount, &a.TokensUsed,
			&a.TotalExchanges, &a.TotalTokensUsed,
			&a.CreatedAt, &a.ExpiresAt, &a.LastActiveAt, &a.ArchivedAt, &a.ArchivedReason,
		); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func scanGuestSessions(rows *sql.Rows) ([]GuestSession, error) {
	var out []GuestSession
	for rows.Next() {
		var gs GuestSession
		if err := rows.Scan(
			&gs.ID, &gs.IPAddress, &gs.ExchangeCount, &gs.TokensUsed,
			&gs.TotalExchanges, &gs.TotalTokensUsed,
			&gs.CreatedAt, &gs.ExpiresAt, &gs.LastActiveAt,
		); err != nil {
			return nil, err
		}
		out = append(out, gs)
	}
	return out, rows.Err()
}

// MigrateGuestTrialToUser copies guest trial conversations and messages into chat_conversations / chat_messages.
func MigrateGuestTrialToUser(guestSessionID, userID string) (int64, error) {
	if guestSessionID == "" || userID == "" {
		return 0, nil
	}

	rows, err := db.DB.Query(`
		SELECT id, agent_id, name, metadata
		FROM guest_chat_conversations
		WHERE guest_session_id = $1
	`, guestSessionID)
	if err != nil {
		return 0, err
	}
	defer rows.Close()

	var migrated int64
	for rows.Next() {
		var guestConvID, agentID string
		var name sql.NullString
		var metaBytes []byte
		if err := rows.Scan(&guestConvID, &agentID, &name, &metaBytes); err != nil {
			return migrated, err
		}

		tx, err := db.DB.Begin()
		if err != nil {
			return migrated, err
		}

		conv := &ChatConversation{UserID: userID, AgentID: agentID}
		if name.Valid {
			conv.Name = name.String
		}
		if len(metaBytes) > 0 {
			conv.Metadata = metaBytes
		}
		if err := conv.SaveTx(tx); err != nil {
			_ = tx.Rollback()
			return migrated, err
		}

		msgRows, err := db.DB.Query(`
			SELECT role, content, images, tool_calls, tool_result, metadata, error
			FROM guest_chat_messages
			WHERE guest_conversation_id = $1
			ORDER BY created_at ASC
		`, guestConvID)
		if err != nil {
			_ = tx.Rollback()
			return migrated, err
		}
		for msgRows.Next() {
			var role, content string
			var imagesJSON, toolCallsJSON, toolResultJSON, metadataJSON sql.NullString
			var errText sql.NullString
			if err := msgRows.Scan(&role, &content, &imagesJSON, &toolCallsJSON, &toolResultJSON, &metadataJSON, &errText); err != nil {
				msgRows.Close()
				_ = tx.Rollback()
				return migrated, err
			}
			msg := &ChatMessage{ConversationID: conv.ID, Role: role, Content: content}
			if imagesJSON.Valid && imagesJSON.String != "" {
				_ = json.Unmarshal([]byte(imagesJSON.String), &msg.Images)
			}
			if toolCallsJSON.Valid && toolCallsJSON.String != "" {
				_ = json.Unmarshal([]byte(toolCallsJSON.String), &msg.ToolCalls)
			}
			if toolResultJSON.Valid && toolResultJSON.String != "" {
				_ = json.Unmarshal([]byte(toolResultJSON.String), &msg.ToolResult)
			}
			if metadataJSON.Valid && metadataJSON.String != "" {
				_ = json.Unmarshal([]byte(metadataJSON.String), &msg.Metadata)
			}
			if errText.Valid {
				msg.Error = &errText.String
			}
			if err := msg.SaveTx(tx); err != nil {
				msgRows.Close()
				_ = tx.Rollback()
				return migrated, err
			}
		}
		msgRows.Close()

		if _, err := tx.Exec(`DELETE FROM guest_chat_conversations WHERE id = $1`, guestConvID); err != nil {
			_ = tx.Rollback()
			return migrated, err
		}

		if err := tx.Commit(); err != nil {
			return migrated, err
		}
		migrated++
	}
	return migrated, rows.Err()
}

// PurgeExpiredGuestData archives then deletes expired guest sessions (cascades guest chat tables).
func PurgeExpiredGuestData(olderThan time.Time) (sessionsDeleted int64, conversationsDeleted int64, err error) {
	_, err = db.DB.Exec(`
		INSERT INTO guest_session_usage_archive (
			session_id, ip_address, exchange_count, tokens_used,
			total_exchanges, total_tokens_used,
			created_at, expires_at, last_active_at, archived_reason
		)
		SELECT id, ip_address, exchange_count, tokens_used,
		       total_exchanges, total_tokens_used,
		       created_at, expires_at, last_active_at, 'purge'
		FROM guest_sessions
		WHERE expires_at < NOW() OR created_at < $1
		ON CONFLICT (session_id) DO NOTHING
	`, olderThan)
	if err != nil {
		return 0, 0, err
	}

	resSess, err := db.DB.Exec(`
		DELETE FROM guest_sessions
		WHERE expires_at < NOW() OR created_at < $1
	`, olderThan)
	if err != nil {
		return 0, 0, err
	}
	if resSess != nil {
		sessionsDeleted, _ = resSess.RowsAffected()
	}
	return sessionsDeleted, 0, nil
}

func normalizeGuestIP(ip string) string {
	ip = strings.TrimSpace(ip)
	if ip == "" {
		return "unknown"
	}
	return ip
}
