package main

import (
	"context"
	"flag"
	"fmt"
	"strconv"
	"strings"

	"github.com/caleblewallen/lewnotes/cli/client"
)

type stringListFlag []string

func (s *stringListFlag) String() string { return strings.Join(*s, ",") }

func (s *stringListFlag) Set(value string) error {
	*s = append(*s, value)
	return nil
}

func todoFileArg(file string) string {
	clean := strings.TrimSpace(strings.ReplaceAll(file, `\`, "/"))
	clean = strings.TrimPrefix(clean, "/")
	if clean != "" && !strings.HasSuffix(strings.ToLower(clean), ".md") {
		clean += ".md"
	}
	return clean
}

func todoTarget(arg string) (string, int, error) {
	idx := strings.LastIndex(arg, ":")
	if idx <= 0 || idx == len(arg)-1 {
		return "", 0, &usageError{message: "todo target must be <file>:<line>"}
	}
	file := todoFileArg(arg[:idx])
	line, err := strconv.Atoi(arg[idx+1:])
	if err != nil || line <= 0 {
		return "", 0, &usageError{message: "todo line must be a positive integer"}
	}
	return file, line, nil
}

// todoFileETag returns the current note ETag, or "" when the file does not
// exist yet (creating a new todo file does not need If-Match).
func todoFileETag(ctx context.Context, c *client.Client, file string) (string, error) {
	note, err := c.GetNoteByPath(ctx, todoFileArg(file))
	if err != nil {
		if isNotFound(err) {
			return "", nil
		}
		return "", err
	}
	return note.ETag, nil
}

func runTodoList(a *app, args []string) int {
	fs := flag.NewFlagSet("todo list", flag.ContinueOnError)
	status := fs.String("status", "", "open, done, or all")
	project := fs.String("project", "", "project token filter")
	contextName := fs.String("context", "", "context token filter")
	priority := fs.String("priority", "", "priority letter filter")
	dueBefore := fs.String("due-before", "", "only todos due before YYYY-MM-DD")
	file := fs.String("file", "", "only one todo file")
	query := fs.String("q", "", "substring search in raw lines")
	rest, err := parseCommandFlags(fs, args)
	if err != nil {
		return a.out.fail(err)
	}
	if len(rest) != 0 {
		return a.out.fail(&usageError{message: "todo list takes no positional arguments"})
	}
	if err := a.connect(true); err != nil {
		return a.out.fail(err)
	}
	ctx, cancel := contextWithTimeout(a.opts)
	defer cancel()
	result, err := a.c.ListTodos(ctx, client.TodoFilter{
		Status:    *status,
		Project:   *project,
		Context:   *contextName,
		Priority:  *priority,
		DueBefore: *dueBefore,
		File:      todoFileArg(*file),
		Query:     *query,
	})
	if err != nil {
		return a.out.fail(err)
	}
	items := make([]any, 0, len(result.Todos))
	for _, todo := range result.Todos {
		items = append(items, todo)
	}
	return a.out.list(items, func() {
		for _, todo := range result.Todos {
			fmt.Fprintf(a.out.out, "%s:%d\t%s\n", todo.Path, todo.Line, todo.Raw)
		}
	})
}

func noteRefValue(raw string) (string, error) {
	ref := strings.TrimSpace(raw)
	if ref != "" && strings.ContainsAny(ref, " \t\r\n") {
		return "", &usageError{message: "note reference must not contain whitespace"}
	}
	return ref, nil
}

func appendNoteToken(text, ref string) string {
	if ref == "" {
		return text
	}
	return strings.TrimSpace(text) + " note:" + ref
}

func runTodoAdd(a *app, args []string) int {
	fs := flag.NewFlagSet("todo add", flag.ContinueOnError)
	file := fs.String("file", "todo.md", "todo file")
	line := fs.Int("line", 0, "insert relative to this existing line")
	above := fs.Bool("above", false, "insert above the target line, or at the top")
	note := fs.String("note", "", "link a description note by id or path")
	rest, err := parseCommandFlags(fs, args)
	if err != nil {
		return a.out.fail(err)
	}
	if err := requireArgs(rest, 1, "text"); err != nil {
		return a.out.fail(err)
	}
	ref, err := noteRefValue(*note)
	if err != nil {
		return a.out.fail(err)
	}
	text := appendNoteToken(strings.Join(rest, " "), ref)
	if err := a.connect(true); err != nil {
		return a.out.fail(err)
	}
	ctx, cancel := contextWithTimeout(a.opts)
	defer cancel()
	target := todoFileArg(*file)
	etag, err := todoFileETag(ctx, a.c, target)
	if err != nil {
		return a.out.fail(err)
	}
	result, err := a.c.AddTodo(ctx, client.AddTodoInput{
		File: target, Line: *line, Text: text, Above: *above,
	}, etag)
	if err != nil {
		return a.out.fail(err)
	}
	return a.out.ok(result, func() {
		fmt.Fprintf(a.out.out, "Added %s:%d\t%s\n", result.Todo.Path, result.Todo.Line, result.Todo.Raw)
	})
}

func runTodoDone(a *app, args []string, completed bool) int {
	fs := flag.NewFlagSet("todo done", flag.ContinueOnError)
	lineHash := fs.String("line-hash", "", "expected line hash from todo list --json")
	rest, err := parseCommandFlags(fs, args)
	if err != nil {
		return a.out.fail(err)
	}
	if err := requireArgs(rest, 1, "target"); err != nil {
		return a.out.fail(err)
	}
	if len(rest) > 1 {
		return a.out.fail(&usageError{message: "todo done/undone takes one <file>:<line> target"})
	}
	file, line, err := todoTarget(rest[0])
	if err != nil {
		return a.out.fail(err)
	}
	if err := a.connect(true); err != nil {
		return a.out.fail(err)
	}
	ctx, cancel := contextWithTimeout(a.opts)
	defer cancel()
	etag, err := todoFileETag(ctx, a.c, file)
	if err != nil {
		return a.out.fail(err)
	}
	result, err := a.c.PatchTodo(ctx, client.PatchTodoInput{
		File: file, Line: line, LineHash: *lineHash,
		Set: &client.TodoSet{Completed: &completed},
	}, etag)
	if err != nil {
		return a.out.fail(err)
	}
	verb := "Completed"
	if !completed {
		verb = "Reopened"
	}
	return a.out.ok(result, func() {
		fmt.Fprintf(a.out.out, "%s %s:%d\t%s\n", verb, result.Todo.Path, result.Todo.Line, result.Todo.Raw)
	})
}

func runTodoEdit(a *app, args []string) int {
	fs := flag.NewFlagSet("todo edit", flag.ContinueOnError)
	var sets stringListFlag
	var addProjects, rmProjects, addContexts, rmContexts stringListFlag
	fs.Var(&sets, "set", "set KEY=VALUE (completed, priority, due, description); repeatable")
	fs.Var(&addProjects, "add-project", "add a +project token; repeatable")
	fs.Var(&rmProjects, "rm-project", "remove a +project token; repeatable")
	fs.Var(&addContexts, "add-context", "add an @context token; repeatable")
	fs.Var(&rmContexts, "rm-context", "remove an @context token; repeatable")
	note := fs.String("note", "", "link a description note by id or path")
	clearNote := fs.Bool("clear-note", false, "remove the description note link")
	lineHash := fs.String("line-hash", "", "expected line hash from todo list --json")
	rest, err := parseCommandFlags(fs, args)
	if err != nil {
		return a.out.fail(err)
	}
	if err := requireArgs(rest, 1, "target"); err != nil {
		return a.out.fail(err)
	}
	if len(rest) > 1 {
		return a.out.fail(&usageError{message: "todo edit takes one <file>:<line> target"})
	}
	file, line, err := todoTarget(rest[0])
	if err != nil {
		return a.out.fail(err)
	}
	set := &client.TodoSet{}
	hasSet := false
	if *note != "" && *clearNote {
		return a.out.fail(&usageError{message: "todo edit takes --note or --clear-note, not both"})
	}
	if *note != "" {
		ref, err := noteRefValue(*note)
		if err != nil {
			return a.out.fail(err)
		}
		set.Note = &ref
		hasSet = true
	}
	if *clearNote {
		empty := ""
		set.Note = &empty
		hasSet = true
	}
	for _, assignment := range sets {
		key, value, ok := strings.Cut(assignment, "=")
		if !ok {
			return a.out.fail(&usageError{message: fmt.Sprintf("--set %q must be KEY=VALUE", assignment)})
		}
		switch strings.ToLower(strings.TrimSpace(key)) {
		case "completed":
			parsed, err := strconv.ParseBool(strings.TrimSpace(value))
			if err != nil {
				return a.out.fail(&usageError{message: "--set completed must be true or false"})
			}
			set.Completed = &parsed
		case "priority":
			set.Priority = &value
		case "due":
			set.Due = &value
		case "description":
			set.Description = &value
		case "note":
			ref, err := noteRefValue(value)
			if err != nil {
				return a.out.fail(err)
			}
			set.Note = &ref
		default:
			return a.out.fail(&usageError{message: fmt.Sprintf("unknown --set key %q (completed, priority, due, description, note)", key)})
		}
		hasSet = true
	}
	if !hasSet && len(addProjects) == 0 && len(rmProjects) == 0 && len(addContexts) == 0 && len(rmContexts) == 0 {
		return a.out.fail(&usageError{message: "todo edit needs --set or a project/context change"})
	}
	var setPtr *client.TodoSet
	if hasSet {
		setPtr = set
	}
	if err := a.connect(true); err != nil {
		return a.out.fail(err)
	}
	ctx, cancel := contextWithTimeout(a.opts)
	defer cancel()
	etag, err := todoFileETag(ctx, a.c, file)
	if err != nil {
		return a.out.fail(err)
	}
	result, err := a.c.PatchTodo(ctx, client.PatchTodoInput{
		File: file, Line: line, LineHash: *lineHash, Set: setPtr,
		AddProjects: []string(addProjects),
		RmProjects:  []string(rmProjects),
		AddContexts: []string(addContexts),
		RmContexts:  []string(rmContexts),
	}, etag)
	if err != nil {
		return a.out.fail(err)
	}
	return a.out.ok(result, func() {
		fmt.Fprintf(a.out.out, "Updated %s:%d\t%s\n", result.Todo.Path, result.Todo.Line, result.Todo.Raw)
	})
}

func runProjectList(a *app, args []string) int {
	rest, err := parseCommandFlags(flag.NewFlagSet("project list", flag.ContinueOnError), args)
	if err != nil {
		return a.out.fail(err)
	}
	if len(rest) != 0 {
		return a.out.fail(&usageError{message: "project list takes no positional arguments"})
	}
	if err := a.connect(true); err != nil {
		return a.out.fail(err)
	}
	ctx, cancel := contextWithTimeout(a.opts)
	defer cancel()
	projects, err := a.c.ListProjects(ctx)
	if err != nil {
		return a.out.fail(err)
	}
	items := make([]any, 0, len(projects))
	for _, project := range projects {
		items = append(items, project)
	}
	return a.out.list(items, func() {
		for _, project := range projects {
			fmt.Fprintf(a.out.out, "%s\t%s\t%d open, %d done\n", project.Key, project.Path, project.Open, project.Done)
		}
	})
}

func runTodoProjects(a *app, args []string, contexts bool) int {
	name := "todo projects"
	if contexts {
		name = "todo contexts"
	}
	rest, err := parseCommandFlags(flag.NewFlagSet(name, flag.ContinueOnError), args)
	if err != nil {
		return a.out.fail(err)
	}
	if len(rest) != 0 {
		return a.out.fail(&usageError{message: name + " takes no positional arguments"})
	}
	if err := a.connect(true); err != nil {
		return a.out.fail(err)
	}
	ctx, cancel := contextWithTimeout(a.opts)
	defer cancel()
	var counts []client.TodoCount
	if contexts {
		counts, err = a.c.TodoContexts(ctx)
	} else {
		counts, err = a.c.TodoProjects(ctx)
	}
	if err != nil {
		return a.out.fail(err)
	}
	items := make([]any, 0, len(counts))
	for _, count := range counts {
		items = append(items, count)
	}
	return a.out.list(items, func() {
		for _, count := range counts {
			fmt.Fprintf(a.out.out, "%s\t%d\n", count.Name, count.Count)
		}
	})
}
