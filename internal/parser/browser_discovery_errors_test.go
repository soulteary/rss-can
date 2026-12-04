package parser

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestBrowserDiscoveryRejectsInvalidRemoteMetadata(t *testing.T) {
	for _, tc := range []struct {
		name, body, want string
		status           int
	}{
		{"service not ready", "starting", "returned 503", http.StatusServiceUnavailable},
		{"missing debugger endpoint", "{}", "no websocket URL", http.StatusOK},
		{"malformed document", "not JSON", "invalid character", http.StatusOK},
		{"malformed authority", `{"webSocketDebuggerUrl":"ws://%gg/devtools/browser/test"}`, "invalid URL escape", http.StatusOK},
		{"invalid debugger endpoint scheme", `{"webSocketDebuggerUrl":"http://example.org/devtools/browser/test"}`, "invalid browser websocket URL", http.StatusOK},
	} {
		t.Run(tc.name, func(t *testing.T) {
			backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/json/version" || r.Header.Get("Accept-Encoding") != "identity" {
					t.Errorf("discovery request = %s, %q", r.URL.Path, r.Header.Get("Accept-Encoding"))
				}
				w.WriteHeader(tc.status)
				_, _ = fmt.Fprint(w, tc.body)
			}))
			defer backend.Close()
			got, err := resolveBrowserURL(t.Context(), backend.URL)
			if got != "" || err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("discovery = %q, %v; want %q", got, err, tc.want)
			}
		})
	}
}

func TestBrowserDiscoveryAcceptsBarePortAndRetainsConfiguredAuthority(t *testing.T) {
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = fmt.Fprint(w, `{"webSocketDebuggerUrl":"ws://localhost:9222/devtools/browser/fixture"}`)
	}))
	defer backend.Close()
	port := backend.URL[strings.LastIndexByte(backend.URL, ':'):]
	got, err := resolveBrowserURL(t.Context(), port)
	want := "ws" + strings.TrimPrefix(backend.URL, "http") + "/devtools/browser/fixture"
	if err != nil || got != want {
		t.Fatalf("discovery = %s, %v; want %s", got, err, want)
	}
}
