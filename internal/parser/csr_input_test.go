package parser

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/soulteary/RSS-Can/internal/define"
	"github.com/soulteary/RSS-Can/internal/limits"
)

func TestCSRItemDecoderRejectsIncompleteAndOverlongLists(t *testing.T) {
	const many = "[{}"
	for _, tc := range []struct{ name, input, detail string }{
		{"scalar", "true", "must be an array"},
		{"trailing null", "null true", "trailing browser JSON"},
		{"trailing array", "[] true", "trailing browser JSON"},
		{"unclosed array", "[{}", "end of JSON input"},
		{"non-object item", "[42]", "cannot unmarshal"},
		{"too many items", many + strings.Repeat(",{}", limits.MaxItems) + "]", "item limit"},
		{"too many bytes", "[" + strings.Repeat(" ", limits.MaxPageBytes) + "]", "size limit"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := parseCSRItems(tc.input)
			if got.Code != define.ERROR_CODE_PARSE_CONTENT_FAILED || !strings.Contains(got.Status, tc.detail) || len(got.Body) != 0 {
				t.Fatalf("decode = %+v, want %q", got, tc.detail)
			}
		})
	}
	for _, input := range []string{"null", "[]"} {
		if got := parseCSRItems(input); got.Code != define.ERROR_CODE_NULL || len(got.Body) != 0 {
			t.Fatalf("empty item list: %s = %+v", input, got)
		}
	}
}

func TestBrowserParserValidatesConfigurationBeforeOpeningBrowser(t *testing.T) {
	config := define.JavaScriptConfig{URL: "https://example.org/", ListContainer: "article"}
	for _, tc := range []struct {
		name, proxy, selector, rule string
		code                        define.ErrorCode
	}{
		{"invalid selector", "", "article[", "", define.ERROR_CODE_PARSE_CONTENT_FAILED},
		{"missing rule", "", "", filepath.Join(t.TempDir(), "missing.js"), define.ERROR_CODE_PARSE_CONTENT_FAILED},
		{"invalid proxy", "mailto:example.org", "", "", define.ERROR_CODE_INIT_NETWORK_FAILED},
	} {
		t.Run(tc.name, func(t *testing.T) {
			config.ReadySelector, config.File = tc.selector, tc.rule
			got := ParsePageByBrowserContext(t.Context(), config, "127.0.0.1:1", tc.proxy, false)
			if got.Code != tc.code || len(got.Body) != 0 {
				t.Fatalf("invalid browser config: %+v, want code %d", got, tc.code)
			}
		})
	}
	canceled, cancel := context.WithCancel(t.Context())
	cancel()
	if got := ParsePageByBrowserContext(canceled, config, "unreachable", "", false); got.Code != define.ERROR_CODE_NETWORK || !strings.Contains(got.Status, "canceled") {
		t.Fatalf("canceled browser request = %+v", got)
	}
}

func TestCSRInjectionLoadsTheRequestedRule(t *testing.T) {
	file := filepath.Join(t.TempDir(), "source.js")
	const content = `potted.SetScope(".article-fixture");`
	if err := os.WriteFile(file, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	if got := GetCSRInjectCode(file); !strings.Contains(got, content) {
		t.Fatal("generated script did not include the captured rule")
	}
	if got := GetCSRInjectCode(file + ".absent"); got != "" {
		t.Fatal("unexpected code returned for a missing rule file")
	}
}
