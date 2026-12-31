package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path"
	"sort"
	"strings"

	"github.com/caleblewallen/lewnotes/cli/client"
)

func runBoardList(a *app, args []string) int {
	rest, err := parseCommandFlags(flag.NewFlagSet("board list", flag.ContinueOnError), args)
	if err != nil {
		return a.out.fail(err)
	}
	if len(rest) != 0 {
		return a.out.fail(&usageError{message: "board list takes no positional arguments"})
	}
	if err := a.connect(true); err != nil {
		return a.out.fail(err)
	}
	ctx, cancel := contextWithTimeout(a.opts)
	defer cancel()
	result, err := a.c.ListWhiteboards(ctx)
	if err != nil {
		return a.out.fail(err)
	}
	items := make([]any, 0, len(result.Whiteboards))
	for _, board := range result.Whiteboards {
		items = append(items, board)
	}
	return a.out.list(items, func() {
		for _, board := range result.Whiteboards {
			fmt.Fprintf(a.out.out, "%s\t%d elements\t%d bytes\n", board.Path, board.ElementCount, board.Size)
		}
	})
}

func runBoardNew(a *app, args []string) int {
	rest, err := parseCommandFlags(flag.NewFlagSet("board new", flag.ContinueOnError), args)
	if err != nil {
		return a.out.fail(err)
	}
	if err := requireArgs(rest, 1, "path"); err != nil {
		return a.out.fail(err)
	}
	if len(rest) > 1 {
		return a.out.fail(&usageError{message: "board new takes one path; quote it if it contains spaces"})
	}
	if err := a.connect(true); err != nil {
		return a.out.fail(err)
	}
	ctx, cancel := contextWithTimeout(a.opts)
	defer cancel()
	board, err := a.c.CreateWhiteboard(ctx, rest[0])
	if err != nil {
		return a.out.fail(err)
	}
	return a.out.ok(board, func() {
		fmt.Fprintf(a.out.out, "Created %s\n", board.Path)
	})
}

func runBoardShow(a *app, args []string) int {
	rest, err := parseCommandFlags(flag.NewFlagSet("board show", flag.ContinueOnError), args)
	if err != nil {
		return a.out.fail(err)
	}
	if err := requireArgs(rest, 1, "ref"); err != nil {
		return a.out.fail(err)
	}
	if len(rest) > 1 {
		return a.out.fail(&usageError{message: "board show takes one ref"})
	}
	if err := a.connect(true); err != nil {
		return a.out.fail(err)
	}
	ctx, cancel := contextWithTimeout(a.opts)
	defer cancel()
	board, err := resolveBoard(ctx, a.c, rest[0])
	if err != nil {
		return a.out.fail(err)
	}
	return a.out.ok(board, func() {
		var formatted bytes.Buffer
		if err := json.Indent(&formatted, board.Scene, "", "  "); err != nil {
			fmt.Fprintln(a.out.out, string(board.Scene))
			return
		}
		fmt.Fprintln(a.out.out, formatted.String())
	})
}

func runBoardInfo(a *app, args []string) int {
	rest, err := parseCommandFlags(flag.NewFlagSet("board info", flag.ContinueOnError), args)
	if err != nil {
		return a.out.fail(err)
	}
	if err := requireArgs(rest, 1, "ref"); err != nil {
		return a.out.fail(err)
	}
	if len(rest) > 1 {
		return a.out.fail(&usageError{message: "board info takes one ref"})
	}
	if err := a.connect(true); err != nil {
		return a.out.fail(err)
	}
	ctx, cancel := contextWithTimeout(a.opts)
	defer cancel()
	board, err := resolveBoardSummary(ctx, a.c, rest[0])
	if err != nil {
		return a.out.fail(err)
	}
	return a.out.ok(board, func() {
		fmt.Fprintf(a.out.out, "%s\n", board.Path)
		fmt.Fprintf(a.out.out, "etag: %s\n", board.ETag)
		fmt.Fprintf(a.out.out, "elements: %d\n", board.ElementCount)
		fmt.Fprintf(a.out.out, "size: %d bytes\n", board.Size)
		fmt.Fprintf(a.out.out, "files: %t\n", board.HasFiles)
		fmt.Fprintf(a.out.out, "updated: %s\n", board.UpdatedAt)
	})
}

func runBoardReplace(a *app, args []string) int {
	fs := flag.NewFlagSet("board replace", flag.ContinueOnError)
	file := fs.String("file", "", "read the replacement scene from a local file")
	fromStdin := fs.Bool("stdin", false, "read the replacement scene from stdin")
	etag := fs.String("etag", "", "expected ETag from board show")
	rest, err := parseCommandFlags(fs, args)
	if err != nil {
		return a.out.fail(err)
	}
	if err := requireArgs(rest, 1, "ref"); err != nil {
		return a.out.fail(err)
	}
	if len(rest) > 1 {
		return a.out.fail(&usageError{message: "board replace takes one ref"})
	}
	hasFile := strings.TrimSpace(*file) != ""
	if hasFile == *fromStdin {
		return a.out.fail(&usageError{message: "pass exactly one of --file or --stdin"})
	}
	if strings.TrimSpace(*etag) == "" {
		return a.out.fail(&usageError{message: "--etag is required; read one from board show"})
	}
	var scene []byte
	if hasFile {
		scene, err = os.ReadFile(*file)
		if err != nil {
			return a.out.fail(fmt.Errorf("read scene file: %w", err))
		}
	} else {
		scene, err = io.ReadAll(os.Stdin)
		if err != nil {
			return a.out.fail(fmt.Errorf("read scene from stdin: %w", err))
		}
	}
	if len(bytes.TrimSpace(scene)) == 0 {
		return a.out.fail(&usageError{message: "whiteboard scene is empty"})
	}
	if err := a.connect(true); err != nil {
		return a.out.fail(err)
	}
	ctx, cancel := contextWithTimeout(a.opts)
	defer cancel()
	board, err := resolveBoardSummary(ctx, a.c, rest[0])
	if err != nil {
		return a.out.fail(err)
	}
	updated, err := a.c.UpdateWhiteboard(ctx, board.Path, scene, strings.TrimSpace(*etag))
	if err != nil {
		return a.out.fail(err)
	}
	return a.out.ok(updated, func() {
		fmt.Fprintf(a.out.out, "Saved %s\n", updated.Path)
	})
}

func runBoardRemove(a *app, args []string) int {
	fs := flag.NewFlagSet("board rm", flag.ContinueOnError)
	yes := fs.Bool("yes", false, "confirm deletion")
	rest, err := parseCommandFlags(fs, args)
	if err != nil {
		return a.out.fail(err)
	}
	if err := requireArgs(rest, 1, "ref"); err != nil {
		return a.out.fail(err)
	}
	if len(rest) > 1 {
		return a.out.fail(&usageError{message: "board rm takes one ref"})
	}
	if !*yes && !stdinIsTerminal() {
		return a.out.fail(&usageError{message: "refusing to delete without --yes when stdin is not a terminal"})
	}
	if err := a.connect(true); err != nil {
		return a.out.fail(err)
	}
	ctx, cancel := contextWithTimeout(a.opts)
	defer cancel()
	board, err := resolveBoardSummary(ctx, a.c, rest[0])
	if err != nil {
		return a.out.fail(err)
	}
	result, err := a.c.DeleteWhiteboard(ctx, board.Path, board.ETag)
	if err != nil {
		return a.out.fail(err)
	}
	return a.out.ok(result, func() {
		fmt.Fprintf(a.out.out, "Moved %s to %s\n", board.Path, result.TrashPath)
	})
}

func runBoardMove(a *app, args []string) int {
	fs := flag.NewFlagSet("board mv", flag.ContinueOnError)
	noRewrite := fs.Bool("no-rewrite", false, "do not rewrite inbound embeds")
	rest, err := parseCommandFlags(fs, args)
	if err != nil {
		return a.out.fail(err)
	}
	if err := requireArgs(rest, 2, "ref", "new-path"); err != nil {
		return a.out.fail(err)
	}
	if len(rest) > 2 {
		return a.out.fail(&usageError{message: "board mv takes a ref and one new path"})
	}
	newPath := strings.TrimPrefix(strings.TrimSpace(rest[1]), "/")
	if newPath == "" {
		return a.out.fail(&usageError{message: "new path cannot be empty"})
	}
	if err := a.connect(true); err != nil {
		return a.out.fail(err)
	}
	ctx, cancel := contextWithTimeout(a.opts)
	defer cancel()
	board, err := resolveBoardSummary(ctx, a.c, rest[0])
	if err != nil {
		return a.out.fail(err)
	}
	result, err := a.c.MoveWhiteboard(ctx, board.Path, newPath, !*noRewrite)
	if err != nil {
		return a.out.fail(err)
	}
	return a.out.ok(result, func() {
		fmt.Fprintf(a.out.out, "Moved to %s; %d link(s) rewritten\n", result.Whiteboard.Path, result.LinksRewritten)
	})
}

// resolveBoard accepts an exact path, a unique path suffix, or a unique
// basename. Exact matches win over suffix matches.
func resolveBoard(ctx context.Context, c *client.Client, ref string) (client.Board, error) {
	board, err := resolveBoardSummary(ctx, c, ref)
	if err != nil {
		return client.Board{}, err
	}
	return c.GetWhiteboard(ctx, board.Path)
}

func resolveBoardSummary(ctx context.Context, c *client.Client, ref string) (client.BoardSummary, error) {
	ref = strings.TrimSpace(strings.TrimPrefix(strings.ReplaceAll(ref, `\`, "/"), "/"))
	if ref == "" {
		return client.BoardSummary{}, &usageError{message: "whiteboard reference is required"}
	}
	list, err := c.ListWhiteboards(ctx)
	if err != nil {
		return client.BoardSummary{}, err
	}
	target := strings.TrimSuffix(ref, ".excalidraw")
	lowerTarget := strings.ToLower(target)

	for _, board := range list.Whiteboards {
		boardPath := strings.TrimPrefix(strings.TrimSuffix(board.Path, ".excalidraw"), "/")
		if strings.EqualFold(board.Path, ref) || strings.EqualFold(boardPath, target) {
			return board, nil
		}
	}

	matches := map[string]client.BoardSummary{}
	for _, board := range list.Whiteboards {
		boardPath := strings.TrimPrefix(strings.TrimSuffix(board.Path, ".excalidraw"), "/")
		lowerPath := strings.ToLower(boardPath)
		base := strings.ToLower(path.Base(boardPath))
		if strings.HasSuffix(lowerPath, "/"+lowerTarget) || (!strings.Contains(ref, "/") && base == lowerTarget) {
			matches[board.Path] = board
		}
	}
	if len(matches) == 0 {
		return client.BoardSummary{}, fmt.Errorf("no whiteboard matches %q", ref)
	}
	if len(matches) > 1 {
		candidates := make([]string, 0, len(matches))
		for candidate := range matches {
			candidates = append(candidates, candidate)
		}
		sort.Strings(candidates)
		return client.BoardSummary{}, &ambiguousError{Ref: ref, Candidates: candidates}
	}
	for _, board := range matches {
		return board, nil
	}
	return client.BoardSummary{}, fmt.Errorf("no whiteboard matches %q", ref)
}
