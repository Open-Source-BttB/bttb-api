package models

import (
	"bttb/db"
	"database/sql"
	"time"
)

type Survey struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

func (s *Survey) Save() error {
	row := db.DB.QueryRow(`
		INSERT INTO surveys (name, description)
		VALUES ($1, $2)
		RETURNING id, created_at, updated_at
	`, s.Name, s.Description)
	return row.Scan(&s.ID, &s.CreatedAt, &s.UpdatedAt)
}

func (s *Survey) Update() error {
	row := db.DB.QueryRow(`
		UPDATE surveys SET name = $1, description = $2, updated_at = NOW()
		WHERE id = $3 RETURNING updated_at
	`, s.Name, s.Description, s.ID)
	return row.Scan(&s.UpdatedAt)
}

func (s *Survey) Delete() error {
	_, err := db.DB.Exec(`DELETE FROM surveys WHERE id = $1`, s.ID)
	return err
}

func GetSurveyByID(id string) (*Survey, error) {
	row := db.DB.QueryRow(`
		SELECT id, name, description, created_at, updated_at
		FROM surveys WHERE id = $1
	`, id)
	var s Survey
	if err := row.Scan(&s.ID, &s.Name, &s.Description, &s.CreatedAt, &s.UpdatedAt); err != nil {
		return nil, err
	}
	return &s, nil
}

func ListSurveys() ([]Survey, error) {
	rows, err := db.DB.Query(`
		SELECT id, name, description, created_at, updated_at
		FROM surveys ORDER BY created_at DESC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := []Survey{}
	for rows.Next() {
		var s Survey
		if err := rows.Scan(&s.ID, &s.Name, &s.Description, &s.CreatedAt, &s.UpdatedAt); err != nil {
			return nil, err
		}
		items = append(items, s)
	}
	return items, nil
}

// SurveyQuestionWithAnswer represents a question and its answer
type SurveyQuestionWithAnswer struct {
	Question   string
	AnswerText string
}

// SurveyWithQuestionsAndAnswers contains all data for a survey with user responses
type SurveyWithQuestionsAndAnswers struct {
	Survey      *Survey
	SurveyTaken *SurveyTaken
	Questions   []SurveyQuestion
	Answers     []SurveyTakenAnswer
	AnswerMap   map[int]*SurveyTakenAnswer
}

// GetSurveyWithQuestionsAndAnswers retrieves survey, questions, and user answers
// If createIfNotExists is true, creates a new survey_taken if none exists (for routes/UI)
// If createIfNotExists is false, returns nil if no survey_taken exists (for reading context)
func GetSurveyWithQuestionsAndAnswers(userID string, surveyID string, createIfNotExists bool) (*SurveyWithQuestionsAndAnswers, error) {
	// Get survey
	survey, err := GetSurveyByID(surveyID)
	if err != nil {
		return nil, err
	}

	// Get latest survey taken for this user
	var surveyTaken *SurveyTaken
	if createIfNotExists {
		// Create if not exists (for routes/UI)
		surveyTaken, err = GetLatestSurveyTakenForUser(userID, surveyID)
		if err != nil {
			return nil, err
		}
	} else {
		// Read-only, don't create (for context building)
		surveyTakens, err := ListUserSurveyTakes(userID, surveyID)
		if err != nil {
			return nil, err
		}
		if len(surveyTakens) == 0 {
			return nil, nil // No survey taken yet
		}
		surveyTaken = &surveyTakens[0] // Latest is first
	}

	// Get all questions for this survey
	questions, err := ListSurveyQuestions(surveyID)
	if err != nil {
		return nil, err
	}

	// Get all answers for this survey taken
	answers, err := ListSurveyTakenAnswers(surveyTaken.ID)
	if err != nil {
		return nil, err
	}

	// Create a map of question ID to answer for quick lookup
	answerMap := make(map[int]*SurveyTakenAnswer)
	for i := range answers {
		answerMap[answers[i].SurveyQuestionID] = &answers[i]
	}

	return &SurveyWithQuestionsAndAnswers{
		Survey:      survey,
		SurveyTaken: surveyTaken,
		Questions:   questions,
		Answers:     answers,
		AnswerMap:   answerMap,
	}, nil
}

// GetSurveyQuestionsAndAnswersByAlias retrieves the latest taken survey questions and answers for a user by survey alias
// Returns only questions that have been answered
func GetSurveyQuestionsAndAnswersByAlias(userID string, surveyAlias string) ([]SurveyQuestionWithAnswer, error) {
	// Resolve survey alias to ID
	surveyID, err := ResolveAlias("survey", surveyAlias)
	if err != nil {
		if err == sql.ErrNoRows {
			return []SurveyQuestionWithAnswer{}, nil
		}
		return nil, err
	}

	// Get survey with questions and answers (don't create if not exists)
	data, err := GetSurveyWithQuestionsAndAnswers(userID, surveyID, false)
	if err != nil {
		return nil, err
	}
	if data == nil {
		// No survey taken yet
		return []SurveyQuestionWithAnswer{}, nil
	}

	// Build the result with only answered questions
	result := []SurveyQuestionWithAnswer{}
	for _, q := range data.Questions {
		answer := data.AnswerMap[q.ID]
		if answer == nil {
			continue
		}

		var answerText string
		if answer.AnswerText != nil && *answer.AnswerText != "" {
			answerText = *answer.AnswerText
		} else if len(answer.SurveyQuestionOptionID) > 0 {
			// Get option text(s)
			opts, err := ListSurveyQuestionOptions(q.ID)
			if err == nil {
				for idx, optionID := range answer.SurveyQuestionOptionID {
					for _, opt := range opts {
						if opt.ID == optionID {
							if idx > 0 {
								answerText += ", "
							}
							answerText += opt.Option
							break
						}
					}
				}
			}
		}

		if answerText != "" {
			result = append(result, SurveyQuestionWithAnswer{
				Question:   q.Question,
				AnswerText: answerText,
			})
		}
	}

	return result, nil
}
