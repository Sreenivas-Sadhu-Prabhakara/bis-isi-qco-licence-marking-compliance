package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/sreenivas-sadhu-prabhakara/bis-isi-qco-licence-marking-compliance/internal/bis"
)

func TestOpenStoreOnAMissingFileLeavesNothingBehind(t *testing.T) {
	path := filepath.Join(t.TempDir(), "register.json")
	store, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("opening the tool must not create the data file")
	}
	store.Read(func(r *bis.Register) {
		if len(r.Licences) != 0 || r.Params.AllConfirmed() {
			t.Error("a fresh store starts empty and unconfirmed")
		}
	})
}

// A data file that will not parse must stop the tool, never be replaced by an
// empty register: an owner who opened the tool and saw nothing would conclude
// they had nothing to do.
func TestOpenStoreRefusesAFileItCannotRead(t *testing.T) {
	path := filepath.Join(t.TempDir(), "register.json")
	if err := os.WriteFile(path, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenStore(path); err == nil {
		t.Fatal("a corrupt data file must be reported, not silently discarded")
	}
}

func TestOpenStoreAcceptsAnEmptyFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "register.json")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenStore(path); err != nil {
		t.Fatalf("a zero-length file is an empty register, not an error: %v", err)
	}
}

func TestWriteIsAtomicAndOwnerOnly(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "register.json")
	store, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}

	if err := store.Write(func(r *bis.Register) error {
		_, err := r.PutLicence(bis.Licence{
			Stage:     bis.StageGranted,
			CMLNumber: "CM/L-0000000",
			ValidUpTo: bis.MustParseDate("2029-01-01"),
		})
		return err
	}); err != nil {
		t.Fatal(err)
	}

	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	// The file holds somebody's licence numbers and factory details.
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Errorf("the data file is mode %o, want 600", perm)
	}

	// No temporary file is left behind.
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		names := []string{}
		for _, e := range entries {
			names = append(names, e.Name())
		}
		t.Errorf("the write left extra files behind: %v", names)
	}

	// It reloads.
	reopened, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	reopened.Read(func(r *bis.Register) {
		if len(r.Licences) != 1 || r.Licences[0].CMLNumber != "CM/L-0000000" {
			t.Fatalf("the register did not round-trip: %+v", r.Licences)
		}
	})
}

// A rejected edit must save nothing and change nothing.
func TestWriteSavesNothingWhenTheEditIsRejected(t *testing.T) {
	path := filepath.Join(t.TempDir(), "register.json")
	store, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	err = store.Write(func(r *bis.Register) error {
		_, err := r.PutLicence(bis.Licence{Stage: bis.StageGranted}) // nothing on it
		return err
	})
	if err == nil {
		t.Fatal("the edit should have been rejected")
	}
	if _, statErr := os.Stat(path); !os.IsNotExist(statErr) {
		t.Fatal("a rejected edit must not create the data file")
	}
}
