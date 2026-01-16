package models

import (
	"bttb/db"
	"database/sql"
	"time"
)

type UserPLevel struct {
	ID            int64     `json:"id"`
	UserID        string    `json:"user_id"`
	SurveyTakenID string    `json:"survey_taken_id"`
	PLevel        string    `json:"plevel"`
	ComputedAt    time.Time `json:"computed_at"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

func GetLatestUserPLevelForSurvey(userID string, surveyID string) (*UserPLevel, error) {
	row := db.DB.QueryRow(`
		SELECT up.id, up.user_id, up.survey_taken_id, up.plevel, up.computed_at, up.created_at, up.updated_at
		FROM user_plevels up
		JOIN survey_taken st ON st.id = up.survey_taken_id
		WHERE up.user_id = $1 AND st.survey_id = $2
		ORDER BY up.computed_at DESC
		LIMIT 1
	`, userID, surveyID)

	var p UserPLevel
	if err := row.Scan(&p.ID, &p.UserID, &p.SurveyTakenID, &p.PLevel, &p.ComputedAt, &p.CreatedAt, &p.UpdatedAt); err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	return &p, nil
}

func InsertUserPLevel(userID string, surveyTakenID string, plevel string, computedAt time.Time) (*UserPLevel, error) {
	row := db.DB.QueryRow(`
		INSERT INTO user_plevels (user_id, survey_taken_id, plevel, computed_at)
		VALUES ($1, $2, $3, $4)
		RETURNING id, created_at, updated_at
	`, userID, surveyTakenID, plevel, computedAt)

	var p UserPLevel
	p.UserID = userID
	p.SurveyTakenID = surveyTakenID
	p.PLevel = plevel
	p.ComputedAt = computedAt
	if err := row.Scan(&p.ID, &p.CreatedAt, &p.UpdatedAt); err != nil {
		return nil, err
	}
	return &p, nil
}
