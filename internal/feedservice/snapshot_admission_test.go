package feedservice

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/soulteary/RSS-Can/internal/access"
	"github.com/soulteary/RSS-Can/internal/define"
)

func TestSnapshotPreparationRejectsPerOwnerAndGlobalOverloads(t *testing.T) {
	for _, tc := range []struct {
		name               string
		ownerQueue, queued int
		stage              Stage
		cause              error
	}{
		{"global capacity", 2, 0, Admission, ErrOverloaded},
		{"owner capacity", 0, 2, RateLimited, ErrRateLimited},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, f := newSnapshotFixture(t, SnapshotOptions{})
			s.prepare = newFairAdmission(1, tc.queued, 1, tc.ownerQueue)
			release, err := s.prepare.acquire(t.Context(), "reader")
			if err != nil {
				t.Fatal(err)
			}
			defer release()
			ctx := access.WithScope(t.Context(), "reader\x00feed", 1)
			got, err := s.Representation(ctx, "feed", "rss")
			var failure *Error
			if !errors.As(err, &failure) || failure.Stage != tc.stage || !errors.Is(err, tc.cause) || got.Body != "" || f.calls.Load() != 0 {
				t.Fatalf("overloaded snapshot = %+v, %v (calls %d)", got, err, f.calls.Load())
			}
			release()
			if got := snapshotGet(t, s, ctx, "feed"); !strings.Contains(got.Body, "first") {
				t.Fatalf("snapshot never recovered after admission release: %+v", got)
			}
		})
	}
}

func TestSnapshotRuleTTLExpiresBeforeDefaultAndRetainsFailedRefresh(t *testing.T) {
	s, f := newSnapshotFixture(t, SnapshotOptions{TTL: time.Minute, RetryInterval: time.Minute})
	f.config.Expire = 1
	first := snapshotGet(t, s, t.Context(), "feed")
	f.advance(2 * time.Second)
	f.setFetch(func(context.Context) define.BodyParsed {
		return define.BodyParsed{Code: define.ERROR_CODE_NETWORK, Status: "upstream not ready"}
	})
	for range 2 {
		got, err := s.Representation(t.Context(), "feed", "rss")
		var failure *Error
		if !errors.As(err, &failure) || failure.Stage != Fetch || !strings.Contains(err.Error(), "upstream not ready") || got.Body != "" {
			t.Fatalf("expired snapshot = %+v, %v", got, err)
		}
	}
	if calls := f.calls.Load(); calls != 2 {
		t.Fatalf("failed refresh retried before backoff: %d calls", calls)
	}
	f.advance(2 * time.Minute)
	f.setFetch(nil)
	got := snapshotGet(t, s, t.Context(), "feed")
	if got.Body != first.Body || !got.ChangedAt.Equal(first.ChangedAt) || !got.FetchedAt.After(first.FetchedAt) {
		t.Fatalf("snapshot lost metadata after retry: %+v, initial %+v", got, first)
	}
}
