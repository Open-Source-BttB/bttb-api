package handlers

import (
	"database/sql"
	"fmt"
	"net/http"
	"sort"
	"strings"

	"bttb/db"
	smmodels "bttb/integrations/survey-monkey/models"

	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

type resolvedAnswer struct {
	QuestionID   string   `json:"question_id"`
	QuestionText string   `json:"question_text"`
	Answers      []string `json:"answers"`
	Position     *int     `json:"position,omitempty"`
}

func getResponseContext(c *gin.Context) {
	email := strings.TrimSpace(c.Query("email"))
	if email == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "email is required"})
		return
	}

	record, err := smmodels.GetSurveyResponseByEmail(email)
	if err != nil {
		if err == sql.ErrNoRows {
			c.JSON(http.StatusNotFound, gin.H{"error": "response not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	surveyID := gjson.GetBytes(record.ResponseJSON, "survey_id").String()
	if surveyID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "survey_id missing from response_json"})
		return
	}

	questionTextMap, optionTextMap, questionPositionMap, err := loadSurveyQuestionMappings(surveyID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	resolved := resolveAnswers(record.ResponseJSON, questionTextMap, optionTextMap, questionPositionMap)
	contextText := buildContextText(resolved)

	format := strings.TrimSpace(strings.ToLower(c.Query("format")))
	if format == "text" {
		c.String(http.StatusOK, contextText)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"email":         email,
		"survey_id":     surveyID,
		"response_id":   gjson.GetBytes(record.ResponseJSON, "response_id").String(),
		"collector_id":  gjson.GetBytes(record.ResponseJSON, "collector_id").String(),
		"resolved":      resolved,
		"context_text":  contextText,
		"response_json": record.ResponseJSON,
	})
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

func resolveAnswers(responseJSON []byte, questionText map[string]string, optionText map[string]map[string]string, questionPosition map[string]*int) []resolvedAnswer {
	answers := []resolvedAnswer{}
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

		answers = append(answers, resolvedAnswer{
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

func buildContextText(resolved []resolvedAnswer) string {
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
