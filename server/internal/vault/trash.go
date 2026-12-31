package vault

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const trashRel = ".lewnotes/trash"

// TrashEntry describes one item in the server-owned trash. Trash paths are
// relative to the vault root but live under .lewnotes, so callers must use
// these helpers instead of Resolve.
type TrashEntry struct {
	Name         string `json:"name"`
	TrashPath    string `json:"trash_path"`
	OriginalPath string `json:"original_path,omitempty"`
	DeletedAt    string `json:"deleted_at"`
	IsDir        bool   `json:"is_dir"`
	Size         int64  `json:"size"`
	ETag         string `json:"etag"`
}

type trashMeta struct {
	OriginalPath string `json:"original_path"`
	DeletedAt    string `json:"deleted_at"`
	IsDir        bool   `json:"is_dir,omitempty"`
}

func (v *Vault) trashDir() string {
	return filepath.Join(v.root, ".lewnotes", "trash")
}

func (v *Vault) trashMetaDir() string {
	return filepath.Join(v.trashDir(), ".meta")
}

func (v *Vault) trashMetaPath(name string) string {
	return filepath.Join(v.trashMetaDir(), name+".json")
}

func validTrashName(name string) bool {
	if name == "" || name == "." || name == ".." || strings.ContainsRune(name, 0) {
		return false
	}
	if strings.ContainsAny(name, `/\`) || strings.HasPrefix(name, ".") {
		return false
	}
	return true
}

// MoveToTrash moves a file or directory into .lewnotes/trash with a timestamped
// name, records its original path in a sidecar, and returns the vault-relative
// trash location. The trash is server-owned, so callers must not Resolve it.
func (v *Vault) MoveToTrash(rel string) (string, error) {
	oldFull, err := v.Resolve(rel)
	if err != nil {
		return "", err
	}
	info, err := os.Stat(oldFull)
	if err != nil {
		return "", fmt.Errorf("stat %s: %w", rel, err)
	}
	unlock := v.lock(oldFull)
	defer unlock()

	trashDir := v.trashDir()
	metaDir := v.trashMetaDir()
	if err := os.MkdirAll(trashDir, 0o750); err != nil {
		return "", fmt.Errorf("create trash: %w", err)
	}
	if err := os.MkdirAll(metaDir, 0o750); err != nil {
		return "", fmt.Errorf("create trash metadata: %w", err)
	}

	now := time.Now().UTC()
	stamp := now.Format("20060102-150405")
	base := stamp + "-" + filepath.Base(oldFull)
	dest := filepath.Join(trashDir, base)
	for i := 1; ; i++ {
		if _, err := os.Lstat(dest); errors.Is(err, fs.ErrNotExist) {
			break
		} else if err != nil {
			return "", fmt.Errorf("stat trash candidate: %w", err)
		}
		dest = filepath.Join(trashDir, fmt.Sprintf("%s-%d", base, i))
	}

	name := filepath.Base(dest)
	meta := trashMeta{
		OriginalPath: filepath.ToSlash(strings.ReplaceAll(rel, `\`, "/")),
		DeletedAt:    now.Format(time.RFC3339Nano),
		IsDir:        info.IsDir(),
	}
	if err := writeTrashMeta(v.trashMetaPath(name), meta); err != nil {
		return "", err
	}
	if err := os.Rename(oldFull, dest); err != nil {
		_ = os.Remove(v.trashMetaPath(name))
		return "", fmt.Errorf("trash %s: %w", rel, err)
	}
	syncDir(filepath.Dir(oldFull))
	syncDir(trashDir)

	relDest, err := filepath.Rel(v.root, dest)
	if err != nil {
		return "", fmt.Errorf("describe trash location: %w", err)
	}
	return filepath.ToSlash(relDest), nil
}

func writeTrashMeta(metaPath string, meta trashMeta) error {
	data, err := json.Marshal(meta)
	if err != nil {
		return fmt.Errorf("encode trash metadata: %w", err)
	}
	dir := filepath.Dir(metaPath)
	tmp, err := os.CreateTemp(dir, ".lewnotes-meta-*.tmp")
	if err != nil {
		return fmt.Errorf("create trash metadata temp: %w", err)
	}
	tmpName := tmp.Name()
	closed := false
	defer func() {
		if !closed {
			_ = tmp.Close()
		}
		_ = os.Remove(tmpName)
	}()
	if _, err := tmp.Write(data); err != nil {
		return fmt.Errorf("write trash metadata: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		return fmt.Errorf("sync trash metadata: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close trash metadata: %w", err)
	}
	closed = true
	if err := os.Rename(tmpName, metaPath); err != nil {
		return fmt.Errorf("rename trash metadata: %w", err)
	}
	syncDir(dir)
	return nil
}

func readTrashMeta(metaPath string) (trashMeta, bool) {
	data, err := os.ReadFile(metaPath)
	if err != nil {
		return trashMeta{}, false
	}
	var meta trashMeta
	if err := json.Unmarshal(data, &meta); err != nil {
		return trashMeta{}, false
	}
	return meta, true
}

// TrashEntry returns metadata for one trash item, computing its snapshot ETag.
func (v *Vault) TrashEntry(name string) (TrashEntry, error) {
	if !validTrashName(name) {
		return TrashEntry{}, fmt.Errorf("%w: %q", ErrInvalidPath, name)
	}
	full := filepath.Join(v.trashDir(), name)
	info, err := os.Lstat(full)
	if err != nil {
		return TrashEntry{}, fmt.Errorf("trash entry %s: %w", name, err)
	}
	size, etag, err := snapshotFull(full)
	if err != nil {
		return TrashEntry{}, err
	}
	entry := TrashEntry{
		Name:      name,
		TrashPath: trashRel + "/" + name,
		DeletedAt: info.ModTime().UTC().Format(time.RFC3339),
		IsDir:     info.IsDir(),
		Size:      size,
		ETag:      etag,
	}
	if meta, ok := readTrashMeta(v.trashMetaPath(name)); ok {
		entry.OriginalPath = meta.OriginalPath
		if meta.DeletedAt != "" {
			entry.DeletedAt = meta.DeletedAt
		}
		entry.IsDir = meta.IsDir || info.IsDir()
	}
	return entry, nil
}

// ListTrash returns every non-hidden trash item ordered newest first.
func (v *Vault) ListTrash() ([]TrashEntry, error) {
	items, err := os.ReadDir(v.trashDir())
	if errors.Is(err, fs.ErrNotExist) {
		return []TrashEntry{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("list trash: %w", err)
	}
	entries := make([]TrashEntry, 0, len(items))
	for _, item := range items {
		name := item.Name()
		if name == ".meta" || strings.HasPrefix(name, ".") {
			continue
		}
		entry, err := v.TrashEntry(name)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		entries = append(entries, entry)
	}
	sort.Slice(entries, func(i, j int) bool {
		if entries[i].DeletedAt != entries[j].DeletedAt {
			return entries[i].DeletedAt > entries[j].DeletedAt
		}
		return entries[i].Name > entries[j].Name
	})
	return entries, nil
}

// RestoreTrash moves a trash item back into the vault at destRel. Existing
// destinations are refused. It returns the cleaned destination path.
func (v *Vault) RestoreTrash(name, destRel string) (string, error) {
	if !validTrashName(name) {
		return "", fmt.Errorf("%w: %q", ErrInvalidPath, name)
	}
	clean, err := cleanRestoreRel(destRel)
	if err != nil {
		return "", err
	}
	source := filepath.Join(v.trashDir(), name)
	if _, err := os.Lstat(source); err != nil {
		return "", fmt.Errorf("trash entry %s: %w", name, err)
	}
	dest, err := v.Resolve(clean)
	if err != nil {
		return "", err
	}
	if _, err := os.Lstat(dest); err == nil {
		return "", fmt.Errorf("%w: %s", fs.ErrExist, clean)
	} else if !errors.Is(err, fs.ErrNotExist) {
		return "", fmt.Errorf("stat %s: %w", clean, err)
	}

	first, second := source, dest
	if second < first {
		first, second = second, first
	}
	unlockFirst := v.lock(first)
	defer unlockFirst()
	unlockSecond := v.lock(second)
	defer unlockSecond()

	if err := os.MkdirAll(filepath.Dir(dest), 0o750); err != nil {
		return "", fmt.Errorf("create directory for %s: %w", clean, err)
	}
	if err := os.Rename(source, dest); err != nil {
		return "", fmt.Errorf("restore %s: %w", clean, err)
	}
	syncDir(filepath.Dir(dest))
	syncDir(v.trashDir())
	_ = os.Remove(v.trashMetaPath(name))
	syncDir(v.trashMetaDir())
	return clean, nil
}

// PurgeTrash permanently removes one trash item and its metadata.
func (v *Vault) PurgeTrash(name string) error {
	if !validTrashName(name) {
		return fmt.Errorf("%w: %q", ErrInvalidPath, name)
	}
	full := filepath.Join(v.trashDir(), name)
	if _, err := os.Lstat(full); err != nil {
		return fmt.Errorf("trash entry %s: %w", name, err)
	}
	if err := os.RemoveAll(full); err != nil {
		return fmt.Errorf("purge %s: %w", name, err)
	}
	_ = os.Remove(v.trashMetaPath(name))
	syncDir(v.trashDir())
	syncDir(v.trashMetaDir())
	return nil
}

// Snapshot returns a strong ETag for one vault path based on a recursive
// metadata walk. Directory snapshots change when any descendant changes.
func (v *Vault) Snapshot(rel string) (string, error) {
	full, err := v.Resolve(rel)
	if err != nil {
		return "", err
	}
	_, etag, err := snapshotFull(full)
	return etag, err
}

func snapshotFull(full string) (int64, string, error) {
	h := sha256.New()
	var size int64
	err := filepath.WalkDir(full, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(full, p)
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		fmt.Fprintf(h, "%s\x00%s\x00%v\x00%d\x00%d\n",
			filepath.ToSlash(rel), info.Mode().String(), info.IsDir(), info.Size(), info.ModTime().UnixNano())
		if !info.IsDir() {
			size += info.Size()
		}
		return nil
	})
	if err != nil {
		return 0, "", err
	}
	return size, `"` + hex.EncodeToString(h.Sum(nil)) + `"`, nil
}

func cleanRestoreRel(rel string) (string, error) {
	clean, err := normalizeRel(rel)
	if err != nil {
		return "", err
	}
	for _, segment := range strings.Split(clean, "/") {
		if strings.HasPrefix(segment, ".") {
			return "", fmt.Errorf("%w: %q", ErrInvalidPath, rel)
		}
	}
	if path.Clean(clean) != clean {
		return "", fmt.Errorf("%w: %q", ErrInvalidPath, rel)
	}
	return clean, nil
}
