package manager

import (
	"encoding/json"
	"time"
)

type Player struct {
	KeyHash                  string                 `json:"keyHash"`
	Name                     string                 `json:"name,omitempty"`
	TrustLevel               int                    `json:"trustLevel,omitempty"`
	VACBanned                bool                   `json:"vacBanned,omitempty"`
	Whitelisted              bool                   `json:"whitelisted"`
	UnexpectedErrorVerifying bool                   `json:"unexpectedErrorVerifying"`
	DataTime                 time.Time              `json:"-"`
	Known                    bool                   `json:"known"`
	RawData                  map[string]interface{} `json:"-"`
}

func NewPlayer(data map[string]interface{}, whitelisted bool) *Player {
	p := &Player{
		Known:       true,
		Whitelisted: whitelisted,
		DataTime:    time.Now(),
		RawData:     data,
	}

	if keyHash, ok := data["keyHash"].(string); ok {
		p.KeyHash = keyHash
	}
	if name, ok := data["name"].(string); ok {
		p.Name = name
	}
	if trustLevel, ok := data["trustLevel"].(float64); ok {
		p.TrustLevel = int(trustLevel)
	}
	if vacBanned, ok := data["vacBanned"].(bool); ok {
		p.VACBanned = vacBanned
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
	result := make(map[string]interface{})
	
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
