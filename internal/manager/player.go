package manager

import (
	"encoding/json"
	"time"

	"github.com/emilekm/go-prserverproxy/internal/api"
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

func NewPlayer(data *api.AuthResponse, whitelisted bool) *Player {
	p := &Player{
		Known:       true,
		Whitelisted: whitelisted,
		DataTime:    time.Now(),
		KeyHash:     data.KeyHash,
		Name:        data.Name,
		TrustLevel:  data.TrustLevel,
		VACBanned:   data.VACBanned,
		RawData:     data.RawData,
	}

	return p
}

func NewPlayerMSError(keyHash string) *Player {
	return &Player{
		KeyHash:                  keyHash,
		Known:                    true,
		UnexpectedErrorVerifying: true,
		DataTime:                 time.Now(),
	}
}

func (p *Player) ToJSON() ([]byte, error) {
	result := make(map[string]any)

	result["keyHash"] = p.KeyHash
	result["known"] = p.Known
	result["whitelisted"] = p.Whitelisted
	result["unexpectedErrorVerifying"] = p.UnexpectedErrorVerifying

	if p.Name != "" {
		result["name"] = p.Name
	}
	if p.TrustLevel > 0 {
		result["trustLevel"] = p.TrustLevel
	}
	if p.VACBanned {
		result["vacBanned"] = p.VACBanned
	}

	for k, v := range p.RawData {
		if _, exists := result[k]; !exists {
			result[k] = v
		}
	}

	return json.Marshal(result)
}
