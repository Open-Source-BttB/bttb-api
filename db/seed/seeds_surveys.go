package main

import (
	"bufio"
	"database/sql"
	"fmt"
	"log"
	"os"
	"strings"
)

func seedSurveys(tx *sql.Tx) error {
	surveyName := "Tell us about yourself"
	surveyAlias := "spiritual-checkup"
	surveyDesc := "This helps us personalize your spiritual journey"

	var existingSurveyID string
	err := tx.QueryRow(`SELECT id FROM surveys WHERE name = $1`, surveyName).Scan(&existingSurveyID)
	if err != nil && err != sql.ErrNoRows {
		return err
	}

	var surveyID string
	if existingSurveyID != "" {
		// Ask user whether to replace existing questions/options
		fmt.Printf("Survey '%s' already exists (id=%s). Replace questions/options? (y/N): ", surveyName, existingSurveyID)
		reader := bufio.NewReader(os.Stdin)
		line, _ := reader.ReadString('\n')
		ans := strings.ToLower(strings.TrimSpace(line))
		if ans == "y" || ans == "yes" {
			surveyID = existingSurveyID
			// Remove existing options and questions (keep survey row)
			if _, err := tx.Exec(`
                DELETE FROM survey_question_options
                WHERE survey_question_id IN (
                    SELECT id FROM survey_questions WHERE survey_id = $1
                )
            `, surveyID); err != nil {
				return err
			}
			if _, err := tx.Exec(`
                DELETE FROM survey_questions WHERE survey_id = $1
            `, surveyID); err != nil {
				return err
			}
		} else {
			// Keep existing survey as-is; ensure alias points to it and exit
			surveyID = existingSurveyID
			// Upsert alias
			var aliasRowID int64
			aliasErr := tx.QueryRow(`SELECT id FROM aliases WHERE type = $1 AND alias = $2 LIMIT 1`, "survey", surveyAlias).Scan(&aliasRowID)
			switch aliasErr {
			case nil:
				if _, err := tx.Exec(`UPDATE aliases SET entity_id = $1, updated_at = NOW() WHERE id = $2`, surveyID, aliasRowID); err != nil {
					return err
				}
			case sql.ErrNoRows:
				if _, err := tx.Exec(`
                    INSERT INTO aliases (type, alias, entity_id)
                    VALUES ($1, $2, $3)
                `, "survey", surveyAlias, surveyID); err != nil {
					return err
				}
			default:
				return aliasErr
			}
			log.Println("Seeded: surveys -> existing kept:", surveyName)
			return nil
		}
	} else {
		if err := tx.QueryRow(`
            INSERT INTO surveys (name, description)
            VALUES ($1, $2)
            RETURNING id
        `, surveyName, surveyDesc).Scan(&surveyID); err != nil {
			return err
		}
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
			Text:       "What do you believe will happen when you die?",
			Options: []optionSeed{
				{OrderIndex: 1, Text: "I'm dead. That's it."},
				{OrderIndex: 2, Text: "I will experience heaven because I tried my best to be a good person and live a good life."},
				{OrderIndex: 3, Text: "I will experience heaven because I am devoted to my religion and its practices."},
				{OrderIndex: 4, Text: "I will experience heaven because I am saved by grace through faith in Jesus."},
				{OrderIndex: 5, Text: "I will be reincarnated."},
				{OrderIndex: 6, Text: "I will go to hell."},
				{OrderIndex: 7, Text: "I am not sure what will happen"},
			},
		},
		{
			OrderIndex: 2,
			Required:   true,
			Text:       "How many days in a week do you typically read or listen to the Bible?",
			Options: []optionSeed{
				{OrderIndex: 1, Text: "0"},
				{OrderIndex: 2, Text: "1"},
				{OrderIndex: 3, Text: "2"},
				{OrderIndex: 4, Text: "3"},
				{OrderIndex: 5, Text: "4"},
				{OrderIndex: 6, Text: "5"},
				{OrderIndex: 7, Text: "6"},
				{OrderIndex: 8, Text: "7"},
			},
		},
		{
			OrderIndex: 3,
			Required:   true,
			Text:       "How often do you intentionally interact with someone you are discipling (helping grow spiritually)?",
			Options: []optionSeed{
				{OrderIndex: 1, Text: "Never"},
				{OrderIndex: 2, Text: "A few times a year or less"},
				{OrderIndex: 3, Text: "Monthly"},
				{OrderIndex: 4, Text: "Weekly"},
				{OrderIndex: 5, Text: "Daily"},
			},
		},
		{
			OrderIndex: 4,
			Required:   true,
			Text:       "How capable do you feel in helping someone learn to follow all of Jesus' commands? (Making a disciple)",
			Options: []optionSeed{
				{OrderIndex: 1, Text: "Not Capable (I cannot do this at all)"},
				{OrderIndex: 2, Text: "Barely Capable (I can do this with significant help)"},
				{OrderIndex: 3, Text: "Moderately Capable (I can do this with some help or guidance)"},
				{OrderIndex: 4, Text: "Very Capable (I can do this independently)"},
				{OrderIndex: 5, Text: "Extremely Capable (I can do this independently and teach others)"},
			},
		},
		{
			OrderIndex: 5,
			Required:   false,
			Text:       "Do you believe there is such a thing as good and evil in the world?",
			Options: []optionSeed{
				{OrderIndex: 1, Text: "Yes"},
				{OrderIndex: 2, Text: "Not sure"},
				{OrderIndex: 3, Text: "No"},
			},
		},
		{
			OrderIndex: 6,
			Required:   false,
			Text:       "Temptation is thinking about something that you know is wrong for you. Approximately how often were you tempted during the last week?",
			Options: []optionSeed{
				{OrderIndex: 1, Text: "Never"},
				{OrderIndex: 2, Text: "A few times"},
				{OrderIndex: 3, Text: "Daily"},
				{OrderIndex: 4, Text: "Multiple times a day"},
			},
		},
		{
			OrderIndex: 7,
			Required:   false,
			Text:       "What is your gender?",
			Options: []optionSeed{
				{OrderIndex: 1, Text: "Female"},
				{OrderIndex: 2, Text: "Male"},
				{OrderIndex: 3, Text: "Prefer not to respond"},
			},
		},
		{
			OrderIndex: 8,
			Required:   false,
			Text:       "How old are you?",
			Options: []optionSeed{
				{OrderIndex: 1, Text: "Under 18"},
				{OrderIndex: 2, Text: "18-24"},
				{OrderIndex: 3, Text: "25-34"},
				{OrderIndex: 4, Text: "35-44"},
				{OrderIndex: 5, Text: "45-54"},
				{OrderIndex: 6, Text: "55-64"},
				{OrderIndex: 7, Text: "65+"},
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

	// Upsert alias for the survey id
	var aliasRowID int64
	aliasErr := tx.QueryRow(`SELECT id FROM aliases WHERE type = $1 AND alias = $2 LIMIT 1`, "survey", surveyAlias).Scan(&aliasRowID)
	switch aliasErr {
	case nil:
		if _, err := tx.Exec(`UPDATE aliases SET entity_id = $1, updated_at = NOW() WHERE id = $2`, surveyID, aliasRowID); err != nil {
			return err
		}
	case sql.ErrNoRows:
		if _, err := tx.Exec(`
            INSERT INTO aliases (type, alias, entity_id)
            VALUES ($1, $2, $3)
        `, "survey", surveyAlias, surveyID); err != nil {
			return err
		}
	default:
		return aliasErr
	}

	log.Println("Seeded: surveys -> ", surveyName)
	return nil
}
