package models

import (
	"bttb/db"
	"time"
)

type Survey struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

func (s *Survey) Save() error {
	row := db.DB.QueryRow(`
		INSERT INTO surveys (name, description)
		VALUES ($1, $2)
		RETURNING id, created_at, updated_at
	`, s.Name, s.Description)
	return row.Scan(&s.ID, &s.CreatedAt, &s.UpdatedAt)
}

func (s *Survey) Update() error {
	row := db.DB.QueryRow(`
		UPDATE surveys SET name = $1, description = $2, updated_at = NOW()
		WHERE id = $3 RETURNING updated_at
	`, s.Name, s.Description, s.ID)
	return row.Scan(&s.UpdatedAt)
}

func (s *Survey) Delete() error {
	_, err := db.DB.Exec(`DELETE FROM surveys WHERE id = $1`, s.ID)
	return err
}

func GetSurveyByID(id string) (*Survey, error) {
	row := db.DB.QueryRow(`
		SELECT id, name, description, created_at, updated_at
		FROM surveys WHERE id = $1
	`, id)
	var s Survey
	if err := row.Scan(&s.ID, &s.Name, &s.Description, &s.CreatedAt, &s.UpdatedAt); err != nil {
		return nil, err
	}
	return &s, nil
}

func ListSurveys() ([]Survey, error) {
	rows, err := db.DB.Query(`
		SELECT id, name, description, created_at, updated_at
		FROM surveys ORDER BY created_at DESC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := []Survey{}
	for rows.Next() {
		var s Survey
		if err := rows.Scan(&s.ID, &s.Name, &s.Description, &s.CreatedAt, &s.UpdatedAt); err != nil {
			return nil, err
		}
		items = append(items, s)
	}
	return items, nil
}
