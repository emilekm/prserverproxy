package types

import (
	"encoding/json"
)

type AuthAttempt struct {
	IP              string
	ServerToken     string
	KeyHash         string
	ClientToken     string
	ValidationToken string
	Version         string
	Mod             string
}

type PlayerProfile struct {
	KeyHash    string
	Name       string
	TrustLevel int
	VACBanned  bool
	RawData    map[string]any
}

type ServerSnapshot struct {
	ServerIP   string
	QueryPort  int
	Properties map[string]string
	Config     map[string]any
	Players    []json.RawMessage
}
