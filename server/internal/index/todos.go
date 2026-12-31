package index

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// TodoRow is one indexed todo.txt line. The file path and 1-based file line
// are the address; the line hash catches concurrent edits.
type TodoRow struct {
	FilePath       string
	Line           int
	LineHash       string
	Raw            string
	Completed      bool
	CompletionDate string
	Priority       string
	CreationDate   string
	Description    string
	DueDate        string
	Projects       []string
	Contexts       []string
	Metadata       map[string]string
}

// TodoSearchFilter narrows a todo index search. Match is an FTS5 expression;
// empty means a filter-only list.
type TodoSearchFilter struct {
	Match       string
	Statuses    []string // open | done | overdue
	NegStatuses []string
	Projects    []string
	NegProjects []string
	Contexts    []string
	NegContexts []string
	PathPrefix  string
	Today       string // YYYY-MM-DD, used by overdue
	Limit       int
	Offset      int
}

// TodoSearchHit is one ranked todo line with its display snippet.
type TodoSearchHit struct {
	TodoRow
	Snippet string
}

// ReplaceTodoFile swaps every indexed todo line for one file in a transaction.
func (ix *Index) ReplaceTodoFile(ctx context.Context, filePath string, rows []TodoRow) error {
	tx, err := ix.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin todo replace: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	if err := deleteTodoFileTx(ctx, tx, filePath); err != nil {
		return err
	}
	for _, row := range rows {
		projects, err := json.Marshal(emptyIfNil(row.Projects))
		if err != nil {
			return fmt.Errorf("encode projects for %s:%d: %w", filePath, row.Line, err)
		}
		contexts, err := json.Marshal(emptyIfNil(row.Contexts))
		if err != nil {
			return fmt.Errorf("encode contexts for %s:%d: %w", filePath, row.Line, err)
		}
		meta := row.Metadata
		if meta == nil {
			meta = map[string]string{}
		}
		metadata, err := json.Marshal(meta)
		if err != nil {
			return fmt.Errorf("encode metadata for %s:%d: %w", filePath, row.Line, err)
		}
		completed := 0
		if row.Completed {
			completed = 1
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO todos (
				file_path, line_no, line_hash, raw, completed, completion_date,
				priority, creation_date, description, due_date, projects, contexts, meta
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			filePath, row.Line, row.LineHash, row.Raw, completed, row.CompletionDate,
			row.Priority, row.CreationDate, row.Description, row.DueDate,
			string(projects), string(contexts), string(metadata)); err != nil {
			return fmt.Errorf("insert todo %s:%d: %w", filePath, row.Line, err)
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO todos_fts (file_path, line_no, raw, description)
			VALUES (?, ?, ?, ?)`, filePath, row.Line, row.Raw, row.Description); err != nil {
			return fmt.Errorf("index todo fts %s:%d: %w", filePath, row.Line, err)
		}
		seenProjects := map[string]bool{}
		for _, project := range row.Projects {
			if project == "" || seenProjects[project] {
				continue
			}
			seenProjects[project] = true
			if _, err := tx.ExecContext(ctx, `
				INSERT OR IGNORE INTO todo_tokens (file_path, line_no, kind, name)
				VALUES (?, ?, 'project', ?)`, filePath, row.Line, project); err != nil {
				return fmt.Errorf("index todo project %s:%d: %w", filePath, row.Line, err)
			}
		}
		seenContexts := map[string]bool{}
		for _, contextName := range row.Contexts {
			if contextName == "" || seenContexts[contextName] {
				continue
			}
			seenContexts[contextName] = true
			if _, err := tx.ExecContext(ctx, `
				INSERT OR IGNORE INTO todo_tokens (file_path, line_no, kind, name)
				VALUES (?, ?, 'context', ?)`, filePath, row.Line, contextName); err != nil {
				return fmt.Errorf("index todo context %s:%d: %w", filePath, row.Line, err)
			}
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit todo replace %s: %w", filePath, err)
	}
	return nil
}

// DeleteTodoFile removes every indexed todo line for one file.
func (ix *Index) DeleteTodoFile(ctx context.Context, filePath string) error {
	tx, err := ix.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin todo delete: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := deleteTodoFileTx(ctx, tx, filePath); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit todo delete %s: %w", filePath, err)
	}
	return nil
}

func deleteTodoFileTx(ctx context.Context, tx *sql.Tx, filePath string) error {
	for _, statement := range []string{
		`DELETE FROM todos_fts WHERE file_path = ?`,
		`DELETE FROM todo_tokens WHERE file_path = ?`,
		`DELETE FROM todos WHERE file_path = ?`,
	} {
		if _, err := tx.ExecContext(ctx, statement, filePath); err != nil {
			return fmt.Errorf("clear todo rows for %s: %w", filePath, err)
		}
	}
	return nil
}

// TodoFilePaths lists files that currently have indexed todo rows.
func (ix *Index) TodoFilePaths(ctx context.Context) ([]string, error) {
	rows, err := ix.db.QueryContext(ctx, `SELECT DISTINCT file_path FROM todos ORDER BY file_path`)
	if err != nil {
		return nil, fmt.Errorf("list indexed todo files: %w", err)
	}
	defer rows.Close()
	paths := []string{}
	for rows.Next() {
		var filePath string
		if err := rows.Scan(&filePath); err != nil {
			return nil, fmt.Errorf("scan todo file path: %w", err)
		}
		paths = append(paths, filePath)
	}
	return paths, rows.Err()
}

// CountTodos returns how many todo lines are indexed.
func (ix *Index) CountTodos(ctx context.Context) (int, error) {
	var count int
	if err := ix.db.QueryRowContext(ctx, `SELECT count(*) FROM todos`).Scan(&count); err != nil {
		return 0, fmt.Errorf("count todos: %w", err)
	}
	return count, nil
}

// SearchTodos runs an FTS5 query or a filter-only list over todo lines.
func (ix *Index) SearchTodos(ctx context.Context, f TodoSearchFilter) ([]TodoSearchHit, int, error) {
	where := []string{"1=1"}
	args := []any{}

	join := ""
	snippetExpr := "t.raw"
	order := "t.file_path ASC, t.line_no ASC"
	if f.Match != "" {
		join = " JOIN todos_fts f ON f.file_path = t.file_path AND f.line_no = t.line_no "
		where = append(where, "todos_fts MATCH ?")
		args = append(args, f.Match)
		snippetExpr = "snippet(todos_fts, 2, '<mark>', '</mark>', '…', 18)"
		order = "bm25(todos_fts, 0.0, 0.0, 1.0, 4.0) ASC, t.file_path ASC, t.line_no ASC"
	}

	today := f.Today
	if today == "" {
		today = time.Now().UTC().Format("2006-01-02")
	}
	overdueSQL := "(t.completed = 0 AND t.due_date != '' AND t.due_date < ?)"
	appendStatus := func(status string, negate bool) error {
		var condition string
		switch status {
		case "open":
			condition = "t.completed = 0"
		case "done":
			condition = "t.completed = 1"
		case "overdue":
			condition = overdueSQL
		default:
			return fmt.Errorf("unknown todo status %q", status)
		}
		if negate {
			if status == "overdue" {
				where = append(where, "NOT "+condition)
				args = append(args, today)
				return nil
			}
			where = append(where, "NOT ("+condition+")")
			return nil
		}
		where = append(where, condition)
		if status == "overdue" {
			args = append(args, today)
		}
		return nil
	}
	for _, status := range f.Statuses {
		if err := appendStatus(status, false); err != nil {
			return nil, 0, err
		}
	}
	for _, status := range f.NegStatuses {
		if err := appendStatus(status, true); err != nil {
			return nil, 0, err
		}
	}
	addTokenFilter := func(kind string, names, negated []string) {
		for _, name := range names {
			where = append(where, `EXISTS (
				SELECT 1 FROM todo_tokens tok
				WHERE tok.file_path = t.file_path AND tok.line_no = t.line_no
				  AND tok.kind = ? AND tok.name = ?)`)
			args = append(args, kind, name)
		}
		for _, name := range negated {
			where = append(where, `NOT EXISTS (
				SELECT 1 FROM todo_tokens tok
				WHERE tok.file_path = t.file_path AND tok.line_no = t.line_no
				  AND tok.kind = ? AND tok.name = ?)`)
			args = append(args, kind, name)
		}
	}
	addTokenFilter("project", f.Projects, f.NegProjects)
	addTokenFilter("context", f.Contexts, f.NegContexts)
	if f.PathPrefix != "" {
		where = append(where, `t.file_path LIKE ? ESCAPE '\'`)
		args = append(args, likePrefix(f.PathPrefix))
	}

	limit := f.Limit
	if limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}
	offset := f.Offset
	if offset < 0 {
		offset = 0
	}

	clause := strings.Join(where, " AND ")
	var total int
	countQuery := `SELECT count(*) FROM todos t` + join + ` WHERE ` + clause
	if err := ix.db.QueryRowContext(ctx, countQuery, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count todo search hits: %w", err)
	}

	query := `SELECT t.file_path, t.line_no, t.line_hash, t.raw, t.completed,
		t.completion_date, t.priority, t.creation_date, t.description, t.due_date,
		t.projects, t.contexts, t.meta, ` + snippetExpr + `
		FROM todos t` + join + ` WHERE ` + clause + ` ORDER BY ` + order + ` LIMIT ? OFFSET ?`
	args = append(args, limit, offset)

	rows, err := ix.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, 0, fmt.Errorf("search todos: %w", err)
	}
	defer rows.Close()

	hits := []TodoSearchHit{}
	for rows.Next() {
		var (
			hit       TodoSearchHit
			completed int
			projects  string
			contexts  string
			metadata  string
		)
		if err := rows.Scan(
			&hit.FilePath, &hit.Line, &hit.LineHash, &hit.Raw, &completed,
			&hit.CompletionDate, &hit.Priority, &hit.CreationDate, &hit.Description,
			&hit.DueDate, &projects, &contexts, &metadata, &hit.Snippet,
		); err != nil {
			return nil, 0, fmt.Errorf("scan todo search hit: %w", err)
		}
		hit.Completed = completed != 0
		_ = json.Unmarshal([]byte(projects), &hit.Projects)
		_ = json.Unmarshal([]byte(contexts), &hit.Contexts)
		_ = json.Unmarshal([]byte(metadata), &hit.Metadata)
		if hit.Projects == nil {
			hit.Projects = []string{}
		}
		if hit.Contexts == nil {
			hit.Contexts = []string{}
		}
		if hit.Metadata == nil {
			hit.Metadata = map[string]string{}
		}
		hits = append(hits, hit)
	}
	return hits, total, rows.Err()
}

func emptyIfNil(values []string) []string {
	if values == nil {
		return []string{}
	}
	return values
}
