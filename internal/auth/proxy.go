package auth

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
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

	log.Printf("Auth Proxy bound to %s:%d", ap.localIP, port)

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
			log.Printf("Error getting player data: %v", err)
			return
		}
		ap.conn.WriteToUDP(playerData, addr)
		return
	}

	if len(dataStr) >= 15 && dataStr[:15] == "\\addwhitelist\\\\" {
		hash := dataStr[15:]
		if err := ap.playerManager.AddToWhitelist(hash); err != nil {
			log.Printf("Error adding to whitelist: %v", err)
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

	log.Printf("Unknown auth message: %s", dataStr)
}

func (ap *AuthProxy) handleConfiguration(data string, addr *net.UDPAddr) {
	parts := splitByBackslash(data)
	if len(parts) < 4 {
		log.Printf("Invalid configuration packet")
		return
	}

	port, err := strconv.Atoi(parts[0])
	if err != nil {
		log.Printf("Invalid port in configuration: %v", err)
		return
	}

	serverIP := parts[1]
	licenseKey := parts[2]
	configJSON := parts[3]

	if licenseKey == "" {
		log.Printf("Error reading license key for server with queryport %d", port)
		return
	}

	var config map[string]interface{}
	if err := json.Unmarshal([]byte(configJSON), &config); err != nil {
		log.Printf("Error parsing configuration JSON: %v", err)
		return
	}

	server := ap.serversManager.GetOrNew(port)
	server.SetLicenseKey(licenseKey)
	server.SetServerIP(serverIP)
	server.UpdateConfiguration(config)
	server.SetPythonAddr(addr)
}

func (ap *AuthProxy) handlePlayerList(data string, addr *net.UDPAddr) {
	parts := splitByBackslash(data)
	if len(parts) < 2 {
		log.Printf("Invalid playerlist packet")
		return
	}

	port, err := strconv.Atoi(parts[0])
	if err != nil {
		log.Printf("Invalid port in playerlist: %v", err)
		return
	}

	var players []interface{}
	if err := json.Unmarshal([]byte(parts[1]), &players); err != nil {
		log.Printf("Error parsing players JSON: %v", err)
		return
	}

	server := ap.serversManager.GetOrNew(port)
	server.SetPlayers(players)
	server.SetPythonAddr(addr)
}

func (ap *AuthProxy) handleAuth(ctx context.Context, data string, addr *net.UDPAddr) {
	re := regexp.MustCompile(`^\\auth\\\\pid\\(\d*)\\ch\\(.*)\\resp\\(.*)\\ip\\(-?\d*)\\skey\\(\d*)\\reqproof\\1\\$`)
	matches := re.FindStringSubmatch(data)

	if matches == nil {
		log.Printf("WARNING: could not parse auth request: %s", data)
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
		log.Printf("Client response is not in protocol! %s", clientResponse)
		ap.sendNotOkay(request, addr)
		return
	}

	if server.GetLicenseKey() == "" {
		log.Printf("Denied a player (%s): server not ready", clientResponse[:32])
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
		Version:         server.GetVersion(),
		Mod:             server.GetMod(),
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
			server.GetConfiguration(),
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
		log.Printf("Server Error, but IP/Hash are custom blocked. Join denied. Request: %v", request)
		return
	}

	ap.playerManager.AddPlayerMSError(keyHash)
	log.Printf("Error connecting to masterserver. Join not denied. Error: %v", err)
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
	pythonAddr := server.GetPythonAddr()
	if pythonAddr == nil {
		return
	}

	data["denyReason"] = reason
	jsonData, err := json.Marshal(data)
	if err != nil {
		log.Printf("Error marshaling denied data: %v", err)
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
