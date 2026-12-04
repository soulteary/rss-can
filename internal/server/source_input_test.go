package server

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/soulteary/RSS-Can/internal/access"
	"github.com/soulteary/RSS-Can/internal/define"
	"github.com/soulteary/RSS-Can/internal/source"
)

func TestSourcePreviewErrorsHaveSpecificClientResponses(t *testing.T) {
	for _, tc := range []struct {
		name, code string
		err        error
		status     int
	}{
		{"source quota", "SOURCE_LIMIT", access.ErrSourceLimit, 429},
		{"document budget", "SOURCE_COMPLEXITY", source.ErrDocumentBudget, 422},
		{"upstream failure", "SOURCE_INVALID", errors.New("private fixture detail"), 422},
		{"empty matching items", "RULE_NO_MATCH", nil, 422},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app, controller, _ := accessApp(t)
			controller.Preview = func(context.Context, source.Spec) ([]define.InfoItem, error) { return nil, tc.err }
			status, body := postSourceManagement(t, app, "/api/sources/preview", sourceBody("Preview"))
			if status != tc.status || !strings.Contains(body, tc.code) || strings.Contains(body, "private fixture detail") {
				t.Fatalf("preview error = %d, %s", status, body)
			}
		})
	}
	t.Run("unsupported selector", func(t *testing.T) {
		app, controller, _ := accessApp(t)
		controller.Preview = func(context.Context, source.Spec) ([]define.InfoItem, error) {
			t.Error("preview should not fetch an invalid selection")
			return nil, nil
		}
		body := strings.Replace(sourceBody("Preview"), `"article"`, `"section > article"`, 1)
		status, reply := postSourceManagement(t, app, "/api/sources/preview", body)
		if status != 400 || !strings.Contains(reply, "SIMPLE_SELECTOR_REQUIRED") {
			t.Fatalf("invalid selector response = %d, %s", status, reply)
		}
	})
}

func TestGrantCreationDefaultsAndInvalidInputs(t *testing.T) {
	for _, tc := range []struct {
		name, path, body string
		status           int
	}{
		{"default format", "private-a", `{}`, 201},
		{"malformed body", "private-a", `{`, 400},
		{"negative lifetime", "private-a", `{"days":-1}`, 400},
		{"unrecognized format", "private-a", `{"formats":["html"]}`, 400},
		{"absent source", "missing", `{}`, 404},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app, controller, _ := accessApp(t)
			status, body := postSourceManagement(t, app, "/api/sources/"+tc.path+"/grants", tc.body)
			if status != tc.status {
				t.Fatalf("grant create = %d %s, want %d", status, body, tc.status)
			}
			grants := controller.Store.Grants("alice")
			if tc.status == 201 {
				if len(grants) != 1 || len(grants[0].Formats) != 1 || grants[0].Formats[0] != "rss" {
					t.Fatalf("default grant = %+v", grants)
				}
			} else if len(grants) != 0 {
				t.Fatalf("invalid request persisted a grant: %+v", grants)
			}
		})
	}
}
