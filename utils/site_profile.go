package utils

import "strings"

const (
	SiteProfileBTTB = "bttb"
	SiteProfileRS   = "rs"
)

type SiteProfile struct {
	Name                     string
	PrimaryColor             string
	CORSOrigins              []string
	AccessTokenCookie        string
	RefreshTokenCookie       string
	DailyEmailSubject        string
	JobQueueSize             int
	UnsubscribeLogoMaxHeight string
}

type DailyAuthCopy struct {
	Title              string
	Header             string
	GreetingPrefix     string
	Intro              string
	ButtonLabel        string
	RecommendationsTag string
}

func normalizeSiteProfileName(raw string) string {
	value := strings.ToLower(strings.TrimSpace(raw))
	switch value {
	case "":
		return ""
	case SiteProfileBTTB, "bttb.ai":
		return SiteProfileBTTB
	case SiteProfileRS, "rallysite", "rallysite.ai":
		return SiteProfileRS
	default:
		return ""
	}
}

func CurrentSiteProfileName() string {
	return normalizeSiteProfileName(GetEnv("SITE_PROFILE", ""))
}

func CurrentSiteProfile() SiteProfile {
	profile := defaultSiteProfile()
	switch CurrentSiteProfileName() {
	case SiteProfileBTTB:
		profile = bttbSiteProfile()
	case SiteProfileRS:
		profile = rsSiteProfile()
	}

	if color := strings.TrimSpace(GetEnv("BRAND_PRIMARY_COLOR", "")); color != "" {
		profile.PrimaryColor = color
	}
	if originsRaw := strings.TrimSpace(GetEnv("CORS_ALLOWED_ORIGINS", "")); originsRaw != "" {
		parts := strings.Split(originsRaw, ",")
		origins := make([]string, 0, len(parts))
		for _, p := range parts {
			origin := strings.TrimSpace(p)
			if origin != "" {
				origins = append(origins, origin)
			}
		}
		if len(origins) > 0 {
			profile.CORSOrigins = origins
		}
	}
	profile.AccessTokenCookie = GetEnv("ACCESS_TOKEN_COOKIE_NAME", profile.AccessTokenCookie)
	profile.RefreshTokenCookie = GetEnv("REFRESH_TOKEN_COOKIE_NAME", profile.RefreshTokenCookie)
	profile.DailyEmailSubject = GetEnv("DAILY_EMAIL_SUBJECT_TEMPLATE", profile.DailyEmailSubject)

	return profile
}

func defaultSiteProfile() SiteProfile {
	return SiteProfile{
		Name:                     "default",
		PrimaryColor:             "#2C3E50",
		CORSOrigins:              []string{"http://localhost:3000"},
		AccessTokenCookie:        "access_token_local",
		RefreshTokenCookie:       "refresh_token_local",
		DailyEmailSubject:        "Daily Reminder - Sign in to LOCALHOST",
		JobQueueSize:             200,
		UnsubscribeLogoMaxHeight: "48px",
	}
}

func bttbSiteProfile() SiteProfile {
	return SiteProfile{
		Name:         SiteProfileBTTB,
		PrimaryColor: "#D25E2A",
		CORSOrigins: []string{
			"https://w3.bttb.ai",
			"https://www.bttb.ai",
			"https://bttb.ai",
			"http://localhost:3000",
		},
		AccessTokenCookie:        "access_token",
		RefreshTokenCookie:       "refresh_token",
		DailyEmailSubject:        "🙏 Daily Reminder - BTTB Spiritual Fitness Workout",
		JobQueueSize:             500,
		UnsubscribeLogoMaxHeight: "40px",
	}
}

func rsSiteProfile() SiteProfile {
	return SiteProfile{
		Name:         SiteProfileRS,
		PrimaryColor: "#3498DB",
		CORSOrigins: []string{
			"https://w3.rallysite.ai",
			"https://www.rallysite.ai",
			"https://rallysite.ai",
			"http://localhost:3000",
		},
		AccessTokenCookie:        "access_token-v2",
		RefreshTokenCookie:       "refresh_token-v2",
		DailyEmailSubject:        "🎯🤖 Daily Reminder - Sign in to RallySite.AI",
		JobQueueSize:             100,
		UnsubscribeLogoMaxHeight: "60px",
	}
}

func CurrentDailyAuthCopy() DailyAuthCopy {
	switch CurrentSiteProfileName() {
	case SiteProfileBTTB:
		return DailyAuthCopy{
			Title:              "Start Your Spiritual Fitness Workout",
			Header:             "Start Your Spiritual Fitness Workout",
			GreetingPrefix:     "Hi",
			Intro:              "Click the button to start your Spiritual Fitness Workout! Be sure to stay tuned until the end where you will complete your daily routine by engaging with the BTTB Librarian for personalized coaching and daily activities.",
			ButtonLabel:        "Start Workout",
			RecommendationsTag: "from the Christian Analyst based on the survey data we have",
		}
	case SiteProfileRS:
		return DailyAuthCopy{
			Title:              "Daily Auth to %s",
			Header:             "%s",
			GreetingPrefix:     "Hello",
			Intro:              "Here is a daily reminder to log in to your %s account. Click the link below to securely sign in:",
			ButtonLabel:        "Sign in to %s",
			RecommendationsTag: "based on your survey data",
		}
	default:
		return DailyAuthCopy{
			Title:              "Daily Sign-In Reminder",
			Header:             "%s",
			GreetingPrefix:     "Hello",
			Intro:              "Here is your daily reminder to sign in to your %s account.",
			ButtonLabel:        "Sign in to %s",
			RecommendationsTag: "based on your survey data",
		}
	}
}
