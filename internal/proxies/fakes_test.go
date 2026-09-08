package proxies

import (
	"context"
	"encoding/json"
	"net"
	"testing"

	"github.com/emilekm/go-prserverproxy/internal/managers"
	"github.com/emilekm/go-prserverproxy/internal/types"
)

type fakePlayerManager struct {
	validatePlayerFunc func(ctx context.Context, data *types.AuthAttempt, info managers.ServerInfo) (*managers.ValidationResult, error)
	getPlayerDataFunc  func(hash string) (json.RawMessage, error)
	whitelistHashFunc  func(hash string) error
}

func (f *fakePlayerManager) ValidatePlayer(ctx context.Context, data *types.AuthAttempt, info managers.ServerInfo) (*managers.ValidationResult, error) {
	return f.validatePlayerFunc(ctx, data, info)
}

func (f *fakePlayerManager) GetPlayerData(hash string) (json.RawMessage, error) {
	return f.getPlayerDataFunc(hash)
}

func (f *fakePlayerManager) WhitelistHash(hash string) error {
	return f.whitelistHashFunc(hash)
}

type fakeServersManager struct {
	servers map[int]*managers.Server
}

func (f *fakeServersManager) GetOrNew(port int) *managers.Server {
	if f.servers == nil {
		f.servers = map[int]*managers.Server{}
	}
	if s, ok := f.servers[port]; ok {
		return s
	}
	s := managers.NewServer(port)
	f.servers[port] = s
	return s
}

// newUDPSocket opens a loopback UDP socket for tests to send/receive on,
// without touching the actual proxy bind/filter machinery.
func newUDPSocket(t *testing.T) *net.UDPConn {
	t.Helper()
	conn, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.ParseIP("127.0.0.1"), Port: 0})
	if err != nil {
		t.Fatalf("failed to open UDP socket: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	return conn
}
