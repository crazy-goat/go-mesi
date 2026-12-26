package mesi

import (
	"context"
	"time"
)

type Cache interface {
	Get(ctx context.Context, key string) (string, bool, error)
	Set(ctx context.Context, key string, value string, ttl time.Duration) error
	Delete(ctx context.Context, key string) error
}

type CacheKeyFunc func(url string) string

func DefaultCacheKey(url string) string {
	return "mesi:" + url
}

// Fragment cache keys have their own version so body-only entries from older
// versions miss on upgrade, and older workers never serve the encoded value.
// The version marker replaces the old "|ssrf=" marker without growing the key.
func fragmentCacheKey(key string, config EsiParserConfig) string {
	return key + "|esi1=" + securityPolicyFingerprint(config)
}

func encodeCachedFragment(body string, isESI bool) string {
	if isESI {
		return "1" + body
	}
	return "0" + body
}

func getCachedFragment(ctx context.Context, config EsiParserConfig, key string) (body string, isESI bool, ok bool) {
	value, hit, err := config.Cache.Get(ctx, key)
	if err != nil {
		config.warn("cache_get_error", "key", key, "error", err.Error())
		return "", false, false
	}
	if !hit {
		return "", false, false
	}
	if len(value) == 0 || (value[0] != '0' && value[0] != '1') {
		config.warn("cache_get_error", "key", key, "error", "invalid cached fragment")
		return "", false, false
	}
	return value[1:], value[0] == '1', true
}
