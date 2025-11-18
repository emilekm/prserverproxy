package manager

import (
	"fmt"
	"maps"
	"net"
	"strconv"
	"sync"
	"time"
)

type Server struct {
	mu            sync.RWMutex
	port          int
	pythonAddr    *net.UDPAddr
	lastKeepAlive time.Time
	properties    map[string]string
	players       []any
	licenseKey    string
	serverIP      string
	configuration map[string]any
	ready         bool
}

func NewServer(port int) *Server {
	return &Server{
		port:          port,
		lastKeepAlive: time.Now(),
		properties:    make(map[string]string),
		players:       make([]any, 0),
		configuration: make(map[string]any),
		ready:         false,
	}
}

func (s *Server) SetPythonAddr(addr *net.UDPAddr) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pythonAddr = addr
}

func (s *Server) GetPythonAddr() *net.UDPAddr {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.pythonAddr
}

func (s *Server) SetLicenseKey(key string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.licenseKey = key
}

func (s *Server) GetLicenseKey() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.licenseKey
}

func (s *Server) SetServerIP(ip string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.serverIP = ip
}

func (s *Server) GetServerIP() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.serverIP
}

func (s *Server) SetPlayers(players []any) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.players = players
	s.lastKeepAlive = time.Now()
}

func (s *Server) GetPlayers() []any {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.players
}

func (s *Server) UpdateConfiguration(config map[string]any) {
	s.mu.Lock()
	defer s.mu.Unlock()

	maps.Copy(s.configuration, config)

	s.lastKeepAlive = time.Now()
}

func (s *Server) GetConfiguration() map[string]any {
	s.mu.RLock()
	defer s.mu.RUnlock()

	config := make(map[string]any)

	maps.Copy(config, s.configuration)

	return config
}

func (s *Server) GetServerName() string {
	s.mu.RLock()
	defer s.mu.RUnlock()

	if name, ok := s.properties["hostname"]; ok {
		return name
	}
	return "Unknown server name"
}

func (s *Server) GetGamePort() string {
	s.mu.RLock()
	defer s.mu.RUnlock()

	if port, ok := s.properties["hostport"]; ok {
		return port
	}
	return "Unknown game port"
}

func (s *Server) KeepAlive() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.lastKeepAlive = time.Now()
}

func (s *Server) GetLastKeepAlive() time.Time {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.lastKeepAlive
}

func (s *Server) GetVersion() string {
	s.mu.RLock()
	defer s.mu.RUnlock()

	if version, ok := s.configuration["version"].(string); ok {
		return version
	}
	return ""
}

func (s *Server) GetMod() string {
	s.mu.RLock()
	defer s.mu.RUnlock()

	if mod, ok := s.configuration["mod"].(string); ok {
		return mod
	}
	return ""
}

func (s *Server) ParseInfo(data []byte, properties map[string]string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.properties = properties
	s.lastKeepAlive = time.Now()

	if numPlayers, ok := s.properties["numplayers"]; ok && numPlayers == "0" {
		s.players = make([]any, 0)
	}

	s.ready = true
}

func (s *Server) IsReady() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.ready
}

func (s *Server) GetPort() int {
	return s.port
}

func (s *Server) GetProperties() map[string]string {
	s.mu.RLock()
	defer s.mu.RUnlock()

	props := make(map[string]string)

	maps.Copy(props, s.properties)

	return props
}

func (s *Server) String() string {
	s.mu.RLock()
	defer s.mu.RUnlock()

	name := s.GetServerName()
	gamePort := s.GetGamePort()

	str := fmt.Sprintf("%s (Game: %s, Query: %d) | ", name, gamePort, s.port)

	if s.licenseKey == "" {
		str += "Waiting for server configs..."
	}

	return str
}
