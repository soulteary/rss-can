package network

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/soulteary/RSS-Can/internal/define"
	"github.com/soulteary/RSS-Can/internal/logger"
)

func TestHTTPGetRejectsInvalidOptionsBeforeCallingUpstream(t *testing.T) {
	for _, tc := range []struct {
		name, address, detail string
		opts                  RequestOptions
	}{
		{"invalid proxy syntax", "https://example.org/feed", "invalid proxy", RequestOptions{Proxy: "mailto:example.org"}},
		{"invalid cookie origin", "https://example.org/feed", "invalid cookie origin", RequestOptions{Cookies: "theme=dark"}},
		{"malformed request URL", "http://%zz", "", RequestOptions{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			code, status, res := HttpGetContext(t.Context(), tc.address, "", tc.opts)
			if code != define.ERROR_CODE_INIT_NETWORK_FAILED || !strings.Contains(status, tc.detail) || res != nil {
				t.Fatalf("invalid GET = %d %q response=%v", code, status, res)
			}
		})
	}
}

func TestDocumentFallsBackForUnrecognizedCharset(t *testing.T) {
	logger.Initialize()
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("news"))
	}))
	defer upstream.Close()
	got := GetRemoteDocumentContext(t.Context(), upstream.URL, "unsupported-test-charset", 1, true)
	if got.Code != define.ERROR_CODE_NULL || got.Body != "news" {
		t.Fatalf("unsupported charset fallback = %+v", got)
	}
}
