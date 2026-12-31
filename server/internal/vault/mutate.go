package vault

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// Rename moves a file within the vault. It refuses to overwrite an existing
// destination so a moved note can never silently replace another one.
func (v *Vault) Rename(oldRel, newRel string) error {
	oldFull, err := v.Resolve(oldRel)
	if err != nil {
		return err
	}
	newFull, err := v.Resolve(newRel)
	if err != nil {
		return err
	}
	if oldFull == newFull {
		return nil
	}
	if _, err := os.Lstat(newFull); err == nil {
		return fmt.Errorf("%w: %s", fs.ErrExist, newRel)
	} else if !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("stat %s: %w", newRel, err)
	}

	// Renames can race each other in both directions; lock in a stable order.
	first, second := oldFull, newFull
	if second < first {
		first, second = second, first
	}
	unlockFirst := v.lock(first)
	defer unlockFirst()
	unlockSecond := v.lock(second)
	defer unlockSecond()

	if err := os.MkdirAll(filepath.Dir(newFull), 0o750); err != nil {
		return fmt.Errorf("create directory for %s: %w", newRel, err)
	}
	if err := os.Rename(oldFull, newFull); err != nil {
		return fmt.Errorf("rename %s to %s: %w", oldRel, newRel, err)
	}
	syncDir(filepath.Dir(oldFull))
	syncDir(filepath.Dir(newFull))
	return nil
}

// IsNotePath reports whether rel names a markdown file.
func IsNotePath(rel string) bool {
	return strings.EqualFold(path.Ext(rel), ".md")
}

func syncDir(dir string) {
	if d, err := os.Open(dir); err == nil {
		_ = d.Sync()
		_ = d.Close()
	}
}
