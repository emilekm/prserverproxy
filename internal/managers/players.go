package managers

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/emilekm/go-prserverproxy/internal/api"
)

const (
	playerCacheTimeout = 120 * time.Second
)

type PlayerManager struct {
	mu             sync.RWMutex
	knownPlayers   map[string]*Player
	whitelist      map[string]struct{}
	whitelistNames map[string]struct{}
}

func NewPlayerManager() (*PlayerManager, error) {
	pm := &PlayerManager{
		knownPlayers:   make(map[string]*Player),
		whitelist:      make(map[string]struct{}),
		whitelistNames: make(map[string]struct{}),
	}

	var err error

	pm.whitelist, err = loadLines("whitelist.txt")
	if err != nil {
		return nil, fmt.Errorf("failed to load whitelist: %w", err)
	}

	pm.whitelistNames, err = loadLines("whitelistnames.txt")
	if err != nil {
		return nil, fmt.Errorf("failed to load whitelist names: %w", err)
	}

	return pm, nil
}

func loadLines(filename string) (map[string]struct{}, error) {
	file, err := os.Open(filename)
	if err != nil {
		if os.IsNotExist(err) {
			return make(map[string]struct{}), nil
		}
		return nil, err
	}
	defer file.Close()

	result := make(map[string]struct{})
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line != "" {
			result[strings.ToLower(line)] = struct{}{}
		}
	}

	return result, scanner.Err()
}

func (pm *PlayerManager) addToWhitelistMap(hash string) (added bool) {
	pm.mu.Lock()
	defer pm.mu.Unlock()
	if _, exists := pm.whitelist[hash]; exists {
		return false
	}
	pm.whitelist[hash] = struct{}{}
	return true
}

func (pm *PlayerManager) AddToWhitelist(hash string) error {
	hash = strings.ToLower(strings.TrimSpace(hash))

	if !pm.addToWhitelistMap(hash) {
		return nil
	}

	file, err := os.OpenFile("whitelist.txt", os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		return err
	}
	defer file.Close()

	_, err = file.WriteString(hash + "\n")
	return err
}

func (pm *PlayerManager) IsHashWhitelisted(hash string) bool {
	pm.mu.RLock()
	defer pm.mu.RUnlock()
	_, exists := pm.whitelist[strings.ToLower(hash)]
	return exists
}

func (pm *PlayerManager) IsNameWhitelisted(name string) bool {
	pm.mu.RLock()
	defer pm.mu.RUnlock()
	_, exists := pm.whitelistNames[strings.ToLower(name)]
	return exists
}

func (pm *PlayerManager) IsWhitelisted(keyHash, name string) bool {
	if keyHash != "" {
		if pm.IsHashWhitelisted(keyHash) {
			return true
		}
	}
	if name != "" {
		if pm.IsNameWhitelisted(name) {
			return true
		}
	}
	return false
}

func (pm *PlayerManager) GetPlayerData(hash string) (json.RawMessage, error) {
	pm.mu.RLock()
	player, exists := pm.knownPlayers[hash]
	pm.mu.RUnlock()

	if !exists {
		player = &Player{KeyHash: hash, Known: false}
	}

	return json.Marshal(player)
}

func (pm *PlayerManager) AddPlayerMSError(keyHash string) {
	pm.mu.Lock()
	defer pm.mu.Unlock()

	if _, exists := pm.knownPlayers[keyHash]; exists {
		return
	}

	pm.knownPlayers[keyHash] = NewPlayerMSError(keyHash)
}

func (pm *PlayerManager) AddPlayerAndCheckPoints(playerData *api.AuthResponse, serverInfo ServerInfo) (bool, string) {
	isWhitelisted := pm.IsWhitelisted(playerData.KeyHash, playerData.Name)

	player := NewPlayer(playerData, isWhitelisted)

	pm.mu.Lock()
	pm.knownPlayers[playerData.KeyHash] = player
	pm.mu.Unlock()

	if isWhitelisted {
		return true, "Whitelisted"
	}

	if player.VACBanned && !serverInfo.AllowVACBanned {
		return false, "Vac Banned"
	}

	if player.TrustLevel < serverInfo.MinimumTrust {
		return false, fmt.Sprintf("Low trust. has: %d, required %d", player.TrustLevel, serverInfo.MinimumTrust)
	}

	return true, ""
}

func (pm *PlayerManager) Run(ctx context.Context) error {
	ticker := time.NewTicker(playerCacheTimeout)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
			pm.cleanupOldPlayers()
		}
	}
}

func (pm *PlayerManager) cleanupOldPlayers() {
	pm.mu.Lock()
	defer pm.mu.Unlock()

	cutoff := time.Now().Add(-playerCacheTimeout)
	for hash, player := range pm.knownPlayers {
		if player.DataTime.Before(cutoff) {
			delete(pm.knownPlayers, hash)
		}
	}
}
