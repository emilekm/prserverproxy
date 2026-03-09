package manager

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/emilekm/go-prserverproxy/internal/api"
)

const (
	maxWorkers = 10

	statusUpdateInterval       = 20 * time.Second
	masterServerUpdateInterval = 30 * time.Second

	staleServerTimeout  = 300 * time.Second
	activeServerTimeout = 80 * time.Second
)

type apiClient interface {
	UpdateServerInfo(ctx context.Context, licenseKey string, req *api.ServerInfoRequest) error
}

type ServersManager struct {
	mu         sync.RWMutex
	servers    map[int]*Server
	apiClient  apiClient
	maxWorkers int
}

func NewServersManager(apiClient apiClient) *ServersManager {
	return &ServersManager{
		apiClient:  apiClient,
		servers:    make(map[int]*Server),
		maxWorkers: maxWorkers,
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

func (sm *ServersManager) Run(ctx context.Context) error {
	statusTicker := time.NewTicker(statusUpdateInterval)
	updateTicker := time.NewTicker(masterServerUpdateInterval)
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

	cutoff := time.Now().Add(-staleServerTimeout)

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

	for _, server := range sm.servers {
		slog.Info("Server status", "info", server.String())
	}
}

func (sm *ServersManager) updateMasterServers(ctx context.Context) {
	servers := sm.getActiveServers()

	work := make(chan *Server, len(servers))
	for _, s := range servers {
		work <- s
	}
	close(work)

	var wg sync.WaitGroup
	for range sm.maxWorkers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for s := range work {
				if err := sm.updateServer(ctx, s); err != nil {
					slog.Error("Failed to update server", "port", s.GetPort(), "error", err)
				}
			}
		}()
	}

	wg.Wait()
}

func (sm *ServersManager) getActiveServers() []*Server {
	sm.mu.RLock()
	defer sm.mu.RUnlock()

	cutoff := time.Now().Add(-activeServerTimeout)
	active := make([]*Server, 0)

	for _, server := range sm.servers {
		info := server.GetServerInfo()
		if server.GetLastKeepAlive().After(cutoff) &&
			info.LicenseKey != "" &&
			server.IsReady() &&
			info.HostPort != "" {
			active = append(active, server)
		}
	}

	return active
}

func (sm *ServersManager) updateServer(ctx context.Context, server *Server) error {
	payload := server.GetUpdatePayload()
	req := &api.ServerInfoRequest{
		ServerIP:   payload.ServerIP,
		QueryPort:  server.GetPort(),
		Properties: payload.Properties.ToMap(),
		Config:     payload.Config.ToMap(),
		Players:    payload.Players,
	}

	return sm.apiClient.UpdateServerInfo(ctx, payload.LicenseKey, req)
}
