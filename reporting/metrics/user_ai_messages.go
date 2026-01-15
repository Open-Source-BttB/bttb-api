package metrics

import (
	"context"
	"database/sql"

	"bttb/reporting"

	"github.com/lib/pq"
)

type UserAIMessagesMetric struct {
	BaseMetric
}

func NewUserAIMessagesMetric() UserAIMessagesMetric {
	return UserAIMessagesMetric{BaseMetric: NewMetric("user_ai_messages", "User MSSGS to AIs")}
}

func (m UserAIMessagesMetric) GetMetric(ctx context.Context, db *sql.DB, period reporting.Period) (reporting.MetricValue, error) {
	userID, err := requireUserID(ctx)
	if err != nil {
		return 0, err
	}

	startUTC, endUTC, _, err := periodBoundsUTC(period)
	if err != nil {
		return 0, err
	}

	var count int64
	if err := db.QueryRowContext(
		ctx,
		`SELECT COUNT(*)
		FROM chat_messages cm
		JOIN chat_conversations cc ON cc.id = cm.conversation_id
		WHERE cc.user_id = $1
			AND cm.role = 'user'
			AND cm.created_at >= $2
			AND cm.created_at <= $3`,
		userID,
		startUTC,
		endUTC,
	).Scan(&count); err != nil {
		return 0, err
	}

	return count, nil
}

func (m UserAIMessagesMetric) GetMetrics(ctx context.Context, db *sql.DB, userIDs []string, period reporting.Period) (map[string]reporting.MetricValue, error) {
	values := initUserValueMap(userIDs, int64(0))
	if len(userIDs) == 0 {
		return values, nil
	}

	startUTC, endUTC, _, err := periodBoundsUTC(period)
	if err != nil {
		return nil, err
	}

	rows, err := db.QueryContext(
		ctx,
		`SELECT cc.user_id, COUNT(*)
		FROM chat_messages cm
		JOIN chat_conversations cc ON cc.id = cm.conversation_id
		WHERE cc.user_id = ANY($1)
			AND cm.role = 'user'
			AND cm.created_at >= $2
			AND cm.created_at <= $3
		GROUP BY cc.user_id`,
		pq.Array(userIDs),
		startUTC,
		endUTC,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		var userID string
		var count int64
		if err := rows.Scan(&userID, &count); err != nil {
			return nil, err
		}
		values[userID] = count
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return values, nil
}
