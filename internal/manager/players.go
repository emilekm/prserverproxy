package manager

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"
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

func NewPlayerManager() *PlayerManager {
	pm := &PlayerManager{
		knownPlayers:   make(map[string]*Player),
		whitelist:      make(map[string]struct{}),
		whitelistNames: make(map[string]struct{}),
	}

	pm.loadWhitelist("whitelist.txt")
	pm.loadWhitelistNames("whitelistnames.txt")

	return pm
}

func (pm *PlayerManager) loadWhitelist(filename string) error {
	file, err := os.Open(filename)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line != "" {
			pm.whitelist[strings.ToLower(line)] = struct{}{}
		}
	}

	return scanner.Err()
}

func (pm *PlayerManager) loadWhitelistNames(filename string) error {
	file, err := os.Open(filename)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line != "" {
			pm.whitelistNames[strings.ToLower(line)] = struct{}{}
		}
	}

	return scanner.Err()
}

func (pm *PlayerManager) AddToWhitelist(hash string) error {
	hash = strings.ToLower(strings.TrimSpace(hash))

	pm.mu.Lock()
	if _, exists := pm.whitelist[hash]; exists {
		pm.mu.Unlock()
		return nil
	}
	pm.whitelist[hash] = struct{}{}
	pm.mu.Unlock()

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

func (pm *PlayerManager) IsWhitelisted(data map[string]any) bool {
	if keyHash, ok := data["keyHash"].(string); ok {
		if pm.IsHashWhitelisted(keyHash) {
			return true
		}
	}
	if name, ok := data["name"].(string); ok {
		if pm.IsNameWhitelisted(name) {
			return true
		}
	}
	return false
}

func (pm *PlayerManager) GetPlayerData(hash string) ([]byte, error) {
	pm.mu.RLock()
	player, exists := pm.knownPlayers[hash]
	pm.mu.RUnlock()

	if !exists {
		data := map[string]any{
			"keyHash": hash,
			"known":   false,
		}
		jsonData, err := json.Marshal(data)
		if err != nil {
			return nil, err
		}
		return append([]byte("\\playerdata\\\\"), jsonData...), nil
	}

	jsonData, err := player.ToJSON()
	if err != nil {
		return nil, err
	}

	return append([]byte("\\playerdata\\\\"), jsonData...), nil
}

func (pm *PlayerManager) AddPlayerMSError(keyHash string) {
	pm.mu.Lock()
	defer pm.mu.Unlock()

	if _, exists := pm.knownPlayers[keyHash]; exists {
		return
	}

	pm.knownPlayers[keyHash] = NewPlayerMSError(keyHash)
}

func (pm *PlayerManager) AddPlayerAndCheckPoints(data map[string]any, serverConfig *ServerConfiguration, customCheckOkay bool) (bool, string) {
	isWhitelisted := pm.IsWhitelisted(data)

	pm.mu.Lock()
	keyHash, _ := data["keyHash"].(string)
	pm.knownPlayers[keyHash] = NewPlayer(data, isWhitelisted)
	pm.mu.Unlock()

	if isWhitelisted {
		return true, "Whitelisted"
	}

	if !customCheckOkay {
		return false, "Custom checks failed"
	}

	vacBanned, _ := data["vacBanned"].(bool)
	if vacBanned && !serverConfig.AllowVACBanned {
		return false, "Vac Banned"
	}

	trustLevel := 0
	if val, ok := data["trustLevel"].(float64); ok {
		trustLevel = int(val)
	} else if val, ok := data["trustLevel"].(int); ok {
		trustLevel = val
	}

	if trustLevel < serverConfig.MinimumTrust {
		return false, fmt.Sprintf("Low trust. has: %d, required %d", trustLevel, serverConfig.MinimumTrust)
	}

	return true, ""
}

func (pm *PlayerManager) Run(ctx context.Context) error {
	ticker := time.NewTicker(120 * time.Second)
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

