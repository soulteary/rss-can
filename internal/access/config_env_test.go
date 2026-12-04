package access

import (
	"net/netip"
	"reflect"
	"strings"
	"testing"
)

func TestTeamSettingsFromEnvironment(t *testing.T) {
	defaults := map[string]string{
		"RSS_ACCESS_MODE": "team", "RSS_ACCESS_STORE": "/work/access.json",
		"RSS_PUBLIC_ORIGIN": "https://feeds.example.org", "RSS_TRUSTED_PROXIES": "192.0.2.0/24, 2001:db8::/32",
		"RSS_WARDEN_URL": "https://accounts.example.org", "RSS_WARDEN_API_KEY": "test-key",
	}
	for key, value := range defaults {
		t.Setenv(key, value)
	}
	want := &Config{
		StorePath: "/work/access.json", PublicOrigin: "https://feeds.example.org",
		TrustedProxies: []netip.Prefix{netip.MustParsePrefix("192.0.2.0/24"), netip.MustParsePrefix("2001:db8::/32")},
		WardenURL:      "https://accounts.example.org", WardenAPIKey: "test-key",
	}
	got, err := FromEnv()
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("team configuration = %+v, %v", got, err)
	}
	for _, address := range []string{"192.0.2.10:80", "[2001:db8::1]:443", "[::ffff:192.0.2.10]:80"} {
		if !got.Trusted(address) {
			t.Errorf("configured proxy %q not trusted", address)
		}
	}
	for _, address := range []string{"198.51.100.1:80", "unresolved:80", "192.0.2.10"} {
		if got.Trusted(address) {
			t.Errorf("proxy %q trusted without a matching address", address)
		}
	}
	for _, tc := range []struct{ key, value, errorText string }{
		{"RSS_ACCESS_MODE", "unused", "standalone or team"},
		{"RSS_TRUSTED_PROXIES", "192.0.2.1", "explicit CIDR"},
		{"RSS_ACCESS_STORE", "", "requires access store"},
		{"RSS_PUBLIC_ORIGIN", "https://feeds.example.org/list", "HTTPS origin"},
		{"RSS_WARDEN_API_KEY", "", "requires Warden URL and API key"},
	} {
		t.Run(tc.key, func(t *testing.T) {
			t.Setenv(tc.key, tc.value)
			if _, err := FromEnv(); err == nil || !strings.Contains(err.Error(), tc.errorText) {
				t.Fatalf("invalid team config: %v, want %q", err, tc.errorText)
			}
		})
	}
	t.Setenv("RSS_ACCESS_MODE", "standalone")
	if got, err := FromEnv(); got != nil || err != nil {
		t.Fatalf("standalone unexpectedly enabled team access: %+v, %v", got, err)
	}
}
