package server

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/soulteary/RSS-Can/internal/access"
	"github.com/soulteary/RSS-Can/internal/define"
	"github.com/soulteary/RSS-Can/internal/limits"
	"github.com/soulteary/RSS-Can/internal/logger"
	"github.com/soulteary/RSS-Can/internal/rule"
)

func TestStandaloneListKeepsAvailableRulesWhenAConfigFails(t *testing.T) {
	logger.Initialize()
	options := DefaultOptions()
	options.FeedPath = "/news"
	options.RuleDirectory = "rules"
	view := pageView{
		options: options,
		snapshot: func() map[string]define.RuleCache {
			return map[string]define.RuleCache{
				"z-later": {File: filepath.Join("rules", "later.js"), Sign: "789012345"},
				"a-first": {File: filepath.Join("rules", "first.js"), Sign: "123456789"},
				"broken":  {File: "broken-rule.js"},
			}
		},
		configure: func(_ context.Context, input define.RuleCache) (define.JavaScriptConfig, error) {
			if input.File == "broken-rule.js" {
				return define.JavaScriptConfig{}, errors.New("unavailable config")
			}
			return define.JavaScriptConfig{Name: filepath.Base(input.File)}, nil
		},
	}
	body, err := view.renderListPage(t.Context(), []byte("{%PROJECT_FEED_LIST%}"))
	if err != nil {
		t.Fatal(err)
	}
	html := string(body)
	first := strings.Index(html, "first.js")
	last := strings.Index(html, "later.js")
	if first < 0 || last <= first || strings.Contains(html, "broken-rule") || strings.Contains(html, "123456789") {
		t.Fatalf("list order, failed rule, or shortened signature incorrect: %s", html)
	}
	for _, format := range []string{"rss", "atom", "json"} {
		if !strings.Contains(html, "/news/a-first/"+format) {
			t.Errorf("missing permalink for %s: %s", format, html)
		}
	}
}

func TestRuleListReportsTimeoutAndOutputLimit(t *testing.T) {
	logger.Initialize()
	options := DefaultOptions()
	options.Timeout = time.Second
	for _, tc := range []struct {
		name   string
		view   pageView
		status int
		msg    string
	}{
		{"configuration timeout", pageView{
			snapshot: func() map[string]define.RuleCache { return map[string]define.RuleCache{"feed": {}} },
			configure: func(context.Context, define.RuleCache) (define.JavaScriptConfig, error) {
				return define.JavaScriptConfig{}, context.DeadlineExceeded
			},
		}, http.StatusGatewayTimeout, "generation timed out"},
		{"oversized output", pageView{metadata: func() map[string]rule.Metadata {
			return map[string]rule.Metadata{"feed": {Name: strings.Repeat("a", limits.MaxFeedBytes)}}
		}}, http.StatusInternalServerError, "generation failed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tc.view.options = options
			app := fiber.New()
			app.Get("/list", tc.view.listPage())
			status, body := testResponse(t, app, httptest.NewRequest(http.MethodGet, "/list", nil))
			if status != tc.status || !strings.Contains(body, tc.msg) {
				t.Fatalf("list response = %d %s", status, body)
			}
		})
	}
}

func TestListAdmissionReleasesCancelledWaiters(t *testing.T) {
	a := newListAdmission()
	var release []func()
	for range ListConcurrency {
		done, err := a.acquire(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		release = append(release, done)
		t.Cleanup(done)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	wait := make(chan error, 1)
	go func() {
		done, err := a.acquire(ctx)
		if done != nil {
			done()
		}
		wait <- err
	}()
	due := time.Now().Add(time.Second)
	for len(a.admitted) != ListConcurrency+1 && time.Now().Before(due) {
		time.Sleep(time.Millisecond)
	}
	if len(a.admitted) != ListConcurrency+1 {
		t.Fatal("waiter never entered queue")
	}
	cancel()
	if err := <-wait; !errors.Is(err, context.Canceled) || len(a.admitted) != ListConcurrency {
		t.Fatalf("cancelled waiter retained queue slot: depth=%d error=%v", len(a.admitted), err)
	}
	release[0]()
	done, err := a.acquire(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	done()
}

func TestRuleListFiltersMetadataForCurrentReader(t *testing.T) {
	_, controller, _ := accessApp(t)
	for _, src := range []access.Source{
		{ID: "mine", Owner: "alice"}, {ID: "neighbor", Owner: "bob"},
		{ID: "public", Owner: "bob", Public: true},
	} {
		if err := controller.Store.PutSource(src); err != nil {
			t.Fatal(err)
		}
	}
	view := pageView{options: DefaultOptions(), access: controller, metadata: func() map[string]rule.Metadata {
		return map[string]rule.Metadata{"mine": {Name: "My Feed"}, "neighbor": {Name: "Bob Feed"}, "public": {Name: "Public Feed"}}
	}}
	ctx := context.WithValue(t.Context(), accessSubjectKey{}, "alice")
	body, err := view.renderListPage(ctx, []byte("{%PROJECT_FEED_LIST%}"))
	if got := string(body); err != nil || !strings.Contains(got, "My Feed") || !strings.Contains(got, "Public Feed") || strings.Contains(got, "Bob Feed") {
		t.Fatalf("reader's metadata = %s, %v", body, err)
	}
}
