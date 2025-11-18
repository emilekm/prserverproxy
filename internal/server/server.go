package server

import (
	"context"
	"log/slog"
	"net"
	"time"

	"golang.org/x/sync/errgroup"

	"github.com/emilekm/go-prserverproxy/internal/api"
	"github.com/emilekm/go-prserverproxy/internal/auth"
	"github.com/emilekm/go-prserverproxy/internal/manager"
	"github.com/emilekm/go-prserverproxy/internal/serverlist"
)

type BF2MasterServer struct {
	bindAddr        string
	packetFilter    *net.IPNet
	authProxy       *auth.AuthProxy
	serverListProxy *serverlist.ServerListProxy
	serversManager  *manager.ServersManager
	playerManager   *manager.PlayerManager
	apiClient       *api.Client
}

func NewBF2MasterServer(bindAddr string, packetFilter *net.IPNet) *BF2MasterServer {
	apiClient := api.NewClient(15 * time.Second)
	serversManager := manager.NewServersManager(apiClient)
	playerManager := manager.NewPlayerManager()

	authProxy := auth.NewAuthProxy(
		playerManager,
		serversManager,
		bindAddr,
		packetFilter,
		apiClient,
	)

	serverListProxy := serverlist.NewServerListProxy(
		serversManager,
		bindAddr,
		packetFilter,
	)

	return &BF2MasterServer{
		bindAddr:        bindAddr,
		packetFilter:    packetFilter,
		authProxy:       authProxy,
		serverListProxy: serverListProxy,
		serversManager:  serversManager,
		playerManager:   playerManager,
		apiClient:       apiClient,
	}
}

func (s *BF2MasterServer) Start(ctx context.Context) error {
	slog.Info("Starting BF2 master server", "bind_addr", s.bindAddr, "subnet", s.packetFilter)

	g, ctx := errgroup.WithContext(ctx)

	g.Go(func() error {
		return s.authProxy.Listen(ctx, 29910)
	})

	g.Go(func() error {
		return s.serverListProxy.Listen(ctx, 27900)
	})

	g.Go(func() error {
		return s.serversManager.Run(ctx)
	})

	g.Go(func() error {
		return s.playerManager.Run(ctx)
	})

	return g.Wait()
}
