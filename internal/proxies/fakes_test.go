package proxies

import (
	"context"
	"net"
	"testing"

	"github.com/emilekm/go-prserverproxy/internal/managers"
	"github.com/emilekm/go-prserverproxy/internal/types"
)

type fakeAPIClient struct {
	validateSessionFunc func(ctx context.Context, attempt types.AuthAttempt) (*types.PlayerProfile, error)
}

func (f *fakeAPIClient) ValidateSession(ctx context.Context, attempt types.AuthAttempt) (*types.PlayerProfile, error) {
	return f.validateSessionFunc(ctx, attempt)
}

type fakeServersManager struct {
	apiClient *fakeAPIClient
	servers   map[int]*managers.Server
}

func (f *fakeServersManager) GetOrNew(port int) *managers.Server {
	if f.servers == nil {
		f.servers = map[int]*managers.Server{}
	}
	if s, ok := f.servers[port]; ok {
		return s
	}
	s := managers.NewServer(f.apiClient, port)
	f.servers[port] = s
	return s
}

func (f *fakeServersManager) FindByPythonAddr(addr *net.UDPAddr) *managers.Server {
	for _, s := range f.servers {
		if pa := s.PythonAddr(); pa != nil && pa.String() == addr.String() {
			return s
		}
	}
	return nil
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
