package manager

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/yourusername/bf2proxy/internal/api"
)

type ServersManager struct {
	mu         sync.RWMutex
	servers    map[int]*Server
	apiClient  *api.Client
	maxWorkers int
}

func NewServersManager(apiClient *api.Client) *ServersManager {
	return &ServersManager{
		servers:    make(map[int]*Server),
		apiClient:  apiClient,
		maxWorkers: 10,
	}
}

func (sm *ServersManager) GetOrNew(port int) *Server {
	sm.mu.Lock()
	defer sm.mu.Unlock()
	
	if server, exists := sm.servers[port]; exists {
		return server
	}
	
	server := NewServer(port)
	sm.servers[port] = server
	return server
}

func (sm *ServersManager) GetServer(port int) (*Server, bool) {
	sm.mu.RLock()
	defer sm.mu.RUnlock()
	
	server, exists := sm.servers[port]
	return server, exists
}

func (sm *ServersManager) Run(ctx context.Context) error {
	statusTicker := time.NewTicker(20 * time.Second)
	updateTicker := time.NewTicker(30 * time.Second)
	defer statusTicker.Stop()
	defer updateTicker.Stop()
	
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-statusTicker.C:
			sm.cleanupStaleServers()
			sm.printStatus()
		case <-updateTicker.C:
			sm.updateMasterServers(ctx)
		}
	}
}

func (sm *ServersManager) cleanupStaleServers() {
	sm.mu.Lock()
	defer sm.mu.Unlock()
	
	cutoff := time.Now().Add(-300 * time.Second)
	
	for port, server := range sm.servers {
		if server.GetLastKeepAlive().Before(cutoff) {
			delete(sm.servers, port)
		}
	}
}

func (sm *ServersManager) printStatus() {
	sm.mu.RLock()
	defer sm.mu.RUnlock()
	
	if len(sm.servers) == 0 {
		return
	}
	
	fmt.Printf("[%s]\n", time.Now().Format("2006-01-02 15:04:05"))
	for _, server := range sm.servers {
		fmt.Println(server.String())
	}
}

func (sm *ServersManager) updateMasterServers(ctx context.Context) {
	servers := sm.getActiveServers()
	
	sem := make(chan struct{}, sm.maxWorkers)
	var wg sync.WaitGroup
	
	for _, srv := range servers {
		wg.Add(1)
		go func(s *Server) {
			defer wg.Done()
			
			sem <- struct{}{}
			defer func() { <-sem }()
			
			if err := sm.updateServer(ctx, s); err != nil {
				slog.Error("Failed to update server", "port", s.GetPort(), "error", err)
			}
		}(srv)
	}
	
	wg.Wait()
}

func (sm *ServersManager) getActiveServers() []*Server {
	sm.mu.RLock()
	defer sm.mu.RUnlock()
	
	cutoff := time.Now().Add(-80 * time.Second)
	active := make([]*Server, 0)
	
	for _, server := range sm.servers {
		state := server.GetState()
		gamePort := state.Properties.HostPort
		if gamePort == "" {
			gamePort = "Unknown game port"
		}
		if server.GetLastKeepAlive().After(cutoff) &&
			state.LicenseKey != "" &&
			server.IsReady() &&
			gamePort != "" &&
			gamePort != "Unknown game port" {
			active = append(active, server)
		}
	}
	
	return active
}

func (sm *ServersManager) updateServer(ctx context.Context, server *Server) error {
	state := server.GetState()
	req := &api.ServerInfoRequest{
		ServerIP:   state.ServerIP,
		QueryPort:  server.GetPort(),
		Properties: state.Properties.ToMap(),
		Config:     state.Configuration.ToMap(),
		Players:    state.Players,
	}
	
	return sm.apiClient.UpdateServerInfo(ctx, state.LicenseKey, req)
}
