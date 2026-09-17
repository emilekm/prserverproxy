package helpers

import (
	"context"
	"fmt"
	"time"

	syncmap "github.com/zolstein/sync-map"
)

type lastKeepAliveProvider[V any] = func(V) time.Time

func CleanupStaleMapEntries[K comparable, V any](m *syncmap.Map[K, V], timeout time.Duration, getLastKeepAlive lastKeepAliveProvider[V]) {
	cutoff := time.Now().Add(-timeout)

	m.Range(func(key K, value V) bool {
		lastKeepAlive := getLastKeepAlive(value)
		if lastKeepAlive.Before(cutoff) {
			m.Delete(key)
		}

		return true
	})
}

func Truncate(s string, max int) string {
	if len(s) <= max {
		return s
	}

	return fmt.Sprintf("%s... (truncated, %d bytes total)", s[:max], len(s))
}

func RunPeriodicTask(ctx context.Context, interval time.Duration, task func()) error {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
			task()
		}
	}
}
