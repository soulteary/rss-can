package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/soulteary/RSS-Can/internal/access"
	"github.com/soulteary/RSS-Can/internal/feedservice"
	"github.com/soulteary/RSS-Can/internal/network"
)

type refreshGeneratorFunc func(context.Context, string, string) (string, error)

func (f refreshGeneratorFunc) Generate(ctx context.Context, id, format string) (string, error) {
	return f(ctx, id, format)
}

func TestManagedRefreshFallsBackToUncachedGeneration(t *testing.T) {
	_, controller, _ := accessApp(t)
	generator := refreshGeneratorFunc(func(ctx context.Context, id, format string) (string, error) {
		if !network.CacheRefresh(ctx) || access.ScopeFromContext(ctx).Key != "alice\x00private-a" {
			t.Error("legacy generator did not receive the owner scope and refresh flag")
		}
		if id != "private-a" || format != "rss" {
			t.Errorf("legacy generator requested %s, %s", id, format)
		}
		return "feed data", nil
	})
	app := fiber.New()
	app.Post("/refresh/:id", func(c fiber.Ctx) error {
		c.Locals(subjectLocal, "alice")
		return c.Next()
	}, controller.refreshManaged(generator))
	status, body := postSourceManagement(t, app, "/refresh/private-a", "{}")
	assertRefreshMetadata(t, status, body)
}

type bareSnapshotGenerator struct{}

func (bareSnapshotGenerator) Generate(context.Context, string, string) (string, error) {
	return "", errors.New("snapshot path should be used")
}

func (bareSnapshotGenerator) Refresh(context.Context, string, string) (feedservice.Representation, error) {
	return feedservice.Representation{}, nil
}

func TestManagedRefreshUsesCurrentTimeForUncachedSnapshot(t *testing.T) {
	_, controller, _ := accessApp(t)
	app := fiber.New()
	app.Post("/refresh/:id", func(c fiber.Ctx) error {
		c.Locals(subjectLocal, "alice")
		return c.Next()
	}, controller.refreshManaged(bareSnapshotGenerator{}))
	status, body := postSourceManagement(t, app, "/refresh/private-a", "{}")
	assertRefreshMetadata(t, status, body)
}

func assertRefreshMetadata(t *testing.T, status int, body string) {
	t.Helper()
	var response struct {
		FetchedAt time.Time `json:"fetched_at"`
		Stale     bool      `json:"stale"`
	}
	if status != http.StatusOK || json.Unmarshal([]byte(body), &response) != nil || response.FetchedAt.IsZero() || response.Stale {
		t.Fatalf("refresh = %d %s", status, body)
	}
}
