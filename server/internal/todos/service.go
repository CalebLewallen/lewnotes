package todos

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"path"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/bmatcuk/doublestar/v4"
	"github.com/oklog/ulid/v2"

	"github.com/caleblewallen/lewnotes/server/internal/events"
	"github.com/caleblewallen/lewnotes/server/internal/index"
	"github.com/caleblewallen/lewnotes/server/internal/markdown"
	"github.com/caleblewallen/lewnotes/server/internal/notes"
	"github.com/caleblewallen/lewnotes/server/internal/vault"
)

var (
	ErrNotFound     = errors.New("todo file not found")
	ErrLineNotFound = errors.New("todo line not found")
	ErrInvalidFile  = errors.New("file is not a matching todo file")
	ErrInvalidTodo  = errors.New("invalid todo")
	ErrInvalidQuery = errors.New("invalid todo filter")
)

// DefaultGlobs matches the default todo.txt files from lewnotes.example.toml.
var DefaultGlobs = []string{"todo.md", "todos/**/*.md"}

// Candidate is one current line returned when a line hash is stale.
type Candidate struct {
	Line     int    `json:"line"`
	LineHash string `json:"line_hash"`
	Raw      string `json:"raw"`
}

// LineConflictError reports a stale line hash with the file's current lines.
type LineConflictError struct {
	Path       string
	Candidates []Candidate
}

func (e *LineConflictError) Error() string {
	parts := make([]string, 0, len(e.Candidates))
	for _, candidate := range e.Candidates {
		parts = append(parts, fmt.Sprintf("%d:%s", candidate.Line, candidate.LineHash))
	}
	if len(parts) == 0 {
		return "todo line changed"
	}
	return "todo line changed; current candidates: " + strings.Join(parts, ", ")
}

// Item is one todo line in API output.
type Item struct {
	Path     string `json:"path"`
	Line     int    `json:"line"`
	LineHash string `json:"line_hash"`
	Raw      string `json:"raw"`
	Fields   Fields `json:"fields"`
	Links    *Links `json:"links,omitempty"`
}

// ProjectLink is a +project token resolved against project notes.
type ProjectLink struct {
	Key        string `json:"key"`
	ID         string `json:"id,omitempty"`
	Path       string `json:"path,omitempty"`
	Title      string `json:"title,omitempty"`
	Resolution string `json:"resolution"`
}

// NoteLink is a note:<ref> metadata token resolved against notes.
type NoteLink struct {
	Ref        string `json:"ref"`
	ID         string `json:"id,omitempty"`
	Path       string `json:"path,omitempty"`
	Title      string `json:"title,omitempty"`
	Resolution string `json:"resolution"`
}

// Links are the resolved relationships carried by a todo line.
type Links struct {
	Projects []ProjectLink `json:"projects,omitempty"`
	Note     *NoteLink     `json:"note,omitempty"`
}

// ListFilter narrows a todo list request.
type ListFilter struct {
	Status    string
	Project   string
	Context   string
	Priority  string
	DueBefore string
	File      string
	Query     string
}

// ListResult is one page of todos (todos are not paginated in v1).
type ListResult struct {
	Todos []Item `json:"todos"`
	Total int    `json:"total"`
}

// AddInput describes a new todo line.
type AddInput struct {
	File  string `json:"file"`
	Line  int    `json:"line,omitempty"`
	Text  string `json:"text"`
	Above bool   `json:"above,omitempty"`
}

// Set holds PATCH set fields. Nil fields are left untouched.
type Set struct {
	Completed   *bool   `json:"completed,omitempty"`
	Priority    *string `json:"priority,omitempty"`
	Due         *string `json:"due,omitempty"`
	Description *string `json:"description,omitempty"`
	Note        *string `json:"note,omitempty"`
}

// PatchInput is the body of PATCH /api/v1/todos.
type PatchInput struct {
	File        string   `json:"file"`
	Line        int      `json:"line"`
	LineHash    string   `json:"line_hash,omitempty"`
	Set         Set      `json:"set,omitempty"`
	AddProjects []string `json:"add_projects,omitempty"`
	RmProjects  []string `json:"rm_projects,omitempty"`
	AddContexts []string `json:"add_contexts,omitempty"`
	RmContexts  []string `json:"rm_contexts,omitempty"`
}

func (in PatchInput) change() Change {
	return Change{
		Completed:   in.Set.Completed,
		Priority:    in.Set.Priority,
		Due:         in.Set.Due,
		Description: in.Set.Description,
		Note:        in.Set.Note,
		AddProjects: in.AddProjects,
		RmProjects:  in.RmProjects,
		AddContexts: in.AddContexts,
		RmContexts:  in.RmContexts,
	}
}

// MoveInput moves one line from one todo file to another.
type MoveInput struct {
	File     string `json:"file"`
	Line     int    `json:"line"`
	LineHash string `json:"line_hash,omitempty"`
	ToFile   string `json:"to_file"`
	ToETag   string `json:"to_etag,omitempty"`
}

// MoveResult is returned by POST /api/v1/todos/move.
type MoveResult struct {
	Moved bool   `json:"moved"`
	From  string `json:"from"`
	To    string `json:"to"`
	Todo  Item   `json:"todo"`
	ETag  string `json:"etag"`
}

// NameCount is one project or context with the number of lines carrying it.
type NameCount struct {
	Name  string    `json:"name"`
	Count int       `json:"count"`
	Note  *NoteLink `json:"note,omitempty"`
}

// ProjectSummary is a project note with its todo counts.
type ProjectSummary struct {
	Key   string `json:"key"`
	ID    string `json:"id"`
	Path  string `json:"path"`
	Title string `json:"title"`
	Open  int    `json:"open"`
	Done  int    `json:"done"`
}

// Options wires a todo service.
type Options struct {
	Vault  *vault.Vault
	Notes  *notes.Service
	Index  *index.Index
	Events *events.Hub
	Logger *slog.Logger
	Globs  []string
	Now    func() time.Time
}

// Service is the single mutation path for todo files.
type Service struct {
	vault  *vault.Vault
	notes  *notes.Service
	index  *index.Index
	events *events.Hub
	logger *slog.Logger
	globs  []string
	now    func() time.Time
	mu     sync.Mutex
}

// New builds a todo service and wires its index rows into note writes.
func New(opts Options) *Service {
	if opts.Logger == nil {
		opts.Logger = slog.Default()
	}
	if opts.Now == nil {
		opts.Now = time.Now
	}
	globs := opts.Globs
	if len(globs) == 0 {
		globs = DefaultGlobs
	}
	svc := &Service{
		vault:  opts.Vault,
		notes:  opts.Notes,
		index:  opts.Index,
		events: opts.Events,
		logger: opts.Logger,
		globs:  append([]string(nil), globs...),
		now:    opts.Now,
	}
	if opts.Notes != nil && opts.Index != nil {
		opts.Notes.AddIndexer(svc)
	}
	if opts.Notes != nil {
		opts.Notes.SetTodoMatcher(svc.MatchesFile)
	}
	return svc
}

type lineRecord struct {
	line       int
	start      int
	contentEnd int
	end        int
	raw        string
	eol        string
	hash       string
	todo       Todo
}

type fileDoc struct {
	data      []byte
	bodyStart int
	records   []lineRecord
}

func parseFile(data []byte) (fileDoc, error) {
	doc, err := markdown.Parse(data)
	if err != nil {
		return fileDoc{}, fmt.Errorf("%w: %v", ErrInvalidTodo, err)
	}
	bodyStart := len(data) - len(doc.Body)
	baseLine := bytes.Count(data[:bodyStart], []byte{'\n'})
	out := fileDoc{data: data, bodyStart: bodyStart}

	bodyLine := 0
	for pos := bodyStart; pos < len(data); {
		bodyLine++
		lineStart := pos
		nl := bytes.IndexByte(data[pos:], '\n')
		var lineEnd int
		if nl < 0 {
			lineEnd = len(data)
		} else {
			lineEnd = pos + nl + 1
		}
		contentEnd := lineEnd
		if contentEnd > lineStart && data[contentEnd-1] == '\n' {
			contentEnd--
		}
		if contentEnd > lineStart && data[contentEnd-1] == '\r' {
			contentEnd--
		}
		raw := string(data[lineStart:contentEnd])
		eol := string(data[contentEnd:lineEnd])
		if strings.TrimSpace(raw) != "" {
			out.records = append(out.records, lineRecord{
				line:       baseLine + bodyLine,
				start:      lineStart,
				contentEnd: contentEnd,
				end:        lineEnd,
				raw:        raw,
				eol:        eol,
				hash:       Hash(raw),
				todo:       Parse(raw),
			})
		}
		pos = lineEnd
	}
	return out, nil
}

func (d fileDoc) item(rec lineRecord) Item {
	return Item{
		Path:     "",
		Line:     rec.line,
		LineHash: rec.hash,
		Raw:      rec.raw,
		Fields:   rec.todo.Fields(),
	}
}

func (s *Service) matchesGlob(rel string) bool {
	for _, pattern := range s.globs {
		if ok, err := doublestar.Match(pattern, rel); err == nil && ok {
			return true
		}
	}
	return false
}

// MatchesFile reports whether rel is a markdown file matching todos.globs.
func (s *Service) MatchesFile(rel string) bool {
	return strings.EqualFold(path.Ext(rel), ".md") && s.matchesGlob(rel)
}

func cleanFile(rel string) (string, error) {
	clean := strings.TrimSpace(strings.ReplaceAll(rel, `\`, "/"))
	clean = strings.TrimPrefix(clean, "/")
	clean = path.Clean(clean)
	if clean == "." || clean == ".." || clean == "" || strings.HasPrefix(clean, "../") || path.IsAbs(clean) {
		return "", fmt.Errorf("%w: invalid file path", ErrInvalidFile)
	}
	if len(clean) > 512 || strings.ContainsRune(clean, 0) {
		return "", fmt.Errorf("%w: invalid file path", ErrInvalidFile)
	}
	for _, segment := range strings.Split(clean, "/") {
		if segment == "" || strings.HasPrefix(segment, ".") {
			return "", fmt.Errorf("%w: invalid file path", ErrInvalidFile)
		}
	}
	if !strings.HasSuffix(strings.ToLower(clean), ".md") {
		clean += ".md"
	}
	return clean, nil
}

func (s *Service) cleanTodoFile(rel string) (string, error) {
	clean, err := cleanFile(rel)
	if err != nil {
		return "", err
	}
	if !s.matchesGlob(clean) {
		return "", fmt.Errorf("%w: %s does not match todos.globs (%s)",
			ErrInvalidFile, clean, strings.Join(s.globs, ", "))
	}
	return clean, nil
}

// List returns todo lines from every file matching todos.globs.
func (s *Service) List(ctx context.Context, filter ListFilter) (ListResult, error) {
	status := strings.ToLower(strings.TrimSpace(filter.Status))
	switch status {
	case "", "open", "done", "all":
	default:
		return ListResult{}, fmt.Errorf("%w: status must be open, done, or all", ErrInvalidQuery)
	}
	if filter.DueBefore != "" && !ValidDate(filter.DueBefore) {
		return ListResult{}, fmt.Errorf("%w: due_before must be YYYY-MM-DD", ErrInvalidQuery)
	}
	if filter.Priority != "" {
		upper := strings.ToUpper(strings.TrimSpace(filter.Priority))
		if len(upper) != 1 || upper[0] < 'A' || upper[0] > 'Z' {
			return ListResult{}, fmt.Errorf("%w: priority must be one letter A-Z", ErrInvalidQuery)
		}
		filter.Priority = upper
	}
	project := strings.TrimPrefix(strings.TrimSpace(filter.Project), "+")
	contextName := strings.TrimPrefix(strings.TrimSpace(filter.Context), "@")
	query := strings.ToLower(strings.TrimSpace(filter.Query))

	files, err := s.todoFiles(ctx, filter.File)
	if err != nil {
		return ListResult{}, err
	}
	result := ListResult{Todos: []Item{}}
	resolver := s.newResolver(ctx)
	for _, rel := range files {
		if err := ctx.Err(); err != nil {
			return ListResult{}, err
		}
		data, _, err := s.vault.Read(rel)
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				continue
			}
			return ListResult{}, err
		}
		doc, err := parseFile(data)
		if err != nil {
			s.logger.Warn("parse todo file", "path", rel, "error", err)
			continue
		}
		for _, rec := range doc.records {
			todo := rec.todo
			if status == "open" || status == "" {
				if todo.Completed {
					continue
				}
			} else if status == "done" && !todo.Completed {
				continue
			}
			if project != "" && !contains(todo.Projects, project) {
				continue
			}
			if contextName != "" && !contains(todo.Contexts, contextName) {
				continue
			}
			if filter.Priority != "" && todo.Priority != filter.Priority {
				continue
			}
			if filter.DueBefore != "" && (todo.Due == "" || todo.Due >= filter.DueBefore) {
				continue
			}
			if query != "" && !strings.Contains(strings.ToLower(rec.raw), query) {
				continue
			}
			item := doc.item(rec)
			item.Path = rel
			resolver.attach(ctx, &item)
			result.Todos = append(result.Todos, item)
		}
	}
	result.Total = len(result.Todos)
	return result, nil
}

func (s *Service) todoFiles(ctx context.Context, only string) ([]string, error) {
	if only != "" {
		clean, err := s.cleanTodoFile(only)
		if err != nil {
			return nil, err
		}
		if _, err := s.vault.Stat(clean); err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				return nil, nil
			}
			return nil, err
		}
		return []string{clean}, nil
	}
	files := []string{}
	if err := s.vault.Walk(func(rel string, info fs.FileInfo) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if strings.EqualFold(path.Ext(rel), ".md") && s.matchesGlob(rel) {
			files = append(files, rel)
		}
		return nil
	}); err != nil {
		return nil, fmt.Errorf("walk todo files: %w", err)
	}
	sort.Strings(files)
	return files, nil
}

// Add inserts a new todo line. Existing files require If-Match; a missing file
// is created inside the todo globs with a fresh frontmatter id.
func (s *Service) Add(ctx context.Context, in AddInput, ifMatch string) (Item, string, error) {
	rel, err := s.cleanTodoFile(in.File)
	if err != nil {
		return Item{}, "", err
	}
	text := strings.TrimSpace(strings.TrimRight(in.Text, "\r\n"))
	if text == "" || strings.ContainsAny(text, "\r\n") {
		return Item{}, "", fmt.Errorf("%w: text must be a single non-empty line", ErrInvalidTodo)
	}
	if in.Line < 0 {
		return Item{}, "", fmt.Errorf("%w: line must be positive", ErrInvalidTodo)
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	data, info, err := s.vault.Read(rel)
	exists := err == nil
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return Item{}, "", err
	}
	if exists {
		if err := notes.CheckIfMatch(ifMatch, data); err != nil {
			return Item{}, "", err
		}
	} else {
		data = nil
	}

	if !markdown.ValidID(documentID(data)) {
		data, _, err = markdown.EnsureID(data, ulid.Make().String())
		if err != nil {
			return Item{}, "", fmt.Errorf("%w: %v", ErrInvalidTodo, err)
		}
	}
	doc, err := parseFile(data)
	if err != nil {
		return Item{}, "", err
	}

	eol := detectEOL(data)
	insertAt := len(data)
	newContent := append([]byte(nil), data...)
	switch {
	case in.Line > 0:
		rec, ok := findRecord(doc, in.Line)
		if !ok {
			return Item{}, "", ErrLineNotFound
		}
		if in.Above {
			insertAt = rec.start
			newContent = insertBytes(newContent, insertAt, []byte(text+eol))
		} else if rec.eol == "" {
			insertAt = rec.end
			newContent = insertBytes(newContent, insertAt, []byte(eol+text+eol))
		} else {
			insertAt = rec.end
			newContent = insertBytes(newContent, insertAt, []byte(text+eol))
		}
	case in.Above:
		insertAt = doc.bodyStart
		if len(doc.records) > 0 {
			insertAt = doc.records[0].start
		}
		newContent = insertBytes(newContent, insertAt, []byte(text+eol))
	default:
		if len(newContent) > 0 && newContent[len(newContent)-1] != '\n' {
			newContent = append(newContent, []byte(eol)...)
			insertAt = len(newContent)
		}
		newContent = append(newContent, []byte(text+eol)...)
	}

	perm := fs.FileMode(0o644)
	if exists && info != nil {
		perm = info.Mode().Perm()
	}
	if err := s.vault.WriteAtomic(rel, newContent, perm); err != nil {
		return Item{}, "", err
	}
	if err := s.reindex(ctx, rel); err != nil {
		return Item{}, "", err
	}

	updated, err := parseFile(newContent)
	if err != nil {
		return Item{}, "", err
	}
	item, ok := findInserted(updated, rel, text, insertAt)
	if !ok {
		return Item{}, "", fmt.Errorf("find inserted todo line in %s", rel)
	}
	item.Path = rel
	s.newResolver(ctx).attach(ctx, &item)
	etag := notes.ETag(newContent)
	s.publish(ctx, "todo.created", item, etag)
	return item, etag, nil
}

// Patch edits one todo line in place, preserving every untouched byte.
func (s *Service) Patch(ctx context.Context, in PatchInput, ifMatch string) (Item, string, error) {
	rel, err := s.cleanTodoFile(in.File)
	if err != nil {
		return Item{}, "", err
	}
	if in.Line <= 0 {
		return Item{}, "", fmt.Errorf("%w: line must be positive", ErrInvalidTodo)
	}
	change := in.change()
	if change.Empty() {
		return Item{}, "", fmt.Errorf("%w: no changes supplied", ErrInvalidTodo)
	}
	if in.Set.Description != nil && strings.ContainsAny(*in.Set.Description, "\r\n") {
		return Item{}, "", fmt.Errorf("%w: description must be a single line", ErrInvalidTodo)
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	data, info, err := s.vault.Read(rel)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return Item{}, "", ErrNotFound
		}
		return Item{}, "", err
	}
	if err := notes.CheckIfMatch(ifMatch, data); err != nil {
		return Item{}, "", err
	}

	originalHash := notes.ETag(data)
	if !markdown.ValidID(documentID(data)) {
		data, _, err = markdown.EnsureID(data, ulid.Make().String())
		if err != nil {
			return Item{}, "", fmt.Errorf("%w: %v", ErrInvalidTodo, err)
		}
	}
	doc, err := parseFile(data)
	if err != nil {
		return Item{}, "", err
	}
	rec, ok := findRecord(doc, in.Line)
	if !ok {
		return Item{}, "", ErrLineNotFound
	}
	if in.LineHash != "" && in.LineHash != rec.hash {
		return Item{}, "", &LineConflictError{Path: rel, Candidates: candidates(doc, rel)}
	}

	today := s.now().UTC().Format("2006-01-02")
	newRaw, err := Apply(rec.raw, change, today)
	if err != nil {
		return Item{}, "", fmt.Errorf("%w: %v", ErrInvalidTodo, err)
	}

	newContent := make([]byte, 0, len(data)+len(newRaw)-len(rec.raw))
	newContent = append(newContent, data[:rec.start]...)
	newContent = append(newContent, newRaw...)
	newContent = append(newContent, data[rec.contentEnd:]...)
	if bytes.Equal(newContent, data) && originalHash == notes.ETag(data) {
		doc, _ = parseFile(data)
		rec, _ = findRecord(doc, in.Line)
		item := doc.item(rec)
		item.Path = rel
		s.newResolver(ctx).attach(ctx, &item)
		return item, notes.ETag(data), nil
	}
	if err := s.vault.WriteAtomic(rel, newContent, info.Mode().Perm()); err != nil {
		return Item{}, "", err
	}
	if err := s.reindex(ctx, rel); err != nil {
		return Item{}, "", err
	}
	updated, err := parseFile(newContent)
	if err != nil {
		return Item{}, "", err
	}
	updatedRec, ok := findRecord(updated, in.Line)
	if !ok {
		return Item{}, "", ErrLineNotFound
	}
	item := updated.item(updatedRec)
	item.Path = rel
	s.newResolver(ctx).attach(ctx, &item)
	etag := notes.ETag(newContent)
	s.publish(ctx, "todo.updated", item, etag)
	return item, etag, nil
}

// Move removes a line from one todo file and appends it to another. The source
// requires If-Match; an existing destination requires to_etag.
func (s *Service) Move(ctx context.Context, in MoveInput, ifMatch string) (MoveResult, error) {
	from, err := s.cleanTodoFile(in.File)
	if err != nil {
		return MoveResult{}, err
	}
	to, err := s.cleanTodoFile(in.ToFile)
	if err != nil {
		return MoveResult{}, err
	}
	if in.Line <= 0 {
		return MoveResult{}, fmt.Errorf("%w: line must be positive", ErrInvalidTodo)
	}
	if from == to {
		return MoveResult{}, fmt.Errorf("%w: source and destination are the same file", ErrInvalidTodo)
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	fromData, fromInfo, err := s.vault.Read(from)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return MoveResult{}, ErrNotFound
		}
		return MoveResult{}, err
	}
	if err := notes.CheckIfMatch(ifMatch, fromData); err != nil {
		return MoveResult{}, err
	}
	fromDoc, err := parseFile(fromData)
	if err != nil {
		return MoveResult{}, err
	}
	rec, ok := findRecord(fromDoc, in.Line)
	if !ok {
		return MoveResult{}, ErrLineNotFound
	}
	if in.LineHash != "" && in.LineHash != rec.hash {
		return MoveResult{}, &LineConflictError{Path: from, Candidates: candidates(fromDoc, from)}
	}

	toData, toInfo, err := s.vault.Read(to)
	toExists := err == nil
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return MoveResult{}, err
	}
	if toExists {
		if err := notes.CheckIfMatch(in.ToETag, toData); err != nil {
			return MoveResult{}, err
		}
	} else {
		toData = nil
	}
	if !markdown.ValidID(documentID(toData)) {
		toData, _, err = markdown.EnsureID(toData, ulid.Make().String())
		if err != nil {
			return MoveResult{}, fmt.Errorf("%w: %v", ErrInvalidTodo, err)
		}
	}
	eol := detectEOL(toData)
	insertAt := len(toData)
	newTo := append([]byte(nil), toData...)
	if len(newTo) > 0 && newTo[len(newTo)-1] != '\n' {
		newTo = append(newTo, []byte(eol)...)
		insertAt = len(newTo)
	}
	newTo = append(newTo, []byte(rec.raw+eol)...)

	newFrom := append(append([]byte(nil), fromData[:rec.start]...), fromData[rec.end:]...)

	destPerm := fs.FileMode(0o644)
	if toExists && toInfo != nil {
		destPerm = toInfo.Mode().Perm()
	}
	if err := s.vault.WriteAtomic(from, newFrom, fromInfo.Mode().Perm()); err != nil {
		return MoveResult{}, err
	}
	if err := s.vault.WriteAtomic(to, newTo, destPerm); err != nil {
		return MoveResult{}, err
	}
	if err := s.reindex(ctx, from); err != nil {
		return MoveResult{}, err
	}
	if err := s.reindex(ctx, to); err != nil {
		return MoveResult{}, err
	}
	updatedTo, err := parseFile(newTo)
	if err != nil {
		return MoveResult{}, err
	}
	item, ok := findInserted(updatedTo, to, rec.raw, insertAt)
	if !ok {
		return MoveResult{}, fmt.Errorf("find moved todo line in %s", to)
	}
	item.Path = to
	s.newResolver(ctx).attach(ctx, &item)
	etag := notes.ETag(newTo)
	s.publish(ctx, "todo.deleted", Item{Path: from, Line: rec.line, LineHash: rec.hash, Raw: rec.raw}, notes.ETag(newFrom))
	s.publish(ctx, "todo.created", item, etag)
	return MoveResult{Moved: true, From: from, To: to, Todo: item, ETag: etag}, nil
}

// Projects returns distinct project tokens with line counts and the matching
// project note when one exists.
func (s *Service) Projects(ctx context.Context) ([]NameCount, error) {
	counts, err := s.countTokens(ctx, func(t Todo) []string { return t.Projects })
	if err != nil {
		return nil, err
	}
	resolver := s.newResolver(ctx)
	for i := range counts {
		if link, ok := resolver.project(counts[i].Name); ok {
			counts[i].Note = &NoteLink{
				Ref: counts[i].Name, ID: link.ID, Path: link.Path, Title: link.Title,
				Resolution: link.Resolution,
			}
		}
	}
	return counts, nil
}

// ProjectList returns project notes with open and done todo counts.
func (s *Service) ProjectList(ctx context.Context) ([]ProjectSummary, error) {
	byKey := map[string]ProjectSummary{}
	if s.index != nil {
		rows, err := s.index.ProjectNotes(ctx)
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			if _, exists := byKey[row.Key]; exists {
				continue
			}
			byKey[row.Key] = ProjectSummary{Key: row.Key, ID: row.ID, Path: row.Path, Title: row.Title}
		}
	}
	files, err := s.todoFiles(ctx, "")
	if err != nil {
		return nil, err
	}
	for _, rel := range files {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		data, _, err := s.vault.Read(rel)
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				continue
			}
			return nil, err
		}
		doc, err := parseFile(data)
		if err != nil {
			continue
		}
		for _, rec := range doc.records {
			seen := map[string]bool{}
			for _, project := range rec.todo.Projects {
				key := index.NormalizeProjectKey(project)
				if key == "" || seen[key] {
					continue
				}
				seen[key] = true
				summary, ok := byKey[key]
				if !ok {
					summary = ProjectSummary{Key: key}
				}
				if rec.todo.Completed {
					summary.Done++
				} else {
					summary.Open++
				}
				byKey[key] = summary
			}
		}
	}
	out := make([]ProjectSummary, 0, len(byKey))
	for _, summary := range byKey {
		out = append(out, summary)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Key < out[j].Key })
	return out, nil
}

// linkResolver resolves todo tokens against the index for one request.
type linkResolver struct {
	index     *index.Index
	projects  map[string]ProjectLink
	noteCache map[string]*NoteLink
}

func (s *Service) newResolver(ctx context.Context) *linkResolver {
	r := &linkResolver{
		index:     s.index,
		projects:  map[string]ProjectLink{},
		noteCache: map[string]*NoteLink{},
	}
	if s.index == nil {
		return r
	}
	rows, err := s.index.ProjectNotes(ctx)
	if err != nil {
		s.logger.Warn("resolve project notes", "error", err)
		return r
	}
	for _, row := range rows {
		if _, exists := r.projects[row.Key]; exists {
			continue
		}
		r.projects[row.Key] = ProjectLink{
			Key: row.Key, ID: row.ID, Path: row.Path, Title: row.Title, Resolution: "resolved",
		}
	}
	return r
}

func (r *linkResolver) project(name string) (ProjectLink, bool) {
	link, ok := r.projects[index.NormalizeProjectKey(name)]
	return link, ok
}

func (r *linkResolver) resolveNote(ctx context.Context, ref string) *NoteLink {
	if cached, ok := r.noteCache[ref]; ok {
		return cached
	}
	link := &NoteLink{Ref: ref, Resolution: "unresolved"}
	if r.index != nil {
		var row index.Note
		var err error
		if isULID(ref) {
			row, err = r.index.NoteByID(ctx, ref)
		} else {
			clean, cleanErr := notes.CleanPath(ref)
			if cleanErr == nil {
				row, err = r.index.NoteByPath(ctx, clean)
			}
			if cleanErr != nil || err != nil {
				row, err = r.index.NoteByID(ctx, ref)
			}
		}
		if err == nil {
			link.ID = row.ID
			link.Path = row.Path
			link.Title = row.Title
			link.Resolution = "resolved"
		}
	}
	r.noteCache[ref] = link
	return link
}

func (r *linkResolver) attach(ctx context.Context, item *Item) {
	if item == nil {
		return
	}
	todo := Parse(item.Raw)
	var links Links
	seen := map[string]bool{}
	for _, project := range todo.Projects {
		key := index.NormalizeProjectKey(project)
		if key == "" || seen[key] {
			continue
		}
		seen[key] = true
		if link, ok := r.project(key); ok {
			link.Key = project
			links.Projects = append(links.Projects, link)
		} else {
			links.Projects = append(links.Projects, ProjectLink{Key: project, Resolution: "unresolved"})
		}
	}
	if ref := strings.TrimSpace(todo.Metadata["note"]); ref != "" {
		links.Note = r.resolveNote(ctx, ref)
	}
	if len(links.Projects) == 0 && links.Note == nil {
		item.Links = nil
		return
	}
	item.Links = &links
}

func isULID(value string) bool {
	if len(value) != 26 {
		return false
	}
	for i := 0; i < len(value); i++ {
		c := value[i]
		if (c >= '0' && c <= '9') || (c >= 'A' && c <= 'Z') {
			continue
		}
		return false
	}
	return true
}

// Contexts returns distinct context tokens with line counts.
func (s *Service) Contexts(ctx context.Context) ([]NameCount, error) {
	return s.countTokens(ctx, func(t Todo) []string { return t.Contexts })
}

func (s *Service) countTokens(ctx context.Context, pick func(Todo) []string) ([]NameCount, error) {
	files, err := s.todoFiles(ctx, "")
	if err != nil {
		return nil, err
	}
	counts := map[string]int{}
	for _, rel := range files {
		data, _, err := s.vault.Read(rel)
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				continue
			}
			return nil, err
		}
		doc, err := parseFile(data)
		if err != nil {
			continue
		}
		for _, rec := range doc.records {
			seen := map[string]bool{}
			for _, name := range pick(rec.todo) {
				if seen[name] {
					continue
				}
				seen[name] = true
				counts[name]++
			}
		}
	}
	out := make([]NameCount, 0, len(counts))
	for name, count := range counts {
		out = append(out, NameCount{Name: name, Count: count})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

func (s *Service) reindex(ctx context.Context, rel string) error {
	if s.notes == nil {
		return nil
	}
	if err := s.notes.ReindexFile(ctx, rel); err != nil {
		s.logger.Error("reindex todo file", "path", rel, "error", err)
		return fmt.Errorf("reindex %s: %w", rel, err)
	}
	return nil
}

func (s *Service) publish(ctx context.Context, kind string, item Item, etag string) {
	if s.events == nil {
		return
	}
	s.events.Publish(kind, map[string]any{
		"path":      item.Path,
		"line":      item.Line,
		"line_hash": item.LineHash,
		"raw":       item.Raw,
		"etag":      etag,
		"origin":    notes.OriginFromContext(ctx),
	})
}

func findRecord(doc fileDoc, line int) (lineRecord, bool) {
	for _, rec := range doc.records {
		if rec.line == line {
			return rec, true
		}
	}
	return lineRecord{}, false
}

func findInserted(doc fileDoc, rel, raw string, insertAt int) (Item, bool) {
	for _, rec := range doc.records {
		if rec.line == 0 {
			continue
		}
		// The inserted line starts at insertAt unless a leading newline was
		// added for a file without a trailing newline; match the raw text and
		// corresponding line number.
		if rec.raw == raw && (rec.start == insertAt || (insertAt > 0 && rec.start <= insertAt && insertAt <= rec.end)) {
			item := doc.item(rec)
			item.Path = rel
			return item, true
		}
	}
	for _, rec := range doc.records {
		if rec.raw == raw {
			item := doc.item(rec)
			item.Path = rel
			return item, true
		}
	}
	return Item{}, false
}

func candidates(doc fileDoc, rel string) []Candidate {
	out := make([]Candidate, 0, len(doc.records))
	for _, rec := range doc.records {
		out = append(out, Candidate{Line: rec.line, LineHash: rec.hash, Raw: rec.raw})
	}
	return out
}

func contains(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

func documentID(data []byte) string {
	doc, err := markdown.Parse(data)
	if err != nil {
		return ""
	}
	return doc.ID()
}

func detectEOL(data []byte) string {
	if i := bytes.IndexByte(data, '\n'); i > 0 && data[i-1] == '\r' {
		return "\r\n"
	}
	return "\n"
}

func insertBytes(data []byte, at int, insert []byte) []byte {
	out := make([]byte, 0, len(data)+len(insert))
	out = append(out, data[:at]...)
	out = append(out, insert...)
	out = append(out, data[at:]...)
	return out
}
