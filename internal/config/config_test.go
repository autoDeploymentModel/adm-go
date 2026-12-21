package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadLegacySettingsReadOnly(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("ADM_GO_DATA_DIR", dir)
	// 无文件：返回默认且不落盘
	got, err := LoadSettings()
	if err != nil || got.Language != "" {
		t.Fatalf("LoadSettings empty: %+v %v", got, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "config.json")); err == nil {
		t.Fatal("LoadSettings must not create config.json")
	}
	raw := []byte(`{"language":"en","agent_default_provider":"local","agent_workdirs":[{"path":"/tmp/p","is_default":true}]}`)
	if err := os.WriteFile(filepath.Join(dir, "config.json"), raw, 0o644); err != nil {
		t.Fatal(err)
	}
	got, err = LoadSettings()
	if err != nil {
		t.Fatalf("LoadSettings legacy: %v", err)
	}
	if got.Language != "en" || got.AgentDefaultProvider != "local" || len(got.AgentWorkdirs) != 1 || got.AgentWorkdirs[0].Path != "/tmp/p" {
		t.Fatalf("unexpected legacy settings: %+v", got)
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
