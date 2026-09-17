package types

import (
	"encoding/json"
	"maps"
	"time"
)

type ValidatePlayer struct {
	IP              string `json:"ip"`
	ServerToken     string `json:"servertoken"`
	KeyHash         string `json:"keyhash"`
	ClientToken     string `json:"clienttoken"`
	ValidationToken string `json:"validationtoken"`
}

type AuthAttempt struct {
	ValidatePlayer
	Version string `json:"version"`
	Mod     string `json:"mod"`
}

type PlayerProfile struct {
	KeyHash    string         `json:"keyHash"`
	Name       string         `json:"name"`
	TrustLevel int            `json:"trustLevel"`
	VACBanned  bool           `json:"vacBanned"`
	RawData    map[string]any `json:"-"`
}

type ServerSnapshot struct {
	ServerIP   string            `json:"ServerIp"`
	QueryPort  int               `json:"QueryPort"`
	Properties map[string]string `json:"Properties"`
	Config     map[string]any    `json:"Config"`
	Players    []json.RawMessage `json:"Players"`
}

type Player struct {
	PlayerProfile
	Whitelisted              bool      `json:"whitelisted"`
	UnexpectedErrorVerifying bool      `json:"unexpectedErrorVerifying"`
	DataTime                 time.Time `json:"-"`
	Known                    bool      `json:"known"`
}

// MarshalJSON merges RawData (the full API response) with the typed fields,
// giving typed fields precedence so they cannot be overwritten by raw API data.
func (p *Player) MarshalJSON() ([]byte, error) {
	// Start from RawData so all extra API fields (legacy, createdAt, relatedKeys, etc.) are included.
	merged := make(map[string]any, len(p.RawData))
	maps.Copy(merged, p.RawData)

	type plain Player
	typed, err := json.Marshal((*plain)(p))
	if err != nil {
		return nil, err
	}
	var typedMap map[string]any
	if err := json.Unmarshal(typed, &typedMap); err != nil {
		return nil, err
	}
	maps.Copy(merged, typedMap)

	return json.Marshal(merged)
}
