package models

import (
	"bttb/db"
	"database/sql"
	"time"
)

type SurveyTaken struct {
	ID                     string     `json:"id"`
	UserID                 string     `json:"user_id"`
	SurveyID               string     `json:"survey_id"`
	StartedAt              time.Time  `json:"started_at"`
	CompletedAt            *time.Time `json:"completed_at"`
	LastAnsweredQuestionID *int       `json:"last_answered_question_id"`
	CreatedAt              time.Time  `json:"created_at"`
	UpdatedAt              time.Time  `json:"updated_at"`
}

func StartOrGetSurveyTaken(userID string, surveyID string) (*SurveyTaken, error) {
	row := db.DB.QueryRow(`
		SELECT id, user_id, survey_id, started_at, completed_at, last_answered_question_id, created_at, updated_at
		FROM survey_taken
		WHERE user_id = $1 AND survey_id = $2 AND completed_at IS NULL
		ORDER BY started_at DESC
		LIMIT 1
	`, userID, surveyID)
	var t SurveyTaken
	var completed sql.NullTime
	var lastQ sql.NullInt32
	if err := row.Scan(&t.ID, &t.UserID, &t.SurveyID, &t.StartedAt, &completed, &lastQ, &t.CreatedAt, &t.UpdatedAt); err == nil {
		if completed.Valid {
			v := completed.Time
			t.CompletedAt = &v
		}
		if lastQ.Valid {
			v := int(lastQ.Int32)
			t.LastAnsweredQuestionID = &v
		}
		return &t, nil
	}

	row = db.DB.QueryRow(`
		INSERT INTO survey_taken (user_id, survey_id)
		VALUES ($1, $2)
		RETURNING id, started_at, created_at, updated_at
	`, userID, surveyID)
	if err := row.Scan(&t.ID, &t.StartedAt, &t.CreatedAt, &t.UpdatedAt); err != nil {
		return nil, err
	}
	t.UserID = userID
	t.SurveyID = surveyID
	return &t, nil
}

func GetSurveyTakenByID(id string) (*SurveyTaken, error) {
	row := db.DB.QueryRow(`
		SELECT id, user_id, survey_id, started_at, completed_at, last_answered_question_id, created_at, updated_at
		FROM survey_taken WHERE id = $1
	`, id)
	var t SurveyTaken
	var completed sql.NullTime
	var lastQ sql.NullInt32
	if err := row.Scan(&t.ID, &t.UserID, &t.SurveyID, &t.StartedAt, &completed, &lastQ, &t.CreatedAt, &t.UpdatedAt); err != nil {
		return nil, err
	}
	if completed.Valid {
		v := completed.Time
		t.CompletedAt = &v
	}
	if lastQ.Valid {
		v := int(lastQ.Int32)
		t.LastAnsweredQuestionID = &v
	}
	return &t, nil
}

func (t *SurveyTaken) Complete() error {
	row := db.DB.QueryRow(`
		UPDATE survey_taken SET completed_at = NOW(), updated_at = NOW() WHERE id = $1 RETURNING completed_at, updated_at
	`, t.ID)
	var completed time.Time
	if err := row.Scan(&completed, &t.UpdatedAt); err != nil {
		return err
	}
	t.CompletedAt = &completed
	return nil
}

func (t *SurveyTaken) SetLastAnsweredQuestionID(questionID int) error {
	row := db.DB.QueryRow(`
		UPDATE survey_taken SET last_answered_question_id = $1, updated_at = NOW() WHERE id = $2 RETURNING updated_at
	`, questionID, t.ID)
	if err := row.Scan(&t.UpdatedAt); err != nil {
		return err
	}
	t.LastAnsweredQuestionID = &questionID
	return nil
}

// AreRequiredQuestionsAnswered returns true if all required questions for this take's survey have an answer row
func AreRequiredQuestionsAnswered(surveyTakenID string) (bool, error) {
	// total required
	row := db.DB.QueryRow(`
        SELECT COALESCE(req.total_required, 0) AS total_required,
               COALESCE(ans.answered_required, 0) AS answered_required
        FROM (
            SELECT COUNT(*) AS total_required
            FROM survey_questions q
            JOIN survey_taken t ON t.survey_id = q.survey_id
            WHERE t.id = $1 AND q.required = TRUE
        ) req,
        (
            SELECT COUNT(*) AS answered_required
            FROM survey_taken_answers a
            JOIN survey_questions q ON q.id = a.survey_question_id
            WHERE a.survey_taken_id = $1 AND q.required = TRUE
        ) ans
    `, surveyTakenID)
	var totalRequired, answeredRequired int
	if err := row.Scan(&totalRequired, &answeredRequired); err != nil {
		return false, err
	}
	if totalRequired == 0 {
		// no required questions -> consider satisfied
		return true, nil
	}
	return answeredRequired >= totalRequired, nil
}

// IsLastQuestionInSurvey checks if the given question is the last by order_index within its survey
func IsLastQuestionInSurvey(questionID int) (bool, error) {
	row := db.DB.QueryRow(`
        SELECT q.order_index = (
            SELECT MAX(order_index) FROM survey_questions WHERE survey_id = q.survey_id
        ) AS is_last
        FROM survey_questions q
        WHERE q.id = $1
    `, questionID)
	var isLast sql.NullBool
	if err := row.Scan(&isLast); err != nil {
		return false, err
	}
	return isLast.Valid && isLast.Bool, nil
}

type SurveyProgress struct {
	AnsweredCount   int     `json:"answered_count"`
	TotalQuestions  int     `json:"total_questions"`
	PercentComplete float64 `json:"percent_complete"`
}

func GetSurveyProgress(surveyTakenID string) (*SurveyProgress, error) {
	row := db.DB.QueryRow(`
		SELECT s.count_q, a.count_a FROM (
			SELECT COUNT(*) AS count_q
			FROM survey_questions q
			JOIN survey_taken t ON t.survey_id = q.survey_id
			WHERE t.id = $1
		) s,
		(
			SELECT COUNT(*) AS count_a FROM survey_taken_answers WHERE survey_taken_id = $1
		) a
	`, surveyTakenID)
	var totalQ, answered int
	if err := row.Scan(&totalQ, &answered); err != nil {
		return nil, err
	}
	var percent float64
	if totalQ > 0 {
		percent = float64(answered) / float64(totalQ)
	}
	return &SurveyProgress{AnsweredCount: answered, TotalQuestions: totalQ, PercentComplete: percent}, nil
}

func ListUserSurveyTakes(userID string, surveyID string) ([]SurveyTaken, error) {
	rows, err := db.DB.Query(`
		SELECT id, user_id, survey_id, started_at, completed_at, last_answered_question_id, created_at, updated_at
		FROM survey_taken WHERE user_id = $1 AND survey_id = $2 ORDER BY started_at DESC
	`, userID, surveyID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []SurveyTaken{}
	for rows.Next() {
		var t SurveyTaken
		var completed sql.NullTime
		var lastQ sql.NullInt32
		if err := rows.Scan(&t.ID, &t.UserID, &t.SurveyID, &t.StartedAt, &completed, &lastQ, &t.CreatedAt, &t.UpdatedAt); err != nil {
			return nil, err
		}
		if completed.Valid {
			v := completed.Time
			t.CompletedAt = &v
		}
		if lastQ.Valid {
			v := int(lastQ.Int32)
			t.LastAnsweredQuestionID = &v
		}
		items = append(items, t)
	}
	return items, nil
}

// GetLatestSurveyTakenForUser gets the latest survey taken for a user and survey (completed or not)
// If none exists, creates a new one
func GetLatestSurveyTakenForUser(userID string, surveyID string) (*SurveyTaken, error) {
	row := db.DB.QueryRow(`
		SELECT id, user_id, survey_id, started_at, completed_at, last_answered_question_id, created_at, updated_at
		FROM survey_taken
		WHERE user_id = $1 AND survey_id = $2
		ORDER BY started_at DESC
		LIMIT 1
	`, userID, surveyID)
	var t SurveyTaken
	var completed sql.NullTime
	var lastQ sql.NullInt32
	if err := row.Scan(&t.ID, &t.UserID, &t.SurveyID, &t.StartedAt, &completed, &lastQ, &t.CreatedAt, &t.UpdatedAt); err == nil {
		if completed.Valid {
			v := completed.Time
			t.CompletedAt = &v
		}
		if lastQ.Valid {
			v := int(lastQ.Int32)
			t.LastAnsweredQuestionID = &v
		}
		return &t, nil
	}

	// If no existing take found, create a new one
	row = db.DB.QueryRow(`
		INSERT INTO survey_taken (user_id, survey_id)
		VALUES ($1, $2)
		RETURNING id, started_at, created_at, updated_at
	`, userID, surveyID)
	if err := row.Scan(&t.ID, &t.StartedAt, &t.CreatedAt, &t.UpdatedAt); err != nil {
		return nil, err
	}
	t.UserID = userID
	t.SurveyID = surveyID
	return &t, nil
}
