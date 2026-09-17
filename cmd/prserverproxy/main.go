package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"time"

	applog "github.com/emilekm/go-prserverproxy/internal/log"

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
		slog.LogAttrs(context.TODO(), slog.LevelError, "proxy",
			applog.Error(err),
		)
		os.Exit(1)
	}
	slog.LogAttrs(context.TODO(), slog.LevelInfo, "Proxy exited successfully")
}

func run() error {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()

	if debug, ok := os.LookupEnv("DEBUG"); ok && debug == "true" {
		slog.SetLogLoggerLevel(slog.LevelDebug)
	}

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

	bindIP := net.ParseIP(*bindTo)
	if bindIP == nil {
		return fmt.Errorf("invalid bind address: %s", *bindTo)
	}

	if !ipNet.Contains(bindIP) {
		return fmt.Errorf("bind address %s is not within packet filter subnet %s", *bindTo, filterNet)
	}

	apiClient := api.NewClient(apiClientTimeout)

	// TODO: fix whitelist
	// whitelistRepo, err := managers.NewFileWhitelistRepository("whitelist.txt", "whitelistnames.txt")
	// if err != nil {
	// 	return fmt.Errorf("failed to initialize whitelist: %w", err)
	// }

	serversManager := managers.NewServersManager(apiClient)

	serverListProxy := proxies.NewServerListProxy(serversManager, *bindTo, ipNet)
	authProxy := proxies.NewAuthProxy(serversManager, *bindTo, ipNet)

	gerr, ctx := errgroup.WithContext(ctx)
	gerr.Go(func() error {
		return serversManager.Run(ctx)
	})
	gerr.Go(func() error {
		return serverListProxy.Listen(ctx, serverListProxyPort)
	})
	gerr.Go(func() error {
		return authProxy.Run(ctx, authProxyPort)
	})

	err = gerr.Wait()
	if err != nil {
		if errors.Is(err, context.Canceled) {
			return nil
		}
		return err
	}

	return nil

}
