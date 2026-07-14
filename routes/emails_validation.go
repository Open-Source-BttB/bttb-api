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

func blockErr(blockIndex0 int, format string, args ...any) error {
	// UI displays blocks starting at 1; keep errors aligned.
	prefix := fmt.Sprintf("Block %d: ", blockIndex0+1)
	return fmt.Errorf(prefix+format, args...)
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
			return blockErr(i, "is invalid")
		}
		if strings.TrimSpace(t.Type) == "" {
			return blockErr(i, "type is required")
		}
		if strings.TrimSpace(t.ID) == "" {
			return blockErr(i, "id is required")
		}
		if _, ok := seenIDs[t.ID]; ok {
			return blockErr(i, "id must be unique")
		}
		seenIDs[t.ID] = struct{}{}

		switch t.Type {
		case "link":
			var b struct {
				Auth bool   `json:"auth"`
				URL  string `json:"url"`
			}
			_ = json.Unmarshal(raw, &b)
			if strings.TrimSpace(b.URL) == "" {
				return blockErr(i, "url is required")
			}
			if b.Auth {
				u, err := url.Parse(strings.TrimSpace(b.URL))
				if err != nil {
					return blockErr(i, "url is invalid")
				}
				// Must be relative (in-app). We store it in magic-link redirect param.
				if u.Scheme != "" || u.Host != "" {
					return blockErr(i, "url must be a relative URL (like /my-profile) when auth is true")
				}
				if !strings.HasPrefix(strings.TrimSpace(b.URL), "/") {
					return blockErr(i, "url must start with '/' when auth is true")
				}
			} else {
				if u, err := url.Parse(b.URL); err != nil || u.Scheme == "" || u.Host == "" {
					return blockErr(i, "url must be an absolute URL")
				}
			}
		case "image":
			var b struct {
				Auth    bool    `json:"auth"`
				Src     string  `json:"src"`
				LinkURL *string `json:"linkUrl"`
			}
			_ = json.Unmarshal(raw, &b)
			if b.Src != "" {
				if u, err := url.Parse(b.Src); err != nil || u.Scheme == "" || u.Host == "" {
					return blockErr(i, "src must be an absolute URL")
				}
			}
			if b.LinkURL != nil && strings.TrimSpace(*b.LinkURL) != "" {
				rawURL := strings.TrimSpace(*b.LinkURL)
				if b.Auth {
					u, err := url.Parse(rawURL)
					if err != nil {
						return blockErr(i, "link-through is invalid")
					}
					if u.Scheme != "" || u.Host != "" {
						return blockErr(i, "link-through must be a relative URL (like /my-profile) when auth is true")
					}
					if !strings.HasPrefix(rawURL, "/") {
						return blockErr(i, "link-through must start with '/' when auth is true")
					}
				} else {
					if u, err := url.Parse(rawURL); err != nil || u.Scheme == "" || u.Host == "" {
						return blockErr(i, "link-through must be an absolute URL")
					}
				}
			}
		case "text", "predefined":
			// ok (strict templateKey validation is handled at render time; unknown keys are allowed)
		default:
			return blockErr(i, "type %q is invalid", t.Type)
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

// oneTimeScheduleInPast reports whether a one-time schedule's fire time has
// already passed relative to now. Non one-time schedules return false, while
// malformed one-time schedules (missing/invalid fields) return true so callers
// can safely reset them instead of failing validation.
func oneTimeScheduleInPast(s models.EmailSchedule, now time.Time) bool {
	if s.Type != models.ScheduleTypeOneTime {
		return false
	}
	if s.ScheduledDate == nil || s.ScheduledTime == nil || s.ScheduledTimezone == nil {
		return true
	}
	loc, err := time.LoadLocation(*s.ScheduledTimezone)
	if err != nil {
		return true
	}
	fire, err := parseLocalDateTime(*s.ScheduledDate, *s.ScheduledTime, loc)
	if err != nil {
		return true
	}
	return fire.Before(now.In(loc))
}
