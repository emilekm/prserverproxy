package managers

import (
	"testing"

	"github.com/emilekm/go-prserverproxy/internal/types"
)

func TestWhitelistRule(t *testing.T) {
	tests := []struct {
		name        string
		whitelisted bool
		wantVerdict ruleVerdict
	}{
		{"whitelisted allows", true, ruleAllow},
		{"not whitelisted passes to next rule", false, ruleNext},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := ruleContext{
				player: &types.Player{Whitelisted: tt.whitelisted},
			}
			verdict, _ := whitelistRule{}.Check(ctx)
			if verdict != tt.wantVerdict {
				t.Errorf("verdict = %v, want %v", verdict, tt.wantVerdict)
			}
		})
	}
}

func TestVACBanRule(t *testing.T) {
	tests := []struct {
		name           string
		vacBanned      bool
		allowVACBanned bool
		wantVerdict    ruleVerdict
	}{
		{"banned and not allowed denies", true, false, ruleDeny},
		{"banned but allowed passes", true, true, ruleNext},
		{"not banned passes", false, false, ruleNext},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := ruleContext{
				player:         &types.Player{PlayerProfile: types.PlayerProfile{VACBanned: tt.vacBanned}},
				allowVACBanned: tt.allowVACBanned,
			}
			verdict, _ := vacBanRule{}.Check(ctx)
			if verdict != tt.wantVerdict {
				t.Errorf("verdict = %v, want %v", verdict, tt.wantVerdict)
			}
		})
	}
}

func TestTrustLevelRule(t *testing.T) {
	tests := []struct {
		name         string
		trustLevel   int
		minimumTrust int
		wantVerdict  ruleVerdict
		wantReason   string
	}{
		{"below minimum denies", 1, 5, ruleDeny, "Low trust. has: 1, required 5"},
		{"meets minimum passes", 5, 5, ruleNext, ""},
		{"above minimum passes", 10, 5, ruleNext, ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := ruleContext{
				player:       &types.Player{PlayerProfile: types.PlayerProfile{TrustLevel: tt.trustLevel}},
				minimumTrust: tt.minimumTrust,
			}
			verdict, reason := trustLevelRule{}.Check(ctx)
			if verdict != tt.wantVerdict {
				t.Errorf("verdict = %v, want %v", verdict, tt.wantVerdict)
			}
			if reason != tt.wantReason {
				t.Errorf("reason = %q, want %q", reason, tt.wantReason)
			}
		})
	}
}

// TestRunValidationRulesPrecedence pins down the chain's ordering: whitelist
// short-circuits even when the player is VAC banned and under-trust.
func TestRunValidationRulesPrecedence(t *testing.T) {
	allow, reason := runValidationRules(ruleContext{
		player: &types.Player{
			PlayerProfile: types.PlayerProfile{VACBanned: true, TrustLevel: 0},
			Whitelisted:   true,
		},
		allowVACBanned: false,
		minimumTrust:   10,
	})
	if !allow || reason != "Whitelisted" {
		t.Errorf("got (%v, %q), want (true, %q)", allow, reason, "Whitelisted")
	}
}
