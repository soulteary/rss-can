package application

import (
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/soulteary/RSS-Can/internal/access"
	"github.com/soulteary/RSS-Can/internal/network"
)

func TestApplicationAppliesDefaultsAndPublishesSnapshots(t *testing.T) {
	cfg := testConfig(t, "cached", "https://example.org")
	cfg.Server.ShutdownTimeout = 0
	cfg.BrowserTimeout = 0
	cfg.Network.DefaultTTL = 0
	cfg.Cache.MemoryTTL = 0
	cfg.Snapshots.TTL = time.Minute
	app, err := New(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = app.Close() })
	got := app.config
	if got.Server.ShutdownTimeout != cfg.Server.Timeout+time.Second || got.BrowserTimeout != 5*time.Second {
		t.Fatalf("timeout defaults = %+v", got.Server)
	}
	if got.Network.DefaultTTL != 10*time.Minute || got.Cache.MemoryTTL != 10*time.Minute || app.snapshots == nil {
		t.Fatalf("cache defaults = %+v, %+v, snapshot=%v", got.Network, got.Cache, app.snapshots != nil)
	}
	if status, _ := response(t, app, "/_/health/"); status != http.StatusOK {
		t.Fatalf("application with snapshots health = %d", status)
	}
	if err := app.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := app.snapshots.Representation(t.Context(), "site", "rss"); err == nil || !strings.Contains(err.Error(), "closed") {
		t.Fatalf("snapshot service remained open: %v", err)
	}
}

func TestApplicationRejectsInvalidRuntimeAndSnapshotSettings(t *testing.T) {
	for _, tc := range []struct {
		name, detail string
		change       func(*testing.T, *Config)
	}{
		{"fetch policy", "rss_fetch_policy", func(_ *testing.T, c *Config) { c.Network.Policy.Mode = "unknown" }},
		{"fetch proxy", "proxy", func(_ *testing.T, c *Config) { c.Network.Proxy = "mailto:unknown" }},
		{"Deno runtime", "deno", func(t *testing.T, c *Config) { c.JavaScript.Binary = filepath.Join(t.TempDir(), "missing-deno") }},
		{"snapshot counts", "snapshot configuration", func(_ *testing.T, c *Config) {
			c.Snapshots.TTL, c.Snapshots.MaxEntries = time.Minute, -1
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := testConfig(t, "bootstrap", "https://example.org")
			cfg.Server.Access = nil
			cfg.Network.Policy = network.FetchPolicy{}
			tc.change(t, &cfg)
			app, err := New(t.Context(), cfg)
			if app != nil || err == nil || !strings.Contains(strings.ToLower(err.Error()), tc.detail) {
				t.Fatalf("start = app:%v err:%v, want %q", app != nil, err, tc.detail)
			}
		})
	}
}

func TestApplicationAccessStorePreservesIssuerAndReleasesLocks(t *testing.T) {
	cfg := teamConfig(t)
	path := cfg.Server.Access.StorePath
	store, err := access.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if app, err := New(t.Context(), cfg); app != nil || err == nil || !strings.Contains(err.Error(), "already in use") {
		t.Fatalf("startup with held store = app:%v err:%v", app != nil, err)
	}
	if err := store.BindIssuer("https://previous-warden.example.org"); err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	if app, err := New(t.Context(), cfg); app != nil || err == nil || !strings.Contains(err.Error(), "different directory issuer") {
		t.Fatalf("directory rebinding = app:%v err:%v", app != nil, err)
	}
	reopened, err := access.Open(path)
	if err != nil {
		t.Fatalf("rejected startup retained the store lock: %v", err)
	}
	_ = reopened.Close()
}
