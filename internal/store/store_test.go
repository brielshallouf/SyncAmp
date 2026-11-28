package store

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func run(p, status string, ago time.Duration) Run {
	t := time.Now().Add(-ago)
	return Run{Profile: p, Start: t, End: t, Status: status, Trigger: "manual"}
}

func TestPersistsAndReloads(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "history.json")
	s, err := Open(path, 100)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Add(run("Docs", "success", time.Hour)); err != nil {
		t.Fatal(err)
	}
	again, err := Open(path, 100)
	if err != nil || len(again.All()) != 1 || again.All()[0].Profile != "Docs" {
		t.Fatalf("history must survive a restart: %v %+v", err, again.All())
	}
	if runtime.GOOS != "windows" {
		if st, _ := os.Stat(path); st.Mode().Perm()&0o077 != 0 {
			t.Errorf("history can contain client output: file mode %v is too open", st.Mode().Perm())
		}
	}
}

func TestIsCappedKeepingTheNewest(t *testing.T) {
	s, _ := Open(filepath.Join(t.TempDir(), "h.json"), 3)
	for i, p := range []string{"a", "b", "c", "d", "e"} {
		_ = s.Add(run(p, "success", time.Duration(10-i)*time.Hour))
	}
	all := s.All()
	if len(all) != 3 || all[0].Profile != "c" || all[2].Profile != "e" {
		t.Errorf("want the 3 newest (c,d,e), got %+v", all)
	}
}

// A damaged history file must never stop backups from being supervised.
func TestCorruptHistoryIsSetAsideNotFatal(t *testing.T) {
	path := filepath.Join(t.TempDir(), "h.json")
	_ = os.WriteFile(path, []byte("{ this is not json"), 0o600)
	s, err := Open(path, 10)
	if err != nil || len(s.All()) != 0 {
		t.Fatalf("must start empty without error: %v %+v", err, s.All())
	}
	if _, err := os.Stat(path + ".corrupt"); err != nil {
		t.Error("the bad file should be kept for inspection as .corrupt")
	}
	if err := s.Add(run("Docs", "success", 0)); err != nil {
		t.Errorf("the store must be usable again: %v", err)
	}
}

func TestQueries(t *testing.T) {
	s, _ := Open(filepath.Join(t.TempDir(), "h.json"), 50)
	_ = s.Add(run("Docs", "success", 50*time.Hour))
	_ = s.Add(run("Docs", "failed", 2*time.Hour))
	w := run("Docs", "warning", time.Hour)
	w.Source = "key-1"
	_ = s.Add(w)
	_ = s.Add(run("Photos", "failed", time.Hour))

	if r, ok := s.Last("Docs"); !ok || r.Status != "warning" {
		t.Errorf("Last: %+v", r)
	}
	if r, ok := s.LastSuccess("Docs"); !ok || r.Status != "warning" {
		t.Errorf("a warning (success with errors) counts as completed: %+v", r)
	}
	if _, ok := s.LastSuccess("Photos"); ok {
		t.Error("only failures: there is no last success")
	}
	if _, ok := s.Last("Nobody"); ok {
		t.Error("unknown profile")
	}
	if !s.HasSource("key-1") || s.HasSource("key-2") {
		t.Error("HasSource")
	}
	if !s.Near("Docs", time.Now().Add(-time.Hour), 3*time.Minute) || s.Near("Docs", time.Now().Add(-20*time.Hour), 3*time.Minute) || s.Near("Nobody", time.Now(), time.Hour) {
		t.Error("Near")
	}
}
