package routes

import (
	"bttb/jobs"
	"bttb/models"
	"database/sql"
	"fmt"
	"net/http"

	"github.com/gin-gonic/gin"
)

// Surveys CRUD
func listSurveys(c *gin.Context) {
	items, err := models.ListSurveys()
	if err != nil {
		c.AbortWithError(http.StatusInternalServerError, err)
		return
	}
	c.JSON(http.StatusOK, items)
}

type upsertSurveyRequest struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

func createSurvey(c *gin.Context) {
	var req upsertSurveyRequest
	if err := c.ShouldBindJSON(&req); err != nil || req.Name == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request body"})
		return
	}

	s := &models.Survey{Name: req.Name, Description: req.Description}
	if err := s.Save(); err != nil {
		c.AbortWithError(http.StatusInternalServerError, err)
		return
	}
	c.JSON(http.StatusCreated, s)
}

func updateSurvey(c *gin.Context) {
	id := c.Param("id")
	var req upsertSurveyRequest
	if err := c.ShouldBindJSON(&req); err != nil || req.Name == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request body"})
		return
	}

	s, err := models.GetSurveyByID(id)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Survey not found"})
		return
	}
	s.Name = req.Name
	s.Description = req.Description
	if err := s.Update(); err != nil {
		c.AbortWithError(http.StatusInternalServerError, err)
		return
	}
	c.JSON(http.StatusOK, s)
}

func deleteSurvey(c *gin.Context) {
	id := c.Param("id")
	s := &models.Survey{ID: id}
	if err := s.Delete(); err != nil {
		c.AbortWithError(http.StatusInternalServerError, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// Questions
type upsertQuestionRequest struct {
	Question   string `json:"question"`
	OrderIndex int    `json:"order_index"`
	Type       string `json:"type"`
	Required   bool   `json:"required"`
}

func isValidSurveyQuestionType(t string) bool {
	switch t {
	case "single_choice", "multi_choice", "text", "number", "date", "time", "datetime", "boolean":
		return true
	default:
		return false
	}
}

func listSurveyQuestions(c *gin.Context) {
	surveyID := c.Param("id")
	items, err := models.ListSurveyQuestions(surveyID)
	if err != nil {
		c.AbortWithError(http.StatusInternalServerError, err)
		return
	}
	c.JSON(http.StatusOK, items)
}

func createSurveyQuestion(c *gin.Context) {
	surveyID := c.Param("id")
	var req upsertQuestionRequest
	if err := c.ShouldBindJSON(&req); err != nil || req.Question == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request body"})
		return
	}
	if req.Type == "" {
		req.Type = "single_choice"
	}
	if !isValidSurveyQuestionType(req.Type) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid question type"})
		return
	}
	q := &models.SurveyQuestion{SurveyID: surveyID, Question: req.Question, OrderIndex: req.OrderIndex, Type: req.Type, Required: req.Required}
	if err := q.Save(); err != nil {
		c.AbortWithError(http.StatusInternalServerError, err)
		return
	}
	c.JSON(http.StatusCreated, q)
}

func updateSurveyQuestion(c *gin.Context) {
	questionID := c.Param("question_id")
	var req upsertQuestionRequest
	if err := c.ShouldBindJSON(&req); err != nil || req.Question == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request body"})
		return
	}
	// parse id
	q := &models.SurveyQuestion{}
	if _, err := fmt.Sscanf(questionID, "%d", &q.ID); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid question id"})
		return
	}
	if req.Type == "" {
		req.Type = "single_choice"
	}
	if !isValidSurveyQuestionType(req.Type) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid question type"})
		return
	}
	q.Question = req.Question
	q.OrderIndex = req.OrderIndex
	q.Type = req.Type
	q.Required = req.Required
	if err := q.Update(); err != nil {
		c.AbortWithError(http.StatusInternalServerError, err)
		return
	}
	c.JSON(http.StatusOK, q)
}

func deleteSurveyQuestion(c *gin.Context) {
	questionID := c.Param("question_id")
	q := &models.SurveyQuestion{}
	if _, err := fmt.Sscanf(questionID, "%d", &q.ID); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid question id"})
		return
	}
	if err := q.Delete(); err != nil {
		c.AbortWithError(http.StatusInternalServerError, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// Options
type upsertOptionRequest struct {
	Option     string `json:"option"`
	OrderIndex int    `json:"order_index"`
}

func listSurveyQuestionOptions(c *gin.Context) {
	var qID int
	if _, err := fmt.Sscanf(c.Param("question_id"), "%d", &qID); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid question id"})
		return
	}
	items, err := models.ListSurveyQuestionOptions(qID)
	if err != nil {
		c.AbortWithError(http.StatusInternalServerError, err)
		return
	}
	c.JSON(http.StatusOK, items)
}

func createSurveyQuestionOption(c *gin.Context) {
	var qID int
	if _, err := fmt.Sscanf(c.Param("question_id"), "%d", &qID); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid question id"})
		return
	}
	var req upsertOptionRequest
	if err := c.ShouldBindJSON(&req); err != nil || req.Option == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request body"})
		return
	}
	o := &models.SurveyQuestionOption{SurveyQuestionID: qID, Option: req.Option, OrderIndex: req.OrderIndex}
	if err := o.Save(); err != nil {
		c.AbortWithError(http.StatusInternalServerError, err)
		return
	}
	c.JSON(http.StatusCreated, o)
}

func updateSurveyQuestionOption(c *gin.Context) {
	var id int
	if _, err := fmt.Sscanf(c.Param("option_id"), "%d", &id); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid option id"})
		return
	}
	var req upsertOptionRequest
	if err := c.ShouldBindJSON(&req); err != nil || req.Option == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request body"})
		return
	}
	o := &models.SurveyQuestionOption{ID: id, Option: req.Option, OrderIndex: req.OrderIndex}
	if err := o.Update(); err != nil {
		c.AbortWithError(http.StatusInternalServerError, err)
		return
	}
	c.JSON(http.StatusOK, o)
}

func deleteSurveyQuestionOption(c *gin.Context) {
	var id int
	if _, err := fmt.Sscanf(c.Param("option_id"), "%d", &id); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid option id"})
		return
	}
	o := &models.SurveyQuestionOption{ID: id}
	if err := o.Delete(); err != nil {
		c.AbortWithError(http.StatusInternalServerError, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// Alias resolution is handled via query param isAlias=true

// Takes and answers
type startSurveyRequest struct {
	SurveyID      string `json:"survey_id"`
	TakenSurveyID string `json:"taken_survey_id"`
}

func startSurvey(c *gin.Context) {
	userIDValue, exists := c.Get("user_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "User ID not found in context"})
		return
	}
	userID, ok := userIDValue.(string)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "User ID is not a string"})
		return
	}

	var req startSurveyRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request body"})
		return
	}
	if req.SurveyID == "" && req.TakenSurveyID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "survey_id or taken_survey_id is required"})
		return
	}

	var t *models.SurveyTaken
	var err error
	if req.TakenSurveyID != "" {
		// resume existing take
		t, err = models.GetSurveyTakenByID(req.TakenSurveyID)
		if err != nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "survey take not found"})
			return
		}
		if t.UserID != userID {
			c.JSON(http.StatusForbidden, gin.H{"error": "not owner of this survey take"})
			return
		}
	} else {
		// start a new take
		t, err = models.StartOrGetSurveyTaken(userID, req.SurveyID)
		if err != nil {
			c.AbortWithError(http.StatusInternalServerError, err)
			return
		}
	}
	if err != nil {
		c.AbortWithError(http.StatusInternalServerError, err)
		return
	}
	c.JSON(http.StatusOK, t)
}

type upsertAnswerRequest struct {
	SurveyTakenID string  `json:"survey_taken_id"`
	QuestionID    int     `json:"question_id"`
	OptionIDs     []int   `json:"option_ids"`
	AnswerText    *string `json:"answer_text"`
}

func upsertAnswer(c *gin.Context) {
	userIDValue, exists := c.Get("user_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "User ID not found in context"})
		return
	}
	_ = userIDValue // future: enforce ownership of the take if desired

	var req upsertAnswerRequest
	if err := c.ShouldBindJSON(&req); err != nil || req.SurveyTakenID == "" || req.QuestionID == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request body"})
		return
	}

	// If option_ids present (single or multiple), store as JSON array
	if len(req.OptionIDs) > 0 {
		if _, err := models.GetSurveyQuestionByID(req.QuestionID); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid question id"})
			return
		}
		ans, err := models.UpsertSurveyTakenAnswer(req.SurveyTakenID, req.QuestionID, req.OptionIDs, nil)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		t, err := models.GetSurveyTakenByID(req.SurveyTakenID)
		if err == nil {
			_ = t.SetLastAnsweredQuestionID(req.QuestionID)
			// can complete if all required questions are answered or if the last question is answered
			shouldComplete, _ := models.AreRequiredQuestionsAnswered(t.ID)
			if !shouldComplete {
				shouldComplete, _ = models.IsLastQuestionInSurvey(req.QuestionID)
			}
			if shouldComplete {
				if err := t.Complete(); err == nil {
					if shouldEnqueuePLevel(t.SurveyID) {
						jobs.EnqueueUserPLevelJob(t.ID)
					}
				}
			}
		}
		c.JSON(http.StatusOK, ans)
		return
	}

	// Otherwise, treat as free-text answer
	if req.AnswerText == nil || *req.AnswerText == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Provide option_ids or answer_text"})
		return
	}
	ans, err := models.UpsertSurveyTakenAnswer(req.SurveyTakenID, req.QuestionID, nil, req.AnswerText)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// update last answered question pointer and check completion
	t, err := models.GetSurveyTakenByID(req.SurveyTakenID)
	if err == nil {
		_ = t.SetLastAnsweredQuestionID(req.QuestionID)
		// can complete if all required questions are answered or if the last question is answered
		shouldComplete, _ := models.AreRequiredQuestionsAnswered(t.ID)
		if !shouldComplete {
			shouldComplete, _ = models.IsLastQuestionInSurvey(req.QuestionID)
		}
		if shouldComplete {
			if err := t.Complete(); err == nil {
				if shouldEnqueuePLevel(t.SurveyID) {
					jobs.EnqueueUserPLevelJob(t.ID)
				}
			}
		}
	}

	c.JSON(http.StatusOK, ans)
}

func getSurveyProgress(c *gin.Context) {
	stID := c.Param("survey_taken_id")
	p, err := models.GetSurveyProgress(stID)
	if err != nil {
		c.AbortWithError(http.StatusInternalServerError, err)
		return
	}
	c.JSON(http.StatusOK, p)
}

func completeSurvey(c *gin.Context) {
	stID := c.Param("survey_taken_id")
	t, err := models.GetSurveyTakenByID(stID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "survey take not found"})
		return
	}
	if err := t.Complete(); err != nil {
		c.AbortWithError(http.StatusInternalServerError, err)
		return
	}
	if shouldEnqueuePLevel(t.SurveyID) {
		jobs.EnqueueUserPLevelJob(t.ID)
	}
	c.JSON(http.StatusOK, t)
}

func shouldEnqueuePLevel(surveyID string) bool {
	resolved, err := models.ResolveAlias("survey", "spiritual-checkup")
	if err != nil {
		return false
	}
	return resolved == surveyID
}

// getSurveyFull returns a survey with all questions and options in a single object
func getSurveyFull(c *gin.Context) {
	id := c.Param("id")
	if c.Query("is_alias") == "true" {
		resolved, err := models.ResolveAlias("survey", id)
		if err == sql.ErrNoRows {
			c.JSON(http.StatusNotFound, gin.H{"error": "Survey alias not found"})
			return
		} else if err != nil {
			c.AbortWithError(http.StatusInternalServerError, err)
			return
		}
		id = resolved
	}
	s, err := models.GetSurveyByID(id)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Survey not found"})
		return
	}

	questions, err := models.ListSurveyQuestions(id)
	if err != nil {
		c.AbortWithError(http.StatusInternalServerError, err)
		return
	}

	type optionDTO struct {
		ID         int    `json:"id"`
		Option     string `json:"option"`
		OrderIndex int    `json:"order_index"`
	}
	type questionDTO struct {
		ID         int         `json:"id"`
		SurveyID   string      `json:"survey_id"`
		Question   string      `json:"question"`
		OrderIndex int         `json:"order_index"`
		Type       string      `json:"type"`
		Required   bool        `json:"required"`
		Options    []optionDTO `json:"options"`
	}
	type surveyDTO struct {
		ID          string        `json:"id"`
		Name        string        `json:"name"`
		Description string        `json:"description"`
		Questions   []questionDTO `json:"questions"`
	}

	result := surveyDTO{ID: s.ID, Name: s.Name, Description: s.Description}
	for _, q := range questions {
		opts, err := models.ListSurveyQuestionOptions(q.ID)
		if err != nil {
			c.AbortWithError(http.StatusInternalServerError, err)
			return
		}
		dto := questionDTO{
			ID:         q.ID,
			SurveyID:   q.SurveyID,
			Question:   q.Question,
			OrderIndex: q.OrderIndex,
			Type:       q.Type,
			Required:   q.Required,
		}
		for _, o := range opts {
			dto.Options = append(dto.Options, optionDTO{ID: o.ID, Option: o.Option, OrderIndex: o.OrderIndex})
		}
		result.Questions = append(result.Questions, dto)
	}

	c.JSON(http.StatusOK, result)
}

// getSurveyWithUserAnswers returns a survey with questions, options, and the user's answers
// GET /surveys/:id/with-answers
func getSurveyWithUserAnswers(c *gin.Context) {
	userIDValue, exists := c.Get("user_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "User ID not found in context"})
		return
	}
	userID, ok := userIDValue.(string)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "User ID is not a string"})
		return
	}

	surveyID := c.Param("id")
	if c.Query("is_alias") == "true" {
		resolved, err := models.ResolveAlias("survey", surveyID)
		if err == sql.ErrNoRows {
			c.JSON(http.StatusNotFound, gin.H{"error": "Survey alias not found"})
			return
		} else if err != nil {
			c.AbortWithError(http.StatusInternalServerError, err)
			return
		}
		surveyID = resolved
	}

	// Get survey with questions and answers (create survey_taken if not exists)
	data, err := models.GetSurveyWithQuestionsAndAnswers(userID, surveyID, true)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Survey not found"})
		return
	}

	type optionDTO struct {
		ID         int    `json:"id"`
		Option     string `json:"option"`
		OrderIndex int    `json:"order_index"`
		Selected   bool   `json:"selected"`
	}
	type answerDTO struct {
		OptionIDs  []int   `json:"option_ids,omitempty"`
		AnswerText *string `json:"answer_text,omitempty"`
	}
	type questionDTO struct {
		ID         int         `json:"id"`
		SurveyID   string      `json:"survey_id"`
		Question   string      `json:"question"`
		OrderIndex int         `json:"order_index"`
		Type       string      `json:"type"`
		Required   bool        `json:"required"`
		Options    []optionDTO `json:"options"`
		Answer     *answerDTO  `json:"answer,omitempty"`
	}
	type surveyWithAnswersDTO struct {
		Survey      models.Survey      `json:"survey"`
		SurveyTaken models.SurveyTaken `json:"survey_taken"`
		Questions   []questionDTO      `json:"questions"`
	}

	result := surveyWithAnswersDTO{
		Survey:      *data.Survey,
		SurveyTaken: *data.SurveyTaken,
		Questions:   []questionDTO{},
	}

	for _, q := range data.Questions {
		// Get options for this question
		opts, err := models.ListSurveyQuestionOptions(q.ID)
		if err != nil {
			c.AbortWithError(http.StatusInternalServerError, err)
			return
		}

		// Get answer for this question
		answer := data.AnswerMap[q.ID]
		var answerData *answerDTO
		var selectedOptionIDs []int

		if answer != nil {
			// Determine selected option IDs
			if len(answer.SurveyQuestionOptionID) > 0 {
				// Options selected (single or multiple)
				selectedOptionIDs = answer.SurveyQuestionOptionID
			} else if answer.AnswerText != nil {
				// It's a text answer
				answerData = &answerDTO{AnswerText: answer.AnswerText}
			}

			// If we have option IDs but no answerData yet, create one
			if answerData == nil && len(selectedOptionIDs) > 0 {
				answerData = &answerDTO{OptionIDs: selectedOptionIDs}
			}
		}

		// Build options with selected flag
		optionDTOs := []optionDTO{}
		for _, o := range opts {
			selected := false
			if len(selectedOptionIDs) > 0 {
				for _, id := range selectedOptionIDs {
					if id == o.ID {
						selected = true
						break
					}
				}
			}
			optionDTOs = append(optionDTOs, optionDTO{
				ID:         o.ID,
				Option:     o.Option,
				OrderIndex: o.OrderIndex,
				Selected:   selected,
			})
		}

		questionDTO := questionDTO{
			ID:         q.ID,
			SurveyID:   q.SurveyID,
			Question:   q.Question,
			OrderIndex: q.OrderIndex,
			Type:       q.Type,
			Required:   q.Required,
			Options:    optionDTOs,
			Answer:     answerData,
		}

		result.Questions = append(result.Questions, questionDTO)
	}

	c.JSON(http.StatusOK, result)
}
