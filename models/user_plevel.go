package models

import (
	"bttb/db"
	"database/sql"
	"time"
)

type UserPLevel struct {
	ID         int64     `json:"id"`
	UserID     string    `json:"user_id"`
	SurveyID   string    `json:"survey_id"`
	PLevel     string    `json:"plevel"`
	ComputedAt time.Time `json:"computed_at"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

func GetLatestUserPLevel(userID string, surveyID string) (*UserPLevel, error) {
	row := db.DB.QueryRow(`
		SELECT id, user_id, survey_id, plevel, computed_at, created_at, updated_at
		FROM user_plevels
		WHERE user_id = $1 AND survey_id = $2
		ORDER BY computed_at DESC
		LIMIT 1
	`, userID, surveyID)

	var p UserPLevel
	if err := row.Scan(&p.ID, &p.UserID, &p.SurveyID, &p.PLevel, &p.ComputedAt, &p.CreatedAt, &p.UpdatedAt); err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	return &p, nil
}

func InsertUserPLevel(userID string, surveyID string, plevel string, computedAt time.Time) (*UserPLevel, error) {
	row := db.DB.QueryRow(`
		INSERT INTO user_plevels (user_id, survey_id, plevel, computed_at)
		VALUES ($1, $2, $3, $4)
		RETURNING id, created_at, updated_at
	`, userID, surveyID, plevel, computedAt)

	var p UserPLevel
	p.UserID = userID
	p.SurveyID = surveyID
	p.PLevel = plevel
	p.ComputedAt = computedAt
	if err := row.Scan(&p.ID, &p.CreatedAt, &p.UpdatedAt); err != nil {
		return nil, err
	}
	return &p, nil
}
