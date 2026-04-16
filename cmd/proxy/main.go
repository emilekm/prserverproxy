package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"os"
	"time"

	"github.com/emilekm/go-prserverproxy/internal/api"
	"github.com/emilekm/go-prserverproxy/internal/managers"
	"github.com/emilekm/go-prserverproxy/internal/proxies"
	"golang.org/x/sync/errgroup"
)

const (
	authProxyPort       = 29910
	serverListProxyPort = 27900

	apiClientTimeout = 15 * time.Second
)

func main() {
	if err := run(); err != nil {
		slog.Error("Error running proxy", "error", err)
		os.Exit(1)
	}
	slog.Info("Proxy exited successfully")
}

func run() error {
	bindTo := flag.String("bindto", "127.0.0.1", "Bind to this interface")
	packetFilter := flag.String("packetfilter", "", "Only accept packets from this subnet")
	flag.Parse()

	filterNet := *packetFilter
	if filterNet == "" {
		filterNet = *bindTo + "/32"
	}

	_, ipNet, err := net.ParseCIDR(filterNet)
	if err != nil {
		return fmt.Errorf("invalid packet filter subnet: %w", err)
	}
	apiClient := api.NewClient(apiClientTimeout)
	playersManager, err := managers.NewPlayerManager(apiClient)
	if err != nil {
		return fmt.Errorf("failed to initialize player manager: %w", err)
	}
	serversManager := managers.NewServersManager(apiClient)
	serverListProxy := proxies.NewServerListProxy(serversManager, *bindTo, ipNet)
	authProxy := proxies.NewAuthProxy(playersManager, serversManager, apiClient, *bindTo, ipNet)

	gerr, ctx := errgroup.WithContext(context.Background())
	gerr.Go(func() error {
		return playersManager.Run(ctx)
	})
	gerr.Go(func() error {
		return serversManager.Run(ctx)
	})
	gerr.Go(func() error {
		return serverListProxy.Listen(ctx, serverListProxyPort)
	})
	gerr.Go(func() error {
		return authProxy.Listen(ctx, authProxyPort)
	})

	return gerr.Wait()
}
