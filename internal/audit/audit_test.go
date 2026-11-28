package audit

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/brielshallouf/syncamp/internal/config"
)

// realClient returns an absolute path to an executable that exists on every OS.
func realClient(t *testing.T) string {
	if runtime.GOOS == "windows" {
		return os.Getenv("ComSpec")
	}
	p := filepath.Join(t.TempDir(), "client.sh")
	_ = os.WriteFile(p, []byte("#!/bin/sh\n"), 0o755)
	return p
}

func levels(fs []Finding, msgPart string) []string {
	var out []string
	for _, f := range fs {
		if strings.Contains(f.Msg, msgPart) {
			out = append(out, f.Level)
		}
	}
	return out
}

func check(t *testing.T, mut func(*config.Config)) []Finding {
	cfg := config.Default()
	cfg.ClientPath = realClient(t)
	if mut != nil {
		mut(&cfg)
	}
	return Check(filepath.Join(t.TempDir(), "config.json"), cfg)
}

func TestDefaultConfigHasNoFailures(t *testing.T) {
	for _, f := range check(t, nil) {
		if f.Level == Fail {
			t.Errorf("a default config must not FAIL: %s", f.Msg)
		}
	}
}

func TestFindingsForRiskySettings(t *testing.T) {
	cases := []struct {
		name  string
		mut   func(*config.Config)
		match string
		want  string
	}{
		{"client missing", func(c *config.Config) { c.ClientPath = "" }, "client not found", Fail},
		{"non-loopback API", func(c *config.Config) { c.ListenAddr = "0.0.0.0:5801" }, "config invalid", Fail},
		{"plain-http server", func(c *config.Config) { c.Server.URL = "http://backup.example.com:5800" }, "plain http", Warn},
		{"scheduler mode", func(c *config.Config) { c.Mode = "scheduler" }, "scheduler mode", Warn},
		{"no failure patterns", func(c *config.Config) { c.FailurePatterns = nil }, "failurePatterns", Warn},
		{"no webhook", nil, "no webhook", Info},
		{"monitor mode explained", nil, "monitor mode", Info},
	}
	for _, c := range cases {
		got := levels(check(t, c.mut), c.match)
		if len(got) == 0 || got[0] != c.want {
			t.Errorf("%s: want a %s finding about %q, got %v", c.name, c.want, c.match, got)
		}
	}
}

func TestLoopbackHttpServerIsNotWarnedAbout(t *testing.T) {
	if got := levels(check(t, func(c *config.Config) { c.Server.URL = "http://127.0.0.1:5800" }), "plain http"); len(got) != 0 {
		t.Errorf("loopback http is fine: %v", got)
	}
	if got := levels(check(t, func(c *config.Config) { c.Server.URL = "https://backup.example.com" }), "plain http"); len(got) != 0 {
		t.Errorf("https is fine: %v", got)
	}
}
