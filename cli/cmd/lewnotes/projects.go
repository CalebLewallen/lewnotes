package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"unicode"

	"github.com/caleblewallen/lewnotes/cli/client"
)

func normalizeProjectKey(raw string) (string, error) {
	key := strings.ToLower(strings.TrimSpace(raw))
	key = strings.TrimPrefix(key, "+")
	if key == "" {
		return "", &usageError{message: "project key cannot be empty"}
	}
	if strings.IndexFunc(key, unicode.IsSpace) >= 0 {
		return "", &usageError{message: "project key must not contain whitespace"}
	}
	return key, nil
}

func projectKeyFromTitle(title string) string {
	var b strings.Builder
	lastDash := false
	for _, r := range strings.ToLower(strings.TrimSpace(title)) {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			b.WriteRune(r)
			lastDash = false
		case !lastDash:
			b.WriteByte('-')
			lastDash = true
		}
	}
	key := strings.Trim(b.String(), "-")
	if key == "" {
		return "project"
	}
	return key
}

func projectHubTemplate(title, key string) string {
	return fmt.Sprintf("# %s\n\nProject key: `+%s`\n\n## Brief\n\nWhat this project is, why it matters, and what done looks like.\n\n## Decisions\n\n- \n\n## References\n\n- \n\n## Tasks\n\nAdd `+%s` tasks in a todo file and link their long-form notes with `note:<ref>`.\n",
		title, key, key)
}

func runProjectNew(a *app, args []string) int {
	fs := flag.NewFlagSet("project new", flag.ContinueOnError)
	keyFlag := fs.String("key", "", "project key for +key todo tokens; defaults to a slug of the title")
	folder := fs.String("folder", "projects", "folder inside the inbox")
	pathFlag := fs.String("path", "", "exact path inside the inbox")
	body := fs.String("body", "", "hub body; defaults to the project brief template")
	stdin := fs.Bool("stdin", false, "read the hub body from stdin")
	rest, err := parseCommandFlags(fs, args)
	if err != nil {
		return a.out.fail(err)
	}
	if err := requireArgs(rest, 1, "title"); err != nil {
		return a.out.fail(err)
	}
	if len(rest) > 1 {
		return a.out.fail(&usageError{message: "project new accepts one title; quote it if it contains spaces"})
	}
	if *stdin && *body != "" {
		return a.out.fail(&usageError{message: "use either --body or --stdin, not both"})
	}
	title := strings.TrimSpace(rest[0])
	if title == "" {
		return a.out.fail(&usageError{message: "title cannot be empty"})
	}
	var key string
	if strings.TrimSpace(*keyFlag) != "" {
		key, err = normalizeProjectKey(*keyFlag)
		if err != nil {
			return a.out.fail(err)
		}
	} else {
		key = projectKeyFromTitle(title)
	}
	notePath, err := noteDestination(title, *folder, *pathFlag)
	if err != nil {
		return a.out.fail(err)
	}
	content := *body
	if *stdin {
		data, readErr := io.ReadAll(io.LimitReader(os.Stdin, 10<<20))
		if readErr != nil {
			return a.out.fail(fmt.Errorf("read stdin: %w", readErr))
		}
		content = string(data)
	}
	if strings.TrimSpace(content) == "" {
		content = projectHubTemplate(title, key)
	} else if !strings.HasSuffix(content, "\n") {
		content += "\n"
	}

	if err := a.connect(true); err != nil {
		return a.out.fail(err)
	}
	ctx, cancel := contextWithTimeout(a.opts)
	defer cancel()
	note, err := a.c.CreateNote(ctx, client.CreateNoteInput{
		Path:        notePath,
		Content:     content,
		Frontmatter: map[string]any{"project": key, "title": title},
	})
	if err != nil {
		return a.out.fail(err)
	}
	return a.out.ok(note, func() {
		fmt.Fprintf(a.out.out, "Created project hub %s (+%s)\n", note.Path, key)
	})
}

func runProjectMark(a *app, args []string) int {
	rest, err := parseCommandFlags(flag.NewFlagSet("project mark", flag.ContinueOnError), args)
	if err != nil {
		return a.out.fail(err)
	}
	if err := requireArgs(rest, 2, "ref", "key"); err != nil {
		return a.out.fail(err)
	}
	if len(rest) > 2 {
		return a.out.fail(&usageError{message: "project mark takes a note ref and one key"})
	}
	key, err := normalizeProjectKey(rest[1])
	if err != nil {
		return a.out.fail(err)
	}
	if err := a.connect(true); err != nil {
		return a.out.fail(err)
	}
	ctx, cancel := contextWithTimeout(a.opts)
	defer cancel()
	note, err := resolveNote(ctx, a.c, rest[0])
	if err != nil {
		return a.out.fail(err)
	}
	updated, err := a.c.PatchNote(ctx, note.ID, []client.PatchOp{{
		Type:        "set_frontmatter",
		Frontmatter: map[string]any{"project": key},
	}}, note.ETag)
	if err != nil {
		return a.out.fail(err)
	}
	return a.out.ok(updated, func() {
		fmt.Fprintf(a.out.out, "Marked %s as project +%s\n", updated.Path, key)
	})
}

func runProjectUnmark(a *app, args []string) int {
	rest, err := parseCommandFlags(flag.NewFlagSet("project unmark", flag.ContinueOnError), args)
	if err != nil {
		return a.out.fail(err)
	}
	if err := requireArgs(rest, 1, "ref"); err != nil {
		return a.out.fail(err)
	}
	if len(rest) > 1 {
		return a.out.fail(&usageError{message: "project unmark takes one ref"})
	}
	if err := a.connect(true); err != nil {
		return a.out.fail(err)
	}
	ctx, cancel := contextWithTimeout(a.opts)
	defer cancel()
	note, err := resolveNote(ctx, a.c, rest[0])
	if err != nil {
		return a.out.fail(err)
	}
	updated, err := a.c.PatchNote(ctx, note.ID, []client.PatchOp{{
		Type:        "set_frontmatter",
		Frontmatter: map[string]any{"project": nil},
	}}, note.ETag)
	if err != nil {
		return a.out.fail(err)
	}
	return a.out.ok(updated, func() {
		fmt.Fprintf(a.out.out, "Removed project role from %s\n", updated.Path)
	})
}
