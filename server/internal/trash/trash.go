// Package trash owns listing, restoring, and purging server-side soft deletes.
// Files remain the source of truth: restoring a trashed item moves it back and
// triggers an incremental scan so the index catches up.
package trash

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"path"
	"strings"

	"github.com/caleblewallen/lewnotes/server/internal/events"
	"github.com/caleblewallen/lewnotes/server/internal/index"
	"github.com/caleblewallen/lewnotes/server/internal/notes"
	"github.com/caleblewallen/lewnotes/server/internal/vault"
)

var (
	ErrNotFound             = errors.New("trash item not found")
	ErrInvalidName          = errors.New("invalid trash item name")
	ErrInvalidPath          = errors.New("invalid restore path")
	ErrDestinationRequired  = errors.New("original path is unknown; supply a restore path")
	ErrExists               = errors.New("a file or folder already exists at that path")
	ErrPreconditionRequired = errors.New("if-match is required")
)

// ConflictError reports a stale If-Match with the current trash item ETag.
type ConflictError struct {
	ETag string
}

func (e *ConflictError) Error() string {
	return "trash item changed since the provided if-match"
}

// Item is one API-facing trash entry.
type Item struct {
	Name         string `json:"name"`
	TrashPath    string `json:"trash_path"`
	OriginalPath string `json:"original_path,omitempty"`
	DeletedAt    string `json:"deleted_at"`
	Kind         string `json:"kind"`
	Size         int64  `json:"size"`
	IsDir        bool   `json:"is_dir"`
	ETag         string `json:"etag"`
}

// ListResult is the response of GET /api/v1/trash.
type ListResult struct {
	Items []Item `json:"items"`
	Total int    `json:"total"`
}

// RestoreResult reports a restore back into the vault.
type RestoreResult struct {
	Restored  bool     `json:"restored"`
	Path      string   `json:"path"`
	TrashPath string   `json:"trash_path"`
	Warnings  []string `json:"warnings,omitempty"`
}

// PurgeResult reports a permanent delete from the trash.
type PurgeResult struct {
	Purged    bool   `json:"purged"`
	TrashPath string `json:"trash_path"`
}

// Options wires the trash service.
type Options struct {
	Vault   *vault.Vault
	Scanner *index.Scanner
	Events  *events.Hub
	Logger  *slog.Logger
}

// Service coordinates trash operations with reindexing and events.
type Service struct {
	vault   *vault.Vault
	scanner *index.Scanner
	events  *events.Hub
	logger  *slog.Logger
}

// New builds a trash service.
func New(opts Options) *Service {
	if opts.Logger == nil {
		opts.Logger = slog.Default()
	}
	return &Service{
		vault:   opts.Vault,
		scanner: opts.Scanner,
		events:  opts.Events,
		logger:  opts.Logger,
	}
}

func validName(name string) error {
	if name == "" || name == "." || name == ".." || strings.HasPrefix(name, ".") ||
		strings.ContainsAny(name, `/\`) || strings.ContainsRune(name, 0) {
		return ErrInvalidName
	}
	return nil
}

func itemKind(entry vault.TrashEntry) string {
	if entry.IsDir {
		return "folder"
	}
	target := entry.OriginalPath
	if target == "" {
		target = entry.Name
	}
	switch strings.ToLower(path.Ext(target)) {
	case ".md":
		return "note"
	case ".excalidraw":
		return "whiteboard"
	default:
		return "file"
	}
}

// List returns every trash item newest first.
func (s *Service) List(ctx context.Context) (ListResult, error) {
	if err := ctx.Err(); err != nil {
		return ListResult{}, err
	}
	entries, err := s.vault.ListTrash()
	if err != nil {
		return ListResult{}, err
	}
	items := make([]Item, 0, len(entries))
	for _, entry := range entries {
		items = append(items, Item{
			Name:         entry.Name,
			TrashPath:    entry.TrashPath,
			OriginalPath: entry.OriginalPath,
			DeletedAt:    entry.DeletedAt,
			Kind:         itemKind(entry),
			Size:         entry.Size,
			IsDir:        entry.IsDir,
			ETag:         entry.ETag,
		})
	}
	return ListResult{Items: items, Total: len(items)}, nil
}

// Restore moves one trash item back into the vault and refreshes the index.
func (s *Service) Restore(ctx context.Context, name, destRel, ifMatch string) (RestoreResult, error) {
	if err := ctx.Err(); err != nil {
		return RestoreResult{}, err
	}
	if err := validName(name); err != nil {
		return RestoreResult{}, err
	}
	entry, err := s.vault.TrashEntry(name)
	if errors.Is(err, fs.ErrNotExist) {
		return RestoreResult{}, ErrNotFound
	}
	if errors.Is(err, vault.ErrInvalidPath) {
		return RestoreResult{}, ErrInvalidName
	}
	if err != nil {
		return RestoreResult{}, err
	}
	if err := checkIfMatch(ifMatch, entry.ETag); err != nil {
		return RestoreResult{}, err
	}

	dest := strings.TrimSpace(destRel)
	if dest == "" {
		dest = entry.OriginalPath
	}
	if dest == "" {
		return RestoreResult{}, ErrDestinationRequired
	}
	clean, err := s.vault.RestoreTrash(name, dest)
	switch {
	case errors.Is(err, fs.ErrExist):
		return RestoreResult{}, ErrExists
	case errors.Is(err, fs.ErrNotExist):
		return RestoreResult{}, ErrNotFound
	case errors.Is(err, vault.ErrInvalidPath), errors.Is(err, vault.ErrEscapesVault), errors.Is(err, vault.ErrReservedPath):
		return RestoreResult{}, fmt.Errorf("%w: %v", ErrInvalidPath, err)
	case err != nil:
		return RestoreResult{}, err
	}

	warnings := []string{}
	if s.scanner != nil {
		if _, err := s.scanner.Run(ctx, false); err != nil {
			warnings = append(warnings, "reindex restored files: "+err.Error())
		}
	}
	origin := notes.OriginFromContext(ctx)
	if s.events != nil {
		s.events.Publish("tree.changed", map[string]any{
			"path":   clean,
			"trash":  entry.TrashPath,
			"origin": origin,
		})
		s.events.Publish("trash.changed", map[string]any{
			"action": "restored",
			"name":   name,
			"path":   clean,
			"trash":  entry.TrashPath,
			"origin": origin,
		})
	}
	return RestoreResult{
		Restored:  true,
		Path:      clean,
		TrashPath: entry.TrashPath,
		Warnings:  warnings,
	}, nil
}

// Purge permanently removes one trash item after checking its ETag.
func (s *Service) Purge(ctx context.Context, name, ifMatch string) (PurgeResult, error) {
	if err := ctx.Err(); err != nil {
		return PurgeResult{}, err
	}
	if err := validName(name); err != nil {
		return PurgeResult{}, err
	}
	entry, err := s.vault.TrashEntry(name)
	if errors.Is(err, fs.ErrNotExist) {
		return PurgeResult{}, ErrNotFound
	}
	if errors.Is(err, vault.ErrInvalidPath) {
		return PurgeResult{}, ErrInvalidName
	}
	if err != nil {
		return PurgeResult{}, err
	}
	if err := checkIfMatch(ifMatch, entry.ETag); err != nil {
		return PurgeResult{}, err
	}
	if err := s.vault.PurgeTrash(name); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return PurgeResult{}, ErrNotFound
		}
		return PurgeResult{}, err
	}
	if s.events != nil {
		s.events.Publish("trash.changed", map[string]any{
			"action": "purged",
			"name":   name,
			"trash":  entry.TrashPath,
			"origin": notes.OriginFromContext(ctx),
		})
	}
	return PurgeResult{Purged: true, TrashPath: entry.TrashPath}, nil
}

func checkIfMatch(ifMatch, current string) error {
	if err := notes.CheckETag(ifMatch, current); err != nil {
		var conflict *notes.ConflictError
		if errors.As(err, &conflict) {
			return &ConflictError{ETag: conflict.ETag}
		}
		if errors.Is(err, notes.ErrPreconditionRequired) {
			return ErrPreconditionRequired
		}
		return err
	}
	return nil
}
