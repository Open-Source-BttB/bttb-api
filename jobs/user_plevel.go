package jobs

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"time"

	"bttb/db"
	"bttb/models"
)

var (
	listSurveyQuestions       = models.ListSurveyQuestions
	listSurveyQuestionOptions = models.ListSurveyQuestionOptions
)

const (
	spiritualCheckupAlias        = "spiritual-checkup"
	deathQuestionOrderIndex      = 1
	bibleEngagementOrderIndex    = 2
	discipleOthersOrderIndex     = 3
	deathSavedByGraceOptionIndex = 4
	bibleEngagementMaxLowIndex   = 4
	discipleWeeklyOptionIndex    = 4
	discipleDailyOptionIndex     = 5
)

type UserPLevelJob struct {
	SurveyTakenID string
}

func (j UserPLevelJob) Execute() error {
	return computeAndStoreUserPLevel(j.SurveyTakenID)
}

func EnqueueUserPLevelJob(surveyTakenID string) {
	job := UserPLevelJob{SurveyTakenID: surveyTakenID}
	select {
	case JobQueue <- job:
	default:
		log.Printf("Job queue is full, dropping user plevel job for survey_taken: %s", surveyTakenID)
	}
}

func computeAndStoreUserPLevel(surveyTakenID string) error {
	take, err := models.GetSurveyTakenByID(surveyTakenID)
	if err != nil {
		return err
	}
	if take.CompletedAt == nil {
		return nil
	}

	surveyID, err := resolveSpiritualCheckupSurveyID()
	if err != nil {
		return err
	}
	if surveyID == "" || take.SurveyID != surveyID {
		return nil
	}

	plevel, err := computePLevelForTake(take.SurveyID, take.ID)
	if err != nil || plevel == "" {
		return err
	}

	computedAt := *take.CompletedAt
	return storePLevelIfChanged(take.UserID, take.SurveyID, take.ID, plevel, computedAt)
}

func resolveSpiritualCheckupSurveyID() (string, error) {
	id, err := models.ResolveAlias("survey", spiritualCheckupAlias)
	if err != nil {
		if err == sql.ErrNoRows {
			return "", nil
		}
		return "", err
	}
	return id, nil
}

func computePLevelForTake(surveyID string, surveyTakenID string) (string, error) {
	answers, err := models.ListSurveyTakenAnswers(surveyTakenID)
	if err != nil {
		return "", err
	}
	return computePLevelForSurveyAnswers(surveyID, answers)
}

func computePLevelForSurveyAnswers(surveyID string, answers []models.SurveyTakenAnswer) (string, error) {
	questions, err := listSurveyQuestions(surveyID)
	if err != nil {
		return "", err
	}
	questionByOrder := map[int]models.SurveyQuestion{}
	for _, q := range questions {
		questionByOrder[q.OrderIndex] = q
	}

	deathQ, ok := questionByOrder[deathQuestionOrderIndex]
	if !ok {
		return "", fmt.Errorf("plevel: missing death question order_index=%d", deathQuestionOrderIndex)
	}
	bibleQ, ok := questionByOrder[bibleEngagementOrderIndex]
	if !ok {
		return "", fmt.Errorf("plevel: missing bible engagement question order_index=%d", bibleEngagementOrderIndex)
	}
	discipleQ, ok := questionByOrder[discipleOthersOrderIndex]
	if !ok {
		return "", fmt.Errorf("plevel: missing disciple question order_index=%d", discipleOthersOrderIndex)
	}

	answerMap := map[int]models.SurveyTakenAnswer{}
	for _, a := range answers {
		answerMap[a.SurveyQuestionID] = a
	}

	deathOrder, err := optionOrderIndexForAnswer(deathQ.ID, answerMap[deathQ.ID])
	if err != nil {
		return "", err
	}
	bibleOrder, err := optionOrderIndexForAnswer(bibleQ.ID, answerMap[bibleQ.ID])
	if err != nil {
		return "", err
	}
	discipleOrder, err := optionOrderIndexForAnswer(discipleQ.ID, answerMap[discipleQ.ID])
	if err != nil {
		return "", err
	}

	if deathOrder != deathSavedByGraceOptionIndex {
		return "P1", nil
	}
	if bibleOrder <= bibleEngagementMaxLowIndex {
		return "P2", nil
	}
	if discipleOrder == discipleWeeklyOptionIndex || discipleOrder == discipleDailyOptionIndex {
		return "P4", nil
	}
	return "P3", nil
}

func optionOrderIndexForAnswer(questionID int, answer models.SurveyTakenAnswer) (int, error) {
	if len(answer.SurveyQuestionOptionID) == 0 {
		return 0, fmt.Errorf("plevel: missing answer options for question_id=%d", questionID)
	}
	optionID := answer.SurveyQuestionOptionID[0]
	options, err := listSurveyQuestionOptions(questionID)
	if err != nil {
		return 0, err
	}
	for _, opt := range options {
		if opt.ID == optionID {
			return opt.OrderIndex, nil
		}
	}
	return 0, fmt.Errorf("plevel: option not found question_id=%d option_id=%d", questionID, optionID)
}

func storePLevelIfChanged(userID string, surveyID string, surveyTakenID string, plevel string, computedAt time.Time) error {
	latest, err := models.GetLatestUserPLevelForSurvey(userID, surveyID)
	if err != nil {
		return err
	}
	if latest != nil && latest.PLevel == plevel {
		return nil
	}
	_, err = models.InsertUserPLevel(userID, surveyTakenID, plevel, computedAt)
	return err
}

func RunUserPLevelBackfill(ctx context.Context) error {
	surveyID, err := resolveSpiritualCheckupSurveyID()
	if err != nil {
		return err
	}
	if surveyID == "" {
		return nil
	}

	rows, err := db.DB.QueryContext(ctx, `
		SELECT id, user_id, survey_id, completed_at
		FROM survey_taken
		WHERE survey_id = $1 AND completed_at IS NOT NULL
		ORDER BY completed_at ASC
	`, surveyID)
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var (
			takeID    string
			userID    string
			sID       string
			completed time.Time
		)
		if err := rows.Scan(&takeID, &userID, &sID, &completed); err != nil {
			return err
		}
		plevel, err := computePLevelForTake(sID, takeID)
		if err != nil || plevel == "" {
			if err != nil {
				return err
			}
			continue
		}
		if err := storePLevelIfChanged(userID, sID, takeID, plevel, completed); err != nil {
			return err
		}
	}

	return rows.Err()
}
