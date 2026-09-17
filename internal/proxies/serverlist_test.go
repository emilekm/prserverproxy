package proxies

import (
	"testing"
	"time"

	"github.com/emilekm/go-prserverproxy/internal/managers"
)

func TestHandleKeepAlive(t *testing.T) {
	p := &ServerListProxy{}
	server := managers.NewServer(nil, 12345)
	before := server.GetLastKeepAlive()

	time.Sleep(time.Millisecond)
	p.handleKeepAlive(server, 12345)

	if !server.GetLastKeepAlive().After(before) {
		t.Error("KeepAlive timestamp was not updated")
	}
}

func TestHandleServerInfo(t *testing.T) {
	p := &ServerListProxy{}
	server := managers.NewServer(nil, 12345)

	payload := buildPropertiesPayload(
		"hostname", "Test Server",
		"hostport", "16567",
		"numplayers", "0",
	)

	p.handleServerInfo(server, payload, 12345)

	info := server.GetServerInfo()
	if info.HostPort != "16567" {
		t.Errorf("HostPort = %q, want %q", info.HostPort, "16567")
	}
}

// buildPropertiesPayload mirrors the null-delimited key/value binary format
// ParseServerInfo expects, matching internal/protocol's own test helper.
func buildPropertiesPayload(pairs ...string) []byte {
	var out []byte
	for _, s := range pairs {
		out = append(out, []byte(s)...)
		out = append(out, 0x00)
	}
	out = append(out, 0x00)
	return out
}
