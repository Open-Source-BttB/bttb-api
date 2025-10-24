package models

import (
	"bttb/db"
	"time"
)

type SurveyQuestionOption struct {
	ID               int       `json:"id"`
	SurveyQuestionID int       `json:"survey_question_id"`
	Option           string    `json:"option"`
	OrderIndex       int       `json:"order_index"`
	CreatedAt        time.Time `json:"created_at"`
	UpdatedAt        time.Time `json:"updated_at"`
}

func ListSurveyQuestionOptions(questionID int) ([]SurveyQuestionOption, error) {
	rows, err := db.DB.Query(`
        SELECT id, survey_question_id, option, order_index, created_at, updated_at
        FROM survey_question_options WHERE survey_question_id = $1 ORDER BY order_index ASC, id ASC
    `, questionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := []SurveyQuestionOption{}
	for rows.Next() {
		var o SurveyQuestionOption
		if err := rows.Scan(&o.ID, &o.SurveyQuestionID, &o.Option, &o.OrderIndex, &o.CreatedAt, &o.UpdatedAt); err != nil {
			return nil, err
		}
		items = append(items, o)
	}
	return items, nil
}

func (o *SurveyQuestionOption) Save() error {
	row := db.DB.QueryRow(`
        INSERT INTO survey_question_options (survey_question_id, option, order_index)
        VALUES ($1, $2, $3)
        RETURNING id, created_at, updated_at
    `, o.SurveyQuestionID, o.Option, o.OrderIndex)
	return row.Scan(&o.ID, &o.CreatedAt, &o.UpdatedAt)
}

func (o *SurveyQuestionOption) Update() error {
	row := db.DB.QueryRow(`
        UPDATE survey_question_options SET option = $1, order_index = $2, updated_at = NOW() WHERE id = $3 RETURNING updated_at
    `, o.Option, o.OrderIndex, o.ID)
	return row.Scan(&o.UpdatedAt)
}

func (o *SurveyQuestionOption) Delete() error {
	_, err := db.DB.Exec(`DELETE FROM survey_question_options WHERE id = $1`, o.ID)
	return err
}
