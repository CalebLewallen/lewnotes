// Package attachments stores uploaded files under the configured attachments
// folder. Attachments are ordinary vault files; the index only tells us which
// notes reference them.
package attachments

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"path"
	"sort"
	"strings"
	"sync"

	"github.com/caleblewallen/lewnotes/server/internal/events"
	"github.com/caleblewallen/lewnotes/server/internal/index"
	"github.com/caleblewallen/lewnotes/server/internal/notes"
	"github.com/caleblewallen/lewnotes/server/internal/vault"
)

var (
	ErrTooLarge             = errors.New("attachment is too large")
	ErrUnsupportedMIME      = errors.New("attachment MIME type is not allowed")
	ErrInvalidName          = errors.New("invalid attachment name or folder")
	ErrNotFound             = errors.New("attachment not found")
	ErrInvalidPath          = errors.New("invalid attachment path")
	ErrPreconditionRequired = errors.New("if-match is required")
)

// ConflictError reports a stale If-Match with the current attachment ETag.
type ConflictError struct {
	ETag string
}

func (e *ConflictError) Error() string {
	return "attachment changed since the provided if-match"
}

// Defaults mirror lewnotes.example.toml.
const (
	DefaultMaxBytes = 50 << 20
	defaultFolder   = "attachments"
)

// Attachment is the result of an upload.
type Attachment struct {
	Path     string `json:"path"`
	Markdown string `json:"markdown"`
	SHA256   string `json:"sha256"`
	Size     int64  `json:"size"`
	MIME     string `json:"mime"`
}

// Summary is one entry in GET /api/v1/attachments.
type Summary struct {
	Path     string `json:"path"`
	SHA256   string `json:"sha256"`
	Size     int64  `json:"size"`
	MIME     string `json:"mime"`
	Orphaned bool   `json:"orphaned"`
}

// ListResult is the response of GET /api/v1/attachments.
type ListResult struct {
	Attachments []Summary `json:"attachments"`
	Total       int       `json:"total"`
}

// Info is the snapshot metadata for one attachment.
type Info struct {
	Path string `json:"path"`
	ETag string `json:"etag"`
}

// DeleteResult reports a soft-deleted attachment.
type DeleteResult struct {
	Deleted   bool     `json:"deleted"`
	Path      string   `json:"path"`
	TrashPath string   `json:"trash_path"`
	Warnings  []string `json:"warnings,omitempty"`
}

// Options wires an attachment service.
type Options struct {
	Vault        *vault.Vault
	Index        *index.Index
	Events       *events.Hub
	Logger       *slog.Logger
	Folder       string
	MaxBytes     int64
	AllowedMIME  []string
	NameStrategy string
}

// Service is the single mutation path for uploaded attachments.
type Service struct {
	vault        *vault.Vault
	index        *index.Index
	events       *events.Hub
	logger       *slog.Logger
	folder       string
	maxBytes     int64
	allowedMIME  []string
	nameStrategy string
	mu           sync.Mutex
}

// New builds an attachment service.
func New(opts Options) *Service {
	if opts.Logger == nil {
		opts.Logger = slog.Default()
	}
	folder := strings.Trim(strings.ReplaceAll(opts.Folder, `\`, "/"), "/")
	if folder == "" {
		folder = defaultFolder
	}
	if opts.MaxBytes <= 0 {
		opts.MaxBytes = DefaultMaxBytes
	}
	allowed := opts.AllowedMIME
	if len(allowed) == 0 {
		allowed = []string{"image/*", "application/pdf", "text/*"}
	}
	strategy := opts.NameStrategy
	if strategy == "" {
		strategy = "original"
	}
	return &Service{
		vault:        opts.Vault,
		index:        opts.Index,
		events:       opts.Events,
		logger:       opts.Logger,
		folder:       folder,
		maxBytes:     opts.MaxBytes,
		allowedMIME:  append([]string(nil), allowed...),
		nameStrategy: strategy,
	}
}

// MaxBytes is the configured per-file size limit.
func (s *Service) MaxBytes() int64 { return s.maxBytes }

// Folder is the vault-relative attachments directory.
func (s *Service) Folder() string { return s.folder }

// CleanPath validates a vault-relative attachment path. Notes and whiteboards
// keep their dedicated endpoints because deleting them has link/index effects.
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
	switch strings.ToLower(path.Ext(clean)) {
	case ".md", ".excalidraw":
		return "", fmt.Errorf("%w: notes and whiteboards have their own delete endpoints", ErrInvalidPath)
	}
	return clean, nil
}

// CheckIfMatch compares an If-Match header against the file's ETag.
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

// Info returns an attachment's path and current content ETag.
func (s *Service) Info(ctx context.Context, rel string) (Info, error) {
	if err := ctx.Err(); err != nil {
		return Info{}, err
	}
	clean, err := CleanPath(rel)
	if err != nil {
		return Info{}, err
	}
	info, err := s.vault.Stat(clean)
	if errors.Is(err, fs.ErrNotExist) {
		return Info{}, ErrNotFound
	}
	if err != nil {
		if errors.Is(err, vault.ErrInvalidPath) || errors.Is(err, vault.ErrEscapesVault) || errors.Is(err, vault.ErrReservedPath) {
			return Info{}, fmt.Errorf("%w: %v", ErrInvalidPath, err)
		}
		return Info{}, err
	}
	if info.IsDir() {
		return Info{}, ErrNotFound
	}
	data, _, err := s.vault.Read(clean)
	if errors.Is(err, fs.ErrNotExist) {
		return Info{}, ErrNotFound
	}
	if err != nil {
		return Info{}, err
	}
	return Info{Path: clean, ETag: notes.ETag(data)}, nil
}

// Delete moves one attachment to the server trash after checking If-Match.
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
	info, err := s.vault.Stat(clean)
	if errors.Is(err, fs.ErrNotExist) {
		return DeleteResult{}, ErrNotFound
	}
	if err != nil {
		if errors.Is(err, vault.ErrInvalidPath) || errors.Is(err, vault.ErrEscapesVault) || errors.Is(err, vault.ErrReservedPath) {
			return DeleteResult{}, fmt.Errorf("%w: %v", ErrInvalidPath, err)
		}
		return DeleteResult{}, err
	}
	if info.IsDir() {
		return DeleteResult{}, ErrNotFound
	}
	data, _, err := s.vault.Read(clean)
	if errors.Is(err, fs.ErrNotExist) {
		return DeleteResult{}, ErrNotFound
	}
	if err != nil {
		return DeleteResult{}, err
	}
	if err := CheckIfMatch(ifMatch, data); err != nil {
		return DeleteResult{}, err
	}
	trashPath, err := s.vault.MoveToTrash(clean)
	if err != nil {
		return DeleteResult{}, err
	}
	warnings := []string{}
	if s.index != nil {
		if err := s.index.DeleteAttachment(ctx, clean); err != nil {
			warnings = append(warnings, "remove attachment index: "+err.Error())
		}
	}
	origin := notes.OriginFromContext(ctx)
	if s.events != nil {
		s.events.Publish("attachment.deleted", map[string]any{
			"path":   clean,
			"trash":  trashPath,
			"origin": origin,
		})
		s.events.Publish("tree.changed", map[string]any{
			"path":   clean,
			"origin": origin,
		})
	}
	return DeleteResult{
		Deleted:   true,
		Path:      clean,
		TrashPath: trashPath,
		Warnings:  warnings,
	}, nil
}

// Upload writes one file into the attachments folder. Collisions get -1, -2,
// or use the hashed strategy; existing files are never overwritten.
func (s *Service) Upload(ctx context.Context, r io.Reader, filename, folder string) (Attachment, error) {
	if err := ctx.Err(); err != nil {
		return Attachment{}, err
	}
	data, err := io.ReadAll(io.LimitReader(r, s.maxBytes+1))
	if err != nil {
		return Attachment{}, fmt.Errorf("read attachment: %w", err)
	}
	if int64(len(data)) > s.maxBytes {
		return Attachment{}, ErrTooLarge
	}

	name, err := sanitizeFilename(filename)
	if err != nil {
		return Attachment{}, err
	}
	subfolder, err := cleanFolder(folder, s.folder)
	if err != nil {
		return Attachment{}, err
	}
	mimeType := sniffMIME(data)
	if !s.mimeAllowed(mimeType) {
		return Attachment{}, fmt.Errorf("%w: %s", ErrUnsupportedMIME, mimeType)
	}
	sum := sha256.Sum256(data)
	digest := hex.EncodeToString(sum[:])

	s.mu.Lock()
	defer s.mu.Unlock()

	destDir := s.folder
	if subfolder != "" {
		destDir += "/" + subfolder
	}
	var dest string
	switch s.nameStrategy {
	case "hashed":
		dest, err = s.hashedDestination(destDir, name, digest)
	default:
		dest, err = s.originalDestination(destDir, name)
	}
	if err != nil {
		return Attachment{}, err
	}
	if err := s.vault.WriteAtomic(dest, data, 0o644); err != nil {
		return Attachment{}, err
	}
	if s.index != nil {
		info, err := s.vault.Stat(dest)
		if err != nil {
			return Attachment{}, fmt.Errorf("stat uploaded attachment: %w", err)
		}
		if err := s.index.UpsertAttachment(ctx, index.AttachmentRow{
			Path:   dest,
			SHA256: digest,
			Size:   int64(len(data)),
			MIME:   mimeType,
			Mtime:  info.ModTime().UnixNano(),
		}); err != nil {
			return Attachment{}, err
		}
	}
	result := Attachment{
		Path:     dest,
		Markdown: "![[" + dest + "]]",
		SHA256:   digest,
		Size:     int64(len(data)),
		MIME:     mimeType,
	}
	if s.events != nil {
		s.events.Publish("attachment.created", map[string]any{
			"path":   dest,
			"mime":   mimeType,
			"size":   len(data),
			"sha256": digest,
			"origin": notes.OriginFromContext(ctx),
		})
	}
	return result, nil
}

// List reports each attachment's metadata and whether any indexed note still
// references it. When an index is wired, rows come from the metadata table;
// otherwise the folder is walked directly.
func (s *Service) List(ctx context.Context, orphaned *bool) (ListResult, error) {
	if s.index != nil {
		return s.listIndexed(ctx, orphaned)
	}
	return s.listFromVault(ctx, orphaned)
}

func (s *Service) listIndexed(ctx context.Context, orphaned *bool) (ListResult, error) {
	rows, err := s.index.ListAttachments(ctx)
	if err != nil {
		return ListResult{}, err
	}
	result := ListResult{Attachments: []Summary{}}
	for _, row := range rows {
		referenced, err := s.index.AttachmentReferenced(ctx, row.Path)
		if err != nil {
			return ListResult{}, err
		}
		isOrphan := !referenced
		if orphaned != nil && *orphaned != isOrphan {
			continue
		}
		result.Attachments = append(result.Attachments, Summary{
			Path:     row.Path,
			SHA256:   row.SHA256,
			Size:     row.Size,
			MIME:     row.MIME,
			Orphaned: isOrphan,
		})
	}
	result.Total = len(result.Attachments)
	return result, nil
}

// SyncIndex walks the attachments folder and brings the metadata table in step
// with the files. It is the scanner's post-scan hook and rebuilds after a DB
// delete; unchanged size+mtime files are skipped.
func (s *Service) SyncIndex(ctx context.Context) error {
	if s.index == nil {
		return nil
	}
	prefix := s.folder + "/"
	type fileMeta struct {
		size  int64
		mtime int64
	}
	files := map[string]fileMeta{}
	if err := s.vault.Walk(func(rel string, info fs.FileInfo) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if strings.HasPrefix(rel, prefix) && !info.IsDir() {
			files[rel] = fileMeta{size: info.Size(), mtime: info.ModTime().UnixNano()}
		}
		return nil
	}); err != nil {
		return fmt.Errorf("walk attachments: %w", err)
	}
	existingRows, err := s.index.ListAttachments(ctx)
	if err != nil {
		return err
	}
	existing := make(map[string]index.AttachmentRow, len(existingRows))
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
			return fmt.Errorf("read attachment %s: %w", rel, err)
		}
		sum := sha256.Sum256(data)
		row := index.AttachmentRow{
			Path:   rel,
			SHA256: hex.EncodeToString(sum[:]),
			Size:   info.Size(),
			MIME:   sniffMIME(data),
			Mtime:  info.ModTime().UnixNano(),
		}
		if err := s.index.UpsertAttachment(ctx, row); err != nil {
			return err
		}
	}
	for rel := range existing {
		if _, ok := files[rel]; ok {
			continue
		}
		if err := s.index.DeleteAttachment(ctx, rel); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) listFromVault(ctx context.Context, orphaned *bool) (ListResult, error) {
	prefix := s.folder + "/"
	paths := []string{}
	if err := s.vault.Walk(func(rel string, info fs.FileInfo) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if strings.HasPrefix(rel, prefix) && !info.IsDir() {
			paths = append(paths, rel)
		}
		return nil
	}); err != nil {
		return ListResult{}, fmt.Errorf("walk attachments: %w", err)
	}
	sort.Strings(paths)

	result := ListResult{Attachments: []Summary{}}
	for _, rel := range paths {
		data, info, err := s.vault.Read(rel)
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				continue
			}
			return ListResult{}, err
		}
		sum := sha256.Sum256(data)
		isOrphan := true
		if s.index != nil {
			referenced, err := s.index.AttachmentReferenced(ctx, rel)
			if err != nil {
				return ListResult{}, err
			}
			isOrphan = !referenced
		}
		if orphaned != nil && *orphaned != isOrphan {
			continue
		}
		result.Attachments = append(result.Attachments, Summary{
			Path:     rel,
			SHA256:   hex.EncodeToString(sum[:]),
			Size:     info.Size(),
			MIME:     sniffMIME(data),
			Orphaned: isOrphan,
		})
	}
	result.Total = len(result.Attachments)
	return result, nil
}

func (s *Service) originalDestination(dir, name string) (string, error) {
	ext := path.Ext(name)
	stem := strings.TrimSuffix(name, ext)
	for i := 0; i < 10000; i++ {
		candidate := name
		if i > 0 {
			candidate = fmt.Sprintf("%s-%d%s", stem, i, ext)
		}
		rel := dir + "/" + candidate
		_, err := s.vault.Stat(rel)
		if errors.Is(err, fs.ErrNotExist) {
			return rel, nil
		}
		if err != nil {
			return "", err
		}
	}
	return "", fmt.Errorf("%w: too many files named %s", ErrInvalidName, name)
}

func (s *Service) hashedDestination(dir, name, digest string) (string, error) {
	ext := path.Ext(name)
	slug := strings.TrimSuffix(name, ext)
	slug = strings.ToLower(strings.ReplaceAll(slug, " ", "-"))
	base := digest[:12] + "-" + slug + ext
	for i := 0; i < 10000; i++ {
		candidate := base
		if i > 0 {
			candidate = fmt.Sprintf("%s-%d%s", digest[:12]+"-"+slug, i, ext)
		}
		rel := dir + "/" + candidate
		_, err := s.vault.Stat(rel)
		if errors.Is(err, fs.ErrNotExist) {
			return rel, nil
		}
		if err != nil {
			return "", err
		}
	}
	return "", fmt.Errorf("%w: too many hashed files named %s", ErrInvalidName, name)
}

func sanitizeFilename(filename string) (string, error) {
	name := strings.ReplaceAll(filename, `\`, "/")
	name = path.Base(name)
	name = strings.Map(func(r rune) rune {
		switch {
		case r < 0x20 || r == 0x7f:
			return -1
		case strings.ContainsRune(`<>:"/\|?*`, r):
			return '-'
		default:
			return r
		}
	}, name)
	name = strings.Trim(strings.TrimSpace(name), ". ")
	if name == "" {
		return "", fmt.Errorf("%w: filename is empty", ErrInvalidName)
	}
	if len(name) > 200 {
		ext := path.Ext(name)
		if len(ext) > 20 {
			ext = ""
		}
		stem := []rune(strings.TrimSuffix(name, ext))
		for len(string(stem))+len(ext) > 200 && len(stem) > 0 {
			stem = stem[:len(stem)-1]
		}
		name = strings.TrimRight(string(stem), ". ") + ext
	}
	return name, nil
}

func cleanFolder(folder, root string) (string, error) {
	raw := strings.TrimSpace(strings.ReplaceAll(folder, `\`, "/"))
	raw = strings.Trim(raw, "/")
	if raw == "" {
		return "", nil
	}
	// Accept either a folder inside the attachments root or a path that
	// already starts with the configured root.
	if raw == root {
		return "", nil
	}
	if strings.HasPrefix(raw, root+"/") {
		raw = strings.TrimPrefix(raw, root+"/")
	}
	for _, segment := range strings.Split(raw, "/") {
		if segment == "" || segment == "." || segment == ".." || strings.HasPrefix(segment, ".") {
			return "", fmt.Errorf("%w: invalid folder %q", ErrInvalidName, folder)
		}
	}
	clean := path.Clean(raw)
	if clean == "." || clean == ".." || strings.HasPrefix(clean, "../") || path.IsAbs(clean) {
		return "", fmt.Errorf("%w: invalid folder %q", ErrInvalidName, folder)
	}
	return clean, nil
}

func sniffMIME(data []byte) string {
	contentType := http.DetectContentType(data)
	if semi := strings.IndexByte(contentType, ';'); semi >= 0 {
		contentType = contentType[:semi]
	}
	return strings.ToLower(strings.TrimSpace(contentType))
}

func (s *Service) mimeAllowed(mimeType string) bool {
	for _, pattern := range s.allowedMIME {
		pattern = strings.ToLower(strings.TrimSpace(pattern))
		switch {
		case pattern == "*" || pattern == "*/*":
			return true
		case strings.HasSuffix(pattern, "/*"):
			if strings.HasPrefix(mimeType, strings.TrimSuffix(pattern, "*")) {
				return true
			}
		case pattern == mimeType:
			return true
		}
	}
	return false
}
