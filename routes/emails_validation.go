package routes

import (
	"bttb/models"
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"time"
)

type emailPayloadValidationOptions struct {
	SkipScheduleValidation bool
}

func validateEmailPayload(ctx context.Context, p models.EmailItemPayload, opts emailPayloadValidationOptions) error {
	name := strings.TrimSpace(p.Name)
	if name == "" {
		return fmt.Errorf("name is required")
	}
	if len(name) > 200 {
		return fmt.Errorf("name is too long")
	}

	subject := strings.TrimSpace(p.Subject)
	if subject == "" {
		return fmt.Errorf("subject is required")
	}
	if len(subject) > 500 {
		return fmt.Errorf("subject is too long")
	}

	if p.Description != nil && len(*p.Description) > 2000 {
		return fmt.Errorf("description is too long")
	}

	// Recipients
	switch p.Recipients.Mode {
	case models.RecipientModeManual:
		emails, err := models.NormalizeAndValidateEmails(p.Recipients.Emails)
		if err != nil {
			return err
		}
		_ = emails // normalization will happen again in model layer; this ensures validation.
	case models.RecipientModeAll:
		// ok
	case models.RecipientModeList:
		if len(p.Recipients.ListIDs) == 0 {
			return fmt.Errorf("listIds is required when mode is 'list'")
		}
		if err := models.ValidateEmailListIDsExist(ctx, p.Recipients.ListIDs); err != nil {
			return err
		}
	default:
		return fmt.Errorf("invalid recipients.mode")
	}

	// Blocks basic validation (shape + URLs where relevant).
	if p.Blocks == nil {
		p.Blocks = []models.EmailBlock{}
	}
	seenIDs := map[string]struct{}{}
	for i, raw := range p.Blocks {
		var t struct {
			Type string `json:"type"`
			ID   string `json:"id"`
		}
		if err := json.Unmarshal(raw, &t); err != nil {
			return fmt.Errorf("blocks[%d] is invalid", i)
		}
		if strings.TrimSpace(t.Type) == "" {
			return fmt.Errorf("blocks[%d].type is required", i)
		}
		if strings.TrimSpace(t.ID) == "" {
			return fmt.Errorf("blocks[%d].id is required", i)
		}
		if _, ok := seenIDs[t.ID]; ok {
			return fmt.Errorf("blocks[%d].id must be unique", i)
		}
		seenIDs[t.ID] = struct{}{}

		switch t.Type {
		case "link":
			var b struct {
				URL string `json:"url"`
			}
			_ = json.Unmarshal(raw, &b)
			if b.URL != "" {
				if u, err := url.Parse(b.URL); err != nil || u.Scheme == "" || u.Host == "" {
					return fmt.Errorf("blocks[%d].url must be an absolute URL", i)
				}
			}
		case "image":
			var b struct {
				Src     string  `json:"src"`
				LinkURL *string `json:"linkUrl"`
			}
			_ = json.Unmarshal(raw, &b)
			if b.Src != "" {
				if u, err := url.Parse(b.Src); err != nil || u.Scheme == "" || u.Host == "" {
					return fmt.Errorf("blocks[%d].src must be an absolute URL", i)
				}
			}
			if b.LinkURL != nil && *b.LinkURL != "" {
				if u, err := url.Parse(*b.LinkURL); err != nil || u.Scheme == "" || u.Host == "" {
					return fmt.Errorf("blocks[%d].linkUrl must be an absolute URL", i)
				}
			}
		case "text", "predefined":
			// ok (strict templateKey validation is handled at render time; unknown keys are allowed)
		default:
			return fmt.Errorf("blocks[%d].type is invalid", i)
		}
	}

	// Schedule
	if opts.SkipScheduleValidation {
		return nil
	}
	switch p.Schedule.Type {
	case models.ScheduleTypeNone:
		// ok
	case models.ScheduleTypeOneTime:
		if p.Schedule.ScheduledDate == nil || *p.Schedule.ScheduledDate == "" {
			return fmt.Errorf("scheduledDate is required")
		}
		if p.Schedule.ScheduledTime == nil || *p.Schedule.ScheduledTime == "" {
			return fmt.Errorf("scheduledTime is required")
		}
		if p.Schedule.ScheduledTimezone == nil || *p.Schedule.ScheduledTimezone == "" {
			return fmt.Errorf("scheduledTimezone is required")
		}
		loc, err := time.LoadLocation(*p.Schedule.ScheduledTimezone)
		if err != nil {
			return fmt.Errorf("scheduledTimezone is invalid")
		}
		fire, err := parseLocalDateTime(*p.Schedule.ScheduledDate, *p.Schedule.ScheduledTime, loc)
		if err != nil {
			return fmt.Errorf("scheduledDate/scheduledTime is invalid")
		}
		if fire.Before(time.Now().In(loc)) {
			return fmt.Errorf("scheduled time cannot be in the past")
		}
	case models.ScheduleTypeRecurring:
		if len(p.Schedule.RecurringDays) == 0 {
			return fmt.Errorf("recurringDays is required")
		}
		if p.Schedule.RecurringTime == nil || *p.Schedule.RecurringTime == "" {
			return fmt.Errorf("recurringTime is required")
		}
		if p.Schedule.RecurringTimezone == nil || *p.Schedule.RecurringTimezone == "" {
			return fmt.Errorf("recurringTimezone is required")
		}
		if _, err := time.LoadLocation(*p.Schedule.RecurringTimezone); err != nil {
			return fmt.Errorf("recurringTimezone is invalid")
		}
		seen := map[int]struct{}{}
		for _, d := range p.Schedule.RecurringDays {
			if d < 0 || d > 6 {
				return fmt.Errorf("recurringDays must be 0..6")
			}
			seen[d] = struct{}{}
		}
	default:
		return fmt.Errorf("schedule.type is invalid")
	}

	return nil
}

func parseLocalDateTime(dateStr, timeStr string, loc *time.Location) (time.Time, error) {
	// dateStr: YYYY-MM-DD, timeStr: HH:mm
	t, err := time.ParseInLocation("2006-01-02 15:04", dateStr+" "+timeStr, loc)
	if err != nil {
		return time.Time{}, err
	}
	return t, nil
}
