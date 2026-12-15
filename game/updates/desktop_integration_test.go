package updates

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func TestRunningGameReplacesItself(t *testing.T) {
	if dir := os.Getenv("S30_TEST_REPLACE_DIR"); dir != "" {
		target, err := executablePath()
		if err != nil || filepath.Dir(target) != dir {
			t.Fatalf("unexpected test executable: %s, %v", target, err)
		}
		stage := filepath.Join(dir, ".s30-update-test")
		backup := filepath.Join(stage, "previous")
		if _, err = os.Stat(backup); err == nil {
			if err = os.WriteFile("restarted", []byte("ok"), 0600); err != nil {
				t.Fatal(err)
			}
			return
		}
		p := preparedDesktop(t, target, filepath.Join(stage, "download"))
		if restart, installErr := p.Install(); installErr != nil || !restart {
			t.Fatalf("restart = %v, install = %v", restart, installErr)
		}
		return
	}

	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	stage := filepath.Join(dir, ".s30-update-test")
	if err = os.Mkdir(stage, 0700); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(dir, "game")
	if runtime.GOOS == "windows" {
		target += ".exe"
	}
	data, err := os.ReadFile(os.Args[0])
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{target, filepath.Join(stage, "download")} {
		if err = os.WriteFile(path, data, 0755); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.Command(target, "-test.run=^TestRunningGameReplacesItself$")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "S30_TEST_REPLACE_DIR="+dir)
	if out, runErr := cmd.CombinedOutput(); runErr != nil {
		t.Fatalf("update failed: %v, %s", runErr, out)
	}
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); {
		if _, err = os.Stat(filepath.Join(dir, "restarted")); err == nil {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if err != nil {
		t.Fatal(err)
	}
	original, err := os.Stat(filepath.Join(stage, "previous"))
	if err != nil {
		t.Fatal(err)
	}
	installed, err := os.Stat(target)
	if err != nil || os.SameFile(original, installed) {
		t.Fatalf("game was not replaced: %v", err)
	}
}
