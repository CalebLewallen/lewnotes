package todos

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"strings"

	"github.com/caleblewallen/lewnotes/server/internal/index"
)

// IndexFile refreshes the todo rows for one markdown file. Files outside
// todos.globs have no rows even if they previously did.
func (s *Service) IndexFile(ctx context.Context, rel string, data []byte) error {
	if s.index == nil {
		return nil
	}
	rel = cleanIndexPath(rel)
	if rel == "" || !s.matchesGlob(rel) {
		return s.index.DeleteTodoFile(ctx, rel)
	}
	doc, err := parseFile(data)
	if err != nil {
		return err
	}
	rows := make([]index.TodoRow, 0, len(doc.records))
	for _, rec := range doc.records {
		todo := rec.todo
		rows = append(rows, index.TodoRow{
			FilePath:       rel,
			Line:           rec.line,
			LineHash:       rec.hash,
			Raw:            rec.raw,
			Completed:      todo.Completed,
			CompletionDate: todo.CompletionDate,
			Priority:       todo.Priority,
			CreationDate:   todo.CreationDate,
			Description:    todo.Description,
			DueDate:        todo.Due,
			Projects:       append([]string{}, todo.Projects...),
			Contexts:       append([]string{}, todo.Contexts...),
			Metadata:       cloneMetadata(todo.Metadata),
		})
	}
	return s.index.ReplaceTodoFile(ctx, rel, rows)
}

// RemoveFile drops the todo rows for a file that was deleted or moved away.
func (s *Service) RemoveFile(ctx context.Context, rel string) error {
	if s.index == nil {
		return nil
	}
	return s.index.DeleteTodoFile(ctx, cleanIndexPath(rel))
}

// SyncIndex is the scanner's post-scan hook: it rebuilds todo rows for every
// matching file and removes rows for files that no longer match or exist.
func (s *Service) SyncIndex(ctx context.Context) error {
	if s.index == nil {
		return nil
	}
	indexed, err := s.index.TodoFilePaths(ctx)
	if err != nil {
		return err
	}
	files, err := s.todoFiles(ctx, "")
	if err != nil {
		return err
	}
	seen := make(map[string]bool, len(files))
	for _, rel := range files {
		if err := ctx.Err(); err != nil {
			return err
		}
		seen[rel] = true
		data, _, err := s.vault.Read(rel)
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				continue
			}
			return fmt.Errorf("read todo file %s: %w", rel, err)
		}
		if err := s.IndexFile(ctx, rel, data); err != nil {
			if errors.Is(err, ErrInvalidTodo) {
				s.logger.Warn("parse todo file", "path", rel, "error", err)
				if deleteErr := s.index.DeleteTodoFile(ctx, rel); deleteErr != nil {
					return deleteErr
				}
				continue
			}
			return err
		}
	}
	for _, rel := range indexed {
		if seen[rel] {
			continue
		}
		if err := s.index.DeleteTodoFile(ctx, rel); err != nil {
			return err
		}
	}
	return nil
}

func cleanIndexPath(rel string) string {
	clean := strings.TrimSpace(strings.ReplaceAll(rel, `\`, "/"))
	clean = strings.Trim(clean, "/")
	if clean == "" {
		return ""
	}
	return path.Clean(clean)
}

func cloneMetadata(meta map[string]string) map[string]string {
	out := make(map[string]string, len(meta))
	for key, value := range meta {
		out[key] = value
	}
	return out
}
