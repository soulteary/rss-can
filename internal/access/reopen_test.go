package access

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/soulteary/RSS-Can/internal/source"
)

func TestOpenRejectsInconsistentAccessRecords(t *testing.T) {
	newState := func() state {
		spec := managedSpec().Normalized()
		return state{
			Version:    1,
			Principals: map[string]Principal{"owner": {}, "reader": {}},
			Sources: map[string]Source{
				"feed": {ID: "feed", Owner: "owner", Readers: []string{"reader"}, Spec: &spec, Revision: 2, Previous: []source.Spec{spec}},
			},
			Grants: map[string]Grant{
				"grant": {ID: "grant", Source: "feed", Subject: "reader", Digest: strings.Repeat("ab", 32), Formats: []string{"rss"}, ExpiresAt: time.Now().Add(time.Hour)},
			},
		}
	}
	changeSource := func(change func(*Source)) func(*state) {
		return func(s *state) {
			value := s.Sources["feed"]
			change(&value)
			s.Sources["feed"] = value
		}
	}
	changeGrant := func(change func(*Grant)) func(*state) {
		return func(s *state) {
			value := s.Grants["grant"]
			change(&value)
			s.Grants["grant"] = value
		}
	}
	cases := map[string]func(*state){
		"unknown owner":     changeSource(func(v *Source) { v.Owner = "unknown" }),
		"unknown reader":    changeSource(func(v *Source) { v.Readers = []string{"unknown"} }),
		"blank reader":      changeSource(func(v *Source) { v.Readers = []string{""} }),
		"invalid principal": func(s *state) { s.Principals[""] = Principal{} },
		"missing revision":  changeSource(func(v *Source) { v.Revision = 0 }),
		"too many revisions": changeSource(func(v *Source) {
			v.Previous = make([]source.Spec, 6)
		}),
		"invalid history": changeSource(func(v *Source) { v.Previous = []source.Spec{{}} }),
		"unknown source":  changeGrant(func(v *Grant) { v.Source = "unknown" }),
		"unknown subject": changeGrant(func(v *Grant) { v.Subject = "unknown" }),
		"invalid digest":  changeGrant(func(v *Grant) { v.Digest = strings.Repeat("z", 64) }),
		"invalid label":   changeGrant(func(v *Grant) { v.Label = "first\nsecond" }),
	}
	write := func(t *testing.T, path string, value state) {
		t.Helper()
		body, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, body, 0600); err != nil {
			t.Fatal(err)
		}
	}
	for label, corrupt := range cases {
		t.Run(label, func(t *testing.T) {
			directory := t.TempDir()
			if err := os.Chmod(directory, 0700); err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(directory, "access.json")
			damaged := newState()
			corrupt(&damaged)
			write(t, path, damaged)
			store, err := Open(path)
			if store != nil {
				_ = store.Close()
			}
			if !errors.Is(err, ErrInvalid) {
				t.Fatalf("open damaged store = %v", err)
			}
			write(t, path, newState())
			store, err = Open(path)
			if err != nil {
				t.Fatalf("reopen repaired store: %v", err)
			}
			t.Cleanup(func() { _ = store.Close() })
			managed := store.ManagedSources()
			if len(managed) != 1 || managed[0].ID != "feed" || managed[0].Revision != 2 {
				t.Fatalf("managed sources = %+v", managed)
			}
		})
	}
}

func TestManagedSourceListingReturnsIndependentCopies(t *testing.T) {
	s := testStore(t)
	put(t, s, Source{ID: "static", Owner: "owner", Readers: []string{"reader"}})
	managed, err := s.CreateManaged("owner", managedSpec())
	if err != nil {
		t.Fatal(err)
	}
	spec := managedSpec().Normalized()
	spec.Name = "updated"
	if _, err := s.UpdateManaged("owner", managed.ID, spec, managed.Revision); err != nil {
		t.Fatal(err)
	}

	sources := s.ManagedSources()
	if len(sources) != 1 || sources[0].ID != managed.ID || sources[0].Spec.Name != spec.Name {
		t.Fatalf("managed sources = %+v", sources)
	}
	sources[0].Spec.Name = "local edit"
	sources[0].Previous[0].Name = "local history edit"

	if got, _ := s.Managed(managed.ID); got.Spec.Name != spec.Name || got.Previous[0].Name != managedSpec().Name {
		t.Fatalf("listing mutated persisted source: %+v", got)
	}

	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if len(s.ManagedSources()) != 0 {
		t.Fatal("closed store returned readable content")
	}
}

func TestGrantListingReturnsIndependentCopies(t *testing.T) {
	s := testStore(t)
	put(t, s, Source{ID: "feed", Owner: "owner"})
	grant, _, err := s.CreateGrant("owner", "feed", []string{"rss"}, time.Now().Add(time.Hour), "reader")
	if err != nil {
		t.Fatal(err)
	}

	grants := s.Grants("owner")
	if len(grants) != 1 || grants[0].ID != grant.ID || grants[0].Digest != "" {
		t.Fatalf("listed grants = %+v", grants)
	}
	grants[0].Formats[0] = "json"

	if got := s.Grants("owner"); len(got) != 1 || got[0].Formats[0] != "rss" {
		t.Fatalf("listing mutated persisted grant: %+v", got)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if len(s.Grants("owner")) != 0 {
		t.Fatal("closed store returned grants")
	}
}
