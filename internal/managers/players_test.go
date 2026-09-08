package managers

import (
	"testing"

	"github.com/emilekm/go-prserverproxy/internal/types"
	syncmap "github.com/zolstein/sync-map"
)

func newTestPlayerManager(whitelistedHashes, whitelistedNames []string) *PlayerManager {
	wl := &FileWhitelistRepository{}
	for _, h := range whitelistedHashes {
		wl.hashes.Store(h, struct{}{})
	}
	for _, n := range whitelistedNames {
		wl.names.Store(n, struct{}{})
	}

	return &PlayerManager{
		whitelist:    wl,
		knownPlayers: &syncmap.Map[string, *types.Player]{},
	}
}

// TestAddPlayerAndCheckPoints pins down the current precedence of validation
// rules: whitelist (by hash or name) short-circuits everything, then VAC ban,
// then trust level. This is a characterization test for a future refactor
// (ADR 001, Chain of Responsibility) and must keep passing unchanged.
func TestAddPlayerAndCheckPoints(t *testing.T) {
	tests := []struct {
		name              string
		whitelistedHashes []string
		whitelistedNames  []string
		player            types.PlayerProfile
		allowVACBanned    bool
		minimumTrust      int
		wantAllow         bool
		wantReason        string
	}{
		{
			name:              "whitelisted by hash allows despite VAC ban",
			whitelistedHashes: []string{"hash1"},
			player:            types.PlayerProfile{KeyHash: "hash1", VACBanned: true},
			allowVACBanned:    false,
			wantAllow:         true,
			wantReason:        "Whitelisted",
		},
		{
			name:             "whitelisted by name allows despite low trust",
			whitelistedNames: []string{"PlayerName"},
			player:           types.PlayerProfile{KeyHash: "hash2", Name: "PlayerName", TrustLevel: 0},
			minimumTrust:     10,
			wantAllow:        true,
			wantReason:       "Whitelisted",
		},
		{
			name:           "not whitelisted, VAC banned and not allowed",
			player:         types.PlayerProfile{KeyHash: "hash3", VACBanned: true},
			allowVACBanned: false,
			wantAllow:      false,
			wantReason:     "Vac Banned",
		},
		{
			name:           "not whitelisted, VAC banned but allowed, trust ok",
			player:         types.PlayerProfile{KeyHash: "hash4", VACBanned: true, TrustLevel: 5},
			allowVACBanned: true,
			minimumTrust:   0,
			wantAllow:      true,
			wantReason:     "",
		},
		{
			name:         "not whitelisted, not banned, trust below minimum",
			player:       types.PlayerProfile{KeyHash: "hash5", TrustLevel: 1},
			minimumTrust: 5,
			wantAllow:    false,
			wantReason:   "Low trust. has: 1, required 5",
		},
		{
			name:         "clean player allowed",
			player:       types.PlayerProfile{KeyHash: "hash6", TrustLevel: 10},
			minimumTrust: 5,
			wantAllow:    true,
			wantReason:   "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pm := newTestPlayerManager(tt.whitelistedHashes, tt.whitelistedNames)

			allow, reason := pm.addPlayerAndCheckPoints(tt.player, tt.allowVACBanned, tt.minimumTrust)

			if allow != tt.wantAllow {
				t.Errorf("allow = %v, want %v", allow, tt.wantAllow)
			}
			if reason != tt.wantReason {
				t.Errorf("reason = %q, want %q", reason, tt.wantReason)
			}
		})
	}
}
