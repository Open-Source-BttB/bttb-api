package main

import (
	"database/sql"
	"log"
)

func seedSurveys(tx *sql.Tx) error {
	surveyName := "Tell us about yourself"
	surveyDesc := "This helps us personalize your spiritual journey"

	var existingSurveyID string
	err := tx.QueryRow(`SELECT id FROM surveys WHERE name = $1`, surveyName).Scan(&existingSurveyID)
	if err != nil && err != sql.ErrNoRows {
		return err
	}
	if existingSurveyID != "" {
		// already present; nothing to do
		return nil
	}

	var surveyID string
	if err := tx.QueryRow(`
        INSERT INTO surveys (name, description)
        VALUES ($1, $2)
        RETURNING id
    `, surveyName, surveyDesc).Scan(&surveyID); err != nil {
		return err
	}

	type optionSeed struct {
		OrderIndex int
		Text       string
	}
	type questionSeed struct {
		OrderIndex int
		Required   bool
		Text       string
		Options    []optionSeed
	}

	questions := []questionSeed{
		{
			OrderIndex: 1,
			Required:   true,
			Text:       "What is your primary spiritual goal?",
			Options: []optionSeed{
				{OrderIndex: 1, Text: "Inner peace and mindfulness"},
				{OrderIndex: 2, Text: "Personal growth and self-discovery"},
				{OrderIndex: 3, Text: "Connecting with a higher power"},
				{OrderIndex: 4, Text: "Building stronger relationships"},
				{OrderIndex: 5, Text: "Finding purpose and meaning"},
			},
		},
		{
			OrderIndex: 2,
			Required:   true,
			Text:       "How much time can you dedicate to daily spiritual practice?",
			Options: []optionSeed{
				{OrderIndex: 1, Text: "5-10 minutes"},
				{OrderIndex: 2, Text: "15-30 minutes"},
				{OrderIndex: 3, Text: "30-60 minutes"},
				{OrderIndex: 4, Text: "More than 1 hour"},
				{OrderIndex: 5, Text: "Flexible - varies by day"},
			},
		},
		{
			OrderIndex: 3,
			Required:   true,
			Text:       "What type of spiritual practice appeals to you most?",
			Options: []optionSeed{
				{OrderIndex: 1, Text: "Meditation and mindfulness"},
				{OrderIndex: 2, Text: "Prayer and contemplation"},
				{OrderIndex: 3, Text: "Journaling and reflection"},
				{OrderIndex: 4, Text: "Physical practices (yoga, walking)"},
				{OrderIndex: 5, Text: "Study and learning"},
			},
		},
		{
			OrderIndex: 4,
			Required:   false,
			Text:       "Have you practiced spirituality or mindfulness before?",
			Options: []optionSeed{
				{OrderIndex: 1, Text: "Never - this is completely new"},
				{OrderIndex: 2, Text: "Occasionally - tried a few times"},
				{OrderIndex: 3, Text: "Regularly - I have a consistent practice"},
				{OrderIndex: 4, Text: "Extensively - I consider myself experienced"},
				{OrderIndex: 5, Text: "I'm a teacher or guide in spiritual practices"},
			},
		},
		{
			OrderIndex: 5,
			Required:   false,
			Text:       "What challenges do you face in maintaining a spiritual practice?",
			Options: []optionSeed{
				{OrderIndex: 1, Text: "Finding time in my schedule"},
				{OrderIndex: 2, Text: "Staying motivated and consistent"},
				{OrderIndex: 3, Text: "Dealing with distractions"},
				{OrderIndex: 4, Text: "Knowing what practices to do"},
				{OrderIndex: 5, Text: "Measuring progress or results"},
			},
		},
	}

	for _, q := range questions {
		var questionID int
		if err := tx.QueryRow(`
            INSERT INTO survey_questions (survey_id, question, order_index, type, required)
            VALUES ($1, $2, $3, $4, $5)
            RETURNING id
        `, surveyID, q.Text, q.OrderIndex, "single_choice", q.Required).Scan(&questionID); err != nil {
			return err
		}
		for _, o := range q.Options {
			if _, err := tx.Exec(`
                INSERT INTO survey_question_options (survey_question_id, option, order_index)
                VALUES ($1, $2, $3)
            `, questionID, o.Text, o.OrderIndex); err != nil {
				return err
			}
		}
	}

	log.Println("Seeded: surveys -> 'Tell us about yourself'")
	return nil
}
