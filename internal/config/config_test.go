package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSettingsRoundTrip(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("ADM_GO_DATA_DIR", dir)

	settings := DefaultSettings()
	settings.AgentDefaultProvider = "local"
	settings.AgentThinkingEnabled = false
	settings.AgentReasoningEffort = "high"
	settings.AgentWorkdirs = []WorkDirEntry{{Path: dir, IsDefault: true}}
	settings.AgentWorkdir = dir
	settings.AgentProjectMemorySync = nil
	settings.AgentLSPEnabled = nil

	if _, err := SaveSettings(settings); err != nil {
		t.Fatalf("SaveSettings: %v", err)
	}
	got, err := LoadSettings()
	if err != nil {
		t.Fatalf("LoadSettings: %v", err)
	}
	if got.AgentDefaultProvider != "local" || got.AgentThinkingEnabled || got.AgentReasoningEffort != "high" {
		t.Fatalf("unexpected settings: %+v", got)
	}
	if got.AgentProjectMemorySync != nil {
		t.Fatalf("agent_project_memory_sync should stay nil when unset")
	}
	if got.AgentLSPEnabled != nil {
		t.Fatalf("agent_lsp_enabled should stay nil when unset")
	}
	disabled := false
	settings.AgentLSPEnabled = &disabled
	if _, err := SaveSettings(settings); err != nil {
		t.Fatalf("SaveSettings(false): %v", err)
	}
	got, err = LoadSettings()
	if err != nil {
		t.Fatalf("LoadSettings(false): %v", err)
	}
	if got.AgentLSPEnabled == nil || *got.AgentLSPEnabled {
		t.Fatalf("agent_lsp_enabled=false should round-trip, got %v", got.AgentLSPEnabled)
	}
	if len(got.AgentWorkdirs) != 1 || got.AgentWorkdirs[0].Path != dir || !got.AgentWorkdirs[0].IsDefault {
		t.Fatalf("unexpected workdirs: %+v", got.AgentWorkdirs)
	}
}

func TestNormalizeVisionModel(t *testing.T) {
	cases := map[string]string{
		"":                        "admAgent/adm-models",
		"admAgent/admImage-model": "admAgent/adm-models",
		"  admAgent/adm-models  ": "admAgent/adm-models",
		"provider/model":          "provider/model",
	}
	for in, want := range cases {
		if got := NormalizeVisionModel(in); got != want {
			t.Fatalf("NormalizeVisionModel(%q)=%q want %q", in, got, want)
		}
	}
}

func TestWorkdirOperations(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("ADM_GO_DATA_DIR", dir)
	first := filepath.Join(dir, "a")
	second := filepath.Join(dir, "b")
	if err := os.MkdirAll(first, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(second, 0o755); err != nil {
		t.Fatal(err)
	}
	dirs, err := AddWorkdir(first)
	if err != nil || len(dirs) != 1 || !dirs[0].IsDefault {
		t.Fatalf("AddWorkdir first: %+v %v", dirs, err)
	}
	dirs, err = AddWorkdir(second)
	if err != nil || len(dirs) != 2 || dirs[1].IsDefault {
		t.Fatalf("AddWorkdir second: %+v %v", dirs, err)
	}
	dirs, err = SetDefaultWorkdir(second)
	if err != nil || !dirs[1].IsDefault || dirs[0].IsDefault {
		t.Fatalf("SetDefaultWorkdir: %+v %v", dirs, err)
	}
	removed, err := RemoveWorkdir(second)
	if err != nil || len(removed) != 1 || !removed[0].IsDefault {
		t.Fatalf("RemoveWorkdir: %+v %v", removed, err)
	}
}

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
