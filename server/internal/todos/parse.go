// Package todos parses and edits bare todo.txt lines in markdown todo files.
//
// Files are the source of truth and todo lines are addressed by (path, line).
// The parser keeps token spans so mutations change only the intended bytes:
// spacing, unknown key:value metadata, and trailing whitespace survive every
// edit.
package todos

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"regexp"
	"strings"
)

var datePattern = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)

// Todo is one parsed todo.txt line.
type Todo struct {
	Raw            string
	Completed      bool
	Priority       string
	CreationDate   string
	CompletionDate string
	Description    string
	Projects       []string
	Contexts       []string
	Due            string
	Metadata       map[string]string
}

// Fields is the JSON-facing parsed representation of a todo line.
type Fields struct {
	Completed      bool              `json:"completed"`
	Priority       string            `json:"priority,omitempty"`
	CreationDate   string            `json:"creation_date,omitempty"`
	CompletionDate string            `json:"completion_date,omitempty"`
	Description    string            `json:"description"`
	Projects       []string          `json:"projects"`
	Contexts       []string          `json:"contexts"`
	Due            string            `json:"due,omitempty"`
	Metadata       map[string]string `json:"metadata,omitempty"`
}

// Fields converts the parsed values into their stable JSON shape.
func (t Todo) Fields() Fields {
	return Fields{
		Completed:      t.Completed,
		Priority:       t.Priority,
		CreationDate:   t.CreationDate,
		CompletionDate: t.CompletionDate,
		Description:    t.Description,
		Projects:       append([]string{}, t.Projects...),
		Contexts:       append([]string{}, t.Contexts...),
		Due:            t.Due,
		Metadata:       t.Metadata,
	}
}

// Hash returns the stable content hash for one todo line.
func Hash(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

type span struct {
	start int
	end   int
}

type tokenKind int

const (
	tokenProject tokenKind = iota
	tokenContext
	tokenMetadata
)

type token struct {
	span
	kind  tokenKind
	text  string
	value string
	key   string
}

type parsedLine struct {
	raw              string
	completed        bool
	completionDate   string
	completionSpan   *span
	priority         string
	prioritySpan     *span
	creationDate     string
	creationSpan     *span
	descriptionStart int
	trailingStart    int
	tokens           []token
}

// Parse reads one todo line. It is intentionally lenient: every non-blank line
// in a todo file is a todo, and unknown tokens are preserved verbatim.
func Parse(raw string) Todo {
	p := parseLine(raw)
	return p.todo()
}

func parseLine(raw string) parsedLine {
	p := parsedLine{raw: raw, descriptionStart: 0, trailingStart: trailingWhitespaceStart(raw)}
	pos := 0

	if strings.HasPrefix(raw, "x ") {
		p.completed = true
		pos = 2
		if end := dateTokenAt(raw, pos); end > 0 {
			p.completionDate = raw[pos:end]
			p.completionSpan = &span{start: pos, end: end}
			pos = end
		}
		if start, end := tokenAfterSpace(raw, pos); start >= 0 && end > start {
			if dateTokenAt(raw, start) == end {
				p.creationDate = raw[start:end]
				p.creationSpan = &span{start: start, end: end}
				pos = end
			}
		}
		if pos < len(raw) && (raw[pos] == ' ' || raw[pos] == '\t') {
			pos++
		}
		p.descriptionStart = pos
	} else {
		if start, end := priorityAt(raw, 0); end > 0 {
			p.priority = raw[start+1 : end-1]
			p.prioritySpan = &span{start: start, end: end}
			pos = end
			if pos < len(raw) && (raw[pos] == ' ' || raw[pos] == '\t') {
				pos++
			}
		}
		if start, end := tokenAfterSpace(raw, pos); start >= 0 && (pos == 0 || start > 0) {
			// An open task's creation date is either at the start of the line
			// or directly after the priority token.
			if (pos == 0 && start == 0) || p.prioritySpan != nil {
				if dateTokenAt(raw, start) == end {
					p.creationDate = raw[start:end]
					p.creationSpan = &span{start: start, end: end}
					pos = end
					if pos < len(raw) && (raw[pos] == ' ' || raw[pos] == '\t') {
						pos++
					}
				}
			}
		}
		p.descriptionStart = pos
	}
	if p.descriptionStart > p.trailingStart {
		p.descriptionStart = p.trailingStart
	}

	for i := p.descriptionStart; i < p.trailingStart; {
		for i < p.trailingStart && (raw[i] == ' ' || raw[i] == '\t') {
			i++
		}
		start := i
		for i < p.trailingStart && raw[i] != ' ' && raw[i] != '\t' {
			i++
		}
		if start == i {
			break
		}
		text := raw[start:i]
		switch {
		case strings.HasPrefix(text, "+") && len(text) > 1:
			p.tokens = append(p.tokens, token{span: span{start, i}, kind: tokenProject, text: text, value: text[1:]})
		case strings.HasPrefix(text, "@") && len(text) > 1:
			p.tokens = append(p.tokens, token{span: span{start, i}, kind: tokenContext, text: text, value: text[1:]})
		default:
			if key, value, ok := splitMetadata(text); ok {
				p.tokens = append(p.tokens, token{span: span{start, i}, kind: tokenMetadata, text: text, value: value, key: key})
			}
		}
	}
	return p
}

func (p parsedLine) todo() Todo {
	t := Todo{
		Raw:            p.raw,
		Completed:      p.completed,
		Priority:       p.priority,
		CreationDate:   p.creationDate,
		CompletionDate: p.completionDate,
		Description:    strings.TrimSpace(p.raw[p.descriptionStart:p.trailingStart]),
		Projects:       []string{},
		Contexts:       []string{},
		Metadata:       map[string]string{},
	}
	for _, tok := range p.tokens {
		switch tok.kind {
		case tokenProject:
			t.Projects = append(t.Projects, tok.value)
		case tokenContext:
			t.Contexts = append(t.Contexts, tok.value)
		case tokenMetadata:
			t.Metadata[tok.key] = tok.value
			if tok.key == "due" {
				t.Due = tok.value
			}
		}
	}
	return t
}

func splitMetadata(text string) (string, string, bool) {
	idx := strings.IndexByte(text, ':')
	if idx <= 0 || idx == len(text)-1 {
		return "", "", false
	}
	key := text[:idx]
	for i := 0; i < len(key); i++ {
		c := key[i]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_' || c == '-' {
			continue
		}
		return "", "", false
	}
	// Avoid treating a bare URL scheme like "https://..." as metadata.
	if strings.HasPrefix(text[idx:], "://") {
		return "", "", false
	}
	return key, text[idx+1:], true
}

func trailingWhitespaceStart(raw string) int {
	end := len(raw)
	for end > 0 && (raw[end-1] == ' ' || raw[end-1] == '\t') {
		end--
	}
	return end
}

func dateTokenAt(raw string, pos int) int {
	if pos < 0 || pos+10 > len(raw) {
		return 0
	}
	if !datePattern.MatchString(raw[pos : pos+10]) {
		return 0
	}
	end := pos + 10
	if end < len(raw) && raw[end] != ' ' && raw[end] != '\t' {
		return 0
	}
	return end
}

func tokenAfterSpace(raw string, pos int) (int, int) {
	i := pos
	for i < len(raw) && (raw[i] == ' ' || raw[i] == '\t') {
		i++
	}
	if i >= len(raw) {
		return -1, -1
	}
	start := i
	for i < len(raw) && raw[i] != ' ' && raw[i] != '\t' {
		i++
	}
	return start, i
}

func priorityAt(raw string, pos int) (int, int) {
	if pos+3 > len(raw) || raw[pos] != '(' || raw[pos+2] != ')' {
		return 0, 0
	}
	if raw[pos+1] < 'A' || raw[pos+1] > 'Z' {
		return 0, 0
	}
	if pos+3 < len(raw) && raw[pos+3] != ' ' && raw[pos+3] != '\t' {
		return 0, 0
	}
	return pos, pos + 3
}

// ValidDate reports whether s is a YYYY-MM-DD calendar date.
func ValidDate(s string) bool {
	if !datePattern.MatchString(s) {
		return false
	}
	return true
}

// Change describes the mutations accepted by PATCH /api/v1/todos. Nil fields
// leave the corresponding part of the line untouched.
type Change struct {
	Completed   *bool
	Priority    *string
	Due         *string
	Description *string
	Note        *string
	AddProjects []string
	RmProjects  []string
	AddContexts []string
	RmContexts  []string
}

// Empty reports whether the change has no operations.
func (c Change) Empty() bool {
	return c.Completed == nil && c.Priority == nil && c.Due == nil && c.Description == nil && c.Note == nil &&
		len(c.AddProjects) == 0 && len(c.RmProjects) == 0 &&
		len(c.AddContexts) == 0 && len(c.RmContexts) == 0
}

// Apply performs a change against one raw todo line. today is the
// YYYY-MM-DD completion date used when marking a line done.
func Apply(raw string, change Change, today string) (string, error) {
	out := raw
	if change.Completed != nil {
		var err error
		out, err = setCompleted(out, *change.Completed, today)
		if err != nil {
			return "", err
		}
	}
	if change.Priority != nil {
		var err error
		out, err = setPriority(out, *change.Priority)
		if err != nil {
			return "", err
		}
	}
	if change.Description != nil {
		// Replace the description before token edits so due/project/context
		// changes still apply when a label edit carries the existing tokens.
		out = setDescription(out, *change.Description)
	}
	if change.Due != nil {
		var err error
		out, err = setDue(out, *change.Due)
		if err != nil {
			return "", err
		}
	}
	if change.Note != nil {
		var err error
		out, err = setNote(out, *change.Note)
		if err != nil {
			return "", err
		}
	}
	for _, project := range change.RmProjects {
		name, err := tokenName(project)
		if err != nil {
			return "", err
		}
		out = removeToken(out, tokenProject, name, '+')
	}
	for _, project := range change.AddProjects {
		name, err := tokenName(project)
		if err != nil {
			return "", err
		}
		out = addToken(out, tokenProject, name, '+')
	}
	for _, context := range change.RmContexts {
		name, err := tokenName(context)
		if err != nil {
			return "", err
		}
		out = removeToken(out, tokenContext, name, '@')
	}
	for _, context := range change.AddContexts {
		name, err := tokenName(context)
		if err != nil {
			return "", err
		}
		out = addToken(out, tokenContext, name, '@')
	}
	return out, nil
}

func setCompleted(raw string, completed bool, today string) (string, error) {
	p := parseLine(raw)
	if completed == p.completed {
		return raw, nil
	}
	if completed {
		if !ValidDate(today) {
			return "", fmt.Errorf("completion date %q is not YYYY-MM-DD", today)
		}
		rest := raw
		if p.prioritySpan != nil {
			rest = removeSpanWithSpace(raw, p.prioritySpan.start, p.prioritySpan.end)
		}
		return "x " + today + " " + rest, nil
	}
	if p.completionSpan != nil {
		return removeSpanWithSpace(raw, 0, p.completionSpan.end), nil
	}
	return strings.TrimPrefix(raw, "x "), nil
}

func setPriority(raw, priority string) (string, error) {
	if priority != "" && (len(priority) != 1 || priority[0] < 'A' || priority[0] > 'Z') {
		return "", fmt.Errorf("priority %q must be one uppercase letter A-Z", priority)
	}
	p := parseLine(raw)
	if priority == "" {
		if p.prioritySpan == nil {
			return raw, nil
		}
		return removeSpanWithSpace(raw, p.prioritySpan.start, p.prioritySpan.end), nil
	}
	if p.completed {
		return "", fmt.Errorf("completed todos cannot carry a priority; mark it undone first")
	}
	if p.prioritySpan != nil {
		return raw[:p.prioritySpan.start] + "(" + priority + ")" + raw[p.prioritySpan.end:], nil
	}
	return "(" + priority + ") " + raw, nil
}

func setDue(raw, due string) (string, error) {
	if due != "" && !ValidDate(due) {
		return "", fmt.Errorf("due date %q must be YYYY-MM-DD", due)
	}
	p := parseLine(raw)
	for _, tok := range p.tokens {
		if tok.kind != tokenMetadata || tok.key != "due" {
			continue
		}
		if due == "" {
			return removeSpanWithSpace(raw, tok.start, tok.end), nil
		}
		return raw[:tok.start] + "due:" + due + raw[tok.end:], nil
	}
	if due == "" {
		return raw, nil
	}
	return insertBeforeTrailing(raw, p.trailingStart, "due:"+due), nil
}

// setNote sets or clears the note:<ref> metadata token without touching any
// other bytes on the line. The ref is a note id or vault-relative path.
func setNote(raw, note string) (string, error) {
	note = strings.TrimSpace(note)
	if strings.ContainsAny(note, " \t\r\n") {
		return "", fmt.Errorf("note reference %q must not contain whitespace", note)
	}
	p := parseLine(raw)
	for _, tok := range p.tokens {
		if tok.kind != tokenMetadata || tok.key != "note" {
			continue
		}
		if note == "" {
			return removeSpanWithSpace(raw, tok.start, tok.end), nil
		}
		return raw[:tok.start] + "note:" + note + raw[tok.end:], nil
	}
	if note == "" {
		return raw, nil
	}
	return insertBeforeTrailing(raw, p.trailingStart, "note:"+note), nil
}

func setDescription(raw, description string) string {
	if strings.ContainsAny(description, "\r\n") {
		// The caller should validate; keep the line intact rather than split it.
		return raw
	}
	p := parseLine(raw)
	description = strings.TrimSpace(description)
	return raw[:p.descriptionStart] + description + raw[p.trailingStart:]
}

func addToken(raw string, kind tokenKind, name string, prefix byte) string {
	p := parseLine(raw)
	for _, tok := range p.tokens {
		if tok.kind == kind && tok.value == name {
			return raw
		}
	}
	return insertBeforeTrailing(raw, p.trailingStart, string(prefix)+name)
}

func removeToken(raw string, kind tokenKind, name string, prefix byte) string {
	for {
		p := parseLine(raw)
		found := false
		for _, tok := range p.tokens {
			if tok.kind == kind && tok.value == name {
				raw = removeSpanWithSpace(raw, tok.start, tok.end)
				found = true
				break
			}
		}
		if !found {
			return raw
		}
	}
}

func tokenName(value string) (string, error) {
	name := strings.TrimSpace(value)
	name = strings.TrimLeft(name, "+@")
	if name == "" || strings.ContainsAny(name, " \t\r\n") {
		return "", fmt.Errorf("todo token %q is not valid", value)
	}
	return name, nil
}

// insertBeforeTrailing appends token before the line's trailing whitespace,
// adding a single separating space when the preceding text needs one.
func insertBeforeTrailing(raw string, trailingStart int, token string) string {
	before := raw[:trailingStart]
	separator := ""
	if before != "" && before[len(before)-1] != ' ' && before[len(before)-1] != '\t' {
		separator = " "
	}
	return before + separator + token + raw[trailingStart:]
}

// removeSpanWithSpace removes [start:end] plus one adjacent separating space so
// removing a token does not leave an obvious double space. The rest of the
// whitespace and all untouched bytes are preserved.
func removeSpanWithSpace(raw string, start, end int) string {
	if start > 0 && (raw[start-1] == ' ' || raw[start-1] == '\t') {
		start--
	} else if end < len(raw) && (raw[end] == ' ' || raw[end] == '\t') {
		end++
	}
	return raw[:start] + raw[end:]
}
