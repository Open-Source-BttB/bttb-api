package models

import (
	"bttb/db"
	"database/sql"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/tidwall/gjson"
)

type SurveyResponse struct {
	ID           int64           `json:"id"`
	UserEmail    string          `json:"user_email"`
	ResponseID   string          `json:"response_id"`
	ResponseJSON json.RawMessage `json:"response_json"`
	CreatedAt    time.Time       `json:"created_at"`
	UpdatedAt    time.Time       `json:"updated_at"`
}

type ResolvedAnswer struct {
	QuestionID   string   `json:"question_id"`
	QuestionText string   `json:"question_text"`
	Answers      []string `json:"answers"`
	Position     *int     `json:"position,omitempty"`
}

type SurveyResponseContext struct {
	Email        string           `json:"email"`
	SurveyID     string           `json:"survey_id"`
	ResponseID   string           `json:"response_id"`
	CollectorID  string           `json:"collector_id"`
	Resolved     []ResolvedAnswer `json:"resolved"`
	ContextText  string           `json:"context_text"`
	ResponseJSON json.RawMessage  `json:"response_json"`
}

func GetSurveyResponseByEmail(email string) (*SurveyResponse, error) {
	row := db.DB.QueryRow(`
		SELECT id, user_email, response_id, response_json, created_at, updated_at
		FROM sm_survey_responses
		WHERE user_email = $1
		ORDER BY COALESCE(NULLIF(response_json->>'captured_at', '')::timestamptz, updated_at) DESC, updated_at DESC, created_at DESC, id DESC
		LIMIT 1
	`, email)
	var r SurveyResponse
	if err := row.Scan(&r.ID, &r.UserEmail, &r.ResponseID, &r.ResponseJSON, &r.CreatedAt, &r.UpdatedAt); err != nil {
		return nil, err
	}
	return &r, nil
}

func UpsertSurveyResponseByEmail(email string, responseID string, payload json.RawMessage) (*SurveyResponse, error) {
	row := db.DB.QueryRow(`
		INSERT INTO sm_survey_responses (user_email, response_id, response_json)
		VALUES ($1, $2, $3)
		ON CONFLICT (user_email, response_id)
		DO UPDATE SET
			response_json = EXCLUDED.response_json,
			updated_at = NOW()
		RETURNING id, created_at, updated_at
	`, email, responseID, payload)
	var r SurveyResponse
	r.UserEmail = email
	r.ResponseID = responseID
	r.ResponseJSON = payload
	if err := row.Scan(&r.ID, &r.CreatedAt, &r.UpdatedAt); err != nil {
		return nil, err
	}
	return &r, nil
}

func SurveyResponseExists(email string) (bool, error) {
	row := db.DB.QueryRow(`
		SELECT 1 FROM sm_survey_responses WHERE user_email = $1 LIMIT 1
	`, email)
	var ok int
	if err := row.Scan(&ok); err != nil {
		if err == sql.ErrNoRows {
			return false, nil
		}
		return false, err
	}
	return ok == 1, nil
}

func GetSurveyResponseContextByEmail(email string) (*SurveyResponseContext, error) {
	record, err := GetSurveyResponseByEmail(strings.TrimSpace(email))
	if err != nil {
		return nil, err
	}

	surveyID := gjson.GetBytes(record.ResponseJSON, "survey_id").String()
	if surveyID == "" {
		return nil, fmt.Errorf("survey_id missing from response_json")
	}

	questionTextMap, optionTextMap, questionPositionMap, err := loadSurveyQuestionMappings(surveyID)
	if err != nil {
		return nil, err
	}

	resolved := resolveAnswers(record.ResponseJSON, questionTextMap, optionTextMap, questionPositionMap)
	contextText := buildContextText(resolved)

	return &SurveyResponseContext{
		Email:        email,
		SurveyID:     surveyID,
		ResponseID:   gjson.GetBytes(record.ResponseJSON, "response_id").String(),
		CollectorID:  gjson.GetBytes(record.ResponseJSON, "collector_id").String(),
		Resolved:     resolved,
		ContextText:  contextText,
		ResponseJSON: record.ResponseJSON,
	}, nil
}

func loadSurveyQuestionMappings(surveyID string) (map[string]string, map[string]map[string]string, map[string]*int, error) {
	rows, err := db.DB.Query(`
		SELECT q.id, q.question_id, q.question_text, q.position, o.option_id, o.option_text
		FROM sm_survey_questions q
		LEFT JOIN sm_survey_question_options o ON o.smq_id = q.id
		WHERE q.sms_id = $1
	`, surveyID)
	if err != nil {
		return nil, nil, nil, err
	}
	defer rows.Close()

	questionText := make(map[string]string)
	optionText := make(map[string]map[string]string)
	questionPosition := make(map[string]*int)
	for rows.Next() {
		var (
			dbID        int64
			questionID  string
			questionTxt sql.NullString
			position    sql.NullInt32
			optionID    sql.NullString
			optionTxt   sql.NullString
		)
		if err := rows.Scan(&dbID, &questionID, &questionTxt, &position, &optionID, &optionTxt); err != nil {
			return nil, nil, nil, err
		}
		if questionTxt.Valid && strings.TrimSpace(questionTxt.String) != "" {
			questionText[questionID] = questionTxt.String
		} else if _, ok := questionText[questionID]; !ok {
			questionText[questionID] = questionID
		}
		if position.Valid {
			value := int(position.Int32)
			questionPosition[questionID] = &value
		}

		if optionID.Valid && optionTxt.Valid {
			if _, ok := optionText[questionID]; !ok {
				optionText[questionID] = make(map[string]string)
			}
			optionText[questionID][optionID.String] = optionTxt.String
		}
	}
	if err := rows.Err(); err != nil {
		return nil, nil, nil, err
	}
	return questionText, optionText, questionPosition, nil
}

func resolveAnswers(responseJSON []byte, questionText map[string]string, optionText map[string]map[string]string, questionPosition map[string]*int) []ResolvedAnswer {
	answers := []ResolvedAnswer{}
	answerData := gjson.GetBytes(responseJSON, "answers")
	if !answerData.Exists() {
		return answers
	}

	answerData.ForEach(func(_, answer gjson.Result) bool {
		questionID := answer.Get("question_id").String()
		if questionID == "" {
			return true
		}

		answerTexts := []string{}
		choiceIDs := answer.Get("choice_ids")
		choiceIDs.ForEach(func(_, choice gjson.Result) bool {
			value := choice.String()
			if value == "" {
				return true
			}
			if opts, ok := optionText[questionID]; ok {
				if text, found := opts[value]; found {
					answerTexts = append(answerTexts, text)
					return true
				}
			}
			answerTexts = append(answerTexts, value)
			return true
		})

		if text := strings.TrimSpace(answer.Get("text").String()); text != "" {
			answerTexts = append(answerTexts, text)
		}

		answers = append(answers, ResolvedAnswer{
			QuestionID:   questionID,
			QuestionText: questionText[questionID],
			Answers:      answerTexts,
			Position:     questionPosition[questionID],
		})
		return true
	})

	sort.SliceStable(answers, func(i, j int) bool {
		leftPos := answers[i].Position
		rightPos := answers[j].Position
		if leftPos != nil && rightPos != nil && *leftPos != *rightPos {
			return *leftPos < *rightPos
		}
		if leftPos != nil && rightPos == nil {
			return true
		}
		if leftPos == nil && rightPos != nil {
			return false
		}
		return answers[i].QuestionID < answers[j].QuestionID
	})
	return answers
}

func buildContextText(resolved []ResolvedAnswer) string {
	var b strings.Builder
	for _, item := range resolved {
		b.WriteString(fmt.Sprintf("Q: %s\n", item.QuestionText))
		if len(item.Answers) == 0 {
			b.WriteString("A: (no answer)\n\n")
			continue
		}
		b.WriteString(fmt.Sprintf("A: %s\n\n", strings.Join(item.Answers, "; ")))
	}
	return strings.TrimSpace(b.String())
}
