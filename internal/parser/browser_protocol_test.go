package parser

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/soulteary/RSS-Can/internal/define"
	"golang.org/x/net/websocket"
)

type testBrowserCommand struct {
	ID      int64           `json:"id"`
	Session string          `json:"sessionId,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params"`
}

type browserProtocolFixture struct {
	mu       sync.Mutex
	commands []testBrowserCommand
	fail     string
	calls    map[string]int
}

func newBrowserProtocolFixture(t *testing.T, fail string) (*browserProtocolFixture, string) {
	t.Helper()
	fixture := &browserProtocolFixture{fail: fail, calls: make(map[string]int)}
	handler := websocket.Server{
		Handshake: func(*websocket.Config, *http.Request) error { return nil },
		Handler:   fixture.serve,
	}
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	return fixture, "ws" + strings.TrimPrefix(server.URL, "http") + "/devtools/browser/fixture"
}

func (f *browserProtocolFixture) serve(conn *websocket.Conn) {
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
	for {
		var cmd testBrowserCommand
		if err := websocket.JSON.Receive(conn, &cmd); err != nil {
			return
		}
		f.mu.Lock()
		f.commands = append(f.commands, cmd)
		f.calls[cmd.Method]++
		count := f.calls[cmd.Method]
		f.mu.Unlock()

		if cmd.Method == "Target.setDiscoverTargets" && cmd.Session == "" {
			event := map[string]any{"method": "Target.targetCreated", "params": map[string]any{"targetInfo": map[string]any{
				"targetId": "default-tab", "type": "page", "url": "about:blank", "title": "", "attached": false,
			}}}
			if err := websocket.JSON.Send(conn, event); err != nil {
				return
			}
		}
		if err := websocket.JSON.Send(conn, f.reply(cmd, count)); err != nil {
			return
		}
	}
}

func (f *browserProtocolFixture) reply(cmd testBrowserCommand, count int) map[string]any {
	response := map[string]any{"id": cmd.ID}
	if cmd.Session != "" {
		response["sessionId"] = cmd.Session
	}
	if cmd.Method == f.fail {
		response["error"] = map[string]any{"code": -32000, "message": "injected browser command failure"}
		return response
	}
	result := map[string]any{}
	switch cmd.Method {
	case "Target.attachToTarget":
		if count == 1 {
			result["sessionId"] = "root-session"
		} else {
			result["sessionId"] = "page-session"
		}
	case "Target.createBrowserContext":
		result["browserContextId"] = "isolated-context"
	case "Target.createTarget":
		result["targetId"] = "isolated-tab"
	case "Runtime.evaluate":
		result["result"] = map[string]any{"type": "object", "className": "Window"}
	case "Network.setCookie":
		result["success"] = true
	case "Page.addScriptToEvaluateOnNewDocument":
		result["identifier"] = "fixture-script"
	case "Page.getFrameTree":
		result["frameTree"] = map[string]any{"frame": map[string]any{
			"id": "main-frame", "loaderId": "initial-loader", "url": "about:blank",
			"domainAndRegistry": "", "securityOrigin": "", "mimeType": "text/html",
		}}
	}
	response["result"] = result
	return response
}

func (f *browserProtocolFixture) command(t *testing.T, method string) testBrowserCommand {
	t.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	matching := slices.IndexFunc(f.commands, func(cmd testBrowserCommand) bool { return cmd.Method == method })
	if matching < 0 {
		t.Fatalf("browser client never sent %s; got %+v", method, f.commands)
	}
	return f.commands[matching]
}

func TestBrowserPageConfiguresIsolatedContextAndReleasesOnFailure(t *testing.T) {
	fixture, endpoint := newBrowserProtocolFixture(t, "")
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	failure := errors.New("page extraction failed")
	err := withBrowserPage(ctx, endpoint, "http://proxy.example.org:8080", "https://example.org/articles", "theme=dark; units=metric", false,
		func(context.Context) error { return failure })
	if !errors.Is(err, failure) {
		t.Fatalf("page action error = %v", err)
	}
	browserContext := fixture.command(t, "Target.createBrowserContext")
	if !strings.Contains(string(browserContext.Params), "http://proxy.example.org:8080") {
		t.Fatalf("browser context did not receive the configured proxy: %s", browserContext.Params)
	}
	cookie := fixture.command(t, "Network.setCookie")
	if cookie.Session != "page-session" || !strings.Contains(string(cookie.Params), "https://example.org/") || !strings.Contains(string(cookie.Params), "theme") {
		t.Fatalf("cookie applied outside its isolated page and origin: %+v", cookie)
	}
	interception := fixture.command(t, "Fetch.enable")
	if interception.Session != "page-session" || !strings.Contains(string(interception.Params), `"resourceType":"Image"`) {
		t.Fatalf("page did not enable resource interception: %+v", interception)
	}
	dispose := fixture.command(t, "Target.disposeBrowserContext")
	if !strings.Contains(string(dispose.Params), "isolated-context") {
		t.Fatalf("wrong context discarded: %+v", dispose)
	}
}

func TestBrowserExtractionReturnsNavigationErrorAndDisposesContext(t *testing.T) {
	fixture, endpoint := newBrowserProtocolFixture(t, "Page.navigate")
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	config := define.JavaScriptConfig{URL: "https://example.org/articles", ListContainer: "article"}
	got, err := fetchBrowserData(ctx, config, endpoint, "", true)
	if got != "" || err == nil || !strings.Contains(err.Error(), "injected browser command failure") {
		t.Fatalf("navigation failure = %q, %v", got, err)
	}
	navigate := fixture.command(t, "Page.navigate")
	if navigate.Session != "page-session" || !strings.Contains(string(navigate.Params), config.URL) {
		t.Fatalf("navigation not scoped to the isolated page: %+v", navigate)
	}
	fixture.command(t, "Target.disposeBrowserContext")
}
