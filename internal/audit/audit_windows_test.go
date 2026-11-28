//go:build windows

package audit

import (
	"strings"
	"testing"

	"github.com/brielshallouf/syncamp/internal/config"
)

func TestWindowsNotesWatchedUserProfileFolder(t *testing.T) {
	cfg := config.Default()
	cfg.ClientPath = `C:\Windows\System32\cmd.exe`
	cfg.ProfileDirs = []string{`C:\Users\alice\.syncrify`}
	var note string
	for _, f := range Check(`C:\ProgramData\SyncAmp\config.json`, cfg) {
		if strings.Contains(f.Msg, "folder inside a user profile") {
			note = f.Level + ": " + f.Msg
		}
	}
	if !strings.HasPrefix(note, Info) || !strings.Contains(note, "syncamp unwatch") {
		t.Errorf("want an INFO note telling the user how to stop watching it, got %q", note)
	}
	cfg.ProfileDirs = []string{`D:\SharedProfiles`}
	for _, f := range Check(`C:\ProgramData\SyncAmp\config.json`, cfg) {
		if strings.Contains(f.Msg, "folder inside a user profile") {
			t.Error("a folder outside any user profile must not trigger the note")
		}
	}
}
