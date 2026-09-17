package proxies

import (
	"context"
	"fmt"
	"log/slog"
	"net"

	applog "github.com/emilekm/go-prserverproxy/internal/log"
	"golang.org/x/sync/errgroup"
)

type packetHandler func(ctx context.Context, conn *net.UDPConn, data []byte, addr *net.UDPAddr)

// listenAndServeUDP binds a UDP socket, closes it when ctx is canceled, and
// reads packets in a loop, spawning handle for each one accepted by filter.
// This is the skeleton shared by AuthProxy and ServerListProxy.
func listenAndServeUDP(ctx context.Context, name, localIP string, port, bufSize int, filter *net.IPNet, handle packetHandler) error {
	addr := &net.UDPAddr{
		IP:   net.ParseIP(localIP),
		Port: port,
	}

	conn, err := net.ListenUDP("udp", addr)
	if err != nil {
		return fmt.Errorf("failed to bind %s: %w", name, err)
	}
	defer conn.Close()

	slog.LogAttrs(ctx, slog.LevelInfo, name+" bound",
		slog.String("ip", localIP),
		slog.Int("port", port),
	)

	gerr, ctx := errgroup.WithContext(ctx)

	gerr.Go(func() error {
		<-ctx.Done()
		conn.Close()
		return nil
	})

	gerr.Go(func() error {
		return readUDPLoop(ctx, conn, bufSize, filter, handle)
	})

	return gerr.Wait()
}

func readUDPLoop(ctx context.Context, conn *net.UDPConn, bufSize int, filter *net.IPNet, handle packetHandler) error {
	buf := make([]byte, bufSize)
	for {
		n, remoteAddr, err := conn.ReadFromUDP(buf)
		if err != nil {
			slog.LogAttrs(ctx, slog.LevelError, "Error reading from UDP",
				applog.Error(err),
			)
			return err
		}

		if !filter.Contains(remoteAddr.IP) {
			continue
		}

		data := make([]byte, n)
		copy(data, buf[:n])

		go handle(ctx, conn, data, remoteAddr)
	}
}
