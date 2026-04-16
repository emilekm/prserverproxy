package managers

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/emilekm/go-prserverproxy/internal/api"
	"golang.org/x/sync/errgroup"
)

const (
	statusUpdateInterval       = 20 * time.Second
	masterServerUpdateInterval = 30 * time.Second

	staleServerTimeout  = 300 * time.Second
	activeServerTimeout = 80 * time.Second
)

type updateServerApiClient interface {
	UpdateServerInfo(ctx context.Context, licenseKey string, req *api.ServerInfoRequest) error
}

type ServersManager struct {
	apiClient updateServerApiClient

	servers sync.Map // map[int]*Server
}

func NewServersManager(apiClient updateServerApiClient) *ServersManager {
	return &ServersManager{
		apiClient: apiClient,
	}
}

func (sm *ServersManager) GetOrNew(port int) *Server {
	if server, ok := sm.servers.Load(port); ok {
		return server.(*Server)
	}

	server := NewServer(port)
	sm.servers.Store(port, server)
	return server
}

func (sm *ServersManager) Run(ctx context.Context) error {
	gerr, ctx := errgroup.WithContext(ctx)

	gerr.Go(func() error {
		ticker := time.NewTicker(statusUpdateInterval)
		defer ticker.Stop()

		for {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-ticker.C:
				sm.cleanupStaleServers()
				sm.printStatus()
			}
		}
	})

	gerr.Go(func() error {
		ticker := time.NewTicker(masterServerUpdateInterval)
		defer ticker.Stop()

		for {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-ticker.C:
				sm.updateMasterServers(ctx)
			}
		}
	})

	return gerr.Wait()
}

func (sm *ServersManager) cleanupStaleServers() {
	cutoff := time.Now().Add(-staleServerTimeout)

	sm.servers.Range(func(key, value any) bool {
		if value.(*Server).GetLastKeepAlive().Before(cutoff) {
			sm.servers.Delete(key)
		}

		return true
	})
}

func (sm *ServersManager) printStatus() {
	sm.servers.Range(func(key, value any) bool {
		slog.Info("Server status", "info", value.(*Server).String())
		return true
	})
}

func (sm *ServersManager) updateMasterServers(ctx context.Context) {
	sm.servers.Range(func(key, value any) bool {
		server := value.(*Server)
		cutoff := time.Now().Add(-activeServerTimeout)
		if server.GetLastKeepAlive().After(cutoff) && server.IsReady() {
			licenseKey, req := server.ToAPIRequest()
			err := sm.apiClient.UpdateServerInfo(ctx, licenseKey, req)
			if err != nil {
				slog.Error("Failed to update server", "port", server.GetPort(), "error", err)
			}
		}

		return true
	})
}
