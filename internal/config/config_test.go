package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestAdmUserDataDir(t *testing.T) {
	base := t.TempDir()
	t.Setenv("LOCALAPPDATA", base)
	got, err := admUserDataDir()
	if err != nil {
		t.Fatalf("admUserDataDir: %v", err)
	}
	want := filepath.Join(base, ProductName)
	if got != want {
		t.Fatalf("admUserDataDir()=%q want %q", got, want)
	}
	if st, err := os.Stat(got); err != nil || !st.IsDir() {
		t.Fatalf("admUserDataDir() did not create directory: %v", err)
	}
}

func TestPickWindowsRoot(t *testing.T) {
	base := t.TempDir()
	t.Setenv("LOCALAPPDATA", base)
	exe := filepath.Join(base, "Program Files", "ADM-Go")

	got, err := pickWindowsRoot(exe, true)
	if err != nil || got != exe {
		t.Fatalf("pickWindowsRoot(writable)=%q, %v; want %q", got, err, exe)
	}

	got, err = pickWindowsRoot(exe, false)
	if err != nil {
		t.Fatalf("pickWindowsRoot(read-only): %v", err)
	}
	if want := filepath.Join(base, ProductName); got != want {
		t.Fatalf("pickWindowsRoot(read-only)=%q want %q", got, want)
	}
}
