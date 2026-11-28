package main

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
)

// These tests build the real program and run it the way an administrator on a headless server would:
// through its command line, checking text and exit codes (scripts and monitoring depend on them).

var (
	buildOnce sync.Once
	binPath   string
	buildErr  error
)

func builtBinary(t *testing.T) string {
	t.Helper()
	buildOnce.Do(func() {
		dir, err := os.MkdirTemp("", "syncamp-cli-test")
		if err != nil {
			buildErr = err
			return
		}
		binPath = filepath.Join(dir, "syncamp")
		if runtime.GOOS == "windows" {
			binPath += ".exe"
		}
		out, err := exec.Command("go", "build", "-o", binPath, ".").CombinedOutput()
		if err != nil {
			buildErr = &buildFailure{string(out)}
		}
	})
	if buildErr != nil {
		t.Fatalf("could not build the program: %v", buildErr)
	}
	return binPath
}

type buildFailure struct{ out string }

func (b *buildFailure) Error() string { return b.out }

// cli executes the program against its own config and returns stdout, stderr and the exit code.
func cli(t *testing.T, cfg string, args ...string) (string, string, int) {
	t.Helper()
	cmd := exec.Command(builtBinary(t), append([]string{"-config", cfg}, args...)...)
	var so, se bytes.Buffer
	cmd.Stdout, cmd.Stderr = &so, &se
	err := cmd.Run()
	code := 0
	if ee, ok := err.(*exec.ExitError); ok {
		code = ee.ExitCode()
	} else if err != nil {
		t.Fatal(err)
	}
	return so.String(), se.String(), code
}

func newCfg(t *testing.T) string { return filepath.Join(t.TempDir(), "SyncAmp", "config.json") }

func TestUsageAndExitCodes(t *testing.T) {
	cfg := newCfg(t)
	if out, _, code := cli(t, cfg, "version"); code != 0 || strings.TrimSpace(out) == "" {
		t.Errorf("version: %d %q", code, out)
	}
	if _, se, code := cli(t, cfg); code != 2 || !strings.Contains(se, "Usage") {
		t.Errorf("no command must print usage and exit 2: %d %q", code, se)
	}
	if _, _, code := cli(t, cfg, "frobnicate"); code != 2 {
		t.Errorf("unknown command must exit 2, got %d", code)
	}
}

func TestInitValidateAndShow(t *testing.T) {
	cfg := newCfg(t)
	if _, _, code := cli(t, cfg, "init"); code != 0 {
		t.Fatal("init failed")
	}
	if _, se, code := cli(t, cfg, "init"); code != 1 || !strings.Contains(se, "already exists") {
		t.Errorf("init must not overwrite: %d %q", code, se)
	}
	if out, _, code := cli(t, cfg, "config", "validate"); code != 0 || !strings.Contains(out, "valid") {
		t.Errorf("validate: %d %q", code, out)
	}
	out, _, code := cli(t, cfg, "config", "show")
	if code != 0 {
		t.Fatal("show failed")
	}
	var shown map[string]any
	if err := json.Unmarshal([]byte(out), &shown); err != nil {
		t.Fatalf("config show must print JSON: %v\n%s", err, out)
	}
	if shown["mode"] != "monitor" {
		t.Errorf("fresh config must default to monitor mode: %v", shown["mode"])
	}
}

func TestInvalidConfigIsReportedAndRefused(t *testing.T) {
	cfg := newCfg(t)
	_ = os.MkdirAll(filepath.Dir(cfg), 0o755)
	_ = os.WriteFile(cfg, []byte(`{"listenAddr":"0.0.0.0:5801"}`), 0o600)
	if _, se, code := cli(t, cfg, "config", "validate"); code != 1 || !strings.Contains(se, "loopback") {
		t.Errorf("a public listener must be rejected: %d %q", code, se)
	}
}

func TestSafeSettingsCanBeChangedButDangerousOnesCannot(t *testing.T) {
	cfg := newCfg(t)
	cli(t, cfg, "init")
	if _, _, code := cli(t, cfg, "config", "set", "mode", "scheduler"); code != 0 {
		t.Error("mode should be settable")
	}
	if out, _, _ := cli(t, cfg, "config", "show"); !strings.Contains(out, `"scheduler"`) {
		t.Errorf("mode change not saved:\n%s", out)
	}
	if _, se, code := cli(t, cfg, "config", "set", "mode", "bogus"); code != 1 || !strings.Contains(se, "mode must be") {
		t.Errorf("a bad mode must be refused: %d %q", code, se)
	}
	if _, _, code := cli(t, cfg, "config", "set", "webhook", "http://insecure.example/x"); code != 1 {
		t.Error("an http:// webhook must be refused")
	}
	// Security-sensitive options exist only in the file, never as command-line switches.
	for _, key := range []string{"allowInsecureClient", "allowInsecureWebhook", "scanAllUserHomes", "listenAddr", "profileDirs"} {
		if _, se, code := cli(t, cfg, "config", "set", key, "true"); code != 2 || !strings.Contains(se, "non-settable") {
			t.Errorf("%s must not be settable from the CLI: %d %q", key, code, se)
		}
	}
}

func TestWatchAndUnwatchManageProfileFolders(t *testing.T) {
	cfg := newCfg(t)
	cli(t, cfg, "init")
	dir := filepath.Join(t.TempDir(), "profiles")
	if _, _, code := cli(t, cfg, "watch", "relative/path"); code != 2 {
		t.Error("a relative folder must be refused")
	}
	if out, _, code := cli(t, cfg, "watch", dir); code != 0 || !strings.Contains(out, "can run scripts") {
		t.Errorf("watch must work and warn that profiles can run scripts: %d %q", code, out)
	}
	cli(t, cfg, "watch", dir) // twice is harmless
	if got := watched(t, cfg); len(got) != 1 || got[0] != dir {
		t.Errorf("the folder should be listed exactly once, got %v", got)
	}
	if _, _, code := cli(t, cfg, "unwatch", dir); code != 0 {
		t.Error("unwatch failed")
	}
	if got := watched(t, cfg); len(got) != 0 {
		t.Errorf("the folder should be gone, got %v", got)
	}
}

// watched returns the profileDirs that `config show` reports.
func watched(t *testing.T, cfg string) []string {
	t.Helper()
	out, _, code := cli(t, cfg, "config", "show")
	if code != 0 {
		t.Fatal("config show failed")
	}
	var shown struct{ ProfileDirs []string }
	if err := json.Unmarshal([]byte(out), &shown); err != nil {
		t.Fatalf("config show must print JSON: %v", err)
	}
	return shown.ProfileDirs
}

func TestOverdueWindowIsValidated(t *testing.T) {
	cfg := newCfg(t)
	cli(t, cfg, "init")
	if _, _, code := cli(t, cfg, "profile", "stale", "Docs", "26h"); code != 0 {
		t.Error("26h should be accepted")
	}
	if out, _, _ := cli(t, cfg, "config", "show"); !strings.Contains(out, `"staleAfter": "26h"`) {
		t.Errorf("not saved:\n%s", out)
	}
	if _, se, code := cli(t, cfg, "profile", "stale", "Docs", "5m"); code != 1 || !strings.Contains(se, "1h") {
		t.Errorf("a window under an hour must be refused: %d %q", code, se)
	}
	if _, _, code := cli(t, cfg, "profile", "stale", "Docs", "auto"); code != 0 {
		t.Error("auto should reset it")
	}
}

func TestDoctorReportsAndUsesExitCodes(t *testing.T) {
	cfg := newCfg(t)
	cli(t, cfg, "init")
	// No Syncrify client configured/found: that is a FAIL, so exit 2.
	out, _, code := cli(t, cfg, "doctor", "-json")
	var fs []struct{ Level, Msg string }
	if err := json.Unmarshal([]byte(out), &fs); err != nil {
		t.Fatalf("doctor -json must print JSON: %v\n%s", err, out)
	}
	if code != 2 {
		t.Errorf("with no client, doctor must exit 2, got %d", code)
	}
	found := false
	for _, f := range fs {
		found = found || (f.Level == "FAIL" && strings.Contains(f.Msg, "client"))
	}
	if !found {
		t.Errorf("expected a FAIL about the client: %+v", fs)
	}
}

func TestOnlineCommandsFailCleanlyWhenTheServiceIsNotRunning(t *testing.T) {
	cfg := newCfg(t)
	cli(t, cfg, "init")
	// status is for monitoring: unreachable must be exit 2, never a crash or a hang.
	if _, se, code := cli(t, cfg, "status"); code != 2 || se == "" {
		t.Errorf("status without a service: %d %q", code, se)
	}
	if _, _, code := cli(t, cfg, "backup", "Docs"); code == 0 {
		t.Error("backup without a service must not claim success")
	}
}
