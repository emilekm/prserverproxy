package managers

import (
	"fmt"

	"github.com/emilekm/go-prserverproxy/internal/types"
)

type ruleVerdict int

const (
	ruleNext ruleVerdict = iota
	ruleAllow
	ruleDeny
)

type ruleContext struct {
	player         types.PlayerProfile
	whitelisted    bool
	allowVACBanned bool
	minimumTrust   int
}

type validationRule interface {
	Check(ctx ruleContext) (ruleVerdict, string)
}

type whitelistRule struct{}

func (whitelistRule) Check(ctx ruleContext) (ruleVerdict, string) {
	if ctx.whitelisted {
		return ruleAllow, "Whitelisted"
	}
	return ruleNext, ""
}

type vacBanRule struct{}

func (vacBanRule) Check(ctx ruleContext) (ruleVerdict, string) {
	if ctx.player.VACBanned && !ctx.allowVACBanned {
		return ruleDeny, "Vac Banned"
	}
	return ruleNext, ""
}

type trustLevelRule struct{}

func (trustLevelRule) Check(ctx ruleContext) (ruleVerdict, string) {
	if ctx.player.TrustLevel < ctx.minimumTrust {
		return ruleDeny, fmt.Sprintf("Low trust. has: %d, required %d", ctx.player.TrustLevel, ctx.minimumTrust)
	}
	return ruleNext, ""
}

var validationRules = []validationRule{
	whitelistRule{},
	vacBanRule{},
	trustLevelRule{},
}

func runValidationRules(ctx ruleContext) (allow bool, reason string) {
	for _, r := range validationRules {
		switch verdict, ruleReason := r.Check(ctx); verdict {
		case ruleAllow:
			return true, ruleReason
		case ruleDeny:
			return false, ruleReason
		}
	}
	return true, ""
}
