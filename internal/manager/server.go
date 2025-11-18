package manager

import (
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
	Players       []any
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
			Players:       make([]any, 0),
			Configuration: &ServerConfiguration{Extra: make(map[string]any)},
		},
	}
}

func (s *Server) GetState() ServerState {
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

	return ServerState{
		PythonAddr:    s.state.PythonAddr,
		Properties:    propsCopy,
		Players:       slices.Clone(s.state.Players),
		LicenseKey:    s.state.LicenseKey,
		ServerIP:      s.state.ServerIP,
		Configuration: configCopy,
	}
}

func (s *Server) Update(fn func(*ServerState)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	fn(&s.state)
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

func (s *Server) ParseInfo(data []byte, properties map[string]string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.state.Properties = NewServerPropertiesFromMap(properties)
	s.lastKeepAlive = time.Now()

	if s.state.Properties.NumPlayers == "0" {
		s.state.Players = make([]any, 0)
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
