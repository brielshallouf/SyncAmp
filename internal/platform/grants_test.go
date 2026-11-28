package platform

import (
	"os"
	"path/filepath"
	"testing"
)

func TestAccountNamesAreValidatedBeforeAnyToolSeesThem(t *testing.T) {
	good := []string{"alice", `DOMAIN\alice`, "alice@example.com", "Alice Smith", "svc_backup-01", `WORKGROUP\runneradmin`}
	bad := []string{"", "-rf", "--help", "a;b", "a|b", "a&b", "a`b", "$(x)", "a\nb", `a"b`, "../x", "a/b", string(make([]byte, 200))}
	for _, g := range good {
		if !validAccount(g) {
			t.Errorf("%q should be accepted", g)
		}
	}
	for _, b := range bad {
		if validAccount(b) {
			t.Errorf("%q must be rejected (it is passed to icacls/setfacl)", b)
		}
	}
}

func TestGrantsFileIsParsedDefensively(t *testing.T) {
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, grantsFile), []byte("alice\n\n  bob  \n--evil\n$(rm -rf /)\nWORK\\carol\n"), 0o600)
	got := Grants(dir)
	want := []string{"alice", "bob", `WORK\carol`}
	if len(got) != len(want) {
		t.Fatalf("got %v want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("got %v want %v", got, want)
		}
	}
	if len(Grants(t.TempDir())) != 0 {
		t.Error("no file means no grants")
	}
	if err := AddGrant(dir, "--bad"); err == nil {
		t.Error("an invalid account name must be refused")
	}
}
