package checks

import (
	"context"
)

func IPCheck(ctx context.Context, ip string) (bool, error) {
	return true, nil
}

func HashCheck(ctx context.Context, hash string) (bool, error) {
	return true, nil
}
