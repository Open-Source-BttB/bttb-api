package client

import "strings"

func IndexSurveyDetailQuestions(detail *SurveyDetail) map[string]SurveyQuestion {
	questionMap := make(map[string]SurveyQuestion)
	if detail == nil {
		return questionMap
	}
	for _, page := range detail.Pages {
		for _, question := range page.Questions {
			if question.ID == "" {
				continue
			}
			if strings.EqualFold(question.Family, "presentation") {
				continue
			}
			questionMap[question.ID] = question
		}
	}
	return questionMap
}

func MergeSurveyQuestions(pageQuestions []SurveyQuestion, detailMap map[string]SurveyQuestion) []SurveyQuestion {
	merged := make([]SurveyQuestion, 0, len(pageQuestions))
	for _, pageQuestion := range pageQuestions {
		detailQuestion, ok := detailMap[pageQuestion.ID]
		if !ok {
			continue
		}
		mergedQuestion := pageQuestion
		mergedQuestion.Answers = detailQuestion.Answers
		if mergedQuestion.Family == "" {
			mergedQuestion.Family = detailQuestion.Family
		}
		if mergedQuestion.Subtype == "" {
			mergedQuestion.Subtype = detailQuestion.Subtype
		}
		merged = append(merged, mergedQuestion)
	}
	return merged
}
