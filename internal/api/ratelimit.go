package api

import (
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"golang.org/x/time/rate"
)

type limiterEntry struct {
	limiter  *rate.Limiter
	lastSeen time.Time
}

// keyedLimiter 按 API Key 前缀或客户端 IP 隔离令牌桶，并自动淘汰过期条目防内存增长。
type keyedLimiter struct {
	mu      sync.Mutex
	entries map[string]*limiterEntry
	limit   rate.Limit
	burst   int
}

func newKeyedLimiter(l rate.Limit, burst int) *keyedLimiter {
	return &keyedLimiter{
		entries: make(map[string]*limiterEntry),
		limit:   l,
		burst:   burst,
	}
}

func (k *keyedLimiter) Allow(key string) bool {
	if k == nil {
		return true
	}
	now := time.Now()
	k.mu.Lock()
	defer k.mu.Unlock()

	// 超过 2048 个活跃桶时顺带清理 10 分钟未活跃桶，防止长运行内存泄漏
	if len(k.entries) > 2048 {
		cutoff := now.Add(-10 * time.Minute)
		for id, ent := range k.entries {
			if ent.lastSeen.Before(cutoff) {
				delete(k.entries, id)
			}
		}
	}

	ent, ok := k.entries[key]
	if !ok {
		ent = &limiterEntry{limiter: rate.NewLimiter(k.limit, k.burst)}
		k.entries[key] = ent
	}
	ent.lastSeen = now
	return ent.limiter.Allow()
}

func clientRateKey(r *http.Request) string {
	if rawKey := extractBearerKey(r); rawKey != "" {
		if len(rawKey) > 16 {
			return "key:" + rawKey[:16]
		}
		return "key:" + rawKey
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	return "ip:" + strings.TrimSpace(host)
}
