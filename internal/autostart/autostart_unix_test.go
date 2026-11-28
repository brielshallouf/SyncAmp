//go:build !windows

package autostart

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEnableWritesALoginEntryAndDisableRemovesIt(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	cfg, err := os.UserConfigDir()
	if err != nil {
		t.Skip(err)
	}
	entry := filepath.Join(cfg, "autostart", "syncamp-app.desktop")

	if err := Enable("/opt/SyncAmp/syncamp-app"); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(entry)
	if err != nil {
		t.Fatal(err)
	}
	got := string(b)
	if !strings.Contains(got, `Exec="/opt/SyncAmp/syncamp-app"`) || !strings.Contains(got, "Type=Application") || strings.Contains(got, " tray") {
		t.Errorf("unexpected desktop entry:\n%s", got)
	}
	if err := Disable(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(entry); !os.IsNotExist(err) {
		t.Error("Disable must remove the entry")
	}
	if err := Disable(); err != nil {
		t.Errorf("disabling twice must be harmless: %v", err)
	}
}
