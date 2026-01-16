package jobs

import (
	"testing"

	"bttb/models"
)

type surveyFixtures struct {
	questions []models.SurveyQuestion
	options   map[int][]models.SurveyQuestionOption
	optionIDs map[int]map[int]int
}

func buildSurveyFixtures() surveyFixtures {
	questions := []models.SurveyQuestion{
		{ID: 10, SurveyID: "survey", OrderIndex: 1},
		{ID: 11, SurveyID: "survey", OrderIndex: 2},
		{ID: 12, SurveyID: "survey", OrderIndex: 3},
	}

	options := map[int][]models.SurveyQuestionOption{}
	optionIDs := map[int]map[int]int{}

	addOptions := func(questionID int, maxOrder int, startID int) {
		optionIDs[questionID] = map[int]int{}
		for order := 1; order <= maxOrder; order++ {
			id := startID + order
			options[questionID] = append(options[questionID], models.SurveyQuestionOption{
				ID:               id,
				SurveyQuestionID: questionID,
				OrderIndex:       order,
			})
			optionIDs[questionID][order] = id
		}
	}

	addOptions(10, 7, 100) // death question options
	addOptions(11, 8, 200) // bible engagement options
	addOptions(12, 5, 300) // disciple others options

	return surveyFixtures{
		questions: questions,
		options:   options,
		optionIDs: optionIDs,
	}
}

func withSurveyFixtures(t *testing.T, fixtures surveyFixtures, fn func()) {
	t.Helper()

	prevListQuestions := listSurveyQuestions
	prevListOptions := listSurveyQuestionOptions
	listSurveyQuestions = func(surveyID string) ([]models.SurveyQuestion, error) {
		return fixtures.questions, nil
	}
	listSurveyQuestionOptions = func(questionID int) ([]models.SurveyQuestionOption, error) {
		return fixtures.options[questionID], nil
	}
	defer func() {
		listSurveyQuestions = prevListQuestions
		listSurveyQuestionOptions = prevListOptions
	}()

	fn()
}

func buildAnswers(optionIDs map[int]map[int]int, deathOrder int, bibleOrder int, discipleOrder int) []models.SurveyTakenAnswer {
	return []models.SurveyTakenAnswer{
		{
			SurveyQuestionID:       10,
			SurveyQuestionOptionID: []int{optionIDs[10][deathOrder]},
		},
		{
			SurveyQuestionID:       11,
			SurveyQuestionOptionID: []int{optionIDs[11][bibleOrder]},
		},
		{
			SurveyQuestionID:       12,
			SurveyQuestionOptionID: []int{optionIDs[12][discipleOrder]},
		},
	}
}

func TestComputePLevelForSurveyAnswers_P1(t *testing.T) {
	fixtures := buildSurveyFixtures()
	withSurveyFixtures(t, fixtures, func() {
		answers := buildAnswers(fixtures.optionIDs, 3, 7, 5)
		plevel, err := computePLevelForSurveyAnswers("survey", answers)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if plevel != "P1" {
			t.Fatalf("expected P1, got %s", plevel)
		}
	})
}

func TestComputePLevelForSurveyAnswers_P2(t *testing.T) {
	fixtures := buildSurveyFixtures()
	withSurveyFixtures(t, fixtures, func() {
		answers := buildAnswers(fixtures.optionIDs, 4, 2, 4)
		plevel, err := computePLevelForSurveyAnswers("survey", answers)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if plevel != "P2" {
			t.Fatalf("expected P2, got %s", plevel)
		}
	})
}

func TestComputePLevelForSurveyAnswers_P3(t *testing.T) {
	fixtures := buildSurveyFixtures()
	withSurveyFixtures(t, fixtures, func() {
		answers := buildAnswers(fixtures.optionIDs, 4, 6, 3)
		plevel, err := computePLevelForSurveyAnswers("survey", answers)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if plevel != "P3" {
			t.Fatalf("expected P3, got %s", plevel)
		}
	})
}

func TestComputePLevelForSurveyAnswers_P4(t *testing.T) {
	fixtures := buildSurveyFixtures()
	withSurveyFixtures(t, fixtures, func() {
		answers := buildAnswers(fixtures.optionIDs, 4, 7, 4)
		plevel, err := computePLevelForSurveyAnswers("survey", answers)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if plevel != "P4" {
			t.Fatalf("expected P4, got %s", plevel)
		}
	})
}
