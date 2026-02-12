package client

import "encoding/json"

type PaginationLinks struct {
	Next string `json:"next"`
	Prev string `json:"prev"`
	Self string `json:"self"`
}

type ResponsesList struct {
	Data  []ResponseSummary `json:"data"`
	Links PaginationLinks   `json:"links"`
}

type SurveysList struct {
	Data  []SurveySummary `json:"data"`
	Links PaginationLinks `json:"links"`
}

type SurveyPagesList struct {
	Data  []SurveyPageSummary `json:"data"`
	Links PaginationLinks     `json:"links"`
}

type SurveyQuestionsList struct {
	Data  []SurveyQuestion `json:"data"`
	Links PaginationLinks  `json:"links"`
}

type SurveyCollectorsList struct {
	Data  []SurveyCollector `json:"data"`
	Links PaginationLinks   `json:"links"`
}

type CollectorResponsesList struct {
	Data  []ResponseSummary `json:"data"`
	Links PaginationLinks   `json:"links"`
}

type CollectorResponsesBulkList struct {
	Data  []json.RawMessage `json:"data"`
	Links PaginationLinks   `json:"links"`
}

type CollectorResponsesOptions struct {
	Page            *int
	PerPage         *int
	Simple          *bool
	CollectorIDs    *string
	StartCreatedAt  *string
	EndCreatedAt    *string
	StartModifiedAt *string
	EndModifiedAt   *string
	Status          *string
	Email           *string
	FirstName       *string
	LastName        *string
	IP              *string
	Custom          *string
	TotalTimeMax    *int
	TotalTimeMin    *int
	TotalTimeUnits  *string
	SortOrder       *string
	SortBy          *string
	PageIDs         *string
	QuestionIDs     *string
	CustomVariables *string
}

type SurveySummary struct {
	ID           string `json:"id"`
	Title        string `json:"title"`
	Status       string `json:"status"`
	DateCreated  string `json:"date_created"`
	DateModified string `json:"date_modified"`
}

type SurveyDetail struct {
	ID           string       `json:"id"`
	Title        string       `json:"title"`
	Pages        []SurveyPage `json:"pages"`
	DateCreated  string       `json:"date_created"`
	DateModified string       `json:"date_modified"`
}

type SurveyPage struct {
	ID        string           `json:"id"`
	Title     string           `json:"title"`
	Questions []SurveyQuestion `json:"questions"`
}

type SurveyPageSummary struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Position int    `json:"position"`
}

type SurveyQuestion struct {
	ID       string                `json:"id"`
	Position int                   `json:"position"`
	Heading  string                `json:"heading"`
	Family   string                `json:"family"`
	Subtype  string                `json:"subtype"`
	Answers  SurveyQuestionAnswers `json:"answers"`
}

type SurveyQuestionAnswers struct {
	Choices []SurveyQuestionChoice `json:"choices"`
	Rows    []SurveyQuestionChoice `json:"rows"`
	Cols    []SurveyQuestionChoice `json:"cols"`
}

type SurveyQuestionChoice struct {
	ID   string `json:"id"`
	Text string `json:"text"`
}

type SurveyCollector struct {
	ID            string `json:"id"`
	Type          string `json:"type"`
	Name          string `json:"name"`
	Status        string `json:"status"`
	ResponseCount int    `json:"response_count"`
	DateCreated   string `json:"date_created"`
	DateModified  string `json:"date_modified"`
	CloseDate     string `json:"close_date"`
	OpenDate      string `json:"open_date"`
	AnonymousType string `json:"anonymous_type"`
}

type ResponseSummary struct {
	ID           string `json:"id"`
	Status       string `json:"status"`
	DateModified string `json:"date_modified"`
	DateCreated  string `json:"date_created"`
}

type ResponseDetail struct {
	ID           string         `json:"id"`
	SurveyID     string         `json:"survey_id"`
	Status       string         `json:"status"`
	DateModified string         `json:"date_modified"`
	DateCreated  string         `json:"date_created"`
	Pages        []ResponsePage `json:"pages"`
}

type ResponsePage struct {
	Questions []ResponseQuestion `json:"questions"`
}

type ResponseQuestion struct {
	ID       string            `json:"id"`
	Headings []QuestionHeading `json:"headings"`
	Answers  []ResponseAnswer  `json:"answers"`
}

type QuestionHeading struct {
	Heading string `json:"heading"`
}

type ResponseAnswer struct {
	Text      *string `json:"text,omitempty"`
	ChoiceID  *string `json:"choice_id,omitempty"`
	RowID     *string `json:"row_id,omitempty"`
	ColID     *string `json:"col_id,omitempty"`
	OtherID   *string `json:"other_id,omitempty"`
	OtherText *string `json:"other_text,omitempty"`
}
