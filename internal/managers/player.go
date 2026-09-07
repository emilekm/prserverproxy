package managers

import (
	"encoding/json"
	"maps"
	"time"

	"github.com/emilekm/go-prserverproxy/internal/types"
)

type Player struct {
	KeyHash                  string         `json:"keyHash"`
	Name                     string         `json:"name,omitempty"`
	TrustLevel               int            `json:"trustLevel,omitempty"`
	VACBanned                bool           `json:"vacBanned,omitempty"`
	Whitelisted              bool           `json:"whitelisted"`
	UnexpectedErrorVerifying bool           `json:"unexpectedErrorVerifying"`
	DataTime                 time.Time      `json:"-"`
	Known                    bool           `json:"known"`
	RawData                  map[string]any `json:"-"`
}

func NewPlayer(data types.PlayerProfile, whitelisted bool) *Player {
	return &Player{
		Known:       true,
		Whitelisted: whitelisted,
		DataTime:    time.Now(),
		KeyHash:     data.KeyHash,
		Name:        data.Name,
		TrustLevel:  data.TrustLevel,
		VACBanned:   data.VACBanned,
		RawData:     data.RawData,
	}
}

func NewPlayerMSError(keyHash string) *Player {
	return &Player{
		KeyHash:                  keyHash,
		Known:                    true,
		UnexpectedErrorVerifying: true,
		DataTime:                 time.Now(),
	}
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
