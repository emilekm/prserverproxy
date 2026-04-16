package proxies

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"net"

	"github.com/emilekm/go-prserverproxy/internal/managers"
	"github.com/emilekm/go-prserverproxy/internal/protocol"
	"golang.org/x/sync/errgroup"
)

var (
	serverChallengePacket = []byte("\t\x00\x00\x00\x00battlefield2\x00")
)

type serversManager interface {
	GetOrNew(port int) *managers.Server
}

type ServerListProxy struct {
	serversManager serversManager
	localIP        string
	filter         *net.IPNet
}

func NewServerListProxy(manager serversManager, localIP string, packetFilter *net.IPNet) *ServerListProxy {
	return &ServerListProxy{
		serversManager: manager,
		localIP:        localIP,
		filter:         packetFilter,
	}
}

func (p *ServerListProxy) Listen(ctx context.Context, port int) error {
	addr := &net.UDPAddr{
		IP:   net.ParseIP(p.localIP),
		Port: port,
	}

	conn, err := net.ListenUDP("udp", addr)
	if err != nil {
		return fmt.Errorf("failed to bind server list proxy: %w", err)
	}
	defer conn.Close()

	slog.Info("ServerList Proxy bound", "ip", p.localIP, "port", port)

	gerr, ctx := errgroup.WithContext(ctx)

	gerr.Go(func() error {
		<-ctx.Done()
		conn.Close()
		return nil
	})

	gerr.Go(func() error {
		return p.listen(ctx, conn)
	})

	return gerr.Wait()
}

func (p *ServerListProxy) listen(ctx context.Context, conn *net.UDPConn) error {
	buf := make([]byte, 4096)
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
			n, remoteAddr, err := conn.ReadFromUDP(buf)
			if err != nil {
				slog.Error("Error reading from UDP", "error", err)
				return err
			}

			if !p.filter.Contains(remoteAddr.IP) {
				continue
			}

			data := make([]byte, n)
			copy(data, buf[:n])

			go p.handlePacket(conn, data, remoteAddr)
		}
	}
}

func (p *ServerListProxy) handlePacket(conn *net.UDPConn, data []byte, addr *net.UDPAddr) {
	if bytes.Equal(data, serverChallengePacket) {
		response := []byte("\xfe\xfd\x09\x00\x00\x00\x00")
		_, err := conn.WriteToUDP(response, addr)
		if err != nil {
			slog.Error("Error sending server list response", "error", err)
		}
		return
	}

	if len(data) <= 5 {
		return
	}

	typ := data[0]
	server := p.serversManager.GetOrNew(addr.Port)

	switch typ {
	case 0x08:
		server.KeepAlive()
	case 0x03:
		properties, err := protocol.ParseServerInfo(data[5:])
		if err != nil {
			slog.Error("Error parsing server info", "error", err)
			return
		}
		server.ParseInfo(properties)
	}
}
