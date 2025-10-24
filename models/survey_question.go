package models

import (
	"bttb/db"
	"time"
)

type SurveyQuestion struct {
	ID         int       `json:"id"`
	SurveyID   string    `json:"survey_id"`
	Question   string    `json:"question"`
	OrderIndex int       `json:"order_index"`
	Type       string    `json:"type"`
	Required   bool      `json:"required"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

func ListSurveyQuestions(surveyID string) ([]SurveyQuestion, error) {
	rows, err := db.DB.Query(`
        SELECT id, survey_id, question, order_index, type, required, created_at, updated_at
        FROM survey_questions WHERE survey_id = $1 ORDER BY order_index ASC, id ASC
	`, surveyID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := []SurveyQuestion{}
	for rows.Next() {
		var q SurveyQuestion
		if err := rows.Scan(&q.ID, &q.SurveyID, &q.Question, &q.OrderIndex, &q.Type, &q.Required, &q.CreatedAt, &q.UpdatedAt); err != nil {
			return nil, err
		}
		items = append(items, q)
	}
	return items, nil
}

func (q *SurveyQuestion) Save() error {
	row := db.DB.QueryRow(`
        INSERT INTO survey_questions (survey_id, question, order_index, type, required)
        VALUES ($1, $2, $3, $4, $5)
        RETURNING id, created_at, updated_at
    `, q.SurveyID, q.Question, q.OrderIndex, q.Type, q.Required)
	return row.Scan(&q.ID, &q.CreatedAt, &q.UpdatedAt)
}

func (q *SurveyQuestion) Update() error {
	row := db.DB.QueryRow(`
        UPDATE survey_questions SET question = $1, order_index = $2, type = $3, required = $4, updated_at = NOW() WHERE id = $5 RETURNING updated_at
    `, q.Question, q.OrderIndex, q.Type, q.Required, q.ID)
	return row.Scan(&q.UpdatedAt)
}

func (q *SurveyQuestion) Delete() error {
	_, err := db.DB.Exec(`DELETE FROM survey_questions WHERE id = $1`, q.ID)
	return err
}

// GetSurveyQuestionByID fetches one question
func GetSurveyQuestionByID(id int) (*SurveyQuestion, error) {
	row := db.DB.QueryRow(`
        SELECT id, survey_id, question, order_index, type, required, created_at, updated_at
        FROM survey_questions WHERE id = $1
    `, id)
	var q SurveyQuestion
	if err := row.Scan(&q.ID, &q.SurveyID, &q.Question, &q.OrderIndex, &q.Type, &q.Required, &q.CreatedAt, &q.UpdatedAt); err != nil {
		return nil, err
	}
	return &q, nil
}
