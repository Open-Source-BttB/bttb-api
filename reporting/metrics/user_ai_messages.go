package metrics

import (
	"context"

	"bttb/reporting"

	"github.com/lib/pq"
)

const UserAIMessagesMetricKey = "user_ai_messages"

type UserAIMessagesMetric struct{}

func NewUserAIMessagesMetric() *UserAIMessagesMetric {
	return &UserAIMessagesMetric{}
}

func (m *UserAIMessagesMetric) Key() string {
	return UserAIMessagesMetricKey
}

func (m *UserAIMessagesMetric) Columns() []reporting.Column {
	return []reporting.Column{
		{Key: "user_ai_messages", Label: "User MSSGS to AIs", Type: reporting.ColumnTypeNumber},
	}
}

func (m *UserAIMessagesMetric) Compute(ctx context.Context, users []reporting.UserID) (reporting.MetricResult, error) {
	result := reporting.MetricResult{}
	if len(users) == 0 {
		return result, nil
	}

	conn, err := getDB()
	if err != nil {
		return nil, err
	}

	startUTC, endUTC, err := periodBoundsUTC(ctx)
	if err != nil {
		return nil, err
	}

	rows, err := conn.QueryContext(
		ctx,
		`SELECT cc.user_id, COUNT(*)
		FROM chat_messages cm
		JOIN chat_conversations cc ON cc.id = cm.conversation_id
		WHERE cc.user_id = ANY($1)
			AND cm.role = 'user'
			AND cm.created_at >= $2
			AND cm.created_at <= $3
		GROUP BY cc.user_id`,
		pq.Array(toUserIDs(users)),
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
		result[reporting.UserID(userID)] = map[string]any{
			"user_ai_messages": count,
		}
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return result, nil
}

func init() {
	_ = reporting.RegisterMetric(NewUserAIMessagesMetric())
}
