package models

import (
	"bttb/db"
	"database/sql"
	"strings"
	"time"
)

const (
	DefaultVoiceProvider = "openai"
	DefaultVoiceCode     = "ash"
)

// AgentAudioMode selects which voice slot on an agent_audio_profile to resolve:
// response (TTS / realtime output) vs STT (speech-to-text input).
type AgentAudioMode string

const (
	AgentAudioModeResponse AgentAudioMode = "response"
	AgentAudioModeSTT      AgentAudioMode = "stt"
)

// IsSTT reports whether the STT voice column should be used.
func (m AgentAudioMode) IsSTT() bool {
	return m == AgentAudioModeSTT
}

// NormalizeAgentAudioMode maps legacy/unknown strings to a valid mode (default: response).
func NormalizeAgentAudioMode(s string) AgentAudioMode {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case string(AgentAudioModeSTT):
		return AgentAudioModeSTT
	default:
		return AgentAudioModeResponse
	}
}

type AgentVoice struct {
	ID               string    `json:"id"`
	ProviderName     string    `json:"provider_name"`
	Code             string    `json:"code"`
	Label            string    `json:"label"`
	SupportsResponse bool      `json:"supports_response"`
	SupportsSTT      bool      `json:"supports_stt"`
	GenderHint       *string   `json:"gender_hint,omitempty"`
	SampleAudioPath  *string   `json:"sample_audio_path,omitempty"`
	IsActive         bool      `json:"is_active"`
	CreatedAt        time.Time `json:"created_at"`
	UpdatedAt        time.Time `json:"updated_at"`
}

type AgentVibe struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Prompt    *string   `json:"prompt,omitempty"`
	IsActive  bool      `json:"is_active"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type AgentAudioProfile struct {
	AgentID         string      `json:"agent_id"`
	ResponseVoiceID *string     `json:"response_voice_id,omitempty"`
	STTVoiceID      *string     `json:"stt_voice_id,omitempty"`
	VibeText        *string     `json:"vibe_text,omitempty"`
	CreatedAt       time.Time   `json:"created_at"`
	UpdatedAt       time.Time   `json:"updated_at"`
	ResponseVoice   *AgentVoice `json:"response_voice,omitempty"`
	STTVoice        *AgentVoice `json:"stt_voice,omitempty"`
}

type ResolvedAgentAudioSettings struct {
	AgentID            string         `json:"agent_id,omitempty"`
	Mode               AgentAudioMode `json:"mode"`
	ProviderName       string         `json:"provider_name"`
	RequestedVoiceCode *string        `json:"requested_voice_code,omitempty"`
	ResolvedVoiceCode  string         `json:"resolved_voice_code"`
	FallbackUsed       bool           `json:"fallback_used"`
	VibePrompt         *string        `json:"vibe_prompt,omitempty"`
}

type UpsertAgentAudioProfileInput struct {
	AgentID         string
	ResponseVoiceID *string
	STTVoiceID      *string
	VibeText        *string
}

type AgentVibeUpdate struct {
	Name     *string
	Prompt   *string
	IsActive *bool
}

func ListAgentVoices(providerName string, onlyActive bool) ([]AgentVoice, error) {
	provider := strings.TrimSpace(providerName)
	if provider == "" {
		provider = DefaultVoiceProvider
	}
	rows, err := db.DB.Query(`
		SELECT id, provider_name, code, label, supports_response, supports_stt, gender_hint, sample_audio_path, is_active, created_at, updated_at
		FROM agent_voices
		WHERE provider_name = $1
		  AND ($2::boolean = FALSE OR is_active = TRUE)
		ORDER BY code ASC
	`, provider, onlyActive)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := []AgentVoice{}
	for rows.Next() {
		v, err := scanAgentVoiceFromRows(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, *v)
	}
	return list, rows.Err()
}

func GetAgentVoiceByProviderAndCode(providerName string, code string) (*AgentVoice, error) {
	row := db.DB.QueryRow(`
		SELECT id, provider_name, code, label, supports_response, supports_stt, gender_hint, sample_audio_path, is_active, created_at, updated_at
		FROM agent_voices
		WHERE provider_name = $1 AND code = $2
		LIMIT 1
	`, strings.TrimSpace(providerName), strings.TrimSpace(code))
	return scanAgentVoiceFromRow(row)
}

func GetFallbackAgentVoice(providerName string) (*AgentVoice, error) {
	provider := strings.TrimSpace(providerName)
	if provider == "" {
		provider = DefaultVoiceProvider
	}
	// Preferred explicit fallback voice.
	if v, err := GetAgentVoiceByProviderAndCode(provider, DefaultVoiceCode); err == nil && v != nil && v.IsActive {
		return v, nil
	}
	// Fallback to any active provider voice.
	row := db.DB.QueryRow(`
		SELECT id, provider_name, code, label, supports_response, supports_stt, gender_hint, sample_audio_path, is_active, created_at, updated_at
		FROM agent_voices
		WHERE provider_name = $1 AND is_active = TRUE
		ORDER BY code ASC
		LIMIT 1
	`, provider)
	return scanAgentVoiceFromRow(row)
}

func (v *AgentVibe) Save() error {
	row := db.DB.QueryRow(`
		INSERT INTO agent_vibes (name, prompt, is_active)
		VALUES ($1, $2, COALESCE($3, TRUE))
		RETURNING id, created_at, updated_at
	`, v.Name, nullableText(v.Prompt), v.IsActive)
	return row.Scan(&v.ID, &v.CreatedAt, &v.UpdatedAt)
}

func (v *AgentVibe) Update() error {
	row := db.DB.QueryRow(`
		UPDATE agent_vibes
		SET name = COALESCE($1, name),
			prompt = $2,
			is_active = COALESCE($3, is_active),
			updated_at = NOW()
		WHERE id = $4
		RETURNING updated_at
	`, nullableText(v.stringPtr(v.Name)), nullableText(v.Prompt), sql.NullBool{Bool: v.IsActive, Valid: true}, v.ID)
	return row.Scan(&v.UpdatedAt)
}

func (v *AgentVibe) Delete() error {
	_, err := db.DB.Exec(`DELETE FROM agent_vibes WHERE id = $1`, v.ID)
	return err
}

func ListAgentVibes(onlyActive bool) ([]AgentVibe, error) {
	rows, err := db.DB.Query(`
		SELECT id, name, prompt, is_active, created_at, updated_at
		FROM agent_vibes
		WHERE ($1::boolean = FALSE OR is_active = TRUE)
		ORDER BY name ASC
	`, onlyActive)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AgentVibe{}
	for rows.Next() {
		vibe, err := scanAgentVibeFromRows(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *vibe)
	}
	return out, rows.Err()
}

func GetAgentVibeByID(id string) (*AgentVibe, error) {
	row := db.DB.QueryRow(`
		SELECT id, name, prompt, is_active, created_at, updated_at
		FROM agent_vibes
		WHERE id = $1
		LIMIT 1
	`, id)
	return scanAgentVibeFromRow(row)
}

func UpdateAgentVibe(id string, update AgentVibeUpdate) (*AgentVibe, error) {
	setParts := []string{}
	args := []any{}
	idx := 1
	if update.Name != nil {
		setParts = append(setParts, "name = $"+itoa(idx))
		args = append(args, strings.TrimSpace(*update.Name))
		idx++
	}
	if update.Prompt != nil {
		setParts = append(setParts, "prompt = $"+itoa(idx))
		args = append(args, nullableText(update.Prompt))
		idx++
	}
	if update.IsActive != nil {
		setParts = append(setParts, "is_active = $"+itoa(idx))
		args = append(args, *update.IsActive)
		idx++
	}
	if len(setParts) > 0 {
		args = append(args, id)
		query := "UPDATE agent_vibes SET " + strings.Join(setParts, ", ") + ", updated_at = NOW() WHERE id = $" + itoa(idx)
		if _, err := db.DB.Exec(query, args...); err != nil {
			return nil, err
		}
	}
	return GetAgentVibeByID(id)
}

func UpsertAgentAudioProfile(in UpsertAgentAudioProfileInput) (*AgentAudioProfile, error) {
	row := db.DB.QueryRow(`
		INSERT INTO agent_audio_profiles (agent_id, response_voice_id, stt_voice_id, vibe_text)
		VALUES ($1, $2::uuid, $3::uuid, $4)
		ON CONFLICT (agent_id)
		DO UPDATE SET
			response_voice_id = EXCLUDED.response_voice_id,
			stt_voice_id = EXCLUDED.stt_voice_id,
			vibe_text = EXCLUDED.vibe_text,
			updated_at = NOW()
		RETURNING created_at, updated_at
	`, in.AgentID, nullableUUID(in.ResponseVoiceID), nullableUUID(in.STTVoiceID), nullableVibeText(in.VibeText))
	var p AgentAudioProfile
	p.AgentID = in.AgentID
	p.ResponseVoiceID = in.ResponseVoiceID
	p.STTVoiceID = in.STTVoiceID
	p.VibeText = in.VibeText
	if err := row.Scan(&p.CreatedAt, &p.UpdatedAt); err != nil {
		return nil, err
	}
	return GetAgentAudioProfile(in.AgentID)
}

func GetAgentAudioProfile(agentID string) (*AgentAudioProfile, error) {
	row := db.DB.QueryRow(`
		SELECT p.agent_id, p.response_voice_id, p.stt_voice_id, p.vibe_text, p.created_at, p.updated_at,
		       rv.id, rv.provider_name, rv.code, rv.label, rv.supports_response, rv.supports_stt, rv.gender_hint, rv.sample_audio_path, rv.is_active, rv.created_at, rv.updated_at,
		       sv.id, sv.provider_name, sv.code, sv.label, sv.supports_response, sv.supports_stt, sv.gender_hint, sv.sample_audio_path, sv.is_active, sv.created_at, sv.updated_at
		FROM agent_audio_profiles p
		LEFT JOIN agent_voices rv ON rv.id = p.response_voice_id
		LEFT JOIN agent_voices sv ON sv.id = p.stt_voice_id
		WHERE p.agent_id = $1
		LIMIT 1
	`, agentID)

	var profile AgentAudioProfile
	var responseVoiceID sql.NullString
	var sttVoiceID sql.NullString
	var vibeText sql.NullString

	var rv AgentVoice
	var rvID sql.NullString
	var rvProviderName sql.NullString
	var rvCode sql.NullString
	var rvLabel sql.NullString
	var rvSupportsResponse sql.NullBool
	var rvSupportsSTT sql.NullBool
	var rvGender sql.NullString
	var rvSample sql.NullString
	var rvIsActive sql.NullBool
	var rvCreatedAt sql.NullTime
	var rvUpdatedAt sql.NullTime

	var sv AgentVoice
	var svID sql.NullString
	var svProviderName sql.NullString
	var svCode sql.NullString
	var svLabel sql.NullString
	var svSupportsResponse sql.NullBool
	var svSupportsSTT sql.NullBool
	var svGender sql.NullString
	var svSample sql.NullString
	var svIsActive sql.NullBool
	var svCreatedAt sql.NullTime
	var svUpdatedAt sql.NullTime

	err := row.Scan(
		&profile.AgentID, &responseVoiceID, &sttVoiceID, &vibeText, &profile.CreatedAt, &profile.UpdatedAt,
		&rvID, &rvProviderName, &rvCode, &rvLabel, &rvSupportsResponse, &rvSupportsSTT, &rvGender, &rvSample, &rvIsActive, &rvCreatedAt, &rvUpdatedAt,
		&svID, &svProviderName, &svCode, &svLabel, &svSupportsResponse, &svSupportsSTT, &svGender, &svSample, &svIsActive, &svCreatedAt, &svUpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	if responseVoiceID.Valid {
		v := responseVoiceID.String
		profile.ResponseVoiceID = &v
	}
	if sttVoiceID.Valid {
		v := sttVoiceID.String
		profile.STTVoiceID = &v
	}
	if vibeText.Valid {
		v := vibeText.String
		profile.VibeText = &v
	}
	if rvID.Valid {
		rv.ID = rvID.String
		if rvProviderName.Valid {
			rv.ProviderName = rvProviderName.String
		}
		if rvCode.Valid {
			rv.Code = rvCode.String
		}
		if rvLabel.Valid {
			rv.Label = rvLabel.String
		}
		if rvSupportsResponse.Valid {
			rv.SupportsResponse = rvSupportsResponse.Bool
		}
		if rvSupportsSTT.Valid {
			rv.SupportsSTT = rvSupportsSTT.Bool
		}
		if rvGender.Valid {
			g := rvGender.String
			rv.GenderHint = &g
		}
		if rvSample.Valid {
			s := rvSample.String
			rv.SampleAudioPath = &s
		}
		if rvIsActive.Valid {
			rv.IsActive = rvIsActive.Bool
		}
		if rvCreatedAt.Valid {
			rv.CreatedAt = rvCreatedAt.Time
		}
		if rvUpdatedAt.Valid {
			rv.UpdatedAt = rvUpdatedAt.Time
		}
		profile.ResponseVoice = &rv
	}
	if svID.Valid {
		sv.ID = svID.String
		if svProviderName.Valid {
			sv.ProviderName = svProviderName.String
		}
		if svCode.Valid {
			sv.Code = svCode.String
		}
		if svLabel.Valid {
			sv.Label = svLabel.String
		}
		if svSupportsResponse.Valid {
			sv.SupportsResponse = svSupportsResponse.Bool
		}
		if svSupportsSTT.Valid {
			sv.SupportsSTT = svSupportsSTT.Bool
		}
		if svGender.Valid {
			g := svGender.String
			sv.GenderHint = &g
		}
		if svSample.Valid {
			s := svSample.String
			sv.SampleAudioPath = &s
		}
		if svIsActive.Valid {
			sv.IsActive = svIsActive.Bool
		}
		if svCreatedAt.Valid {
			sv.CreatedAt = svCreatedAt.Time
		}
		if svUpdatedAt.Valid {
			sv.UpdatedAt = svUpdatedAt.Time
		}
		profile.STTVoice = &sv
	}
	return &profile, nil
}

func ResolveAgentAudioSettings(agentID string, providerName string, mode AgentAudioMode) (*ResolvedAgentAudioSettings, error) {
	provider := strings.TrimSpace(providerName)
	if provider == "" {
		provider = DefaultVoiceProvider
	}
	if mode != AgentAudioModeSTT {
		mode = AgentAudioModeResponse
	}
	resolved := &ResolvedAgentAudioSettings{
		AgentID:      strings.TrimSpace(agentID),
		Mode:         mode,
		ProviderName: provider,
		FallbackUsed: true,
	}

	fallback, err := GetFallbackAgentVoice(provider)
	if err != nil {
		return nil, err
	}
	resolved.ResolvedVoiceCode = fallback.Code

	profile, err := GetAgentAudioProfile(agentID)
	if err != nil {
		if err == sql.ErrNoRows {
			return resolved, nil
		}
		return nil, err
	}

	var chosen *AgentVoice
	if resolved.Mode.IsSTT() {
		chosen = profile.STTVoice
	} else {
		chosen = profile.ResponseVoice
	}
	if chosen != nil {
		reqCode := chosen.Code
		resolved.RequestedVoiceCode = &reqCode
		if chosen.IsActive && strings.EqualFold(chosen.ProviderName, provider) {
			supported := chosen.SupportsResponse
			if resolved.Mode.IsSTT() {
				supported = chosen.SupportsSTT
			}
			if supported {
				resolved.ResolvedVoiceCode = chosen.Code
				resolved.FallbackUsed = false
			}
		}
	}

	if profile.VibeText != nil && strings.TrimSpace(*profile.VibeText) != "" {
		p := strings.TrimSpace(*profile.VibeText)
		resolved.VibePrompt = &p
	}

	return resolved, nil
}

func BuildVibePrompt(v *AgentVibe) string {
	if v == nil {
		return ""
	}
	if v.Prompt == nil {
		return ""
	}
	return strings.TrimSpace(*v.Prompt)
}

func scanAgentVoiceFromRows(rows *sql.Rows) (*AgentVoice, error) {
	var out AgentVoice
	var gender sql.NullString
	var sample sql.NullString
	if err := rows.Scan(&out.ID, &out.ProviderName, &out.Code, &out.Label, &out.SupportsResponse, &out.SupportsSTT, &gender, &sample, &out.IsActive, &out.CreatedAt, &out.UpdatedAt); err != nil {
		return nil, err
	}
	if gender.Valid {
		v := gender.String
		out.GenderHint = &v
	}
	if sample.Valid {
		v := sample.String
		out.SampleAudioPath = &v
	}
	return &out, nil
}

func scanAgentVoiceFromRow(row *sql.Row) (*AgentVoice, error) {
	var out AgentVoice
	var gender sql.NullString
	var sample sql.NullString
	if err := row.Scan(&out.ID, &out.ProviderName, &out.Code, &out.Label, &out.SupportsResponse, &out.SupportsSTT, &gender, &sample, &out.IsActive, &out.CreatedAt, &out.UpdatedAt); err != nil {
		return nil, err
	}
	if gender.Valid {
		v := gender.String
		out.GenderHint = &v
	}
	if sample.Valid {
		v := sample.String
		out.SampleAudioPath = &v
	}
	return &out, nil
}

func scanAgentVibeFromRows(rows *sql.Rows) (*AgentVibe, error) {
	var out AgentVibe
	var prompt sql.NullString
	if err := rows.Scan(&out.ID, &out.Name, &prompt, &out.IsActive, &out.CreatedAt, &out.UpdatedAt); err != nil {
		return nil, err
	}
	if prompt.Valid {
		v := prompt.String
		out.Prompt = &v
	}
	return &out, nil
}

func scanAgentVibeFromRow(row *sql.Row) (*AgentVibe, error) {
	var out AgentVibe
	var prompt sql.NullString
	if err := row.Scan(&out.ID, &out.Name, &prompt, &out.IsActive, &out.CreatedAt, &out.UpdatedAt); err != nil {
		return nil, err
	}
	if prompt.Valid {
		v := prompt.String
		out.Prompt = &v
	}
	return &out, nil
}

func nullableText(v *string) sql.NullString {
	if v == nil {
		return sql.NullString{}
	}
	s := strings.TrimSpace(*v)
	if s == "" {
		return sql.NullString{}
	}
	return sql.NullString{String: s, Valid: true}
}

func nullableUUID(v *string) any {
	if v == nil || strings.TrimSpace(*v) == "" {
		return nil
	}
	return strings.TrimSpace(*v)
}

// nullableVibeText maps optional vibe text to a DB value: NULL for nil/empty/whitespace.
func nullableVibeText(v *string) any {
	if v == nil {
		return nil
	}
	s := strings.TrimSpace(*v)
	if s == "" {
		return nil
	}
	return s
}

func (v *AgentVibe) stringPtr(s string) *string {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	return &s
}
