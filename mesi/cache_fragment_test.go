package mesi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestParseOnHeaderCachedFragment(t *testing.T) {
	for _, tc := range []struct {
		name     string
		header   string
		wantLeaf bool
	}{
		{name: "signalled", header: "dca=esi", wantLeaf: true},
		{name: "unsignalled"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var middleCalls, leafCalls atomic.Int32
			const nested = `<esi:include src="/leaf" />`
			mux := http.NewServeMux()
			mux.HandleFunc("/middle", func(w http.ResponseWriter, _ *http.Request) {
				middleCalls.Add(1)
				if tc.header != "" {
					w.Header().Set("Edge-Control", tc.header)
				}
				_, _ = w.Write([]byte(nested))
			})
			mux.HandleFunc("/leaf", func(w http.ResponseWriter, _ *http.Request) {
				leafCalls.Add(1)
				_, _ = w.Write([]byte("leaf"))
			})
			server := httptest.NewServer(mux)
			t.Cleanup(server.Close)

			config := CreateDefaultConfig()
			config.DefaultUrl = server.URL
			config.BlockPrivateIPs = false
			config.ParseOnHeader = true
			config.Cache = NewMemoryCache(10, time.Hour)

			want, wantLeafCalls := nested, int32(0)
			if tc.wantLeaf {
				want, wantLeafCalls = "leaf", 1
			}
			for request := 1; request <= 2; request++ {
				if got := MESIParse(`<esi:include src="/middle" />`, config); got != want {
					t.Errorf("render %d = %q, want %q", request, got, want)
				}
			}
			if got := middleCalls.Load(); got != 1 {
				t.Errorf("middle calls = %d, want 1", got)
			}
			if got := leafCalls.Load(); got != wantLeafCalls {
				t.Errorf("leaf calls = %d, want %d", got, wantLeafCalls)
			}
		})
	}
}

func TestFetchIgnoresLegacyFragmentCacheEntry(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Edge-Control", "dca=esi")
		_, _ = w.Write([]byte("fresh body"))
	}))
	t.Cleanup(server.Close)

	config := CreateDefaultConfig()
	config.BlockPrivateIPs = false
	config.Cache = NewMemoryCache(10, time.Hour)
	legacyKey := DefaultCacheKey(server.URL) + "|ssrf=" + securityPolicyFingerprint(config)
	if err := config.Cache.Set(context.Background(), legacyKey, "legacy body", time.Hour); err != nil {
		t.Fatal(err)
	}

	body, isESI, err := singleFetchUrl(server.URL, config)
	if body != "fresh body" || !isESI || err != nil {
		t.Fatalf("fetch = (%q, %t, %v), want fresh body with ESI signal", body, isESI, err)
	}
}

func TestFragmentCacheKeyFitsMemcachedLimit(t *testing.T) {
	const maxKeyBytes = 250
	config := CreateDefaultConfig()
	legacySuffix := "|ssrf=" + securityPolicyFingerprint(config)
	base := strings.Repeat("k", maxKeyBytes-len(legacySuffix))
	key := fragmentCacheKey(base, config)
	if len(key) != maxKeyBytes {
		t.Errorf("key length = %d, want %d", len(key), maxKeyBytes)
	}
	if key == base+legacySuffix {
		t.Error("fragment key must be distinct from body-only cache key")
	}
}

func TestCachedFragmentFormat(t *testing.T) {
	config := CreateDefaultConfig()
	config.Cache = NewMemoryCache(10, time.Hour)
	ctx := context.Background()
	const key = "format"
	for _, tc := range []struct {
		name  string
		body  string
		isESI bool
	}{
		{name: "empty", isESI: true},
		{name: "binary", body: "1\x00\xff\n", isESI: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := config.Cache.Set(ctx, key, encodeCachedFragment(tc.body, tc.isESI), time.Hour); err != nil {
				t.Fatal(err)
			}
			body, isESI, ok := getCachedFragment(ctx, config, key)
			if !ok || body != tc.body || isESI != tc.isESI {
				t.Errorf("cached fragment = (%q, %t, %t), want (%q, %t, true)", body, isESI, ok, tc.body, tc.isESI)
			}
		})
	}
	for _, bad := range []string{"", "invalid"} {
		if err := config.Cache.Set(ctx, key, bad, time.Hour); err != nil {
			t.Fatal(err)
		}
		if _, _, ok := getCachedFragment(ctx, config, key); ok {
			t.Errorf("malformed cache value %q was treated as a hit", bad)
		}
	}
}
