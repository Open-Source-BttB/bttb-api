package surveymonkey

import (
	"context"
	"encoding/json"
	"log"
	"net/mail"
	"strings"
	"time"

	"bttb/integrations/survey-monkey/client"
	smmodels "bttb/integrations/survey-monkey/models"

	"github.com/tidwall/gjson"
)

type SyncResult struct {
	NewUserEmailCandidates []string
	SurveyID               string
	SurveyName             string
	CandidateCapturedAt    map[string]string
}

type surveyQuestionMeta struct {
	ID      string
	Family  string
	Heading string
}

func ProcessRecentResponses(ctx context.Context, surveyID string, since time.Time) (SyncResult, error) {
	orgConfig, err := smmodels.GetOrganizationConfig("default")
	if err != nil {
		return SyncResult{CandidateCapturedAt: map[string]string{}}, err
	}
	return ProcessResponsesWithinPeriod(ctx, surveyID, orgConfig.AccessToken, orgConfig.APIBaseURL, since, nil)
}

func ProcessResponsesWithinPeriod(ctx context.Context, surveyID string, accessToken string, apiBaseURL string, since time.Time, until *time.Time) (SyncResult, error) {
	result := SyncResult{
		CandidateCapturedAt: map[string]string{},
	}

	log.Printf("SurveyMonkey: processing recent responses for survey %s since %s", surveyID, since.UTC().Format(time.RFC3339))

	if strings.TrimSpace(surveyID) == "" {
		return result, nil
	}
	result.SurveyID = strings.TrimSpace(surveyID)

	apiClient, err := client.NewClient(accessToken, apiBaseURL)
	if err != nil {
		return result, err
	}

	questionMeta, surveyName, err := syncSurveyDefinition(ctx, apiClient, surveyID)
	if err != nil {
		return result, err
	}
	result.SurveyName = surveyName

	collectors, err := apiClient.ListSurveyCollectors(ctx, surveyID)
	if err != nil {
		return result, err
	}

	startModified := since.UTC().Format(time.RFC3339)
	opts := client.CollectorResponsesOptions{
		StartModifiedAt: &startModified,
	}
	simple := true
	opts.Simple = &simple

	newUserSet := map[string]bool{}
	for _, collector := range collectors {
		responses, err := apiClient.ListCollectorResponsesBulk(ctx, collector.ID, opts)
		if err != nil {
			log.Printf("SurveyMonkey: failed to fetch collector responses for %s: %v", collector.ID, err)
			continue
		}

		for _, raw := range responses {
			capturedAt := extractResponseCapturedAt(raw)
			responsePayload, respondentEmail := buildResponsePayload(raw, surveyID, collector.ID, questionMeta)
			if respondentEmail == "" {
				continue
			}
			respondentEmail = strings.ToLower(strings.TrimSpace(respondentEmail))

			if until != nil && !capturedAt.IsZero() && capturedAt.After(until.UTC()) {
				continue
			}

			if err := storeSurveyResponse(respondentEmail, responsePayload); err != nil {
				log.Printf("SurveyMonkey: failed to store response for %s: %v", respondentEmail, err)
				continue
			}

			if !capturedAt.IsZero() {
				existing := strings.TrimSpace(result.CandidateCapturedAt[respondentEmail])
				if existing == "" {
					result.CandidateCapturedAt[respondentEmail] = capturedAt.UTC().Format(time.RFC3339)
				} else if existingTime, err := time.Parse(time.RFC3339, existing); err != nil || capturedAt.After(existingTime) {
					result.CandidateCapturedAt[respondentEmail] = capturedAt.UTC().Format(time.RFC3339)
				}
			}

			if newUserSet[respondentEmail] {
				continue
			}
			newUserSet[respondentEmail] = true
			result.NewUserEmailCandidates = append(result.NewUserEmailCandidates, respondentEmail)
		}
	}

	return result, nil
}

func syncSurveyDefinition(ctx context.Context, apiClient *client.Client, surveyID string) (map[string]surveyQuestionMeta, string, error) {
	detail, err := apiClient.GetSurveyDetails(ctx, surveyID)
	if err != nil {
		return nil, "", err
	}
	surveyName := detail.Title
	if strings.TrimSpace(surveyName) == "" {
		surveyName = surveyID
	}
	if _, err := smmodels.UpsertSurvey(surveyID, surveyName); err != nil {
		return nil, "", err
	}

	detailQuestionMap := client.IndexSurveyDetailQuestions(detail)

	pages, err := apiClient.ListSurveyPages(ctx, surveyID)
	if err != nil {
		return nil, "", err
	}

	questionMeta := make(map[string]surveyQuestionMeta)
	for pageIndex, page := range pages {
		pageQuestions, err := apiClient.ListSurveyPageQuestions(ctx, surveyID, page.ID)
		if err != nil {
			log.Printf("SurveyMonkey: failed to list questions for page %s: %v", page.ID, err)
			continue
		}
		mergedQuestions := client.MergeSurveyQuestions(pageQuestions, detailQuestionMap)
		pageOrder := page.Position
		if pageOrder <= 0 {
			pageOrder = pageIndex + 1
		}
		for questionIndex, question := range mergedQuestions {
			qText := strings.TrimSpace(question.Heading)
			family := strings.TrimSpace(question.Family)
			questionMeta[question.ID] = surveyQuestionMeta{
				ID:      question.ID,
				Family:  family,
				Heading: qText,
			}

			questionOrder := question.Position
			if questionOrder <= 0 {
				questionOrder = questionIndex + 1
			}
			// simple way to keep global ordering across pages while preserving order inside each page
			// 1000 is just a safe gap (surveys have far fewer than 1000 questions per page)
			combinedPosition := pageOrder*1000 + questionOrder
			qRecord, err := smmodels.UpsertSurveyQuestion(surveyID, question.ID, qText, &combinedPosition)
			if err != nil {
				log.Printf("SurveyMonkey: failed to upsert question %s: %v", question.ID, err)
				continue
			}

			options := buildQuestionOptions(question)
			if err := smmodels.ReplaceSurveyQuestionOptions(qRecord.ID, options); err != nil {
				log.Printf("SurveyMonkey: failed to replace options for question %s: %v", question.ID, err)
			}
		}
	}

	return questionMeta, surveyName, nil
}

func buildQuestionOptions(question client.SurveyQuestion) []smmodels.SurveyQuestionOption {
	options := []smmodels.SurveyQuestionOption{}
	for _, choice := range question.Answers.Choices {
		options = append(options, smmodels.SurveyQuestionOption{
			OptionID:   choice.ID,
			OptionText: choice.Text,
		})
	}
	for _, row := range question.Answers.Rows {
		options = append(options, smmodels.SurveyQuestionOption{
			OptionID:   row.ID,
			OptionText: row.Text,
		})
	}
	for _, col := range question.Answers.Cols {
		options = append(options, smmodels.SurveyQuestionOption{
			OptionID:   col.ID,
			OptionText: col.Text,
		})
	}
	return options
}

func buildResponsePayload(raw json.RawMessage, surveyID string, collectorID string, questionMeta map[string]surveyQuestionMeta) (json.RawMessage, string) {
	responseID := gjson.GetBytes(raw, "id").String()
	capturedAt := extractResponseCapturedAt(raw)
	answers := []map[string]interface{}{}
	respondentEmail := ""

	pages := gjson.GetBytes(raw, "pages")
	if pages.Exists() {
		pages.ForEach(func(_, page gjson.Result) bool {
			questions := page.Get("questions")
			if !questions.Exists() {
				return true
			}
			questions.ForEach(func(_, question gjson.Result) bool {
				qID := question.Get("id").String()
				if qID == "" {
					return true
				}
				meta := questionMeta[qID]

				choiceIDs := []string{}
				textParts := []string{}
				answersList := question.Get("answers")
				answersList.ForEach(func(_, answer gjson.Result) bool {
					if value := strings.TrimSpace(answer.Get("choice_id").String()); value != "" {
						choiceIDs = append(choiceIDs, value)
					}
					if value := strings.TrimSpace(answer.Get("text").String()); value != "" {
						textParts = append(textParts, value)
					}

					return true
				})

				isEmailQuestion := false
				if respondentEmail == "" && len(textParts) > 0 && (meta.Family == "open_ended" || meta.Family == "single_choice") {
					for _, candidate := range textParts {
						candidate = strings.TrimSpace(candidate)
						if candidate == "" {
							continue
						}
						if isValidEmail(candidate) {
							respondentEmail = candidate
							isEmailQuestion = true
							break
						}
					}
				}
				if !isEmailQuestion {
					answerPayload := map[string]interface{}{
						"question_id": qID,
					}
					if len(choiceIDs) > 0 {
						answerPayload["choice_ids"] = choiceIDs
					}
					if len(textParts) > 0 {
						answerPayload["text"] = strings.Join(textParts, "; ")
					}
					answers = append(answers, answerPayload)
				}
				return true
			})
			return true
		})
	}

	payload := map[string]interface{}{
		"survey_id":    surveyID,
		"collector_id": collectorID,
		"response_id":  responseID,
		"answers":      answers,
	}
	if !capturedAt.IsZero() {
		payload["captured_at"] = capturedAt.UTC().Format(time.RFC3339)
	}
	rawPayload, _ := json.Marshal(payload)
	return rawPayload, respondentEmail
}

func isValidEmail(value string) bool {
	value = strings.TrimSpace(value)
	if value == "" {
		return false
	}
	parsed, err := mail.ParseAddress(value)
	if err != nil {
		return false
	}
	return parsed.Address == value
}

func storeSurveyResponse(email string, payload json.RawMessage) error {
	surveyID := strings.TrimSpace(gjson.GetBytes(payload, "survey_id").String())
	responseID := strings.TrimSpace(gjson.GetBytes(payload, "response_id").String())
	if surveyID == "" || responseID == "" {
		return nil
	}
	_, err := smmodels.UpsertSurveyResponseByEmail(email, surveyID, responseID, payload)
	return err
}

func extractResponseCapturedAt(raw json.RawMessage) time.Time {
	candidates := []string{
		strings.TrimSpace(gjson.GetBytes(raw, "date_modified").String()),
		strings.TrimSpace(gjson.GetBytes(raw, "date_created").String()),
	}
	for _, value := range candidates {
		if value == "" {
			continue
		}
		parsed, err := time.Parse(time.RFC3339, value)
		if err == nil {
			return parsed.UTC()
		}
	}
	return time.Time{}
}
