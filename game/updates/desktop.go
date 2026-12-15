package updates

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/creativeprojects/go-selfupdate/update"
)

func fileChecksum(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func verifyFile(path string, artifact Artifact) error {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() != artifact.Size {
		return errors.New("staged update file is missing or has changed")
	}
	digest, err := fileChecksum(path)
	if err != nil || digest != artifact.SHA256 {
		return errors.New("staged update checksum is invalid")
	}
	return nil
}

func (p *Prepared) replaceAndRestart(start func() error) error {
	info, err := os.Lstat(p.target)
	if err != nil || !info.Mode().IsRegular() || info.Mode()&(os.ModeSetuid|os.ModeSetgid) != 0 {
		return errors.New("invalid installed executable")
	}
	current, err := fileChecksum(p.target)
	if err != nil || current != p.original {
		return errors.New("the installed game changed during the update")
	}
	f, err := os.Open(p.payload)
	if err != nil {
		return err
	}
	defer f.Close()
	checksum, err := hex.DecodeString(p.artifact.SHA256)
	if err != nil || len(checksum) != sha256.Size {
		return errors.New("invalid update checksum")
	}
	// Do not let Apply overwrite an existing file.
	next := filepath.Join(filepath.Dir(p.target), "."+filepath.Base(p.target)+".new")
	if _, err = os.Lstat(next); !os.IsNotExist(err) {
		if err == nil {
			return os.ErrExist
		}
		return err
	}
	staging := filepath.Join(p.dir, "staging")
	if err = os.WriteFile(staging, nil, 0600); err != nil {
		return err
	}
	reserved, err := os.OpenFile(next, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		_ = os.Remove(staging)
		return err
	}
	if err = reserved.Close(); err != nil {
		_ = os.Remove(next)
		_ = os.Remove(staging)
		return err
	}
	backup := filepath.Join(p.dir, "previous")
	err = update.Apply(io.LimitReader(f, p.artifact.Size+1), update.Options{
		TargetPath: p.target, TargetMode: info.Mode().Perm(), OldSavePath: backup, Checksum: checksum,
	})
	if err != nil {
		_ = os.Remove(next)
		_ = os.Remove(staging)
		if restoreErr := update.RollbackError(err); restoreErr != nil {
			return fmt.Errorf("update failed: %v; restore %s manually: %w", err, backup, restoreErr)
		}
		return err
	}
	_ = os.Remove(staging)
	if err = os.Chmod(p.target, info.Mode().Perm()); err == nil {
		err = start()
	}
	if err != nil {
		if restoreErr := os.Rename(backup, p.target); restoreErr != nil {
			return fmt.Errorf("restart failed: %v; restore %s manually: %w", err, backup, restoreErr)
		}
		return err
	}
	// Windows can keep the old executable open until this process stops.
	_ = os.WriteFile(filepath.Join(p.dir, "complete"), nil, 0600)
	return nil
}

func cleanupCompletedUpdates() {
	if runtime.GOOS != "windows" && runtime.GOOS != "linux" {
		return
	}
	target, err := executablePath()
	if err != nil {
		return
	}
	cleanupDesktopUpdates(filepath.Dir(target), filepath.Base(target))
}

func cleanupDesktopUpdates(root, executable string) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return
	}
	for _, entry := range entries {
		if !entry.IsDir() || !strings.HasPrefix(entry.Name(), ".s30-update-") {
			continue
		}
		dir := filepath.Join(root, entry.Name())
		_, completeErr := os.Stat(filepath.Join(dir, "complete"))
		_, logErr := os.Stat(filepath.Join(dir, "update.log"))
		_, backupErr := os.Stat(filepath.Join(dir, "previous"))
		staging := filepath.Join(dir, "staging")
		if _, stagingErr := os.Stat(staging); stagingErr == nil && completeErr != nil && executable != "" {
			// Remove only a regular staging file from an interrupted update.
			next := filepath.Join(root, "."+executable+".new")
			if st, statErr := os.Lstat(next); statErr == nil && st.Mode().IsRegular() {
				_ = os.Remove(next)
			}
			if _, statErr := os.Lstat(next); os.IsNotExist(statErr) {
				_ = os.Remove(staging)
			}
		}
		info, statErr := entry.Info()
		abandoned := statErr == nil && time.Since(info.ModTime()) > 48*time.Hour &&
			os.IsNotExist(logErr) && os.IsNotExist(backupErr)
		if completeErr == nil || abandoned {
			if err := os.RemoveAll(dir); err != nil && completeErr == nil {
				_ = os.WriteFile(filepath.Join(dir, "complete"), nil, 0600)
			}
		}
	}
}
