package credentials

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func TestSaveLoad(t *testing.T) {
	path := filepath.Join(t.TempDir(), "navi", "credentials.json")
	f := Empty()
	f.Set(DefaultProfile, Profile{Server: "https://host:9443", Token: "navi_abc", SavedAt: time.Now()})
	if err := Save(path, f); err != nil {
		t.Fatal(err)
	}

	fi, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if perm := fi.Mode().Perm(); perm != 0o600 {
		t.Fatalf("credentials mode = %04o, want 0600", perm)
	}

	got, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	p, ok := got.Get(DefaultProfile)
	if !ok || p.Server != "https://host:9443" || p.Token != "navi_abc" {
		t.Fatalf("unexpected profile %+v (ok=%v)", p, ok)
	}
	if !got.Remove(DefaultProfile) {
		t.Fatal("Remove returned false")
	}
	if _, ok := got.Get(DefaultProfile); ok {
		t.Fatal("profile still present after Remove")
	}
}

func TestRejectLoosePermissions(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows ACL inspection is not implemented")
	}
	path := filepath.Join(t.TempDir(), "credentials.json")
	if err := Save(path, Empty()); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err == nil {
		t.Fatal("expected an error for 0644 credentials")
	}
}

func TestLoadOrEmpty(t *testing.T) {
	f, err := LoadOrEmpty(filepath.Join(t.TempDir(), "missing.json"))
	if err != nil {
		t.Fatal(err)
	}
	if f.Profiles == nil {
		t.Fatal("nil profiles map")
	}
	if _, err := Load(filepath.Join(t.TempDir(), "missing.json")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("Load missing file error = %v", err)
	}
}

func TestMask(t *testing.T) {
	if got := Mask("navi_1234567890"); got != "navi_123…" {
		t.Fatalf("Mask = %q", got)
	}
	if got := Mask("short"); got != "****" {
		t.Fatalf("Mask short = %q", got)
	}
}
