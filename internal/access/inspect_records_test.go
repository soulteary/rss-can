package access

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestInspectStoreLeavesBoundIssuerAndDataUnchanged(t *testing.T) {
	store := testStore(t)
	const previous = "https://directory.example.org"
	if err := store.BindIssuer(previous); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(store.path)
	if err != nil {
		t.Fatal(err)
	}
	if err := Inspect(store.path, previous); err != nil {
		t.Fatalf("inspection acquired the writer lock: %v", err)
	}
	if err := Inspect(store.path, "https://new-directory.example.org"); !errors.Is(err, ErrInvalid) {
		t.Fatalf("inspection with changed issuer = %v", err)
	}
	after, err := os.ReadFile(store.path)
	if err != nil || string(after) != string(before) {
		t.Fatalf("inspection changed access file: %v", err)
	}
}

func TestInspectRejectsInvalidStoredDataWithoutCreatingFiles(t *testing.T) {
	store := testStore(t)
	dir := filepath.Dir(store.path)
	missing := filepath.Join(dir, "future.json")
	if err := Inspect(missing, "https://directory.example.org"); err != nil {
		t.Fatalf("missing store rejected: %v", err)
	}
	for _, path := range []string{missing, missing + ".lock"} {
		if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("inspection wrote %s, stat = %v", path, err)
		}
	}
	const empty = `{"version":1,"principals":{},"sources":{},"grants":{}}`
	for _, tc := range []struct {
		input   string
		invalid bool
	}{
		{empty, false},
		{empty + " {}", true},
		{`{"version":0,"principals":{},"sources":{},"grants":{}}`, true},
		{`{"version":1,"principals":{},`, true},
	} {
		if err := os.WriteFile(missing, []byte(tc.input), 0600); err != nil {
			t.Fatal(err)
		}
		if err := Inspect(missing, ""); (err != nil) != tc.invalid {
			t.Fatalf("inspect %q = %v", tc.input, err)
		}
	}
}
