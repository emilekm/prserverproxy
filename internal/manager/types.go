package manager

// ServerConfiguration and ServerProperties are kept here for future use if typed
// struct parsing is needed again. Currently the server stores these as raw maps
// (map[string]any and map[string]string respectively) to avoid JSON round-trip
// complexity and silent error discards.

/*
import (
	"encoding/json"
	"maps"
)

type ServerConfiguration struct {
	AllowVACBanned bool   `json:"ec_allowVacBanned"`
	MinimumTrust   int    `json:"ec_minimumTrust"`
	MumbleIPPort   string `json:"MumbleIPPort"`
	Version        string `json:"version"`
	Mod            string `json:"mod"`
	CountryFlag    string `json:"countryFlag"`
	Extra          map[string]any
}

func (c *ServerConfiguration) UnmarshalJSON(data []byte) error {
	type Alias ServerConfiguration
	aux := &struct {
		*Alias
	}{
		Alias: (*Alias)(c),
	}

	var raw map[string]any
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}

	if err := json.Unmarshal(data, &aux); err != nil {
		return err
	}

	c.Extra = make(map[string]any)
	knownFields := map[string]struct{}{
		"ec_allowVacBanned": {},
		"ec_minimumTrust":   {},
		"MumbleIPPort":      {},
		"version":           {},
		"mod":               {},
		"countryFlag":       {},
	}

	for k, v := range raw {
		if _, ok := knownFields[k]; !ok {
			c.Extra[k] = v
		}
	}

	return nil
}

func (c *ServerConfiguration) MarshalJSON() ([]byte, error) {
	type Alias ServerConfiguration
	base := (*Alias)(c)

	baseJSON, err := json.Marshal(base)
	if err != nil {
		return nil, err
	}

	var baseMap map[string]any
	if err := json.Unmarshal(baseJSON, &baseMap); err != nil {
		return nil, err
	}

	maps.Copy(baseMap, c.Extra)

	return json.Marshal(baseMap)
}

func (c *ServerConfiguration) ToMap() map[string]any {
	data, _ := json.Marshal(c)
	var result map[string]any
	json.Unmarshal(data, &result)
	return result
}

type ServerProperties struct {
	Hostname         string `json:"hostname"`
	HostPort         string `json:"hostport"`
	GameName         string `json:"gamename"`
	GameVer          string `json:"gamever"`
	MapName          string `json:"mapname"`
	GameType         string `json:"gametype"`
	GameVariant      string `json:"gamevariant"`
	NumPlayers       string `json:"numplayers"`
	MaxPlayers       string `json:"maxplayers"`
	GameMode         string `json:"gamemode"`
	Password         string `json:"password"`
	TimeLimit        string `json:"timelimit"`
	RoundsPerMap     string `json:"roundspermap"`
	BF2Dedicated     string `json:"bf2_dedicated"`
	BF2Ranked        string `json:"bf2_ranked"`
	BF2Anticheat     string `json:"bf2_anticheat"`
	BF2OS            string `json:"bf2_os"`
	BF2Autorec       string `json:"bf2_autorec"`
	BF2D1            string `json:"bf2_d1"`
	BF2D2            string `json:"bf2_d2"`
	BF2Interest      string `json:"bf2_interest"`
	BF2Pure          string `json:"bf2_pure"`
	BF2MapSize       string `json:"bf2_mapsize"`
	BF2GlobalUnlocks string `json:"bf2_globalunlocks"`
	BF2FPS           string `json:"bf2_fps"`
	BF2Plasma        string `json:"bf2_plasma"`
	BF2ReservedSlots string `json:"bf2_reservedslots"`
	BF2TeamRatio     string `json:"bf2_teamratio"`
	BF2TeamDiff      string `json:"bf2_teamdiff"`
	BF2Bots          string `json:"bf2_bots"`
	BF2CoopBotRatio  string `json:"bf2_coopbotratio"`
	BF2CoopBotCount  string `json:"bf2_coopbotcount"`
	BF2CoopBotDiff   string `json:"bf2_coopbotdiff"`
	Extra            map[string]string
}

func (p *ServerProperties) UnmarshalJSON(data []byte) error {
	type Alias ServerProperties
	aux := &struct {
		*Alias
	}{
		Alias: (*Alias)(p),
	}

	var raw map[string]any
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}

	if err := json.Unmarshal(data, &aux); err != nil {
		return err
	}

	p.Extra = make(map[string]string)
	knownFields := map[string]struct{}{
		"hostname": {}, "hostport": {}, "gamename": {}, "gamever": {},
		"mapname": {}, "gametype": {}, "gamevariant": {}, "numplayers": {},
		"maxplayers": {}, "gamemode": {}, "password": {}, "timelimit": {},
		"roundspermap": {}, "bf2_dedicated": {}, "bf2_ranked": {},
		"bf2_anticheat": {}, "bf2_os": {}, "bf2_autorec": {}, "bf2_d1": {},
		"bf2_d2": {}, "bf2_interest": {}, "bf2_pure": {}, "bf2_mapsize": {},
		"bf2_globalunlocks": {}, "bf2_fps": {}, "bf2_plasma": {},
		"bf2_reservedslots": {}, "bf2_teamratio": {}, "bf2_teamdiff": {},
		"bf2_bots": {}, "bf2_coopbotratio": {}, "bf2_coopbotcount": {},
		"bf2_coopbotdiff": {},
	}

	for k, v := range raw {
		if _, ok := knownFields[k]; !ok {
			if str, ok := v.(string); ok {
				p.Extra[k] = str
			}
		}
	}

	return nil
}

func (p *ServerProperties) MarshalJSON() ([]byte, error) {
	type Alias ServerProperties
	base := (*Alias)(p)

	baseJSON, err := json.Marshal(base)
	if err != nil {
		return nil, err
	}

	var baseMap map[string]any
	if err := json.Unmarshal(baseJSON, &baseMap); err != nil {
		return nil, err
	}

	for k, v := range p.Extra {
		baseMap[k] = v
	}

	return json.Marshal(baseMap)
}

func (p *ServerProperties) ToMap() map[string]string {
	data, _ := json.Marshal(p)
	var result map[string]string
	json.Unmarshal(data, &result)
	return result
}

func NewServerPropertiesFromMap(m map[string]string) *ServerProperties {
	data, _ := json.Marshal(m)
	var props ServerProperties
	json.Unmarshal(data, &props)
	return &props
}

func NewServerConfigurationFromMap(m map[string]any) *ServerConfiguration {
	data, _ := json.Marshal(m)
	var config ServerConfiguration
	json.Unmarshal(data, &config)
	return &config
}
*/
