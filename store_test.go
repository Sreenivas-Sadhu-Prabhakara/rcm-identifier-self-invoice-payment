package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/sreenivas-sadhu-prabhakara/rcm-identifier-self-invoice-payment/internal/rcm"
)

func TestEmptyDataFileIsRefused(t *testing.T) {
	path := filepath.Join(t.TempDir(), "register.json")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenStore(path); err == nil {
		t.Fatal("a cut-off, empty data file opened as a new register")
	}
}

func TestFailedWriteChangesNothing(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "data")
	s, err := OpenStore(filepath.Join(dir, "register.json"))
	if err != nil {
		t.Fatal(err)
	}
	name := func() (n string) { s.Read(func(r *rcm.Book) { n = r.Profile.Name }); return }
	rename := func(to string, fail error) error {
		return s.Write(func(r *rcm.Book) error { r.Profile.Name = to; return fail })
	}
	if err := rename("Good", nil); err != nil {
		t.Fatal(err)
	}
	if err := rename("Rejected", errors.New("no")); err == nil || name() != "Good" {
		t.Fatalf("a rejected edit left %q in memory (err %v)", name(), err)
	}
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dir, nil, 0o600); err != nil { // the folder is now a file, so every save fails
		t.Fatal(err)
	}
	if err := rename("Unsaved", nil); err == nil || name() != "Good" {
		t.Fatalf("a failed save left %q in memory (err %v)", name(), err)
	}
}

func TestDamagedDataFileIsRefused(t *testing.T) {
	for name, body := range map[string]string{
		"cut off":      `{"profile":{"name":"x"},"entries":[{"id":"E1"`,
		"not json":     `hello`,
		"dangling ref": `{"entries":[{"id":"E1","kind":"voucher","voucher":{"purchaseId":"E5"}}]}`,
		"empty record": `{"entries":[{"id":"E1","kind":"purchase"}]}`,
	} {
		path := filepath.Join(t.TempDir(), "register.json")
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := OpenStore(path); err == nil {
			t.Errorf("%s: a damaged data file opened", name)
		}
	}
}
