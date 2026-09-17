package proxies

import (
	"bytes"
	"context"
	"log/slog"
	"net"

	"github.com/emilekm/go-prserverproxy/internal/helpers"
	applog "github.com/emilekm/go-prserverproxy/internal/log"
	"github.com/emilekm/go-prserverproxy/internal/managers"
	"github.com/emilekm/go-prserverproxy/internal/protocol"
)

const serverListBufSize = 4096

var (
	serverChallengePacket = []byte("\t\x00\x00\x00\x00battlefield2\x00")
)

type serversManager interface {
	GetOrNew(port int) *managers.Server
	FindByPythonAddr(addr *net.UDPAddr) *managers.Server
}

type ServerListProxy struct {
	serversManager serversManager
	localIP        string
	filter         *net.IPNet
}

func NewServerListProxy(manager serversManager, localIP string, packetFilter *net.IPNet) *ServerListProxy {
	p := &ServerListProxy{
		serversManager: manager,
		localIP:        localIP,
		filter:         packetFilter,
	}

	return p
}

func (p *ServerListProxy) Listen(ctx context.Context, port int) error {
	return listenAndServeUDP(ctx, "ServerList Proxy", p.localIP, port, serverListBufSize, p.filter,
		func(ctx context.Context, conn *net.UDPConn, data []byte, addr *net.UDPAddr) {
			p.handlePacket(conn, data, addr)
		})
}

func (p *ServerListProxy) handlePacket(conn *net.UDPConn, data []byte, addr *net.UDPAddr) {
	slog.LogAttrs(context.TODO(), slog.LevelDebug, "Received packet in server list proxy",
		applog.From(addr.String()),
		applog.Data(helpers.Truncate(string(data), 200)),
	)

	if bytes.Equal(data, serverChallengePacket) {
		response := []byte("\xfe\xfd\x09\x00\x00\x00\x00")
		_, err := conn.WriteToUDP(response, addr)
		if err != nil {
			slog.LogAttrs(context.TODO(), slog.LevelError, "Error sending server list response",
				applog.Error(err),
			)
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
		p.handleKeepAlive(server, addr.Port)
	case 0x03:
		p.handleServerInfo(server, data[5:], addr.Port)
	}
}

func (p *ServerListProxy) handleKeepAlive(server *managers.Server, port int) {
	slog.LogAttrs(context.TODO(), slog.LevelDebug, "Received keep alive in server list proxy",
		applog.GSPort(port),
	)
	server.KeepAlive()
}

func (p *ServerListProxy) handleServerInfo(server *managers.Server, payload []byte, port int) {
	properties, err := protocol.ParseServerInfo(payload)
	if err != nil {
		slog.LogAttrs(context.TODO(), slog.LevelError, "auth_proxy_plain",
			applog.Error(err),
		)
		return
	}

	slog.LogAttrs(context.TODO(), slog.LevelDebug, "Received server info in server list proxy",
		applog.GSPort(port),
		slog.String("hostname", properties["hostname"]),
	)
	server.ParseInfo(properties)
}
