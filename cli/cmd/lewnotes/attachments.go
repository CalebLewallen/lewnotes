package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/caleblewallen/lewnotes/cli/client"
)

func runAttach(a *app, args []string) int {
	fs := flag.NewFlagSet("attach", flag.ContinueOnError)
	folder := fs.String("folder", "", "subfolder inside the attachments folder")
	rest, err := parseCommandFlags(fs, args)
	if err != nil {
		return a.out.fail(err)
	}
	if err := requireArgs(rest, 1, "file"); err != nil {
		return a.out.fail(err)
	}
	if len(rest) > 1 {
		return a.out.fail(&usageError{message: "attach takes exactly one file"})
	}
	localPath := rest[0]
	info, err := os.Stat(localPath)
	if err != nil {
		return a.out.fail(fmt.Errorf("read %s: %w", localPath, err))
	}
	if info.IsDir() {
		return a.out.fail(&usageError{message: fmt.Sprintf("%s is a directory; pass a file", localPath)})
	}
	file, err := os.Open(localPath)
	if err != nil {
		return a.out.fail(fmt.Errorf("open %s: %w", localPath, err))
	}
	defer file.Close()

	if err := a.connect(true); err != nil {
		return a.out.fail(err)
	}
	ctx, cancel := contextWithTimeout(a.opts)
	defer cancel()
	result, err := a.c.UploadAttachment(ctx, file, filepath.Base(localPath), *folder)
	if err != nil {
		return a.out.fail(err)
	}
	return a.out.ok(result, func() {
		fmt.Fprintf(a.out.out, "Uploaded %s (%d bytes, %s)\n%s\n", result.Path, result.Size, result.MIME, result.Markdown)
	})
}

func runAttachRemove(a *app, args []string) int {
	fs := flag.NewFlagSet("attach rm", flag.ContinueOnError)
	yes := fs.Bool("yes", false, "confirm deletion")
	rest, err := parseCommandFlags(fs, args)
	if err != nil {
		return a.out.fail(err)
	}
	if err := requireArgs(rest, 1, "path"); err != nil {
		return a.out.fail(err)
	}
	if len(rest) > 1 {
		return a.out.fail(&usageError{message: "attach rm takes one path"})
	}
	if !*yes && !stdinIsTerminal() {
		return a.out.fail(&usageError{message: "refusing to delete without --yes when stdin is not a terminal"})
	}
	if err := a.connect(true); err != nil {
		return a.out.fail(err)
	}
	ctx, cancel := contextWithTimeout(a.opts)
	defer cancel()
	info, err := resolveAttachment(ctx, a.c, rest[0])
	if err != nil {
		return a.out.fail(err)
	}
	result, err := a.c.DeleteAttachment(ctx, info.Path, info.ETag)
	if err != nil {
		return a.out.fail(err)
	}
	return a.out.ok(result, func() {
		fmt.Fprintf(a.out.out, "Moved %s to %s\n", info.Path, result.TrashPath)
	})
}

// resolveAttachment accepts an exact vault path, a unique path suffix, or a
// unique filename. Exact paths are checked first and need not be indexed.
func resolveAttachment(ctx context.Context, c *client.Client, ref string) (client.AttachmentInfo, error) {
	ref = strings.TrimSpace(strings.TrimPrefix(strings.ReplaceAll(ref, `\`, "/"), "/"))
	if ref == "" {
		return client.AttachmentInfo{}, &usageError{message: "attachment path is required"}
	}
	info, err := c.AttachmentInfo(ctx, ref)
	if err == nil {
		return info, nil
	}
	if !isNotFound(err) {
		return client.AttachmentInfo{}, err
	}

	list, err := c.ListAttachments(ctx, nil)
	if err != nil {
		return client.AttachmentInfo{}, err
	}
	target := strings.ToLower(ref)
	matches := map[string]client.AttachmentSummary{}
	for _, attachment := range list.Attachments {
		attachmentPath := strings.TrimPrefix(attachment.Path, "/")
		lowerPath := strings.ToLower(attachmentPath)
		base := strings.ToLower(path.Base(attachmentPath))
		if lowerPath == target || strings.HasSuffix(lowerPath, "/"+target) ||
			(!strings.Contains(ref, "/") && base == target) {
			matches[attachmentPath] = attachment
		}
	}
	if len(matches) == 0 {
		return client.AttachmentInfo{}, fmt.Errorf("no attachment matches %q", ref)
	}
	if len(matches) > 1 {
		candidates := make([]string, 0, len(matches))
		for candidate := range matches {
			candidates = append(candidates, candidate)
		}
		sort.Strings(candidates)
		return client.AttachmentInfo{}, &ambiguousError{Ref: ref, Candidates: candidates}
	}
	for _, attachment := range matches {
		return c.AttachmentInfo(ctx, attachment.Path)
	}
	return client.AttachmentInfo{}, fmt.Errorf("no attachment matches %q", ref)
}

func runAttachList(a *app, args []string) int {
	fs := flag.NewFlagSet("attach list", flag.ContinueOnError)
	orphaned := fs.Bool("orphaned", false, "only show attachments no note references")
	rest, err := parseCommandFlags(fs, args)
	if err != nil {
		return a.out.fail(err)
	}
	if len(rest) != 0 {
		return a.out.fail(&usageError{message: "attach list takes no positional arguments"})
	}
	var filter *bool
	if *orphaned {
		value := true
		filter = &value
	}
	if err := a.connect(true); err != nil {
		return a.out.fail(err)
	}
	ctx, cancel := contextWithTimeout(a.opts)
	defer cancel()
	result, err := a.c.ListAttachments(ctx, filter)
	if err != nil {
		return a.out.fail(err)
	}
	items := make([]any, 0, len(result.Attachments))
	for _, attachment := range result.Attachments {
		items = append(items, attachment)
	}
	return a.out.list(items, func() {
		for _, attachment := range result.Attachments {
			status := "referenced"
			if attachment.Orphaned {
				status = "orphaned"
			}
			fmt.Fprintf(a.out.out, "%s\t%d\t%s\t%s\n", attachment.Path, attachment.Size, attachment.MIME, status)
		}
	})
}
