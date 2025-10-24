package models

import (
	"bttb/db"
	"database/sql"
	"time"
)

type ChatFolder struct {
	ID        string    `json:"id"`
	UserID    string    `json:"user_id"`
	AgentID   string    `json:"agent_id"`
	ParentID  *string   `json:"parent_id,omitempty"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (f *ChatFolder) Save() error {
	query := `
		INSERT INTO chat_folders (user_id, agent_id, parent_id, name)
		VALUES ($1, $2, $3, $4)
		RETURNING id, created_at, updated_at
	`

	var parent sql.NullString
	if f.ParentID != nil && *f.ParentID != "" {
		parent = sql.NullString{String: *f.ParentID, Valid: true}
	}

	row := db.DB.QueryRow(query, f.UserID, f.AgentID, parent, f.Name)
	return row.Scan(&f.ID, &f.CreatedAt, &f.UpdatedAt)
}

func (f *ChatFolder) UpdateName() error {
	row := db.DB.QueryRow(`
		UPDATE chat_folders SET name = $1, updated_at = NOW() WHERE id = $2 RETURNING updated_at
	`, f.Name, f.ID)
	return row.Scan(&f.UpdatedAt)
}

func (f *ChatFolder) MoveToParent(parentID *string) error {
	var parent sql.NullString
	if parentID != nil && *parentID != "" {
		parent = sql.NullString{String: *parentID, Valid: true}
	}
	row := db.DB.QueryRow(`
		UPDATE chat_folders SET parent_id = $1, updated_at = NOW() WHERE id = $2 RETURNING updated_at
	`, parent, f.ID)
	return row.Scan(&f.UpdatedAt)
}

func (f *ChatFolder) Delete() error {
	_, err := db.DB.Exec(`DELETE FROM chat_folders WHERE id = $1`, f.ID)
	return err
}

func ListFolders(userID string, agentID string, parentID *string) ([]ChatFolder, error) {
	var (
		rows *sql.Rows
		err  error
	)
	if parentID == nil || *parentID == "" {
		rows, err = db.DB.Query(`
			SELECT id, user_id, agent_id, parent_id, name, created_at, updated_at
			FROM chat_folders
			WHERE user_id = $1 AND agent_id = $2 AND parent_id IS NULL
			ORDER BY name ASC
		`, userID, agentID)
	} else {
		rows, err = db.DB.Query(`
			SELECT id, user_id, agent_id, parent_id, name, created_at, updated_at
			FROM chat_folders
			WHERE user_id = $1 AND agent_id = $2 AND parent_id = $3
			ORDER BY name ASC
		`, userID, agentID, *parentID)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := []ChatFolder{}
	for rows.Next() {
		var f ChatFolder
		var parent sql.NullString
		if err := rows.Scan(&f.ID, &f.UserID, &f.AgentID, &parent, &f.Name, &f.CreatedAt, &f.UpdatedAt); err != nil {
			return nil, err
		}
		if parent.Valid {
			v := parent.String
			f.ParentID = &v
		}
		list = append(list, f)
	}
	return list, nil
}

type FolderContent struct {
	Folders       []ChatFolder       `json:"folders"`
	Conversations []ChatConversation `json:"conversations"`
}

func GetFolderContent(userID string, agentID string, parentID *string) (*FolderContent, error) {
	folders, err := ListFolders(userID, agentID, parentID)
	if err != nil {
		return nil, err
	}

	// conversations at this level (folder_id equals parentID or NULL for root)
	var (
		rows *sql.Rows
	)
	if parentID == nil || *parentID == "" {
		rows, err = db.DB.Query(`
			SELECT id, user_id, agent_id, folder_id, name, created_at, updated_at
			FROM chat_conversations
			WHERE user_id = $1 AND agent_id = $2 AND folder_id IS NULL
			ORDER BY updated_at DESC
		`, userID, agentID)
	} else {
		rows, err = db.DB.Query(`
			SELECT id, user_id, agent_id, folder_id, name, created_at, updated_at
			FROM chat_conversations
			WHERE user_id = $1 AND agent_id = $2 AND folder_id = $3
			ORDER BY updated_at DESC
		`, userID, agentID, *parentID)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	convs := []ChatConversation{}
	for rows.Next() {
		var c ChatConversation
		var nameParam sql.NullString
		var folder sql.NullString
		if err := rows.Scan(&c.ID, &c.UserID, &c.AgentID, &folder, &nameParam, &c.CreatedAt, &c.UpdatedAt); err != nil {
			return nil, err
		}
		if nameParam.Valid {
			n := nameParam.String
			c.Name = n
		}
		if folder.Valid {
			v := folder.String
			c.FolderID = &v
		}
		convs = append(convs, c)
	}

	return &FolderContent{Folders: folders, Conversations: convs}, nil
}
