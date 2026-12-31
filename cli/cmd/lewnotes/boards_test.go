package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/caleblewallen/lewnotes/cli/client"
)

func TestBoardCommands(t *testing.T) {
	f := newFakeServer(t)
	cfgPath := writeConfig(t, f)

	stdout, stderr, code := runCLI(t, "board", "list", "--json", "--config", cfgPath)
	if code != 0 {
		t.Fatalf("board list exit = %d, stderr = %s", code, stderr)
	}
	for _, want := range []string{`"path": "whiteboards/Kitchen.excalidraw"`, `"element_count": 2`, `"ok": true`} {
		if !strings.Contains(stdout, want) {
			t.Errorf("board list JSON missing %s:\n%s", want, stdout)
		}
	}

	stdout, stderr, code = runCLI(t, "board", "show", "Kitchen", "--json", "--config", cfgPath)
	if code != 0 {
		t.Fatalf("board show exit = %d, stderr = %s", code, stderr)
	}
	var shown struct {
		OK   bool `json:"ok"`
		Data struct {
			Path  string          `json:"path"`
			ETag  string          `json:"etag"`
			Scene json.RawMessage `json:"scene"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(stdout), &shown); err != nil {
		t.Fatalf("board show JSON = %v\n%s", err, stdout)
	}
	if !shown.OK || shown.Data.Path != "whiteboards/Kitchen.excalidraw" || shown.Data.ETag != `"etag-board-kitchen"` {
		t.Fatalf("board show data = %+v", shown.Data)
	}
	var scene struct {
		Type     string            `json:"type"`
		Elements []json.RawMessage `json:"elements"`
	}
	if err := json.Unmarshal(shown.Data.Scene, &scene); err != nil {
		t.Fatalf("scene JSON = %v: %s", err, shown.Data.Scene)
	}
	if scene.Type != "excalidraw" || len(scene.Elements) != 2 {
		t.Fatalf("scene = %+v", scene)
	}

	stdout, stderr, code = runCLI(t, "board", "show", "whiteboards/Kitchen.excalidraw", "--json", "--config", cfgPath)
	if code != 0 || !strings.Contains(stdout, `"type"`) {
		t.Fatalf("exact path show exit = %d, stderr = %s, stdout = %s", code, stderr, stdout)
	}

	stdout, stderr, code = runCLI(t, "board", "info", "Kitchen", "--json", "--config", cfgPath)
	if code != 0 {
		t.Fatalf("board info exit = %d, stderr = %s", code, stderr)
	}
	var info struct {
		OK   bool `json:"ok"`
		Data struct {
			Path         string `json:"path"`
			ETag         string `json:"etag"`
			Size         int64  `json:"size"`
			ElementCount int    `json:"element_count"`
			HasFiles     bool   `json:"has_files"`
			UpdatedAt    string `json:"updated_at"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(stdout), &info); err != nil {
		t.Fatalf("board info JSON = %v\n%s", err, stdout)
	}
	if !info.OK || info.Data.Path != "whiteboards/Kitchen.excalidraw" || info.Data.ETag != `"etag-board-kitchen"` ||
		info.Data.ElementCount != 2 || info.Data.HasFiles || info.Data.Size == 0 || info.Data.UpdatedAt == "" {
		t.Fatalf("board info data = %+v", info.Data)
	}
	if strings.Contains(stdout, `"scene"`) {
		t.Fatalf("board info leaked the scene: %s", stdout)
	}
	if _, _, code = runCLI(t, "board", "info", "Kitchen", "extra", "--json", "--config", cfgPath); code != 2 {
		t.Fatalf("board info extra arg exit = %d, want 2", code)
	}
	if _, _, code = runCLI(t, "board", "info", "Missing", "--json", "--config", cfgPath); code != 1 {
		t.Fatalf("missing board info exit = %d, want 1", code)
	}
	stdout, stderr, code = runCLI(t, "board", "info", "Kitchen", "--config", cfgPath)
	if code != 0 || !strings.Contains(stdout, "whiteboards/Kitchen.excalidraw\n") ||
		!strings.Contains(stdout, "etag: \"etag-board-kitchen\"") || !strings.Contains(stdout, "elements: 2") {
		t.Fatalf("human board info = %d, stderr = %s, stdout = %q", code, stderr, stdout)
	}

	stdout, stderr, code = runCLI(t, "board", "new", "whiteboards/Garden", "--json", "--config", cfgPath)
	if code != 0 {
		t.Fatalf("board new exit = %d, stderr = %s", code, stderr)
	}
	if !strings.Contains(stdout, `"path": "whiteboards/Garden.excalidraw"`) || !strings.Contains(stdout, `"element_count": 0`) {
		t.Fatalf("board new JSON = %s", stdout)
	}

	saved, stderr, code := runCLI(t, "board", "show", "Garden", "--json", "--config", cfgPath)
	if code != 0 || !strings.Contains(saved, `"elements": []`) {
		t.Fatalf("new board show = %d, %s, %s", code, stderr, saved)
	}

	if _, _, code = runCLI(t, "board", "new", "whiteboards/Garden", "--json", "--config", cfgPath); code != 5 {
		t.Fatalf("duplicate board new exit = %d, want 5", code)
	}
	if _, _, code = runCLI(t, "board", "show", "Missing", "--json", "--config", cfgPath); code == 0 {
		t.Fatal("missing board show succeeded")
	}

	if _, _, code = runCLI(t, "board", "mv", "Kitchen", "--json", "--config", cfgPath); code != 2 {
		t.Fatalf("board mv missing destination exit = %d, want 2", code)
	}
	if _, _, code = runCLI(t, "board", "mv", "Kitchen", "whiteboards/Garden", "--json", "--config", cfgPath); code != 5 {
		t.Fatalf("board mv onto existing exit = %d, want 5", code)
	}
	stdout, stderr, code = runCLI(t, "board", "mv", "Kitchen", "whiteboards/Hall", "--json", "--config", cfgPath)
	if code != 0 {
		t.Fatalf("board mv exit = %d, stderr = %s", code, stderr)
	}
	for _, want := range []string{`"moved": true`, `"path": "whiteboards/Hall.excalidraw"`, `"links_rewritten": 1`} {
		if !strings.Contains(stdout, want) {
			t.Errorf("board mv JSON missing %s:\n%s", want, stdout)
		}
	}
	if _, _, code = runCLI(t, "board", "show", "Kitchen", "--json", "--config", cfgPath); code == 0 {
		t.Fatal("old board path still resolves after move")
	}
	stdout, stderr, code = runCLI(t, "board", "mv", "Hall", "whiteboards/Kitchen.excalidraw", "--no-rewrite", "--config", cfgPath)
	if code != 0 {
		t.Fatalf("board mv --no-rewrite exit = %d, stderr = %s", code, stderr)
	}
	if !strings.Contains(stdout, "Moved to whiteboards/Kitchen.excalidraw; 0 link(s) rewritten") {
		t.Fatalf("human board mv output = %q", stdout)
	}

	f.mu.Lock()
	f.boards["other/Kitchen.excalidraw"] = &client.Board{
		Path: "other/Kitchen.excalidraw", ETag: `"etag-board-other"`,
		Scene: json.RawMessage(`{"type":"excalidraw","elements":[]}`),
	}
	f.mu.Unlock()
	if _, _, code = runCLI(t, "board", "show", "Kitchen", "--json", "--config", cfgPath); code != 3 {
		t.Fatalf("ambiguous board show exit = %d, want 3", code)
	}
	if _, _, code = runCLI(t, "board", "info", "Kitchen", "--json", "--config", cfgPath); code != 3 {
		t.Fatalf("ambiguous board info exit = %d, want 3", code)
	}
	if stdout, stderr, code = runCLI(t, "board", "show", "whiteboards/Kitchen.excalidraw", "--config", cfgPath); code != 0 {
		t.Fatalf("human board show exit = %d, stderr = %s", code, stderr)
	} else if !strings.Contains(stdout, `"type": "excalidraw"`) {
		t.Fatalf("human board show output = %s", stdout)
	}
}

func TestBoardInfoEdgeCases(t *testing.T) {
	f := newFakeServer(t)
	cfgPath := writeConfig(t, f)

	// Exact path, case-insensitive suffix, and basename resolve to the same summary.
	variants := []string{"whiteboards/Kitchen.excalidraw", "WHITEBOARDS/kitchen", "kitchen"}
	var want string
	for i, ref := range variants {
		stdout, stderr, code := runCLI(t, "board", "info", ref, "--json", "--config", cfgPath)
		if code != 0 {
			t.Fatalf("board info %q exit = %d, stderr = %s", ref, code, stderr)
		}
		if i == 0 {
			want = stdout
		} else if stdout != want {
			t.Fatalf("board info %q output differs:\n%s\nvs\n%s", ref, stdout, want)
		}
	}

	// board info must read metadata from the list and never download the scene.
	f.mu.Lock()
	gets := f.boardSceneGets
	f.mu.Unlock()
	if gets != 0 {
		t.Fatalf("board info fetched the scene %d time(s)", gets)
	}

	// --quiet suppresses human output; --json=lines still emits one envelope object.
	stdout, stderr, code := runCLI(t, "board", "info", "Kitchen", "--quiet", "--config", cfgPath)
	if code != 0 || stdout != "" {
		t.Fatalf("quiet board info = %d, stderr = %s, stdout = %q", code, stderr, stdout)
	}
	stdout, stderr, code = runCLI(t, "board", "info", "Kitchen", "--json=lines", "--config", cfgPath)
	if code != 0 {
		t.Fatalf("board info --json=lines exit = %d, stderr = %s", code, stderr)
	}
	var envelope struct {
		OK   bool `json:"ok"`
		Data struct {
			Path string `json:"path"`
			ETag string `json:"etag"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(stdout), &envelope); err != nil || !envelope.OK || envelope.Data.Path != "whiteboards/Kitchen.excalidraw" || envelope.Data.ETag != `"etag-board-kitchen"` {
		t.Fatalf("board info --json=lines = %s (err %v)", stdout, err)
	}

	// Blank and traversal-looking refs fail before any board request.
	if _, _, code = runCLI(t, "board", "info", "   ", "--json", "--config", cfgPath); code != 2 {
		t.Fatalf("blank board info exit = %d, want 2", code)
	}
	if _, _, code = runCLI(t, "board", "info", "../escape", "--json", "--config", cfgPath); code != 1 {
		t.Fatalf("traversal board info exit = %d, want 1", code)
	}

	// After replace, info reports the new ETag, size, element count, and files flag.
	scene := `{"type":"excalidraw","version":2,"source":"info-edge","elements":[{"id":"one","type":"rectangle"}],"appState":{},"files":{"file-1":{"id":"file-1","mimeType":"image/png"}}}`
	withStdin(t, scene)
	stdout, stderr, code = runCLI(t, "board", "replace", "Kitchen", "--stdin", "--etag", `"etag-board-kitchen"`, "--json", "--config", cfgPath)
	if code != 0 {
		t.Fatalf("board replace exit = %d, stderr = %s", code, stderr)
	}
	var replaced struct {
		Data struct {
			ETag string `json:"etag"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(stdout), &replaced); err != nil || replaced.Data.ETag == "" {
		t.Fatalf("board replace output = %s (err %v)", stdout, err)
	}
	stdout, stderr, code = runCLI(t, "board", "info", "Kitchen", "--json", "--config", cfgPath)
	if code != 0 {
		t.Fatalf("board info after replace exit = %d, stderr = %s", code, stderr)
	}
	var updated struct {
		Data struct {
			ETag         string `json:"etag"`
			Size         int64  `json:"size"`
			ElementCount int    `json:"element_count"`
			HasFiles     bool   `json:"has_files"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(stdout), &updated); err != nil {
		t.Fatalf("board info after replace JSON = %v\n%s", err, stdout)
	}
	if updated.Data.ETag != replaced.Data.ETag || updated.Data.Size != int64(len(scene)) || updated.Data.ElementCount != 1 || !updated.Data.HasFiles {
		t.Fatalf("board info after replace = %+v, want etag %s", updated.Data, replaced.Data.ETag)
	}
}

func TestBoardReplaceConflictAndRemove(t *testing.T) {
	f := newFakeServer(t)
	cfgPath := writeConfig(t, f)

	scenePath := filepath.Join(t.TempDir(), "scene.excalidraw")
	scene := `{"type":"excalidraw","version":2,"source":"replace-test","elements":[{"id":"x","type":"ellipse"}],"appState":{},"files":{}}`
	if err := os.WriteFile(scenePath, []byte(scene), 0o644); err != nil {
		t.Fatal(err)
	}

	if _, _, code := runCLI(t, "board", "replace", "Kitchen", "--etag", `"etag-board-kitchen"`, "--json", "--config", cfgPath); code != 2 {
		t.Fatalf("board replace without input exit = %d, want 2", code)
	}
	if _, _, code := runCLI(t, "board", "replace", "Kitchen", "--file", scenePath, "--stdin", "--etag", `"etag-board-kitchen"`, "--json", "--config", cfgPath); code != 2 {
		t.Fatalf("board replace with both inputs exit = %d, want 2", code)
	}
	if _, _, code := runCLI(t, "board", "replace", "Kitchen", "--file", scenePath, "--json", "--config", cfgPath); code != 2 {
		t.Fatalf("board replace without --etag exit = %d, want 2", code)
	}
	if _, _, code := runCLI(t, "board", "replace", "Kitchen", "--file", scenePath, "--etag", `"etag-board-kitchen"`, "extra", "--json", "--config", cfgPath); code != 2 {
		t.Fatalf("board replace extra arg exit = %d, want 2", code)
	}

	stdout, stderr, code := runCLI(t, "board", "replace", "Kitchen", "--file", scenePath, "--etag", `"stale"`, "--json", "--config", cfgPath)
	if code != 5 || !strings.Contains(stdout, `"code": "conflict"`) || !strings.Contains(stdout, `"status": 412`) {
		t.Fatalf("stale board replace = %d, stderr = %s, stdout = %s", code, stderr, stdout)
	}
	stdout, stderr, code = runCLI(t, "board", "show", "Kitchen", "--json", "--config", cfgPath)
	if code != 0 || !strings.Contains(stdout, `"source": "lewnotes"`) {
		t.Fatalf("scene changed after stale replace = %d, stderr = %s, stdout = %s", code, stderr, stdout)
	}

	stdout, stderr, code = runCLI(t, "board", "replace", "Kitchen", "--file", scenePath, "--etag", `"etag-board-kitchen"`, "--json", "--config", cfgPath)
	if code != 0 {
		t.Fatalf("board replace --file exit = %d, stderr = %s", code, stderr)
	}
	var replaced struct {
		OK   bool `json:"ok"`
		Data struct {
			Path  string `json:"path"`
			ETag  string `json:"etag"`
			Scene struct {
				Source   string            `json:"source"`
				Elements []json.RawMessage `json:"elements"`
			} `json:"scene"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(stdout), &replaced); err != nil {
		t.Fatalf("board replace JSON = %v\n%s", err, stdout)
	}
	if !replaced.OK || replaced.Data.Path != "whiteboards/Kitchen.excalidraw" || replaced.Data.ETag == "" || replaced.Data.ETag == `"etag-board-kitchen"` {
		t.Fatalf("board replace data = %+v", replaced.Data)
	}
	if replaced.Data.Scene.Source != "replace-test" || len(replaced.Data.Scene.Elements) != 1 {
		t.Fatalf("board replace scene = %+v", replaced.Data.Scene)
	}

	stdinScene := `{"type":"excalidraw","version":2,"source":"stdin-test","elements":[],"appState":{},"files":{}}`
	withStdin(t, stdinScene)
	stdout, stderr, code = runCLI(t, "board", "replace", "Kitchen", "--stdin", "--etag", replaced.Data.ETag, "--json", "--config", cfgPath)
	if code != 0 {
		t.Fatalf("board replace --stdin exit = %d, stderr = %s", code, stderr)
	}
	var replacedAgain struct {
		Data struct {
			ETag string `json:"etag"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(stdout), &replacedAgain); err != nil {
		t.Fatalf("board replace --stdin JSON = %v\n%s", err, stdout)
	}
	if !strings.Contains(stdout, `"source": "stdin-test"`) || replacedAgain.Data.ETag == replaced.Data.ETag {
		t.Fatalf("stdin replace output = %s", stdout)
	}

	withStdin(t, stdinScene)
	stdout, stderr, code = runCLI(t, "board", "replace", "Kitchen", "--stdin", "--etag", replaced.Data.ETag, "--json", "--config", cfgPath)
	if code != 5 {
		t.Fatalf("stale second board replace = %d, stderr = %s, stdout = %s", code, stderr, stdout)
	}

	withStdin(t, stdinScene)
	stdout, stderr, code = runCLI(t, "board", "replace", "Kitchen", "--stdin", "--etag", replacedAgain.Data.ETag, "--config", cfgPath)
	if code != 0 || stdout != "Saved whiteboards/Kitchen.excalidraw\n" {
		t.Fatalf("human board replace = %d, stderr = %s, stdout = %q", code, stderr, stdout)
	}
	stdout, stderr, code = runCLI(t, "board", "show", "Kitchen", "--json", "--config", cfgPath)
	if code != 0 || !strings.Contains(stdout, `"source": "stdin-test"`) {
		t.Fatalf("board show after stdin replace = %d, stderr = %s, stdout = %s", code, stderr, stdout)
	}

	if _, _, code = runCLI(t, "board", "rm", "Kitchen", "--json", "--config", cfgPath); code != 2 {
		t.Fatalf("board rm without --yes exit = %d, want 2", code)
	}
	if _, _, code = runCLI(t, "board", "rm", "Kitchen", "extra", "--yes", "--json", "--config", cfgPath); code != 2 {
		t.Fatalf("board rm extra arg exit = %d, want 2", code)
	}
	f.mu.Lock()
	f.conflictBoardDelete = true
	f.mu.Unlock()
	if _, _, code = runCLI(t, "board", "rm", "Kitchen", "--yes", "--json", "--config", cfgPath); code != 5 {
		t.Fatalf("conflicting board rm exit = %d, want 5", code)
	}
	f.mu.Lock()
	f.conflictBoardDelete = false
	f.mu.Unlock()

	stdout, stderr, code = runCLI(t, "board", "rm", "Kitchen", "--yes", "--json", "--config", cfgPath)
	if code != 0 {
		t.Fatalf("board rm exit = %d, stderr = %s", code, stderr)
	}
	for _, want := range []string{`"deleted": true`, `"trash_path": ".lewnotes/trash/whiteboards/Kitchen.excalidraw"`} {
		if !strings.Contains(stdout, want) {
			t.Errorf("board rm JSON missing %s:\n%s", want, stdout)
		}
	}
	if _, _, code = runCLI(t, "board", "show", "Kitchen", "--json", "--config", cfgPath); code == 0 {
		t.Fatal("board still resolves after rm")
	}
	if _, _, code = runCLI(t, "board", "rm", "Kitchen", "--yes", "--json", "--config", cfgPath); code == 0 {
		t.Fatal("deleting a missing board succeeded")
	}

	stdout, stderr, code = runCLI(t, "board", "new", "whiteboards/Scratch", "--json", "--config", cfgPath)
	if code != 0 {
		t.Fatalf("board new Scratch exit = %d, stderr = %s", code, stderr)
	}
	stdout, stderr, code = runCLI(t, "board", "rm", "Scratch", "--yes", "--config", cfgPath)
	if code != 0 || !strings.HasPrefix(stdout, "Moved whiteboards/Scratch.excalidraw to .lewnotes/trash/") {
		t.Fatalf("human board rm = %d, stderr = %s, stdout = %q", code, stderr, stdout)
	}
}

func TestCompletionIncludesBoardSubcommands(t *testing.T) {
	for _, shell := range []string{"bash", "zsh", "fish"} {
		t.Run(shell, func(t *testing.T) {
			stdout, stderr, code := runCLI(t, "completion", shell, "--json")
			if code != 0 {
				t.Fatalf("completion %s exit = %d, stderr = %s", shell, code, stderr)
			}
			if !strings.Contains(stdout, "list new show info replace mv rm") {
				t.Fatalf("completion %s missing board subcommands:\n%s", shell, stdout)
			}
		})
	}
}
