package proxies

import (
	"context"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/emilekm/go-prserverproxy/internal/managers"
	"github.com/emilekm/go-prserverproxy/internal/protocol"
	"github.com/emilekm/go-prserverproxy/internal/types"
)

func TestHandleAddWhitelist(t *testing.T) {
	var gotHash string
	pm := &fakePlayerManager{
		whitelistHashFunc: func(hash string) error {
			gotHash = hash
			return nil
		},
	}
	ap := &AuthProxy{playerManager: pm}

	if err := ap.handleAddWhitelist(context.Background(), nil, "somehash123", nil); err != nil {
		t.Fatalf("handleAddWhitelist returned error: %v", err)
	}

	if gotHash != "somehash123" {
		t.Errorf("WhitelistHash called with %q, want %q", gotHash, "somehash123")
	}
}

func TestHandleConfigurationHandler(t *testing.T) {
	sm := &fakeServersManager{}
	ap := &AuthProxy{serversManager: sm}

	addr := &net.UDPAddr{IP: net.ParseIP("1.2.3.4"), Port: 29910}
	payload := `29900\1.2.3.4\licensekey123\{"version":"1.0","mod":"pr"}`

	if err := ap.handleConfiguration(context.Background(), nil, payload, addr); err != nil {
		t.Fatalf("handleConfiguration returned error: %v", err)
	}

	info := sm.GetOrNew(29900).GetServerInfo()
	if info.LicenseKey != "licensekey123" {
		t.Errorf("LicenseKey = %q, want %q", info.LicenseKey, "licensekey123")
	}
	if info.Version != "1.0" || info.Mod != "pr" {
		t.Errorf("Version/Mod = %q/%q, want 1.0/pr", info.Version, info.Mod)
	}
}

func TestHandlePlayerListHandler(t *testing.T) {
	sm := &fakeServersManager{}
	ap := &AuthProxy{serversManager: sm}

	addr := &net.UDPAddr{IP: net.ParseIP("1.2.3.4"), Port: 29910}
	payload := `29900\[{"name":"player1"}]`

	if err := ap.handlePlayerList(context.Background(), nil, payload, addr); err != nil {
		t.Fatalf("handlePlayerList returned error: %v", err)
	}

	snapshot := sm.GetOrNew(29900).ToAPIRequest()
	if len(snapshot.Players) != 1 {
		t.Errorf("Players len = %d, want 1", len(snapshot.Players))
	}
}

func TestHandlePlayerDataHandler(t *testing.T) {
	pm := &fakePlayerManager{
		getPlayerDataFunc: func(hash string) *types.Player {
			return &types.Player{
				PlayerProfile: types.PlayerProfile{
					KeyHash: hash,
				},
			}
		},
	}
	ap := &AuthProxy{playerManager: pm}

	server := newUDPSocket(t)
	client := newUDPSocket(t)
	clientAddr := client.LocalAddr().(*net.UDPAddr)

	if err := ap.handlePlayerData(context.Background(), server, "somehash", clientAddr); err != nil {
		t.Fatalf("handlePlayerData returned error: %v", err)
	}

	client.SetReadDeadline(time.Now().Add(time.Second))
	buf := make([]byte, 1024)
	n, err := client.Read(buf)
	if err != nil {
		t.Fatalf("did not receive reply: %v", err)
	}

	got := string(buf[:n])
	want := `\playerdata\\{"keyHash":"somehash","known":false,"name":"","trustLevel":0,"unexpectedErrorVerifying":false,"vacBanned":false,"whitelisted":false}`
	if got != want {
		t.Errorf("reply = %q, want %q", got, want)
	}
}

func TestProcessAuthRequestHandler(t *testing.T) {
	sm := &fakeServersManager{}
	pm := &fakePlayerManager{
		validatePlayerFunc: func(ctx context.Context, data *types.AuthAttempt, info managers.ServerInfo) (*managers.ValidationResult, error) {
			return &managers.ValidationResult{Allow: true}, nil
		},
	}

	ap := &AuthProxy{
		playerManager:  pm,
		serversManager: sm,
		pool:           newRequestsPool(recentRequestTimeout, 16),
	}

	server := newUDPSocket(t)
	client := newUDPSocket(t)
	clientAddr := client.LocalAddr().(*net.UDPAddr)

	sm.GetOrNew(clientAddr.Port).SetConfiguration("licensekey123", "1.2.3.4", map[string]any{"version": "1.0", "mod": "pr"}, nil)

	resp := strings.Repeat("a", 32) + strings.Repeat("b", 8) + strings.Repeat("c", 32)
	message := buildAuthPacket("0", "challenge", resp, "1", "9999")

	if err := ap.processAuthRequest(context.Background(), server, message, clientAddr); err != nil {
		t.Fatalf("processAuthRequest returned error: %v", err)
	}

	client.SetReadDeadline(time.Now().Add(time.Second))
	buf := make([]byte, 1024)
	n, err := client.Read(buf)
	if err != nil {
		t.Fatalf("did not receive reply: %v", err)
	}

	decoded := protocol.XorGameSpy(buf[:n])
	if !strings.Contains(string(decoded), `\uok\`) {
		t.Errorf("reply = %q, want an approval (\\uok\\) message", decoded)
	}
}
