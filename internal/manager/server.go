package manager

import (
	"encoding/json"
	"fmt"
	"maps"
	"net"
	"slices"
	"sync"
	"time"

	"github.com/emilekm/go-prserverproxy/internal/api"
)

type ServerState struct {
	PythonAddr *net.UDPAddr
	Players    []json.RawMessage
	LicenseKey string
	ServerIP   string

	// Raw maps forwarded verbatim to the API.
	Properties map[string]string
	Config     map[string]any

	// Typed fields extracted from Properties/Config that Go code actually reads.
	HostPort       string
	Hostname       string
	NumPlayers     string
	Version        string
	Mod            string
	AllowVACBanned bool
	MinimumTrust   int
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
		state: ServerState{
			Properties: make(map[string]string),
			Config:     make(map[string]any),
			Players:    make([]json.RawMessage, 0),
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
	return ServerInfo{
		LicenseKey:     s.state.LicenseKey,
		HostPort:       s.state.HostPort,
		Version:        s.state.Version,
		Mod:            s.state.Mod,
		AllowVACBanned: s.state.AllowVACBanned,
		MinimumTrust:   s.state.MinimumTrust,
	}
}

// UpdatePayload is used by ServersManager to build the API request for a server update.
// ToAPIRequest builds the master server update request for this server.
// Returns the license key separately as it is used as an HTTP header, not in the body.
func (s *Server) ToAPIRequest() (licenseKey string, req *api.ServerInfoRequest) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	propsCopy := make(map[string]string, len(s.state.Properties))
	maps.Copy(propsCopy, s.state.Properties)

	configCopy := make(map[string]any, len(s.state.Config))
	maps.Copy(configCopy, s.state.Config)

	return s.state.LicenseKey, &api.ServerInfoRequest{
		ServerIP:   s.state.ServerIP,
		QueryPort:  s.port,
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

func (s *Server) SetConfiguration(licenseKey, serverIP string, config map[string]any, pythonAddr *net.UDPAddr) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.state.LicenseKey = licenseKey
	s.state.ServerIP = serverIP
	s.state.Config = config
	s.state.PythonAddr = pythonAddr

	s.state.Version, _ = config["version"].(string)
	s.state.Mod, _ = config["mod"].(string)
	s.state.AllowVACBanned, _ = config["ec_allowVacBanned"].(bool)
	if trust, ok := config["ec_minimumTrust"].(float64); ok {
		s.state.MinimumTrust = int(trust)
	}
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

	s.state.Properties = properties
	s.state.HostPort = properties["hostport"]
	s.state.Hostname = properties["hostname"]
	s.state.NumPlayers = properties["numplayers"]
	s.lastKeepAlive = time.Now()

	if s.state.NumPlayers == "0" {
		s.state.Players = make([]json.RawMessage, 0)
	}

	s.ready = true
}

func (s *Server) String() string {
	s.mu.RLock()
	defer s.mu.RUnlock()

	name := "Unknown server name"
	if s.state.Hostname != "" {
		name = s.state.Hostname
	}

	gamePort := "Unknown game port"
	if s.state.HostPort != "" {
		gamePort = s.state.HostPort
	}

	suffix := ""
	if s.state.LicenseKey == "" {
		suffix = "Waiting for server configs..."
	}

	return fmt.Sprintf("%s (Game: %s, Query: %d) | %s", name, gamePort, s.port, suffix)
}
