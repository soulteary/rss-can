package cacher

import (
	"strings"
	"testing"
	"time"

	"github.com/soulteary/RSS-Can/internal/define"
)

func TestLegacyMemoryFallbackRoundTripAndExpiration(t *testing.T) {
	redisEnabled, memoryEnabled := define.REDIS, define.IN_MEMORY_CACHE
	define.REDIS, define.IN_MEMORY_CACHE = false, true
	t.Cleanup(func() { define.REDIS, define.IN_MEMORY_CACHE = redisEnabled, memoryEnabled })
	key := "memory-" + t.Name()
	if err := FallbackToMemorySet(key, "cached content"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = FallbackToMemoryDel(key) })
	if err := FallbackToMemoryExpire(key, time.Minute); err != nil {
		t.Fatal(err)
	}
	if got, err := FallbackToMemoryGet(key); got != "cached content" || err != nil {
		t.Fatalf("legacy cache get = %q, %v", got, err)
	}
	if err := FallbackToMemoryDel(key); err != nil {
		t.Fatal(err)
	}
	if got, err := FallbackToMemoryGet(key); got != "" || err != nil {
		t.Fatalf("deleted cache lookup = %q, %v", got, err)
	}
	if err := FallbackToMemoryExpire(key, time.Minute); err != nil {
		t.Fatalf("expiry of an already removed entry = %v", err)
	}
	if got, err := FallbackToMemoryGet(key); got != "" || err != nil {
		t.Fatalf("expiry recreated the removed entry: %q, %v", got, err)
	}
}

func TestLegacyCacheExpireReportsNoBackends(t *testing.T) {
	redisEnabled, memoryEnabled := define.REDIS, define.IN_MEMORY_CACHE
	define.REDIS, define.IN_MEMORY_CACHE = false, false
	t.Cleanup(func() { define.REDIS, define.IN_MEMORY_CACHE = redisEnabled, memoryEnabled })
	if err := Expire(t.Name(), time.Minute); err == nil || !strings.Contains(err.Error(), "no cache enabled") {
		t.Fatalf("legacy expiry with disabled backends = %v", err)
	}
}
