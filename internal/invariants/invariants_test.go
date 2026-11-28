package invariants

import (
	"bytes"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/brielshallouf/syncamp/internal/config"
)

func root(t *testing.T) string {
	t.Helper()
	r, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// sources returns repo-relative paths of files with one of the extensions, skipping tests and tooling dirs.
func sources(t *testing.T, exts ...string) map[string]string {
	t.Helper()
	r := root(t)
	out := map[string]string{}
	_ = filepath.WalkDir(r, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		rel, _ := filepath.Rel(r, p)
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			if rel == ".git" || rel == "dist" || strings.HasPrefix(rel, "macos/.build") || rel == "node_modules" {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasSuffix(rel, "_test.go") {
			return nil
		}
		for _, e := range exts {
			if strings.HasSuffix(rel, e) {
				b, _ := os.ReadFile(p)
				out[rel] = string(b)
			}
		}
		return nil
	})
	if len(out) == 0 {
		t.Fatalf("found no %v files: is the test running from internal/invariants?", exts)
	}
	return out
}

// RULE: the background service must stay free of GUI code. It runs as SYSTEM/root; the window and
// tray libraries belong only in the unprivileged app.
func TestServiceBinaryLinksNoGUILibraries(t *testing.T) {
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("go tool not available")
	}
	banned := []string{"fyne.io/systray", "github.com/jchv/go-webview2", "github.com/godbus/dbus"}
	for _, goos := range []string{"windows", "linux", "darwin"} {
		cmd := exec.Command("go", "list", "-deps", "-f", "{{.ImportPath}}", "./cmd/syncamp")
		cmd.Dir = root(t)
		cmd.Env = append(os.Environ(), "GOOS="+goos, "CGO_ENABLED=0")
		var out, errb bytes.Buffer
		cmd.Stdout, cmd.Stderr = &out, &errb
		if err := cmd.Run(); err != nil {
			t.Fatalf("go list (%s): %v\n%s", goos, err, errb.String())
		}
		for _, dep := range strings.Fields(out.String()) {
			for _, b := range banned {
				if strings.HasPrefix(dep, b) {
					t.Errorf("cmd/syncamp (%s) depends on %s: GUI code must stay in cmd/syncamp-app", goos, dep)
				}
			}
		}
	}
}

// RULE: the app has its own window. Nothing may hand the user off to a browser or open a URL.
func TestNothingLaunchesABrowser(t *testing.T) {
	banned := []string{"xdg-open", "rundll32", "url.dll", "FileProtocolHandler", "OpenBrowser", "OpenPanel", "msedge", "--app=", "NSWorkspace.shared.open", "ShellExecute"}
	for rel, src := range sources(t, ".go", ".swift", ".js") {
		for _, b := range banned {
			if strings.Contains(src, b) {
				t.Errorf("%s mentions %q: SyncAmp must not open a browser or URL (the app has its own window)", rel, b)
			}
		}
	}
}

// RULE: only a short, known list of programs may be started. A new shell-out is a new risk and must be a conscious decision.
func TestOnlyApprovedProgramsAreExecuted(t *testing.T) {
	literal := map[string]bool{"icacls": true, "taskkill": true, "reg": true}
	// Non-literal commands are allowed only here: the Syncrify client, and setfacl found with LookPath.
	variable := map[string]bool{"internal/runner/runner.go": true, "internal/platform/perms_unix.go": true}
	re := regexp.MustCompile(`exec\.Command(?:Context)?\(\s*(?:ctx,\s*)?([^,)]+)`)
	for rel, src := range sources(t, ".go") {
		for _, m := range re.FindAllStringSubmatch(src, -1) {
			arg := strings.TrimSpace(m[1])
			if strings.HasPrefix(arg, `"`) {
				if name, _ := strconv.Unquote(arg); !literal[name] {
					t.Errorf("%s runs %q: not on the approved list (icacls, taskkill, reg)", rel, name)
				}
			} else if !variable[rel] {
				t.Errorf("%s runs a program chosen at run time (%s): only the runner (the Syncrify client) may do that", rel, arg)
			}
		}
	}
}

// RULE: SyncAmp is a CLIENT-side companion. Its one call to the Syncrify server is the anonymous
// build-number probe. Server administration is out of scope.
func TestOnlyTheBuildNumberProbeTalksToTheSyncrifyServer(t *testing.T) {
	ops := regexp.MustCompile(`"operation":\s*\{\s*"(\w+)"`)
	for rel, src := range sources(t, ".go") {
		found := ops.FindAllStringSubmatch(src, -1)
		if rel == "internal/monitor/monitor.go" {
			if len(found) != 1 || found[0][1] != "gbn" {
				t.Errorf("monitor.go must call exactly one server operation, gbn (build number); found %v", found)
			}
			continue
		}
		if len(found) > 0 || strings.Contains(src, "operation=") && !strings.HasPrefix(rel, "internal/api/") {
			t.Errorf("%s talks to the Syncrify server's operations: server administration is out of scope", rel)
		}
	}
}

// RULE: defaults are the safe ones. Anything riskier is an explicit opt-in.
func TestDefaultsAreSafe(t *testing.T) {
	c := config.Default()
	if c.Mode != "monitor" {
		t.Errorf("default mode must be monitor (the Syncrify client schedules itself; double-running backups is harmful), got %q", c.Mode)
	}
	if !strings.HasPrefix(c.ListenAddr, "127.0.0.1:") {
		t.Errorf("the API must listen on loopback by default, got %q", c.ListenAddr)
	}
	if c.ScanAllUserHomes || c.AllowInsecureWebhook || c.AllowInsecureClient || c.LogWatch || c.Webhook != "" {
		t.Errorf("risky options must default to off: %+v", c)
	}
	if err := c.Validate(); err != nil {
		t.Errorf("the default config must be valid: %v", err)
	}
	for _, key := range []string{"allowInsecureClient", "allowInsecureWebhook", "scanAllUserHomes", "listenAddr"} {
		c2 := config.Default()
		switch key {
		case "listenAddr":
			c2.ListenAddr = "0.0.0.0:5801"
		case "allowInsecureClient":
			c2.ClientPath = "relative"
		default:
			continue
		}
		if c2.Validate() == nil {
			t.Errorf("an unsafe %s must fail validation", key)
		}
	}
}

// RULE: every GitHub Action is pinned to a full commit SHA (a tag can be moved; a SHA cannot).
func TestWorkflowActionsArePinnedToCommits(t *testing.T) {
	pin := regexp.MustCompile(`@[0-9a-f]{40}\b`)
	n := 0
	for rel, src := range sources(t, ".yml") {
		if !strings.HasPrefix(rel, ".github/workflows/") {
			continue
		}
		for i, line := range strings.Split(src, "\n") {
			l := strings.TrimSpace(line)
			if !strings.Contains(l, "uses:") || strings.Contains(l, "uses: ./") {
				continue
			}
			n++
			if !pin.MatchString(l) {
				t.Errorf("%s:%d %q is not pinned to a commit SHA (use owner/repo@<40 hex> # vN; Dependabot updates it)", rel, i+1, l)
			}
		}
	}
	if n == 0 {
		t.Error("found no workflow actions: did the layout change?")
	}
}

// RULE: modern toolchain only (the owner asked for nothing old).
func TestGoToolchainIsModern(t *testing.T) {
	b, _ := os.ReadFile(filepath.Join(root(t), "go.mod"))
	m := regexp.MustCompile(`(?m)^go 1\.(\d+)`).FindStringSubmatch(string(b))
	if m == nil {
		t.Fatal("no go directive in go.mod")
	}
	if minor, _ := strconv.Atoi(m[1]); minor < 27 {
		t.Errorf("go.mod says go 1.%d: the project targets Go 1.27+; do not downgrade", minor)
	}
}

// RULE: the UI never builds markup from data (profile names come from user-writable files).
func TestUIDoesNotBuildMarkupFromData(t *testing.T) {
	bad := regexp.MustCompile(`\.innerHTML|insertAdjacentHTML|document\.write|\beval\(|new Function\(|onclick=`)
	for rel, src := range sources(t, ".js", ".html") {
		if strings.HasPrefix(rel, "internal/webui/") || strings.HasPrefix(rel, "tools/") {
			if loc := bad.FindString(src); loc != "" {
				t.Errorf("%s uses %q: build the UI with textContent/createElement only", rel, loc)
			}
		}
	}
}

// RULE: nothing mentions the removed program names or the old two-download layout.
func TestNoStaleNames(t *testing.T) {
	stale := []string{"syncamp-tray", "SyncAmpTray", "Tray / menu-bar app", "Open dashboard"}
	for rel, src := range sources(t, ".go", ".md", ".yml", ".iss", ".ps1", ".sh", ".swift", ".js", ".html", "Makefile") {
		for _, s := range stale {
			if strings.Contains(src, s) {
				t.Errorf("%s still mentions %q (renamed/removed: the app is syncamp-app, one installer per OS)", rel, s)
			}
		}
	}
}

func sortedKeys(m map[string]bool) []string {
	var k []string
	for x := range m {
		k = append(k, x)
	}
	sort.Strings(k)
	return k
}

var _ = runtime.GOOS

// RULE (owner's decision, cost): nothing builds automatically. CI and the rolling build are manual
// (workflow_dispatch); a release is made only by a deliberate version-tag push. Do not add push,
// pull_request or schedule triggers.
func TestNoWorkflowRunsAutomatically(t *testing.T) {
	topKeys := regexp.MustCompile(`(?m)^  ([a-z_]+):`)
	seen := 0
	for rel, src := range sources(t, ".yml") {
		if !strings.HasPrefix(rel, ".github/workflows/") {
			continue
		}
		seen++
		i := strings.Index(src, "\non:\n")
		if i < 0 {
			t.Errorf("%s has no top-level on: block", rel)
			continue
		}
		block := src[i+len("\non:\n"):]
		if j := regexp.MustCompile(`(?m)^\S`).FindStringIndex(block); j != nil {
			block = block[:j[0]]
		}
		for _, m := range topKeys.FindAllStringSubmatch(block, -1) {
			trigger := m[1]
			switch {
			case trigger == "workflow_dispatch" || trigger == "workflow_call":
			case trigger == "push" && strings.HasSuffix(rel, "release.yml") && strings.Contains(block, "tags:") && !strings.Contains(block, "branches:"):
				// a version tag is pushed on purpose: that is the only automatic-looking trigger allowed
			default:
				t.Errorf("%s triggers on %q: builds must be manual (workflow_dispatch) or a deliberate release tag. Automatic builds were removed on the owner's instruction (cost)", rel, trigger)
			}
		}
	}
	if seen < 3 {
		t.Errorf("expected to inspect the workflow files, saw %d", seen)
	}
}
