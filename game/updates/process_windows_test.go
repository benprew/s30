package updates

import (
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows"
)

func lockUpdateFile(t *testing.T, path string) func() {
	t.Helper()
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		t.Fatal(err)
	}
	handle, err := windows.CreateFile(name, windows.GENERIC_READ, windows.FILE_SHARE_READ,
		nil, windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		t.Fatal(err)
	}
	unlocked := false
	unlock := func() {
		if !unlocked {
			_ = windows.CloseHandle(handle)
			unlocked = true
		}
	}
	t.Cleanup(unlock)
	return unlock
}

func TestWindowsLockedGameRemainsInstalled(t *testing.T) {
	dir := t.TempDir()
	stage := filepath.Join(dir, ".s30-update-test")
	if err := os.Mkdir(stage, 0700); err != nil {
		t.Fatal(err)
	}
	target, payload := filepath.Join(dir, "game.exe"), filepath.Join(stage, "download")
	for path, data := range map[string]string{target: "old", payload: "new"} {
		if err := os.WriteFile(path, []byte(data), 0700); err != nil {
			t.Fatal(err)
		}
	}
	p := preparedDesktop(t, target, payload)
	unlock := lockUpdateFile(t, target)
	if restart, err := p.Install(); restart || err == nil {
		t.Fatal("replaced a locked game")
	}
	unlock()
	data, err := os.ReadFile(target)
	if err != nil || string(data) != "old" {
		t.Fatalf("installed file = %q, %v", data, err)
	}
}

func TestWindowsCleanupRetainsMarkerUntilGameExits(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, ".s30-update-completed")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"complete", "previous"} {
		if err := os.WriteFile(filepath.Join(dir, name), nil, 0700); err != nil {
			t.Fatal(err)
		}
	}
	unlock := lockUpdateFile(t, filepath.Join(dir, "previous"))
	cleanupDesktopUpdates(root, "game.exe")
	if _, err := os.Stat(filepath.Join(dir, "complete")); err != nil {
		t.Fatalf("completion marker was lost while the game was locked: %v", err)
	}
	unlock()
	cleanupDesktopUpdates(root, "game.exe")
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("completed update remains after the game exits: %v", err)
	}
}
