package client

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"bttb/utils"
)

const defaultBaseURL = "https://api.surveymonkey.com/v3"

type Client struct {
	baseURL    string
	authToken  string
	httpClient *http.Client
}

func NewClientFromEnv() (*Client, error) {
	authToken := utils.GetEnv("SURVEYMONKEY_ACCESS_TOKEN", "")
	if strings.TrimSpace(authToken) == "" {
		return nil, errors.New("SURVEYMONKEY_ACCESS_TOKEN is not set")
	}
	baseURL := utils.GetEnv("SURVEYMONKEY_API_BASE_URL", defaultBaseURL)
	return &Client{
		baseURL:    strings.TrimRight(baseURL, "/"),
		authToken:  authToken,
		httpClient: &http.Client{Timeout: 30 * time.Second},
	}, nil
}

func (c *Client) ListResponses(ctx context.Context, surveyID string, since time.Time) ([]ResponseSummary, error) {
	escaped := url.QueryEscape(since.UTC().Format(time.RFC3339))
	nextURL := fmt.Sprintf("%s/surveys/%s/responses/bulk?start_modified_at=%s&per_page=100", c.baseURL, surveyID, escaped)
	items := []ResponseSummary{}

	for nextURL != "" {
		var payload ResponsesList
		if err := c.get(ctx, nextURL, &payload); err != nil {
			return nil, err
		}
		items = append(items, payload.Data...)
		nextURL = ""
		if payload.Links.Next != "" {
			if strings.HasPrefix(payload.Links.Next, "http") {
				nextURL = payload.Links.Next
			} else {
				nextURL = c.baseURL + payload.Links.Next
			}
		}
	}
	return items, nil
}

func (c *Client) ListSurveys(ctx context.Context) ([]SurveySummary, error) {
	nextURL := fmt.Sprintf("%s/surveys?per_page=100", c.baseURL)
	items := []SurveySummary{}

	for nextURL != "" {
		var payload SurveysList
		if err := c.get(ctx, nextURL, &payload); err != nil {
			return nil, err
		}
		items = append(items, payload.Data...)
		nextURL = ""
		if payload.Links.Next != "" {
			if strings.HasPrefix(payload.Links.Next, "http") {
				nextURL = payload.Links.Next
			} else {
				nextURL = c.baseURL + payload.Links.Next
			}
		}
	}
	return items, nil
}

func (c *Client) GetSurveyDetails(ctx context.Context, surveyID string) (*SurveyDetail, error) {
	endpoint := fmt.Sprintf("%s/surveys/%s/details", c.baseURL, surveyID)
	var detail SurveyDetail
	if err := c.get(ctx, endpoint, &detail); err != nil {
		return nil, err
	}
	return &detail, nil
}

func (c *Client) ListSurveyPages(ctx context.Context, surveyID string) ([]SurveyPageSummary, error) {
	nextURL := fmt.Sprintf("%s/surveys/%s/pages?per_page=100", c.baseURL, surveyID)
	items := []SurveyPageSummary{}

	for nextURL != "" {
		var payload SurveyPagesList
		if err := c.get(ctx, nextURL, &payload); err != nil {
			return nil, err
		}
		items = append(items, payload.Data...)
		nextURL = ""
		if payload.Links.Next != "" {
			if strings.HasPrefix(payload.Links.Next, "http") {
				nextURL = payload.Links.Next
			} else {
				nextURL = c.baseURL + payload.Links.Next
			}
		}
	}
	return items, nil
}

func (c *Client) ListSurveyPageQuestions(ctx context.Context, surveyID string, pageID string) ([]SurveyQuestion, error) {
	nextURL := fmt.Sprintf("%s/surveys/%s/pages/%s/questions?per_page=100", c.baseURL, surveyID, pageID)
	items := []SurveyQuestion{}

	for nextURL != "" {
		var payload SurveyQuestionsList
		if err := c.get(ctx, nextURL, &payload); err != nil {
			return nil, err
		}
		items = append(items, payload.Data...)
		nextURL = ""
		if payload.Links.Next != "" {
			if strings.HasPrefix(payload.Links.Next, "http") {
				nextURL = payload.Links.Next
			} else {
				nextURL = c.baseURL + payload.Links.Next
			}
		}
	}
	return items, nil
}

func (c *Client) ListSurveyCollectors(ctx context.Context, surveyID string) ([]SurveyCollector, error) {
	nextURL := fmt.Sprintf("%s/surveys/%s/collectors?per_page=100", c.baseURL, surveyID)
	items := []SurveyCollector{}

	for nextURL != "" {
		var payload SurveyCollectorsList
		if err := c.get(ctx, nextURL, &payload); err != nil {
			return nil, err
		}
		items = append(items, payload.Data...)
		nextURL = ""
		if payload.Links.Next != "" {
			if strings.HasPrefix(payload.Links.Next, "http") {
				nextURL = payload.Links.Next
			} else {
				nextURL = c.baseURL + payload.Links.Next
			}
		}
	}
	return items, nil
}

func (c *Client) ListCollectorResponses(ctx context.Context, collectorID string, since *time.Time) ([]ResponseSummary, error) {
	opts := CollectorResponsesOptions{}
	if since != nil {
		escaped := since.UTC().Format(time.RFC3339)
		opts.StartModifiedAt = &escaped
	}
	nextURL := fmt.Sprintf("%s/collectors/%s/responses%s", c.baseURL, collectorID, buildCollectorResponsesQuery(opts))
	items := []ResponseSummary{}

	for nextURL != "" {
		var payload CollectorResponsesList
		if err := c.get(ctx, nextURL, &payload); err != nil {
			return nil, err
		}
		items = append(items, payload.Data...)
		nextURL = ""
		if payload.Links.Next != "" {
			if strings.HasPrefix(payload.Links.Next, "http") {
				nextURL = payload.Links.Next
			} else {
				nextURL = c.baseURL + payload.Links.Next
			}
		}
	}
	return items, nil
}

func (c *Client) ListCollectorResponsesBulk(ctx context.Context, collectorID string, opts CollectorResponsesOptions) ([]json.RawMessage, error) {
	nextURL := fmt.Sprintf("%s/collectors/%s/responses/bulk%s", c.baseURL, collectorID, buildCollectorResponsesQuery(opts))
	items := []json.RawMessage{}

	for nextURL != "" {
		var payload CollectorResponsesBulkList
		if err := c.get(ctx, nextURL, &payload); err != nil {
			return nil, err
		}
		items = append(items, payload.Data...)
		nextURL = ""
		if payload.Links.Next != "" {
			if strings.HasPrefix(payload.Links.Next, "http") {
				nextURL = payload.Links.Next
			} else {
				nextURL = c.baseURL + payload.Links.Next
			}
		}
	}
	return items, nil
}

func (c *Client) ListCollectorResponsesWithOptions(ctx context.Context, collectorID string, opts CollectorResponsesOptions) ([]ResponseSummary, error) {
	nextURL := fmt.Sprintf("%s/collectors/%s/responses%s", c.baseURL, collectorID, buildCollectorResponsesQuery(opts))
	items := []ResponseSummary{}

	for nextURL != "" {
		var payload CollectorResponsesList
		if err := c.get(ctx, nextURL, &payload); err != nil {
			return nil, err
		}
		items = append(items, payload.Data...)
		nextURL = ""
		if payload.Links.Next != "" {
			if strings.HasPrefix(payload.Links.Next, "http") {
				nextURL = payload.Links.Next
			} else {
				nextURL = c.baseURL + payload.Links.Next
			}
		}
	}
	return items, nil
}

func buildCollectorResponsesQuery(opts CollectorResponsesOptions) string {
	values := url.Values{}
	if opts.Page != nil {
		values.Set("page", fmt.Sprintf("%d", *opts.Page))
	}
	if opts.PerPage != nil {
		values.Set("per_page", fmt.Sprintf("%d", *opts.PerPage))
	} else {
		values.Set("per_page", "100")
	}
	if opts.Simple != nil {
		values.Set("simple", fmt.Sprintf("%t", *opts.Simple))
	}
	if opts.CollectorIDs != nil {
		values.Set("collector_ids", *opts.CollectorIDs)
	}
	if opts.StartCreatedAt != nil {
		values.Set("start_created_at", *opts.StartCreatedAt)
	}
	if opts.EndCreatedAt != nil {
		values.Set("end_created_at", *opts.EndCreatedAt)
	}
	if opts.StartModifiedAt != nil {
		values.Set("start_modified_at", *opts.StartModifiedAt)
	}
	if opts.EndModifiedAt != nil {
		values.Set("end_modified_at", *opts.EndModifiedAt)
	}
	if opts.Status != nil {
		values.Set("status", *opts.Status)
	}
	if opts.Email != nil {
		values.Set("email", *opts.Email)
	}
	if opts.FirstName != nil {
		values.Set("first_name", *opts.FirstName)
	}
	if opts.LastName != nil {
		values.Set("last_name", *opts.LastName)
	}
	if opts.IP != nil {
		values.Set("ip", *opts.IP)
	}
	if opts.Custom != nil {
		values.Set("custom", *opts.Custom)
	}
	if opts.TotalTimeMax != nil {
		values.Set("total_time_max", fmt.Sprintf("%d", *opts.TotalTimeMax))
	}
	if opts.TotalTimeMin != nil {
		values.Set("total_time_min", fmt.Sprintf("%d", *opts.TotalTimeMin))
	}
	if opts.TotalTimeUnits != nil {
		values.Set("total_time_units", *opts.TotalTimeUnits)
	}
	if opts.SortOrder != nil {
		values.Set("sort_order", *opts.SortOrder)
	}
	if opts.SortBy != nil {
		values.Set("sort_by", *opts.SortBy)
	}
	if opts.PageIDs != nil {
		values.Set("page_ids", *opts.PageIDs)
	}
	if opts.QuestionIDs != nil {
		values.Set("question_ids", *opts.QuestionIDs)
	}
	if opts.CustomVariables != nil {
		values.Set("custom_variables", *opts.CustomVariables)
	}

	if len(values) == 0 {
		return ""
	}
	return "?" + values.Encode()
}

func (c *Client) GetResponseDetails(ctx context.Context, surveyID string, responseID string) (*ResponseDetail, error) {
	endpoint := fmt.Sprintf("%s/surveys/%s/responses/%s/details", c.baseURL, surveyID, responseID)
	var detail ResponseDetail
	if err := c.get(ctx, endpoint, &detail); err != nil {
		return nil, err
	}
	return &detail, nil
}

func (c *Client) get(ctx context.Context, endpoint string, out interface{}) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.authToken)
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("surveymonkey api error: status %d: %s", resp.StatusCode, string(body))
	}
	return json.Unmarshal(body, out)
}
