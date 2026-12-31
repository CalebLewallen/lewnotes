// Package boards stores Excalidraw whiteboards as opaque vault files. The JSON
// is validated on write, never interpreted element-by-element; SQLite only
// keeps rebuildable metadata.
package boards

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"path"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/caleblewallen/lewnotes/server/internal/events"
	"github.com/caleblewallen/lewnotes/server/internal/index"
	"github.com/caleblewallen/lewnotes/server/internal/notes"
	"github.com/caleblewallen/lewnotes/server/internal/vault"
)

var (
	ErrNotFound             = errors.New("whiteboard not found")
	ErrExists               = errors.New("whiteboard already exists")
	ErrInvalidPath          = errors.New("invalid whiteboard path")
	ErrInvalidBoard         = errors.New("invalid whiteboard scene")
	ErrBoardTooLarge        = errors.New("whiteboard is too large")
	ErrPreconditionRequired = errors.New("if-match is required")
)

// DefaultMaxBytes caps a single whiteboard scene. Embedded images are stored
// as base64 in files for v1, so the limit is larger than a markdown note's.
const DefaultMaxBytes = 20 << 20

// ConflictError reports a stale If-Match with the current ETag.
type ConflictError struct {
	ETag string
}

func (e *ConflictError) Error() string {
	return "whiteboard changed since the provided if-match"
}

// Meta is the indexed, non-content summary of a scene.
type Meta struct {
	ElementCount int
	HasFiles     bool
}

// Summary is the API representation of one whiteboard.
type Summary struct {
	Path         string `json:"path"`
	ETag         string `json:"etag"`
	Size         int64  `json:"size"`
	ElementCount int    `json:"element_count"`
	HasFiles     bool   `json:"has_files"`
	UpdatedAt    string `json:"updated_at"`
}

// ListResult is one page of whiteboard summaries.
type ListResult struct {
	Whiteboards []Summary `json:"whiteboards"`
	Total       int       `json:"total"`
}

// MoveResult reports a whiteboard rename and any partial link-rewrite failures.
type MoveResult struct {
	Moved          bool     `json:"moved"`
	Whiteboard     Summary  `json:"whiteboard"`
	LinksRewritten int      `json:"links_rewritten"`
	Warnings       []string `json:"warnings,omitempty"`
}

// DeleteResult reports a soft delete.
type DeleteResult struct {
	Deleted   bool   `json:"deleted"`
	TrashPath string `json:"trash_path"`
}

// Options wires the whiteboard service.
type Options struct {
	Vault    *vault.Vault
	Index    *index.Index
	Notes    *notes.Service
	Events   *events.Hub
	Logger   *slog.Logger
	MaxBytes int64
}

// Service is the single mutation path for whiteboards.
type Service struct {
	vault    *vault.Vault
	index    *index.Index
	notes    *notes.Service
	events   *events.Hub
	logger   *slog.Logger
	maxBytes int64
	mu       sync.Mutex
}

// New builds a whiteboard service.
func New(opts Options) *Service {
	if opts.Logger == nil {
		opts.Logger = slog.Default()
	}
	if opts.MaxBytes <= 0 {
		opts.MaxBytes = DefaultMaxBytes
	}
	return &Service{
		vault:    opts.Vault,
		index:    opts.Index,
		notes:    opts.Notes,
		events:   opts.Events,
		logger:   opts.Logger,
		maxBytes: opts.MaxBytes,
	}
}

// MaxBytes is the configured per-scene size limit.
func (s *Service) MaxBytes() int64 { return s.maxBytes }

// CleanPath validates and normalizes a vault-relative whiteboard path, adding
// the .excalidraw extension when it is missing.
func CleanPath(rel string) (string, error) {
	clean := strings.TrimSpace(strings.ReplaceAll(rel, `\`, "/"))
	clean = strings.TrimPrefix(clean, "/")
	clean = path.Clean(clean)
	if clean == "." || clean == ".." || strings.HasPrefix(clean, "../") || path.IsAbs(clean) {
		return "", ErrInvalidPath
	}
	if len(clean) > 512 || strings.ContainsRune(clean, 0) {
		return "", ErrInvalidPath
	}
	for _, segment := range strings.Split(clean, "/") {
		if segment == "" || strings.HasPrefix(segment, ".") {
			return "", ErrInvalidPath
		}
	}
	switch ext := path.Ext(clean); {
	case ext == "":
		clean += ".excalidraw"
	case strings.EqualFold(ext, ".excalidraw"):
	default:
		return "", fmt.Errorf("%w: whiteboards must be .excalidraw", ErrInvalidPath)
	}
	return clean, nil
}

// Validate checks the minimal Excalidraw envelope the server promises to
// preserve: type == "excalidraw" and an elements array. Everything else is
// opaque. It reports the element count and whether embedded files exist.
func Validate(data []byte) (Meta, error) {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return Meta{}, fmt.Errorf("%w: %v", ErrInvalidBoard, err)
	}
	if raw == nil {
		return Meta{}, fmt.Errorf("%w: scene must be a JSON object", ErrInvalidBoard)
	}
	var kind string
	if err := json.Unmarshal(raw["type"], &kind); err != nil || kind != "excalidraw" {
		return Meta{}, fmt.Errorf(`%w: scene type must be "excalidraw"`, ErrInvalidBoard)
	}
	elementsRaw, ok := raw["elements"]
	if !ok {
		return Meta{}, fmt.Errorf("%w: scene must have an elements array", ErrInvalidBoard)
	}
	trimmed := bytes.TrimSpace(elementsRaw)
	if len(trimmed) == 0 || trimmed[0] != '[' {
		return Meta{}, fmt.Errorf("%w: elements must be an array", ErrInvalidBoard)
	}
	var elements []json.RawMessage
	if err := json.Unmarshal(elementsRaw, &elements); err != nil {
		return Meta{}, fmt.Errorf("%w: elements must be an array", ErrInvalidBoard)
	}
	hasFiles := false
	if filesRaw, ok := raw["files"]; ok {
		var files map[string]json.RawMessage
		if err := json.Unmarshal(filesRaw, &files); err == nil {
			hasFiles = len(files) > 0
		}
	}
	return Meta{ElementCount: len(elements), HasFiles: hasFiles}, nil
}

// CheckIfMatch compares an If-Match header against the scene's ETag.
func CheckIfMatch(ifMatch string, data []byte) error {
	if strings.TrimSpace(ifMatch) == "" {
		return ErrPreconditionRequired
	}
	current := notes.ETag(data)
	for _, candidate := range strings.Split(ifMatch, ",") {
		candidate = strings.TrimSpace(candidate)
		if candidate == "*" {
			return nil
		}
		candidate = strings.TrimPrefix(candidate, "W/")
		candidate = strings.Trim(candidate, `"`)
		if candidate == strings.Trim(current, `"`) {
			return nil
		}
	}
	return &ConflictError{ETag: current}
}

type emptyScene struct {
	Type     string            `json:"type"`
	Version  int               `json:"version"`
	Source   string            `json:"source"`
	Elements []json.RawMessage `json:"elements"`
	AppState map[string]any    `json:"appState"`
	Files    map[string]any    `json:"files"`
}

// Create writes the canonical empty scene at rel. Existing files are never
// overwritten.
func (s *Service) Create(ctx context.Context, rel string) (Summary, error) {
	if err := ctx.Err(); err != nil {
		return Summary{}, err
	}
	clean, err := CleanPath(rel)
	if err != nil {
		return Summary{}, err
	}
	data, err := json.MarshalIndent(emptyScene{
		Type:     "excalidraw",
		Version:  2,
		Source:   "lewnotes",
		Elements: []json.RawMessage{},
		AppState: map[string]any{},
		Files:    map[string]any{},
	}, "", "  ")
	if err != nil {
		return Summary{}, fmt.Errorf("encode empty whiteboard: %w", err)
	}
	data = append(data, '\n')
	if int64(len(data)) > s.maxBytes {
		return Summary{}, ErrBoardTooLarge
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := s.vault.Stat(clean); err == nil {
		return Summary{}, ErrExists
	} else if !errors.Is(err, fs.ErrNotExist) {
		return Summary{}, err
	}
	if err := s.vault.WriteAtomic(clean, data, 0o644); err != nil {
		return Summary{}, err
	}
	info, err := s.vault.Stat(clean)
	if err != nil {
		return Summary{}, err
	}
	summary, err := s.record(ctx, clean, data, info, Meta{})
	if err != nil {
		return Summary{}, err
	}
	s.publish(ctx, summary)
	return summary, nil
}

// Read returns a scene's raw JSON plus its ETag.
func (s *Service) Read(ctx context.Context, rel string) ([]byte, string, error) {
	if err := ctx.Err(); err != nil {
		return nil, "", err
	}
	clean, err := CleanPath(rel)
	if err != nil {
		return nil, "", err
	}
	data, _, err := s.readFile(clean)
	if err != nil {
		return nil, "", err
	}
	return data, notes.ETag(data), nil
}

// Update replaces a scene after validating it. If-Match is mandatory.
func (s *Service) Update(ctx context.Context, rel string, data []byte, ifMatch string) (Summary, error) {
	if err := ctx.Err(); err != nil {
		return Summary{}, err
	}
	clean, err := CleanPath(rel)
	if err != nil {
		return Summary{}, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	current, info, err := s.readFile(clean)
	if err != nil {
		return Summary{}, err
	}
	if err := CheckIfMatch(ifMatch, current); err != nil {
		return Summary{}, err
	}
	if int64(len(data)) > s.maxBytes {
		return Summary{}, ErrBoardTooLarge
	}
	meta, err := Validate(data)
	if err != nil {
		return Summary{}, err
	}
	perm := info.Mode().Perm()
	if perm == 0 {
		perm = 0o644
	}
	if err := s.vault.WriteAtomic(clean, data, perm); err != nil {
		return Summary{}, err
	}
	fresh, err := s.vault.Stat(clean)
	if err != nil {
		return Summary{}, err
	}
	summary, err := s.record(ctx, clean, data, fresh, meta)
	if err != nil {
		return Summary{}, err
	}
	s.publish(ctx, summary)
	return summary, nil
}

// Delete moves a whiteboard to the trash. If-Match is mandatory.
func (s *Service) Delete(ctx context.Context, rel, ifMatch string) (DeleteResult, error) {
	if err := ctx.Err(); err != nil {
		return DeleteResult{}, err
	}
	clean, err := CleanPath(rel)
	if err != nil {
		return DeleteResult{}, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	current, _, err := s.readFile(clean)
	if err != nil {
		return DeleteResult{}, err
	}
	if err := CheckIfMatch(ifMatch, current); err != nil {
		return DeleteResult{}, err
	}
	trashPath, err := s.vault.MoveToTrash(clean)
	if err != nil {
		return DeleteResult{}, err
	}
	if s.index != nil {
		if err := s.index.DeleteWhiteboard(ctx, clean); err != nil {
			return DeleteResult{}, err
		}
	}
	if s.events != nil {
		origin := notes.OriginFromContext(ctx)
		s.events.Publish("whiteboard.updated", map[string]any{
			"path":    clean,
			"deleted": true,
			"origin":  origin,
		})
		s.events.Publish("tree.changed", map[string]any{
			"path":   clean,
			"origin": origin,
		})
	}
	return DeleteResult{Deleted: true, TrashPath: trashPath}, nil
}

// Move renames a whiteboard atomically, updates its index row, and rewrites
// inbound wikilinks in notes when rewrite is true.
func (s *Service) Move(ctx context.Context, rel, newRel string, rewrite bool) (MoveResult, error) {
	if err := ctx.Err(); err != nil {
		return MoveResult{}, err
	}
	oldClean, err := CleanPath(rel)
	if err != nil {
		return MoveResult{}, err
	}
	newClean, err := CleanPath(newRel)
	if err != nil {
		return MoveResult{}, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	data, info, err := s.readFile(oldClean)
	if err != nil {
		return MoveResult{}, err
	}
	meta, _ := Validate(data)
	if oldClean == newClean {
		sum := sha256.Sum256(data)
		return MoveResult{
			Whiteboard: Summary{
				Path:         oldClean,
				ETag:         `"` + hex.EncodeToString(sum[:]) + `"`,
				Size:         int64(len(data)),
				ElementCount: meta.ElementCount,
				HasFiles:     meta.HasFiles,
				UpdatedAt:    info.ModTime().UTC().Format(time.RFC3339),
			},
		}, nil
	}
	if _, err := s.vault.Stat(newClean); err == nil {
		return MoveResult{}, ErrExists
	} else if !errors.Is(err, fs.ErrNotExist) {
		return MoveResult{}, err
	}

	warnings := []string{}
	oldBaseUnique, newBaseUnique := true, true
	if existing, err := s.List(ctx); err != nil {
		warnings = append(warnings, "list whiteboards for link rewrite: "+err.Error())
	} else {
		oldBase := path.Base(oldClean)
		newBase := path.Base(newClean)
		for _, board := range existing.Whiteboards {
			if board.Path == oldClean {
				continue
			}
			base := path.Base(board.Path)
			if strings.EqualFold(base, oldBase) {
				oldBaseUnique = false
			}
			if strings.EqualFold(base, newBase) {
				newBaseUnique = false
			}
		}
	}

	if err := s.vault.Rename(oldClean, newClean); err != nil {
		if errors.Is(err, fs.ErrExist) {
			return MoveResult{}, ErrExists
		}
		return MoveResult{}, err
	}
	fresh, err := s.vault.Stat(newClean)
	if err != nil {
		return MoveResult{}, err
	}
	summary, err := s.record(ctx, newClean, data, fresh, meta)
	if err != nil {
		return MoveResult{}, err
	}
	if s.index != nil {
		if err := s.index.DeleteWhiteboard(ctx, oldClean); err != nil {
			return MoveResult{}, err
		}
	}

	result := MoveResult{Moved: true, Whiteboard: summary, Warnings: warnings}
	if rewrite && s.notes != nil {
		rewritten, linkWarnings := s.notes.RewriteInboundLinks(ctx, oldClean, newClean, oldBaseUnique, newBaseUnique)
		result.LinksRewritten = rewritten
		result.Warnings = append(result.Warnings, linkWarnings...)
	}

	s.publish(ctx, summary)
	if s.events != nil {
		s.events.Publish("tree.changed", map[string]any{
			"path":     oldClean,
			"new_path": newClean,
			"origin":   notes.OriginFromContext(ctx),
		})
	}
	return result, nil
}

// List returns every indexed whiteboard, falling back to a vault walk when no
// index is wired.
func (s *Service) List(ctx context.Context) (ListResult, error) {
	if s.index == nil {
		return s.listFromVault(ctx)
	}
	rows, err := s.index.ListWhiteboards(ctx)
	if err != nil {
		return ListResult{}, err
	}
	result := ListResult{Whiteboards: make([]Summary, 0, len(rows))}
	for _, row := range rows {
		result.Whiteboards = append(result.Whiteboards, Summary{
			Path:         row.Path,
			ETag:         `"` + row.ContentHash + `"`,
			Size:         row.Size,
			ElementCount: row.ElementCount,
			HasFiles:     row.HasFiles,
			UpdatedAt:    time.Unix(0, row.Mtime).UTC().Format(time.RFC3339),
		})
	}
	result.Total = len(result.Whiteboards)
	return result, nil
}

// SyncIndex walks the vault and brings the whiteboards table in step with the
// .excalidraw files. It is the scanner's post-scan hook and rebuilds after a
// database loss.
func (s *Service) SyncIndex(ctx context.Context) error {
	if s.index == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	type fileMeta struct {
		size  int64
		mtime int64
	}
	files := map[string]fileMeta{}
	if err := s.vault.Walk(func(rel string, info fs.FileInfo) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if !strings.EqualFold(path.Ext(rel), ".excalidraw") || info.IsDir() {
			return nil
		}
		files[rel] = fileMeta{size: info.Size(), mtime: info.ModTime().UnixNano()}
		return nil
	}); err != nil {
		return fmt.Errorf("walk whiteboards: %w", err)
	}
	existingRows, err := s.index.ListWhiteboards(ctx)
	if err != nil {
		return err
	}
	existing := make(map[string]index.WhiteboardRow, len(existingRows))
	for _, row := range existingRows {
		existing[row.Path] = row
	}
	for rel, meta := range files {
		if err := ctx.Err(); err != nil {
			return err
		}
		if row, ok := existing[rel]; ok && row.Size == meta.size && row.Mtime == meta.mtime {
			continue
		}
		data, info, err := s.vault.Read(rel)
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				continue
			}
			return fmt.Errorf("read whiteboard %s: %w", rel, err)
		}
		sceneMeta, err := Validate(data)
		if err != nil {
			s.logger.Warn("indexed an invalid whiteboard scene", "path", rel, "error", err)
			sceneMeta = Meta{}
		}
		sum := sha256.Sum256(data)
		row := index.WhiteboardRow{
			Path:         rel,
			ElementCount: sceneMeta.ElementCount,
			ContentHash:  hex.EncodeToString(sum[:]),
			HasFiles:     sceneMeta.HasFiles,
			Size:         info.Size(),
			Mtime:        info.ModTime().UnixNano(),
		}
		if err := s.index.UpsertWhiteboard(ctx, row); err != nil {
			return err
		}
	}
	for rel := range existing {
		if _, ok := files[rel]; ok {
			continue
		}
		if err := s.index.DeleteWhiteboard(ctx, rel); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) listFromVault(ctx context.Context) (ListResult, error) {
	result := ListResult{Whiteboards: []Summary{}}
	if err := s.vault.Walk(func(rel string, info fs.FileInfo) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if info.IsDir() || !strings.EqualFold(path.Ext(rel), ".excalidraw") {
			return nil
		}
		data, _, err := s.vault.Read(rel)
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			return fmt.Errorf("read whiteboard %s: %w", rel, err)
		}
		meta, err := Validate(data)
		if err != nil {
			meta = Meta{}
		}
		result.Whiteboards = append(result.Whiteboards, Summary{
			Path:         rel,
			ETag:         notes.ETag(data),
			Size:         info.Size(),
			ElementCount: meta.ElementCount,
			HasFiles:     meta.HasFiles,
			UpdatedAt:    info.ModTime().UTC().Format(time.RFC3339),
		})
		return nil
	}); err != nil {
		return ListResult{}, err
	}
	sort.Slice(result.Whiteboards, func(i, j int) bool {
		return result.Whiteboards[i].Path < result.Whiteboards[j].Path
	})
	result.Total = len(result.Whiteboards)
	return result, nil
}

func (s *Service) readFile(rel string) ([]byte, fs.FileInfo, error) {
	info, err := s.vault.Stat(rel)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil, ErrNotFound
	}
	if err != nil {
		return nil, nil, err
	}
	if info.IsDir() {
		return nil, nil, ErrNotFound
	}
	data, fresh, err := s.vault.Read(rel)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil, ErrNotFound
	}
	if err != nil {
		return nil, nil, err
	}
	return data, fresh, nil
}

func (s *Service) record(ctx context.Context, rel string, data []byte, info fs.FileInfo, meta Meta) (Summary, error) {
	sum := sha256.Sum256(data)
	hash := hex.EncodeToString(sum[:])
	if s.index != nil {
		if err := s.index.UpsertWhiteboard(ctx, index.WhiteboardRow{
			Path:         rel,
			ElementCount: meta.ElementCount,
			ContentHash:  hash,
			HasFiles:     meta.HasFiles,
			Size:         int64(len(data)),
			Mtime:        info.ModTime().UnixNano(),
		}); err != nil {
			return Summary{}, err
		}
	}
	return Summary{
		Path:         rel,
		ETag:         `"` + hash + `"`,
		Size:         int64(len(data)),
		ElementCount: meta.ElementCount,
		HasFiles:     meta.HasFiles,
		UpdatedAt:    info.ModTime().UTC().Format(time.RFC3339),
	}, nil
}

func (s *Service) publish(ctx context.Context, summary Summary) {
	if s.events == nil {
		return
	}
	s.events.Publish("whiteboard.updated", map[string]any{
		"path":          summary.Path,
		"etag":          summary.ETag,
		"element_count": summary.ElementCount,
		"has_files":     summary.HasFiles,
		"origin":        notes.OriginFromContext(ctx),
	})
}
