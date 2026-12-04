package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/soulteary/RSS-Can/internal/access"
	"github.com/soulteary/RSS-Can/internal/define"
	"github.com/soulteary/RSS-Can/internal/fn"
	"github.com/soulteary/RSS-Can/internal/source"
)

func TestServeReportsAnUnavailableListenPort(t *testing.T) {
	occupied, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer occupied.Close()
	o := Options{Host: "127.0.0.1", Port: occupied.Addr().(*net.TCPAddr).Port}
	if err := Serve(t.Context(), fiber.New(), o); err == nil {
		t.Fatal("expected occupied listener error")
	}
}

func TestInspectorUsesSafeResponseHeadersAndPreparedDocument(t *testing.T) {
	app := fiber.New()
	const target = "https://example.org/articles"
	app.Get("/inspect/:url", inspectorProxyWithFetcher(func(_ context.Context, url string) (string, error) {
		if url != target {
			t.Fatalf("unexpected target %q", url)
		}
		return `<!doctype html><html><body><article>Fixture</article><script>ignoredScript()</script></body></html>`, nil
	}))
	res, err := app.Test(httptest.NewRequest(http.MethodGet, "/inspect/"+fn.Base64Encode(target), nil))
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	if err != nil || res.StatusCode != http.StatusOK || !strings.Contains(string(body), "<article>Fixture</article>") ||
		strings.Contains(string(body), "ignoredScript") {
		t.Fatalf("unexpected inspector document %d %q: %v", res.StatusCode, body, err)
	}
	for key, want := range map[string]string{"Referrer-Policy": "no-referrer", "Cache-Control": "no-store", "X-Content-Type-Options": "nosniff"} {
		if actual := res.Header.Get(key); actual != want {
			t.Errorf("%s = %q, want %q", key, actual, want)
		}
	}
	if csp := res.Header.Get("Content-Security-Policy"); !strings.Contains(csp, "sandbox allow-scripts") || !strings.Contains(csp, "connect-src 'none'") {
		t.Errorf("inspector content policy = %q", csp)
	}
}

func TestInspectorReportsGenericFetchFailure(t *testing.T) {
	app := fiber.New()
	app.Get("/inspect/:url?", inspectorProxyWithFetcher(func(_ context.Context, _ string) (string, error) {
		return "", errors.New("transport fixture detail")
	}))
	status, body := testResponse(t, app, httptest.NewRequest(http.MethodGet, "/inspect/"+fn.Base64Encode("https://example.org/articles"), nil))
	if status != http.StatusBadGateway || strings.Contains(body, "transport fixture detail") || !strings.Contains(body, "inspector fetch failed") {
		t.Fatalf("unexpected response %d %q", status, body)
	}
	status, _ = testResponse(t, app, httptest.NewRequest(http.MethodGet, "/inspect", nil))
	if status != http.StatusNotFound {
		t.Fatalf("empty URL = %d", status)
	}
}

func TestManagedSourcePreviewBoundsReturnedItems(t *testing.T) {
	app, controller, _ := accessApp(t)
	controller.Preview = func(_ context.Context, spec source.Spec) ([]define.InfoItem, error) {
		if spec.URL != "https://example.org/news" {
			t.Fatalf("preview URL = %q", spec.URL)
		}
		var result []define.InfoItem
		for i := range 7 {
			result = append(result, define.InfoItem{Title: fmt.Sprintf("Message %d", i), Link: fmt.Sprintf("https://example.org/posts/%d", i)})
		}
		return result, nil
	}
	status, body := postSourceManagement(t, app, "/api/sources/preview", sourceBody("Preview"))
	var preview struct {
		Items []define.InfoItem `json:"items"`
		Mode  string            `json:"mode"`
	}
	if status != 200 || json.Unmarshal([]byte(body), &preview) != nil || preview.Mode != "ssr" || len(preview.Items) != 5 || preview.Items[4].Title != "Message 4" {
		t.Fatalf("unexpected preview response %d %s", status, body)
	}
}

func postSourceManagement(t *testing.T, app *fiber.App, path, body string) (int, string) {
	t.Helper()
	request := requestAs(http.MethodPost, path, "alice", body)
	request.Header.Set("Origin", "https://rss.example")
	return testResponse(t, app, request)
}

func TestManagedSourceListAndDeleteRevision(t *testing.T) {
	app, controller, _ := accessApp(t)
	controller.Preview = func(context.Context, source.Spec) ([]define.InfoItem, error) {
		return []define.InfoItem{{Title: "Preview article", Link: "https://example.org/posts/one"}}, nil
	}
	status, body := postSourceManagement(t, app, "/api/sources", sourceBody("Owned"))
	var created struct {
		Source access.Source `json:"source"`
	}
	if status != 201 || json.Unmarshal([]byte(body), &created) != nil || created.Source.ID == "" {
		t.Fatalf("unexpected create response %d %s", status, body)
	}
	id := created.Source.ID
	assertListedManagedSource(t, app, id)
	status, body = postSourceManagement(t, app, "/api/sources/"+id+"/delete", `{"revision":99}`)
	if status != 409 || !strings.Contains(body, "SOURCE_CHANGED") {
		t.Fatalf("stale revision = %d %s", status, body)
	}
	status, body = postSourceManagement(t, app, "/api/sources/"+id+"/delete", `{"revision":1}`)
	if status != http.StatusNoContent {
		t.Fatalf("delete = %d %s", status, body)
	}
	if _, ok := controller.Store.Managed(id); ok {
		t.Fatal("deleted source is still managed")
	}
}

func assertListedManagedSource(t *testing.T, app *fiber.App, id string) {
	t.Helper()
	status, body := testResponse(t, app, requestAs(http.MethodGet, "/api/sources", "alice", ""))
	var listed struct {
		Sources []struct {
			ID        string       `json:"id"`
			CanManage bool         `json:"can_manage"`
			Spec      *source.Spec `json:"spec"`
		} `json:"sources"`
	}
	if status != 200 || json.Unmarshal([]byte(body), &listed) != nil {
		t.Fatalf("unexpected source list %d %s", status, body)
	}
	found := false
	for _, entry := range listed.Sources {
		if entry.ID == id {
			found = entry.CanManage && entry.Spec != nil && entry.Spec.Name == "Owned"
		}
	}
	if !found {
		t.Fatalf("managed entry missing from owner list: %s", body)
	}
}

func TestGrantListingIncludesOnlyActiveGrantsForSubject(t *testing.T) {
	app, controller, _ := accessApp(t)
	now := time.Now()
	current, _, err := controller.Store.CreateGrant("alice", "private-a", []string{"rss"}, now.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	revoked, _, err := controller.Store.CreateGrant("alice", "private-a", []string{"atom"}, now.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if err := controller.Store.RevokeGrant("alice", revoked.ID); err != nil {
		t.Fatal(err)
	}
	status, body := testResponse(t, app, requestAs(http.MethodGet, "/api/grants", "alice", ""))
	var list struct {
		Grants []access.Grant `json:"grants"`
	}
	if status != http.StatusOK || json.Unmarshal([]byte(body), &list) != nil || len(list.Grants) != 1 ||
		list.Grants[0].ID != current.ID || list.Grants[0].Digest != "" || strings.Contains(body, revoked.ID) {
		t.Fatalf("unexpected grants %d %s", status, body)
	}
}
