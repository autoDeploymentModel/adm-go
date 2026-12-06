package service

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestCompareVersion(t *testing.T) {
	if compareVersion("0.10.0", "0.9.9") <= 0 {
		t.Fatal("0.10.0 should be newer than 0.9.9")
	}
	if compareVersion("v0.8.7", "0.8.7") != 0 {
		t.Fatal("v prefix should be ignored")
	}
	if compareVersion("1.0", "1.0.1") >= 0 {
		t.Fatal("1.0 should be older than 1.0.1")
	}
}

func TestSlugifyProvider(t *testing.T) {
	cases := map[string]string{
		"DeepSeek Flash":  "deepseek-flash",
		"  My Provider!!": "my-provider",
		"":                "model",
	}
	for in, want := range cases {
		if got := slugifyProvider(in); got != want {
			t.Fatalf("slugifyProvider(%q)=%q want %q", in, got, want)
		}
	}
}

func TestDownloadWithResume(t *testing.T) {
	body := []byte("hello-adm-go")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "12")
		_, _ = w.Write(body)
	}))
	defer srv.Close()

	dir := t.TempDir()
	final := filepath.Join(dir, "file.bin")
	part := final + ".part"
	var last uint8
	svc := NewModelService()
	err := svc.downloadWithResume(srv.Client(), srv.URL, final, part, func(progress uint8, downloaded, total uint64) {
		last = progress
	})
	if err != nil {
		t.Fatalf("downloadWithResume: %v", err)
	}
	raw, err := os.ReadFile(final)
	if err != nil || string(raw) != string(body) {
		t.Fatalf("unexpected file: %q %v", raw, err)
	}
	if _, err := os.Stat(part); !os.IsNotExist(err) {
		t.Fatal("part file should be renamed")
	}
	if last != 100 {
		t.Fatalf("final progress = %d", last)
	}
}

func TestBridgeUnknownCommand(t *testing.T) {
	b := &BridgeService{}
	if _, err := b.Invoke("definitely_not_a_command", nil); err == nil {
		t.Fatal("expected unknown command error")
	}
}
