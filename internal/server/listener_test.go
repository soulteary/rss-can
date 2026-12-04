package server

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"testing"
	"time"

	"github.com/gofiber/fiber/v3"
)

func TestServeCancellationStopsTheListener(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	app := fiber.New()
	app.Get("/ping", func(c fiber.Ctx) error { return c.SendString("pong") })
	addr := make(chan string, 1)
	app.Hooks().OnListen(func(a fiber.ListenData) error {
		addr <- net.JoinHostPort(a.Host, a.Port)
		return nil
	})
	done := make(chan error, 1)
	go func() { done <- Serve(ctx, app, Options{Host: "127.0.0.1", Timeout: time.Second}) }()
	select {
	case listening := <-addr:
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+listening+"/ping", nil)
		if err != nil {
			t.Fatal(err)
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(res.Body)
		_ = res.Body.Close()
		if err != nil || res.StatusCode != http.StatusOK || string(body) != "pong" {
			t.Fatalf("unexpected listener response: %d %q %v", res.StatusCode, body, err)
		}
	case err := <-done:
		t.Fatalf("listener left early: %v", err)
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("listener did not shut down")
	}
}

func TestServeWithCanceledContextDoesNotListen(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := Serve(ctx, fiber.New(), Options{}); !errors.Is(err, context.Canceled) {
		t.Fatalf("want canceled error, got %v", err)
	}
}
