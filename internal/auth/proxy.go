package auth

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net"
	"regexp"
	"strconv"
	"sync"
	"time"

	"github.com/yourusername/bf2proxy/internal/api"
	"github.com/yourusername/bf2proxy/internal/checks"
	"github.com/yourusername/bf2proxy/internal/manager"
	"github.com/yourusername/bf2proxy/internal/protocol"
)

type AuthProxy struct {
	conn              *net.UDPConn
	playerManager     *manager.PlayerManager
	serversManager    *manager.ServersManager
	localIP           string
	packetFilter      *net.IPNet
	apiClient         *api.Client
	recentRequests    map[string]time.Time
	recentRequestsMu  sync.Mutex
	maxRecentRequests int
}

func NewAuthProxy(
	playerManager *manager.PlayerManager,
	serversManager *manager.ServersManager,
	localIP string,
	packetFilter *net.IPNet,
	apiClient *api.Client,
) *AuthProxy {
	return &AuthProxy{
		playerManager:     playerManager,
		serversManager:    serversManager,
		localIP:           localIP,
		packetFilter:      packetFilter,
		apiClient:         apiClient,
		recentRequests:    make(map[string]time.Time),
		maxRecentRequests: 16,
	}
}

func (ap *AuthProxy) Listen(ctx context.Context, port int) error {
	addr := &net.UDPAddr{
		IP:   net.ParseIP(ap.localIP),
		Port: port,
	}

	conn, err := net.ListenUDP("udp", addr)
	if err != nil {
		return fmt.Errorf("failed to bind auth proxy: %w", err)
	}
	ap.conn = conn
	defer conn.Close()

	slog.Info("Auth Proxy bound", "ip", ap.localIP, "port", port)

	go ap.cleanupRecentRequests(ctx)

	buf := make([]byte, 4096)
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
			n, remoteAddr, err := conn.ReadFromUDP(buf)
			if err != nil {
				continue
			}

			data := make([]byte, n)
			copy(data, buf[:n])

			go ap.handlePacket(ctx, data, remoteAddr)
		}
	}
}

func (ap *AuthProxy) handlePacket(ctx context.Context, data []byte, addr *net.UDPAddr) {
	dataStr := string(data)

	if len(dataStr) >= 14 && dataStr[:14] == "\\playerdata\\\\" {
		hash := dataStr[14:]
		playerData, err := ap.playerManager.GetPlayerData(hash)
		if err != nil {
			slog.Error("Error getting player data", "error", err)
			return
		}
		ap.conn.WriteToUDP(playerData, addr)
		return
	}

	if len(dataStr) >= 15 && dataStr[:15] == "\\addwhitelist\\\\" {
		hash := dataStr[15:]
		if err := ap.playerManager.AddToWhitelist(hash); err != nil {
			slog.Error("Error adding to whitelist", "error", err)
		}
		return
	}

	if len(dataStr) >= 17 && dataStr[:17] == "\\configuration\\\\" {
		ap.handleConfiguration(dataStr[17:], addr)
		return
	}

	if len(dataStr) >= 14 && dataStr[:14] == "\\playerlist\\\\" {
		ap.handlePlayerList(dataStr[14:], addr)
		return
	}

	decoded := protocol.XorGameSpyString(dataStr)

	if len(decoded) >= 7 && decoded[:7] == "\\auth\\\\" {
		ap.handleAuth(ctx, decoded, addr)
		return
	}

	if len(decoded) >= 6 && decoded[:6] == "\\disc\\" {
		return
	}

	if len(decoded) >= 4 && decoded[:4] == "\\ka\\" {
		return
	}

	slog.Warn("Unknown auth message", "message", dataStr)
}

func (ap *AuthProxy) handleConfiguration(data string, addr *net.UDPAddr) {
	parts := splitByBackslash(data)
	if len(parts) < 4 {
		slog.Warn("Invalid configuration packet")
		return
	}

	port, err := strconv.Atoi(parts[0])
	if err != nil {
		slog.Error("Invalid port in configuration", "error", err)
		return
	}

	serverIP := parts[1]
	licenseKey := parts[2]
	configJSON := parts[3]

	if licenseKey == "" {
		slog.Error("Error reading license key for server", "queryport", port)
		return
	}

	var config map[string]interface{}
	if err := json.Unmarshal([]byte(configJSON), &config); err != nil {
		slog.Error("Error parsing configuration JSON", "error", err)
		return
	}

	server := ap.serversManager.GetOrNew(port)
	server.Update(func(state *manager.ServerState) {
		state.LicenseKey = licenseKey
		state.ServerIP = serverIP
		state.Configuration = manager.NewServerConfigurationFromMap(config)
		state.PythonAddr = addr
	})
}

func (ap *AuthProxy) handlePlayerList(data string, addr *net.UDPAddr) {
	parts := splitByBackslash(data)
	if len(parts) < 2 {
		slog.Warn("Invalid playerlist packet")
		return
	}

	port, err := strconv.Atoi(parts[0])
	if err != nil {
		slog.Error("Invalid port in playerlist", "error", err)
		return
	}

	var players []interface{}
	if err := json.Unmarshal([]byte(parts[1]), &players); err != nil {
		slog.Error("Error parsing players JSON", "error", err)
		return
	}

	server := ap.serversManager.GetOrNew(port)
	server.Update(func(state *manager.ServerState) {
		state.Players = players
		state.PythonAddr = addr
	})
}

func (ap *AuthProxy) handleAuth(ctx context.Context, data string, addr *net.UDPAddr) {
	re := regexp.MustCompile(`^\\auth\\\\pid\\(\d*)\\ch\\(.*)\\resp\\(.*)\\ip\\(-?\d*)\\skey\\(\d*)\\reqproof\\1\\$`)
	matches := re.FindStringSubmatch(data)

	if matches == nil {
		slog.Warn("Could not parse auth request", "data", data)
		return
	}

	request := map[string]string{
		"ch":       matches[2],
		"resp":     matches[3],
		"ip":       matches[4],
		"skey":     matches[5],
		"reqproof": "1",
	}

	go ap.processAuthRequest(ctx, request, addr)
}

func (ap *AuthProxy) processAuthRequest(ctx context.Context, request map[string]string, addr *net.UDPAddr) {
	gamespyPort := addr.Port
	server := ap.serversManager.GetOrNew(gamespyPort)
	
	clientResponse := request["resp"]
	responseRegex := regexp.MustCompile(`^[0-9a-f]{72}$`)
	
	if !responseRegex.MatchString(clientResponse) {
		slog.Error("Client response is not in protocol", "response", clientResponse)
		ap.sendNotOkay(request, addr)
		return
	}

	state := server.GetState()
	if state.LicenseKey == "" {
		slog.Warn("Denied a player: server not ready", "keyhash", clientResponse[:32])
		ap.sendNotOkay(request, addr)
		return
	}

	if ap.isRecentRequest(clientResponse) {
		return
	}
	ap.addRecentRequest(clientResponse)

	keyHash := clientResponse[:32]
	clientToken := clientResponse[32:40]
	validationToken := clientResponse[40:72]

	ipInt, _ := strconv.Atoi(request["ip"])
	ipStr := fmt.Sprintf("%d.%d.%d.%d",
		ipInt%256,
		(ipInt>>8)%256,
		(ipInt>>16)%256,
		(ipInt>>24)%256,
	)

	authReq := &api.AuthRequest{
		IP:              request["ip"],
		ServerToken:     request["ch"],
		KeyHash:         keyHash,
		ClientToken:     clientToken,
		ValidationToken: validationToken,
		Version:         state.Configuration.Version,
		Mod:             state.Configuration.Mod,
	}

	customCheckCtx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()

	var ipCheckOK, hashCheckOK bool
	var checkErr error

	ipCheckOK, _ = checks.IPCheck(customCheckCtx, ipStr)
	hashCheckOK, checkErr = checks.HashCheck(customCheckCtx, keyHash)

	customCheckOkay := ipCheckOK && hashCheckOK && checkErr == nil

	authResp, err := ap.apiClient.ValidateSession(ctx, authReq)
	
	if err == nil {
		playerData := authResp.RawData
		accept, reason := ap.playerManager.AddPlayerAndCheckPoints(
			playerData,
			state.Configuration.ToMap(),
			customCheckOkay,
		)

		if accept {
			ap.sendOkay(request, addr)
		} else {
			ap.sendNotOkay(request, addr)
			ap.sendJoinDeniedReport(playerData, server, reason)
		}
		return
	}

	if !customCheckOkay {
		ap.sendNotOkay(request, addr)
		slog.Warn("Server Error, but IP/Hash are custom blocked. Join denied.", "request", request)
		return
	}

	ap.playerManager.AddPlayerMSError(keyHash)
	slog.Error("Error connecting to masterserver. Join not denied.", "error", err)
}

func (ap *AuthProxy) sendOkay(request map[string]string, addr *net.UDPAddr) {
	msg := fmt.Sprintf("\\uok\\\\cd\\%s\\skey\\%s", request["resp"][:32], request["skey"])
	encoded := protocol.XorGameSpy([]byte(msg))
	ap.conn.WriteToUDP(encoded, addr)
}

func (ap *AuthProxy) sendNotOkay(request map[string]string, addr *net.UDPAddr) {
	msg := fmt.Sprintf("\\unok\\\\cd\\%s\\skey\\%s\\errmsg\\Invalid Session", request["resp"][:32], request["skey"])
	encoded := protocol.XorGameSpy([]byte(msg))
	ap.conn.WriteToUDP(encoded, addr)
}

func (ap *AuthProxy) sendJoinDeniedReport(data map[string]interface{}, server *manager.Server, reason string) {
	state := server.GetState()
	pythonAddr := state.PythonAddr
	if pythonAddr == nil {
		return
	}

	data["denyReason"] = reason
	jsonData, err := json.Marshal(data)
	if err != nil {
		slog.Error("Error marshaling denied data", "error", err)
		return
	}

	msg := append([]byte("\\denied\\\\"), jsonData...)
	ap.conn.WriteToUDP(msg, pythonAddr)
}

func (ap *AuthProxy) isRecentRequest(response string) bool {
	ap.recentRequestsMu.Lock()
	defer ap.recentRequestsMu.Unlock()

	_, exists := ap.recentRequests[response]
	return exists
}

func (ap *AuthProxy) addRecentRequest(response string) {
	ap.recentRequestsMu.Lock()
	defer ap.recentRequestsMu.Unlock()

	ap.recentRequests[response] = time.Now()

	if len(ap.recentRequests) > ap.maxRecentRequests*2 {
		cutoff := time.Now().Add(-30 * time.Second)
		for key, timestamp := range ap.recentRequests {
			if timestamp.Before(cutoff) {
				delete(ap.recentRequests, key)
			}
		}
	}
}

func (ap *AuthProxy) cleanupRecentRequests(ctx context.Context) {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			ap.recentRequestsMu.Lock()
			cutoff := time.Now().Add(-30 * time.Second)
			for key, timestamp := range ap.recentRequests {
				if timestamp.Before(cutoff) {
					delete(ap.recentRequests, key)
				}
			}
			ap.recentRequestsMu.Unlock()
		}
	}
}

func splitByBackslash(s string) []string {
	result := []string{}
	current := ""
	
	for _, char := range s {
		if char == '\\' {
			result = append(result, current)
			current = ""
		} else {
			current += string(char)
		}
	}
	
	if current != "" {
		result = append(result, current)
	}
	
	return result
}
