package manager

import (
	"bufio"
	"context"
	"encoding/json"
	"os"
	"strings"
	"sync"
	"time"
)

type PlayerManager struct {
	mu             sync.RWMutex
	knownPlayers   map[string]*Player
	whitelist      map[string]bool
	whitelistNames map[string]bool
	stopCh         chan struct{}
}

func NewPlayerManager() *PlayerManager {
	pm := &PlayerManager{
		knownPlayers:   make(map[string]*Player),
		whitelist:      make(map[string]bool),
		whitelistNames: make(map[string]bool),
		stopCh:         make(chan struct{}),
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
			pm.whitelist[strings.ToLower(line)] = true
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
			pm.whitelistNames[strings.ToLower(line)] = true
		}
	}

	return scanner.Err()
}

func (pm *PlayerManager) AddToWhitelist(hash string) error {
	hash = strings.ToLower(strings.TrimSpace(hash))
	
	pm.mu.Lock()
	if pm.whitelist[hash] {
		pm.mu.Unlock()
		return nil
	}
	pm.whitelist[hash] = true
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
	return pm.whitelist[strings.ToLower(hash)]
}

func (pm *PlayerManager) IsNameWhitelisted(name string) bool {
	pm.mu.RLock()
	defer pm.mu.RUnlock()
	return pm.whitelistNames[strings.ToLower(name)]
}

func (pm *PlayerManager) IsWhitelisted(data map[string]interface{}) bool {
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
		data := map[string]interface{}{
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

func (pm *PlayerManager) AddPlayerAndCheckPoints(data map[string]interface{}, serverConfig map[string]interface{}, customCheckOkay bool) (bool, string) {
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
	allowVacBanned := true
	if val, ok := serverConfig["ec_allowVacBanned"].(bool); ok {
		allowVacBanned = val
	}

	if vacBanned && !allowVacBanned {
		return false, "Vac Banned"
	}

	required := 999
	if val, ok := serverConfig["ec_minimumTrust"].(float64); ok {
		required = int(val)
	} else if val, ok := serverConfig["ec_minimumTrust"].(int); ok {
		required = val
	}

	trustLevel := 0
	if val, ok := data["trustLevel"].(float64); ok {
		trustLevel = int(val)
	} else if val, ok := data["trustLevel"].(int); ok {
		trustLevel = val
	}

	if trustLevel < required {
		return false, "Low trust. has: " + string(rune(trustLevel)) + ", required " + string(rune(required))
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

	cutoff := time.Now().Add(-120 * time.Second)
	for hash, player := range pm.knownPlayers {
		if player.DataTime.Before(cutoff) {
			delete(pm.knownPlayers, hash)
		}
	}
}

func (pm *PlayerManager) Stop() {
	close(pm.stopCh)
}
