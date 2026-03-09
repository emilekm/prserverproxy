package manager

import (
	"encoding/json"
	"fmt"
	"maps"
	"net"
	"slices"
	"sync"
	"time"
)

type ServerState struct {
	PythonAddr    *net.UDPAddr
	Properties    *ServerProperties
	Players       []json.RawMessage
	LicenseKey    string
	ServerIP      string
	Configuration *ServerConfiguration
}

type Server struct {
	mu            sync.RWMutex
	port          int
	lastKeepAlive time.Time
	ready         bool
	state         ServerState
}

func NewServer(port int) *Server {
	return &Server{
		port:          port,
		lastKeepAlive: time.Now(),
		ready:         false,
		state: ServerState{
			Properties:    &ServerProperties{Extra: make(map[string]string)},
			Players:       make([]json.RawMessage, 0),
			Configuration: &ServerConfiguration{Extra: make(map[string]any)},
		},
	}
}

// ServerInfo is used by ServersManager and AuthProxy for activity checks and auth validation.
type ServerInfo struct {
	LicenseKey     string
	HostPort       string
	Version        string
	Mod            string
	AllowVACBanned bool
	MinimumTrust   int
}

func (s *Server) GetServerInfo() ServerInfo {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var hostPort, version, mod string
	var allowVACBanned bool
	var minimumTrust int
	if s.state.Properties != nil {
		hostPort = s.state.Properties.HostPort
	}
	if s.state.Configuration != nil {
		version = s.state.Configuration.Version
		mod = s.state.Configuration.Mod
		allowVACBanned = s.state.Configuration.AllowVACBanned
		minimumTrust = s.state.Configuration.MinimumTrust
	}
	return ServerInfo{
		LicenseKey:     s.state.LicenseKey,
		HostPort:       hostPort,
		Version:        version,
		Mod:            mod,
		AllowVACBanned: allowVACBanned,
		MinimumTrust:   minimumTrust,
	}
}

// UpdatePayload is used by ServersManager to build the API request for a server update.
type UpdatePayload struct {
	LicenseKey string
	ServerIP   string
	Properties *ServerProperties
	Config     *ServerConfiguration
	Players    []json.RawMessage
}

func (s *Server) GetUpdatePayload() UpdatePayload {
	s.mu.RLock()
	defer s.mu.RUnlock()

	propsCopy := &ServerProperties{Extra: make(map[string]string)}
	if s.state.Properties != nil {
		*propsCopy = *s.state.Properties
		maps.Copy(propsCopy.Extra, s.state.Properties.Extra)
	}

	configCopy := &ServerConfiguration{Extra: make(map[string]any)}
	if s.state.Configuration != nil {
		*configCopy = *s.state.Configuration
		maps.Copy(configCopy.Extra, s.state.Configuration.Extra)
	}

	return UpdatePayload{
		LicenseKey: s.state.LicenseKey,
		ServerIP:   s.state.ServerIP,
		Properties: propsCopy,
		Config:     configCopy,
		Players:    slices.Clone(s.state.Players),
	}
}

// PythonAddr returns the UDP address of the game server's Python layer.
func (s *Server) PythonAddr() *net.UDPAddr {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.state.PythonAddr
}

func (s *Server) SetConfiguration(licenseKey, serverIP string, config *ServerConfiguration, pythonAddr *net.UDPAddr) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.state.LicenseKey = licenseKey
	s.state.ServerIP = serverIP
	s.state.Configuration = config
	s.state.PythonAddr = pythonAddr
}

func (s *Server) SetPlayers(players []json.RawMessage, pythonAddr *net.UDPAddr) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.state.Players = players
	s.state.PythonAddr = pythonAddr
}

func (s *Server) GetPort() int {
	return s.port
}

func (s *Server) GetLastKeepAlive() time.Time {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.lastKeepAlive
}

func (s *Server) IsReady() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.ready
}

func (s *Server) KeepAlive() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.lastKeepAlive = time.Now()
}

func (s *Server) ParseInfo(properties map[string]string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.state.Properties = NewServerPropertiesFromMap(properties)
	s.lastKeepAlive = time.Now()

	if s.state.Properties.NumPlayers == "0" {
		s.state.Players = make([]json.RawMessage, 0)
	}

	s.ready = true
}

func (s *Server) String() string {
	s.mu.RLock()
	defer s.mu.RUnlock()

	name := "Unknown server name"
	if s.state.Properties != nil && s.state.Properties.Hostname != "" {
		name = s.state.Properties.Hostname
	}

	gamePort := "Unknown game port"
	if s.state.Properties != nil && s.state.Properties.HostPort != "" {
		gamePort = s.state.Properties.HostPort
	}

	str := fmt.Sprintf("%s (Game: %s, Query: %d) | ", name, gamePort, s.port)

	if s.state.LicenseKey == "" {
		str += "Waiting for server configs..."
	}

	return str
}
