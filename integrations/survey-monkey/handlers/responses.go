package handlers

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"bttb/integrations/survey-monkey/client"

	"github.com/gin-gonic/gin"
)

const defaultStartModifiedHours = 24

func listResponses(c *gin.Context) {
	apiClient, err := client.NewClientFromEnv()
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	surveyID := strings.TrimSpace(c.Query("survey_id"))
	if surveyID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "survey_id is required"})
		return
	}

	since := time.Now().Add(-defaultStartModifiedHours * time.Hour)
	if raw := strings.TrimSpace(c.Query("start_modified_at")); raw != "" {
		parsed, err := time.Parse(time.RFC3339, raw)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "start_modified_at must be RFC3339"})
			return
		}
		since = parsed
	}

	items, err := apiClient.ListResponses(c.Request.Context(), surveyID, since)
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"survey_id": surveyID,
		"since":     since.UTC().Format(time.RFC3339),
		"items":     items,
	})
}

func getResponseDetails(c *gin.Context) {
	apiClient, err := client.NewClientFromEnv()
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	responseID := strings.TrimSpace(c.Param("response_id"))
	if responseID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "response_id is required"})
		return
	}

	surveyID := strings.TrimSpace(c.Query("survey_id"))
	if surveyID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "survey_id is required"})
		return
	}

	detail, err := apiClient.GetResponseDetails(c.Request.Context(), surveyID, responseID)
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, detail)
}

func getSurveyDetails(c *gin.Context) {
	apiClient, err := client.NewClientFromEnv()
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	surveyID := strings.TrimSpace(c.Param("survey_id"))
	if surveyID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "survey_id is required"})
		return
	}

	detail, err := apiClient.GetSurveyDetails(c.Request.Context(), surveyID)
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": err.Error()})
		return
	}
	detailQuestionMap := client.IndexSurveyDetailQuestions(detail)
	pages, err := apiClient.ListSurveyPages(c.Request.Context(), surveyID)
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": err.Error()})
		return
	}
	enrichedPages := make([]client.SurveyPage, 0, len(pages))
	for _, page := range pages {
		pageQuestions, err := apiClient.ListSurveyPageQuestions(c.Request.Context(), surveyID, page.ID)
		if err != nil {
			c.JSON(http.StatusBadGateway, gin.H{"error": err.Error()})
			return
		}
		mergedQuestions := client.MergeSurveyQuestions(pageQuestions, detailQuestionMap)
		enrichedPages = append(enrichedPages, client.SurveyPage{
			ID:        page.ID,
			Title:     page.Title,
			Questions: mergedQuestions,
		})
	}
	detail.Pages = enrichedPages
	c.JSON(http.StatusOK, detail)
}


func listSurveyPages(c *gin.Context) {
	apiClient, err := client.NewClientFromEnv()
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	surveyID := strings.TrimSpace(c.Param("survey_id"))
	if surveyID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "survey_id is required"})
		return
	}

	pages, err := apiClient.ListSurveyPages(c.Request.Context(), surveyID)
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"survey_id": surveyID, "pages": pages})
}

func listSurveyPageQuestions(c *gin.Context) {
	apiClient, err := client.NewClientFromEnv()
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	surveyID := strings.TrimSpace(c.Param("survey_id"))
	pageID := strings.TrimSpace(c.Param("page_id"))
	if surveyID == "" || pageID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "survey_id and page_id are required"})
		return
	}

	questions, err := apiClient.ListSurveyPageQuestions(c.Request.Context(), surveyID, pageID)
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"survey_id": surveyID, "page_id": pageID, "questions": questions})
}

func listSurveyCollectors(c *gin.Context) {
	apiClient, err := client.NewClientFromEnv()
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	surveyID := strings.TrimSpace(c.Param("survey_id"))
	if surveyID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "survey_id is required"})
		return
	}

	collectors, err := apiClient.ListSurveyCollectors(c.Request.Context(), surveyID)
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"survey_id": surveyID, "collectors": collectors})
}

func listCollectorResponses(c *gin.Context) {
	apiClient, err := client.NewClientFromEnv()
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	collectorID := strings.TrimSpace(c.Param("collector_id"))
	if collectorID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "collector_id is required"})
		return
	}

	opts, err := buildCollectorResponsesOptions(c)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	items, err := apiClient.ListCollectorResponsesWithOptions(c.Request.Context(), collectorID, opts)
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": err.Error()})
		return
	}
	response := gin.H{
		"collector_id": collectorID,
		"items":        items,
	}
	addCollectorResponseMeta(response, opts)
	c.JSON(http.StatusOK, response)
}

func listCollectorResponsesBulk(c *gin.Context) {
	apiClient, err := client.NewClientFromEnv()
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	collectorID := strings.TrimSpace(c.Param("collector_id"))
	if collectorID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "collector_id is required"})
		return
	}

	opts, err := buildCollectorResponsesOptions(c)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	items, err := apiClient.ListCollectorResponsesBulk(c.Request.Context(), collectorID, opts)
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": err.Error()})
		return
	}
	response := gin.H{
		"collector_id": collectorID,
		"items":        items,
	}
	addCollectorResponseMeta(response, opts)
	c.JSON(http.StatusOK, response)
}

func buildCollectorResponsesOptions(c *gin.Context) (client.CollectorResponsesOptions, error) {
	opts := client.CollectorResponsesOptions{}

	if raw := strings.TrimSpace(c.Query("page")); raw != "" {
		value, err := parseInt(raw)
		if err != nil {
			return opts, err
		}
		opts.Page = &value
	}
	if raw := strings.TrimSpace(c.Query("per_page")); raw != "" {
		value, err := parseInt(raw)
		if err != nil {
			return opts, err
		}
		opts.PerPage = &value
	}
	if raw := strings.TrimSpace(c.Query("simple")); raw != "" {
		value, err := parseBool(raw)
		if err != nil {
			return opts, err
		}
		opts.Simple = &value
	}

	setOptionalString(&opts.CollectorIDs, c.Query("collector_ids"))
	setOptionalString(&opts.StartCreatedAt, c.Query("start_created_at"))
	setOptionalString(&opts.EndCreatedAt, c.Query("end_created_at"))
	setOptionalString(&opts.StartModifiedAt, c.Query("start_modified_at"))
	setOptionalString(&opts.EndModifiedAt, c.Query("end_modified_at"))
	setOptionalString(&opts.Status, c.Query("status"))
	setOptionalString(&opts.Email, c.Query("email"))
	setOptionalString(&opts.FirstName, c.Query("first_name"))
	setOptionalString(&opts.LastName, c.Query("last_name"))
	setOptionalString(&opts.IP, c.Query("ip"))
	setOptionalString(&opts.Custom, c.Query("custom"))
	setOptionalString(&opts.TotalTimeUnits, c.Query("total_time_units"))
	setOptionalString(&opts.SortOrder, c.Query("sort_order"))
	setOptionalString(&opts.SortBy, c.Query("sort_by"))
	setOptionalString(&opts.PageIDs, c.Query("page_ids"))
	setOptionalString(&opts.QuestionIDs, c.Query("question_ids"))
	setOptionalString(&opts.CustomVariables, c.Query("custom_variables"))

	if raw := strings.TrimSpace(c.Query("total_time_max")); raw != "" {
		value, err := parseInt(raw)
		if err != nil {
			return opts, err
		}
		opts.TotalTimeMax = &value
	}
	if raw := strings.TrimSpace(c.Query("total_time_min")); raw != "" {
		value, err := parseInt(raw)
		if err != nil {
			return opts, err
		}
		opts.TotalTimeMin = &value
	}

	return opts, nil
}

func addCollectorResponseMeta(response gin.H, opts client.CollectorResponsesOptions) {
	if opts.StartModifiedAt != nil {
		response["since"] = *opts.StartModifiedAt
	}
	if opts.Page != nil {
		response["page"] = *opts.Page
	}
	if opts.PerPage != nil {
		response["per_page"] = *opts.PerPage
	}
	if opts.Simple != nil {
		response["simple"] = *opts.Simple
	}
}

func setOptionalString(dest **string, value string) {
	value = strings.TrimSpace(value)
	if value == "" {
		return
	}
	*dest = &value
}

func parseInt(value string) (int, error) {
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return 0, fmt.Errorf("invalid integer: %s", value)
	}
	return parsed, nil
}

func parseBool(value string) (bool, error) {
	parsed, err := strconv.ParseBool(value)
	if err != nil {
		return false, fmt.Errorf("invalid boolean: %s", value)
	}
	return parsed, nil
}
