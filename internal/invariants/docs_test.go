package invariants

import (
	"archive/tar"
	"compress/gzip"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"testing"
)

// intendedRelease is the product decision, stated on its own: ONE download per system and nothing else.
// If you really mean to publish a different set, change this list AND the README download table together.
var intendedRelease = []string{"SHA256SUMS", "SyncAmp-Setup.exe", "SyncAmp-macos.zip", "syncamp-linux-amd64.tar.gz", "syncamp-linux-arm64.tar.gz"}

// publishedFiles is what tools/package-release.sh really publishes, read from the script itself so
// the docs are checked against the truth and not against a second copy of the list.
func publishedFiles(t *testing.T) map[string]bool {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(root(t), "tools", "package-release.sh"))
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	out := map[string]bool{"SHA256SUMS": true}
	for _, m := range regexp.MustCompile(`cp "\$IN/([^"]+)" "\$OUT/"`).FindAllStringSubmatch(s, -1) {
		out[m[1]] = true
	}
	for _, m := range regexp.MustCompile(`-czf "\$OUT/([^"]+)"`).FindAllStringSubmatch(s, -1) {
		out[m[1]] = true
	}
	if len(out) < 4 {
		t.Fatalf("could not read the published file names from package-release.sh: %v", out)
	}
	return out
}

func markdown(t *testing.T) map[string]string {
	t.Helper()
	all := sources(t, ".md")
	out := map[string]string{}
	for rel, s := range all {
		if !strings.HasPrefix(rel, "macos/.build") {
			out[rel] = s
		}
	}
	return out
}

// RULE: the published set is exactly the intended one (no raw tray/service programs next to the installer).
func TestPublishedSetIsTheIntendedOne(t *testing.T) {
	got := sortedKeys(publishedFiles(t))
	want := append([]string(nil), intendedRelease...)
	sort.Strings(want)
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("tools/package-release.sh publishes %v but the intended release is %v. One download per system: if this change is deliberate, update intendedRelease here and the README download table.", got, want)
	}
}

// RULE: a download link in the docs must point at a file the release really contains.
// (This is the exact mistake that left the repo front page linking to removed files.)
func TestDocsLinkOnlyToPublishedFiles(t *testing.T) {
	pub := publishedFiles(t)
	link := regexp.MustCompile(`releases/(?:download/[A-Za-z0-9._-]+|latest/download)/([^)\s"'` + "`" + `<]+)`)
	n := 0
	for rel, src := range markdown(t) {
		for _, m := range link.FindAllStringSubmatch(src, -1) {
			n++
			if !pub[m[1]] {
				t.Errorf("%s links to release file %q, which is not published (published: %v)", rel, m[1], sortedKeys(pub))
			}
		}
		// Plain-text mentions of the individual programs that are no longer published.
		for _, raw := range regexp.MustCompile(`syncamp-(?:windows|darwin)-[a-z0-9]+(?:\.exe)?|syncamp-app-(?:windows|linux)-[a-z0-9]+(?:\.exe)?`).FindAllString(src, -1) {
			t.Errorf("%s mentions %q: the release publishes one installer per OS, not the raw programs", rel, raw)
		}
		for _, m := range regexp.MustCompile(`syncamp-linux-(?:amd64|arm64)(\.tar\.gz)?`).FindAllStringSubmatch(src, -1) {
			if m[1] == "" {
				t.Errorf("%s mentions %q without .tar.gz: Linux is published as a tarball", rel, m[0])
			}
		}
	}
	if n < 4 {
		t.Errorf("expected the README to link to the published downloads, found only %d links", n)
	}
}

func slug(h string) string {
	h = strings.ToLower(strings.TrimSpace(h))
	h = strings.NewReplacer("`", "", "*", "").Replace(h)
	var b strings.Builder
	for _, r := range h {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '-', r == '_':
			b.WriteRune(r)
		case r == ' ':
			b.WriteRune('-')
		}
	}
	return b.String()
}

// RULE: links between the docs, and to their sections, must resolve.
func TestMarkdownRelativeLinksAndAnchorsResolve(t *testing.T) {
	r := root(t)
	docs := markdown(t)
	anchors := map[string]map[string]bool{}
	for rel, src := range docs {
		a := map[string]bool{}
		inFence := false
		for _, line := range strings.Split(src, "\n") {
			if strings.HasPrefix(line, "```") {
				inFence = !inFence
			}
			if m := regexp.MustCompile(`^#{1,6}\s+(.+)$`).FindStringSubmatch(line); m != nil && !inFence {
				a[slug(m[1])] = true
			}
		}
		anchors[rel] = a
	}
	link := regexp.MustCompile(`\]\((?:([^)#\s:]*)(#[^)\s]+)?)\)`)
	for rel, src := range docs {
		for _, m := range link.FindAllStringSubmatch(src, -1) {
			target := rel
			if m[1] != "" {
				target = filepath.ToSlash(filepath.Join(filepath.Dir(rel), m[1]))
				if _, err := os.Stat(filepath.Join(r, target)); err != nil {
					t.Errorf("%s links to %q, which does not exist", rel, m[1])
					continue
				}
			}
			if m[2] != "" && strings.HasSuffix(target, ".md") {
				if !anchors[target][m[2][1:]] {
					t.Errorf("%s links to %s%s, but that section does not exist", rel, filepath.Base(target), m[2])
				}
			}
		}
	}
}

// RULE: the packaging script publishes exactly the documented set, nothing more (no raw per-component exes).
func TestPackageScriptPublishesExactlyTheDocumentedFiles(t *testing.T) {
	bash, err := exec.LookPath("bash")
	if runtime.GOOS == "windows" || err != nil {
		t.Skip("needs bash (runs on the Linux CI job)")
	}
	in, out := t.TempDir(), filepath.Join(t.TempDir(), "publish")
	for _, n := range []string{"SyncAmp-Setup.exe", "SyncAmp-macos.zip", "syncamp-windows-amd64.exe", "syncamp-windows-arm64.exe",
		"syncamp-app-windows-amd64.exe", "syncamp-darwin-arm64", "syncamp-darwin-amd64", "syncamp-linux-amd64", "syncamp-linux-arm64",
		"syncamp-app-linux-amd64", "SHA256SUMS"} {
		_ = os.WriteFile(filepath.Join(in, n), []byte("x"), 0o644)
	}
	cmd := exec.Command(bash, filepath.Join(root(t), "tools", "package-release.sh"), in, out)
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("package-release.sh failed: %v\n%s", err, b)
	}
	ents, _ := os.ReadDir(out)
	var got []string
	for _, e := range ents {
		got = append(got, e.Name())
	}
	want := append([]string(nil), intendedRelease...)
	sort.Strings(got)
	sort.Strings(want)
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("published %v, documented %v", got, want)
	}
	sums, _ := os.ReadFile(filepath.Join(out, "SHA256SUMS"))
	if strings.Contains(string(sums), "SHA256SUMS") || strings.Count(string(sums), "\n") != len(want)-1 {
		t.Errorf("SHA256SUMS must list every other file once and not itself:\n%s", sums)
	}
	members := func(name string) string {
		f, err := os.Open(filepath.Join(out, name))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		gz, err := gzip.NewReader(f)
		if err != nil {
			t.Fatal(err)
		}
		tr := tar.NewReader(gz)
		var names []string
		for {
			h, err := tr.Next()
			if err == io.EOF {
				break
			}
			if err != nil {
				t.Fatal(err)
			}
			names = append(names, h.Name)
		}
		sort.Strings(names)
		return strings.Join(names, ",")
	}
	if m := members("syncamp-linux-amd64.tar.gz"); m != "syncamp,syncamp-app" {
		t.Errorf("amd64 tarball should hold syncamp + syncamp-app, got %s", m)
	}
	if m := members("syncamp-linux-arm64.tar.gz"); m != "syncamp" {
		t.Errorf("arm64 tarball should hold syncamp only, got %s", m)
	}
}
