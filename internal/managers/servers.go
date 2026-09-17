package managers

import (
	"context"
	"log/slog"
	"net"
	"time"

	"github.com/emilekm/go-prserverproxy/internal/helpers"
	applog "github.com/emilekm/go-prserverproxy/internal/log"
	"github.com/emilekm/go-prserverproxy/internal/types"
	syncmap "github.com/zolstein/sync-map"
	"golang.org/x/sync/errgroup"
)

const (
	statusUpdateInterval       = 20 * time.Second
	masterServerUpdateInterval = 30 * time.Second

	staleServerTimeout  = 300 * time.Second
	activeServerTimeout = 80 * time.Second
	playerCacheTimeout  = 120 * time.Second
)

type apiClient interface {
	validateApiClient
	UpdateServerInfo(ctx context.Context, licenseKey string, snap types.ServerSnapshot) error
}

type ServersManager struct {
	apiClient apiClient

	servers *syncmap.Map[int, *Server]
}

func NewServersManager(apiClient apiClient) *ServersManager {
	return &ServersManager{
		apiClient: apiClient,
		servers:   &syncmap.Map[int, *Server]{},
	}
}

func (sm *ServersManager) GetOrNew(port int) *Server {
	if server, ok := sm.servers.Load(port); ok {
		return server
	}

	server := NewServer(sm.apiClient, port)
	sm.servers.Store(port, server)
	return server
}

func (sm *ServersManager) FindByPythonAddr(addr *net.UDPAddr) *Server {
	var server *Server
	sm.servers.Range(func(key int, value *Server) bool {
		svAddr := value.PythonAddr()
		if svAddr != nil && svAddr.String() == addr.String() {
			server = value
			return false
		}
		return true
	})
	return server
}

func (sm *ServersManager) Run(ctx context.Context) error {
	gerr, ctx := errgroup.WithContext(ctx)

	gerr.Go(func() error {
		return helpers.RunPeriodicTask(ctx, statusUpdateInterval, func() {
			sm.cleanupStaleServers()
			sm.printStatus(ctx)
		})
	})

	gerr.Go(func() error {
		return helpers.RunPeriodicTask(ctx, masterServerUpdateInterval, func() {
			sm.updateMasterServers(ctx)
		})
	})

	return gerr.Wait()
}

func (sm *ServersManager) cleanupStaleServers() {
	helpers.CleanupStaleMapEntries(sm.servers, staleServerTimeout, func(s *Server) time.Time {
		return s.GetLastKeepAlive()
	})

	sm.servers.Range(func(key int, s *Server) bool {
		helpers.CleanupStaleMapEntries(s.knownPlayers, playerCacheTimeout, func(p *types.Player) time.Time {
			return p.DataTime
		})
		return true
	})
}

func (sm *ServersManager) printStatus(ctx context.Context) {
	sm.servers.Range(func(key int, server *Server) bool {
		slog.LogAttrs(ctx, slog.LevelInfo, "Server status",
			slog.String("status", server.String()),
		)
		return true
	})
}

func (sm *ServersManager) updateMasterServers(ctx context.Context) {
	sm.servers.Range(func(key int, server *Server) bool {
		cutoff := time.Now().Add(-activeServerTimeout)
		if server.GetLastKeepAlive().After(cutoff) && server.IsReady() {
			req := server.ToAPIRequest()
			licenseKey := server.LicenseKey()
			err := sm.apiClient.UpdateServerInfo(ctx, licenseKey, req)
			if err != nil {
				slog.LogAttrs(ctx, slog.LevelError, "Failed to update server",
					applog.GSPort(server.GetPort()),
					applog.Error(err),
				)
			}
		}

		return true
	})
}
