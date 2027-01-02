package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRegistryExecute(t *testing.T) {
	r := NewRegistry()
	r.RegisterBuiltinTools()

	res, err := r.Execute(context.Background(), "read_directory", `{"path": "."}`)
	if err != nil {
		t.Fatalf("unexpected error executing read_directory: %v", err)
	}
	if res == "" {
		t.Fatal("expected non-empty output from read_directory")
	}
}

func TestReadFileTool(t *testing.T) {
	original := confirmRead
	t.Cleanup(func() { confirmRead = original })
	dir := t.TempDir()
	filePath := filepath.Join(dir, "test.txt")
	expected := "Hello, tgpt tools!"
	if err := os.WriteFile(filePath, []byte(expected), 0644); err != nil {
		t.Fatalf("failed to write test file: %v", err)
	}

	r := NewRegistry()
	r.RegisterBuiltinTools()
	args := fmt.Sprintf(`{"path":%q}`, filePath)
	approved := false
	confirmRead = func(prompt string, defaultYes bool) (bool, error) {
		if defaultYes || !strings.Contains(prompt, fmt.Sprintf("%q", filePath)) {
			t.Fatalf("unsafe read prompt: %q, defaultYes=%v", prompt, defaultYes)
		}
		return approved, nil
	}
	for _, auto := range []bool{false, true} {
		ctx := context.WithValue(context.Background(), AutoExecKey, auto)
		if ok, _, err := PreConfirm(ctx, "read_file", args); ok || err != nil {
			t.Fatalf("declined read allowed: auto=%v err=%v", auto, err)
		}
	}
	if result, _ := r.Execute(context.Background(), "read_file", args); result == expected {
		t.Fatal("declined read returned file contents")
	}
	approved = true
	res, err := r.Execute(context.Background(), "read_file", args)
	if err != nil {
		t.Fatalf("unexpected error executing read_file: %v", err)
	}
	if res != expected {
		t.Fatalf("expected %q, got %q", expected, res)
	}
}

func TestExecuteNonExistentTool(t *testing.T) {
	r := NewRegistry()
	_, err := r.Execute(context.Background(), "non_existent", `{}`)
	if err == nil {
		t.Fatal("expected error executing non-existent tool, got nil")
	}
}

func TestRegistryHas(t *testing.T) {
	r := NewRegistry()
	r.RegisterBuiltinTools()
	if !r.Has("read_file") {
		t.Fatal("expected registry to have built-in read_file tool")
	}
	if r.Has("non_existent_tool") {
		t.Fatal("expected registry to not have non_existent_tool")
	}
}

func TestExecuteCommandAutoExec(t *testing.T) {
	r := NewRegistry()
	r.RegisterBuiltinTools()
	ctx := context.WithValue(context.Background(), AutoExecKey, true)
	res, err := r.Execute(ctx, "execute_command", `{"command": "echo hello"}`)
	if err != nil {
		t.Fatalf("unexpected error executing execute_command: %v", err)
	}
	if !strings.Contains(res, "hello") {
		t.Fatalf("expected output to contain 'hello', got %q", res)
	}
}

func TestExecuteCommandNonzeroExit(t *testing.T) {
	r := NewRegistry()
	r.RegisterBuiltinTools("execute_command")
	ctx := context.WithValue(context.Background(), AutoExecKey, true)
	_, err := r.Execute(ctx, "execute_command", `{"command":"echo command_output && exit 7"}`)
	if err == nil || !strings.Contains(err.Error(), "exit status 7") || !strings.Contains(err.Error(), "command_output") {
		t.Fatalf("expected error with exit status 7 and command output, got %v", err)
	}
}

func TestWriteFileTool(t *testing.T) {
	dir := t.TempDir()
	filePath := filepath.Join(dir, "sub", "test_write.txt")
	expectedContent := "Hello from write_file tool!"

	r := NewRegistry()
	r.RegisterBuiltinTools()
	if !r.Has("write_file") {
		t.Fatal("expected registry to have write_file tool")
	}

	escapedPath := strings.ReplaceAll(filePath, `\`, `\\`)
	argsJSON := `{"path": "` + escapedPath + `", "content": "` + expectedContent + `"}`
	ctx := context.WithValue(context.Background(), ConfirmedKey, true)
	res, err := r.Execute(ctx, "write_file", argsJSON)
	if err != nil {
		t.Fatalf("unexpected error executing write_file for new file: %v", err)
	}
	if !strings.Contains(res, "Successfully wrote") {
		t.Fatalf("expected success message, got %q", res)
	}

	readBack, err := os.ReadFile(filePath)
	if err != nil {
		t.Fatalf("failed to read back written file: %v", err)
	}
	if string(readBack) != expectedContent {
		t.Fatalf("expected %q, got %q", expectedContent, string(readBack))
	}
}

func TestRegisterIndividualTools(t *testing.T) {
	r := NewRegistry()
	r.RegisterBuiltinTools("web_search_exa", "read_file")

	if !r.Has("web_search_exa") {
		t.Error("expected registry to have web_search_exa")
	}
	if !r.Has("read_file") {
		t.Error("expected registry to have read_file")
	}
	if r.Has("web_search_firecrawl") {
		t.Error("expected registry to NOT have web_search_firecrawl")
	}
	if r.Has("execute_command") {
		t.Error("expected registry to NOT have execute_command")
	}
	if r.Has("read_directory") {
		t.Error("expected registry to NOT have read_directory")
	}
	if r.Has("web_fetch") {
		t.Error("expected registry to NOT have web_fetch")
	}
	if r.Has("write_file") {
		t.Error("expected registry to NOT have write_file")
	}
}

func TestParseToolList(t *testing.T) {
	tools, ok := ParseToolList("web_search_exa, read_file")
	if !ok || len(tools) != 2 || tools[0] != "web_search_exa" || tools[1] != "read_file" {
		t.Fatalf("unexpected ParseToolList result: %v, %v", tools, ok)
	}

	_, ok = ParseToolList("invalid_tool")
	if ok {
		t.Fatal("expected ParseToolList to return false for invalid_tool")
	}

	tools, ok = ParseToolList("all")
	if !ok || len(tools) != 1 || tools[0] != "all" {
		t.Fatalf("unexpected ParseToolList result for 'all': %v, %v", tools, ok)
	}
}

func TestPreConfirmAutoExec(t *testing.T) {
	ctx := context.WithValue(context.Background(), AutoExecKey, true)
	proceed, msg, err := PreConfirm(ctx, "execute_command", `{"command": "echo test"}`)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !proceed || msg != "" {
		t.Fatalf("expected proceed true with empty msg, got %v, %q", proceed, msg)
	}
}

func TestWriteFileDeclined(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	parentDir := filepath.Join(dir, "missing")
	newPath := filepath.Join(parentDir, "new.txt")
	const argsJSON = `{"path":"missing/new.txt","content":"test"}`
	const cancelMsg = "File creation cancelled by user."

	originalConfirm := confirmAction
	t.Cleanup(func() { confirmAction = originalConfirm })
	var prompts int
	confirmAction = func(prompt string) (bool, error) {
		prompts++
		if want := fmt.Sprintf("\nCreate new file %q?", newPath); prompt != want {
			t.Errorf("expected prompt %q, got %q", want, prompt)
		}
		return false, nil
	}

	ctx := context.Background()
	proceed, msg, err := PreConfirm(ctx, "write_file", argsJSON)
	if proceed || msg != cancelMsg || err != nil || prompts != 1 {
		t.Fatalf("expected PreConfirm to prompt and decline, got proceed=%v, msg=%q, err=%v, prompts=%d", proceed, msg, err, prompts)
	}

	r := NewRegistry()
	r.RegisterBuiltinTools("write_file")
	msg, err = r.Execute(ctx, "write_file", argsJSON)
	if msg != cancelMsg || err != nil || prompts != 2 {
		t.Fatalf("expected handler to prompt and decline, got msg=%q, err=%v, prompts=%d", msg, err, prompts)
	}
	if _, err := os.Stat(parentDir); !os.IsNotExist(err) {
		t.Fatalf("expected parent directory to remain absent, got %v", err)
	}
}

func TestWriteFileAppendMode(t *testing.T) {
	dir := t.TempDir()
	filePath := filepath.Join(dir, "append_test.txt")
	if err := os.WriteFile(filePath, []byte("Hello "), 0644); err != nil {
		t.Fatalf("failed to create test file: %v", err)
	}

	r := NewRegistry()
	r.RegisterBuiltinTools()

	escapedPath := strings.ReplaceAll(filePath, `\`, `\\`)
	ctx := context.WithValue(context.Background(), AutoExecKey, true)
	argsJSON := `{"path": "` + escapedPath + `", "content": "world!", "append": true}`

	res, err := r.Execute(ctx, "write_file", argsJSON)
	if err != nil {
		t.Fatalf("unexpected error executing write_file in append mode: %v", err)
	}
	if !strings.Contains(res, "Successfully appended") {
		t.Fatalf("expected append success message, got %q", res)
	}

	content, err := os.ReadFile(filePath)
	if err != nil {
		t.Fatalf("failed to read back appended file: %v", err)
	}
	if string(content) != "Hello world!" {
		t.Fatalf("expected 'Hello world!', got %q", string(content))
	}
}

func TestEditFileTool(t *testing.T) {
	dir := t.TempDir()
	filePath := filepath.Join(dir, "edit_test.txt")
	initialContent := "func foo() {\n\treturn 1\n}\n"
	if err := os.WriteFile(filePath, []byte(initialContent), 0644); err != nil {
		t.Fatalf("failed to create test file: %v", err)
	}

	r := NewRegistry()
	r.RegisterBuiltinTools()
	if !r.Has("edit_file") {
		t.Fatal("expected registry to have edit_file tool")
	}

	escapedPath := strings.ReplaceAll(filePath, `\`, `\\`)
	ctx := context.WithValue(context.Background(), AutoExecKey, true)

	// Successful edit
	argsJSON := `{"path": "` + escapedPath + `", "old_content": "return 1", "new_content": "return 42"}`
	res, err := r.Execute(ctx, "edit_file", argsJSON)
	if err != nil {
		t.Fatalf("unexpected error executing edit_file: %v", err)
	}
	if !strings.Contains(res, "Successfully edited") {
		t.Fatalf("expected edit success message, got %q", res)
	}

	readBack, err := os.ReadFile(filePath)
	if err != nil {
		t.Fatalf("failed to read back edited file: %v", err)
	}
	expected := "func foo() {\n\treturn 42\n}\n"
	if string(readBack) != expected {
		t.Fatalf("expected %q, got %q", expected, string(readBack))
	}

	// Target old_content not found error
	notFoundJSON := `{"path": "` + escapedPath + `", "old_content": "non_existent_code", "new_content": "something"}`
	_, err = r.Execute(ctx, "edit_file", notFoundJSON)
	if err == nil || !strings.Contains(err.Error(), "old_content not found") {
		t.Fatalf("expected 'old_content not found' error, got %v", err)
	}

	// Multiple matches error
	multiContent := "foo\nfoo\n"
	if err := os.WriteFile(filePath, []byte(multiContent), 0644); err != nil {
		t.Fatalf("failed to write multi-match file: %v", err)
	}
	multiJSON := `{"path": "` + escapedPath + `", "old_content": "foo", "new_content": "bar"}`
	_, err = r.Execute(ctx, "edit_file", multiJSON)
	if err == nil || !strings.Contains(err.Error(), "appears 2 times") {
		t.Fatalf("expected multiple matches error, got %v", err)
	}

	// Identical old_content and new_content error
	identicalJSON := `{"path": "` + escapedPath + `", "old_content": "foo", "new_content": "foo"}`
	_, err = r.Execute(ctx, "edit_file", identicalJSON)
	if err == nil || !strings.Contains(err.Error(), "identical") {
		t.Fatalf("expected identical content error, got %v", err)
	}

	// Non-existent file edit error
	missingPath := filepath.Join(dir, "does_not_exist.txt")
	escapedMissing := strings.ReplaceAll(missingPath, `\`, `\\`)
	missingJSON := `{"path": "` + escapedMissing + `", "old_content": "a", "new_content": "b"}`

	// PreConfirm should return proceed true without prompting for missing file
	proceed, msg, confirmErr := PreConfirm(context.Background(), "edit_file", missingJSON)
	if confirmErr != nil || !proceed || msg != "" {
		t.Fatalf("expected PreConfirm to skip prompt for missing file, got proceed=%v, msg=%q, err=%v", proceed, msg, confirmErr)
	}

	_, err = r.Execute(ctx, "edit_file", missingJSON)
	if err == nil || !strings.Contains(err.Error(), "failed to read file for editing") {
		t.Fatalf("expected failed to read file error, got %v", err)
	}
}

func TestGrepTool(t *testing.T) {
	dir := t.TempDir()
	file1 := filepath.Join(dir, "file1.go")
	file2 := filepath.Join(dir, "file2.txt")
	if err := os.WriteFile(file1, []byte("package main\nfunc Hello() {\n\tprintln(\"world\")\n}\n"), 0644); err != nil {
		t.Fatalf("failed to write file1: %v", err)
	}
	if err := os.WriteFile(file2, []byte("Hello world in txt file\nfunc Other() {}\n"), 0644); err != nil {
		t.Fatalf("failed to write file2: %v", err)
	}

	r := NewRegistry()
	r.RegisterBuiltinTools()
	if !r.Has("grep") {
		t.Fatal("expected registry to have grep tool")
	}

	escapedDir := strings.ReplaceAll(dir, `\`, `\\`)
	ctx := context.Background()

	// Search regex pattern across dir
	argsJSON := `{"path": "` + escapedDir + `", "pattern": "func \\w+\\(\\)"}`
	res, err := r.Execute(ctx, "grep", argsJSON)
	if err != nil {
		t.Fatalf("unexpected error executing grep: %v", err)
	}
	if !strings.Contains(res, "func Hello()") || !strings.Contains(res, "func Other()") {
		t.Fatalf("expected matches for func Hello() and func Other(), got: %q", res)
	}

	// Search with include filter
	includeJSON := `{"path": "` + escapedDir + `", "pattern": "func", "include": "*.go"}`
	res, err = r.Execute(ctx, "grep", includeJSON)
	if err != nil {
		t.Fatalf("unexpected error executing grep with include: %v", err)
	}
	if !strings.Contains(res, "file1.go") || strings.Contains(res, "file2.txt") {
		t.Fatalf("expected match only in file1.go, got: %q", res)
	}

	// No matches case
	noMatchJSON := `{"path": "` + escapedDir + `", "pattern": "nonexistent_pattern"}`
	res, err = r.Execute(ctx, "grep", noMatchJSON)
	if err != nil {
		t.Fatalf("unexpected error executing grep: %v", err)
	}
	if res != "No matches found." {
		t.Fatalf("expected 'No matches found.', got: %q", res)
	}

	// Binary file skip test
	binaryFile := filepath.Join(dir, "binary.bin")
	binaryData := append([]byte("PNG image data\x00with NUL byte\n"), []byte("MATCH_STRING")...)
	if err := os.WriteFile(binaryFile, binaryData, 0644); err != nil {
		t.Fatalf("failed to write binary file: %v", err)
	}
	binaryJSON := `{"path": "` + escapedDir + `", "pattern": "MATCH_STRING"}`
	res, err = r.Execute(ctx, "grep", binaryJSON)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if strings.Contains(res, "binary.bin") {
		t.Fatalf("expected binary file to be skipped, got matches: %q", res)
	}

	// Long line test (> 64KB)
	longFile := filepath.Join(dir, "longline.txt")
	longLine := strings.Repeat("a", 1000) + "TARGET_KEYWORD" + strings.Repeat("b", 70000) + "\n"
	if err := os.WriteFile(longFile, []byte(longLine), 0644); err != nil {
		t.Fatalf("failed to write long line file: %v", err)
	}
	longJSON := `{"path": "` + escapedDir + `", "pattern": "TARGET_KEYWORD"}`
	res, err = r.Execute(ctx, "grep", longJSON)
	if err != nil {
		t.Fatalf("unexpected error executing grep for long line: %v", err)
	}
	if !strings.Contains(res, "longline.txt") || !strings.Contains(res, "TARGET_KEYWORD") {
		t.Fatalf("expected match in long line file, got: %q", res)
	}
}

func TestGlobTool(t *testing.T) {
	dir := t.TempDir()
	file1 := filepath.Join(dir, "app.go")
	file2 := filepath.Join(dir, "config.json")
	subDir := filepath.Join(dir, "src")
	if err := os.MkdirAll(subDir, 0755); err != nil {
		t.Fatalf("failed to create subDir: %v", err)
	}
	file3 := filepath.Join(subDir, "helper.go")

	if err := os.WriteFile(file1, []byte("package main"), 0644); err != nil {
		t.Fatalf("failed to write file1: %v", err)
	}
	if err := os.WriteFile(file2, []byte("{}"), 0644); err != nil {
		t.Fatalf("failed to write file2: %v", err)
	}
	if err := os.WriteFile(file3, []byte("package src"), 0644); err != nil {
		t.Fatalf("failed to write file3: %v", err)
	}

	r := NewRegistry()
	r.RegisterBuiltinTools()
	if !r.Has("glob") {
		t.Fatal("expected registry to have glob tool")
	}

	escapedDir := strings.ReplaceAll(dir, `\`, `\\`)
	ctx := context.Background()

	// Glob pattern match *.go
	argsJSON := `{"path": "` + escapedDir + `", "pattern": "*.go"}`
	res, err := r.Execute(ctx, "glob", argsJSON)
	if err != nil {
		t.Fatalf("unexpected error executing glob: %v", err)
	}
	if !strings.Contains(res, "app.go") || strings.Contains(res, "config.json") {
		t.Fatalf("expected match only for app.go, got: %q", res)
	}

	// Path-scoped glob match (src/*.go should match src/helper.go but NOT root app.go)
	scopedJSON := `{"path": "` + escapedDir + `", "pattern": "src/*.go"}`
	res, err = r.Execute(ctx, "glob", scopedJSON)
	if err != nil {
		t.Fatalf("unexpected error executing scoped glob: %v", err)
	}
	if !strings.Contains(res, "helper.go") || strings.Contains(res, "app.go") {
		t.Fatalf("expected scoped match for src/helper.go, got: %q", res)
	}

	// A "*" in a path-scoped pattern must not match across directories
	// (src/*.go should NOT match src/nested/deep.go)
	nestedDir := filepath.Join(subDir, "nested")
	if err := os.MkdirAll(nestedDir, 0755); err != nil {
		t.Fatalf("failed to create nestedDir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(nestedDir, "deep.go"), []byte("package nested"), 0644); err != nil {
		t.Fatalf("failed to write nested file: %v", err)
	}
	res, err = r.Execute(ctx, "glob", scopedJSON)
	if err != nil {
		t.Fatalf("unexpected error executing scoped glob: %v", err)
	}
	if !strings.Contains(res, "helper.go") || strings.Contains(res, "deep.go") {
		t.Fatalf("expected src/*.go to match only src/helper.go, got: %q", res)
	}

	// No match case
	noMatchJSON := `{"path": "` + escapedDir + `", "pattern": "*.txt"}`
	res, err = r.Execute(ctx, "glob", noMatchJSON)
	if err != nil {
		t.Fatalf("unexpected error executing glob: %v", err)
	}
	if res != "No matching files found." {
		t.Fatalf("expected 'No matching files found.', got: %q", res)
	}
}

func TestGlobToolDoubleStar(t *testing.T) {
	dir := t.TempDir()
	nestedDir := filepath.Join(dir, "src", "nested")
	if err := os.MkdirAll(nestedDir, 0755); err != nil {
		t.Fatalf("failed to create nestedDir: %v", err)
	}

	files := []string{
		filepath.Join(dir, "app.go"),
		filepath.Join(dir, "config.json"),
		filepath.Join(dir, "myconfig.json"),
		filepath.Join(dir, "src", "helper.go"),
		filepath.Join(dir, "src", "config.json"),
		filepath.Join(nestedDir, "deep.go"),
		filepath.Join(nestedDir, "settings.json"),
	}
	for _, f := range files {
		if err := os.WriteFile(f, []byte("x"), 0644); err != nil {
			t.Fatalf("failed to write %s: %v", f, err)
		}
	}

	r := NewRegistry()
	r.RegisterBuiltinTools()
	escapedDir := strings.ReplaceAll(dir, `\`, `\\`)
	ctx := context.Background()

	// **/*.json should match root-level and nested JSON files
	res, err := r.Execute(ctx, "glob", `{"path": "`+escapedDir+`", "pattern": "**/*.json"}`)
	if err != nil {
		t.Fatalf("unexpected error executing glob: %v", err)
	}
	for _, want := range []string{filepath.Join(dir, "config.json"), filepath.Join(nestedDir, "settings.json")} {
		if !strings.Contains(res, want) {
			t.Errorf("**/*.json missed %q; got:\n%s", want, res)
		}
	}
	if strings.Contains(res, "app.go") {
		t.Errorf("**/*.json should not match app.go; got:\n%s", res)
	}

	// **/config.json should match root and nested config.json, not myconfig.json
	res, err = r.Execute(ctx, "glob", `{"path": "`+escapedDir+`", "pattern": "**/config.json"}`)
	if err != nil {
		t.Fatalf("unexpected error executing glob: %v", err)
	}
	for _, want := range []string{filepath.Join(dir, "config.json"), filepath.Join(dir, "src", "config.json")} {
		if !strings.Contains(res, want) {
			t.Errorf("**/config.json missed %q; got:\n%s", want, res)
		}
	}
	if strings.Contains(res, "myconfig.json") {
		t.Errorf("**/config.json should not match myconfig.json; got:\n%s", res)
	}

	// src/**/*.go should match direct child src/helper.go and nested src/nested/deep.go
	res, err = r.Execute(ctx, "glob", `{"path": "`+escapedDir+`", "pattern": "src/**/*.go"}`)
	if err != nil {
		t.Fatalf("unexpected error executing glob: %v", err)
	}
	for _, want := range []string{filepath.Join(dir, "src", "helper.go"), filepath.Join(nestedDir, "deep.go")} {
		if !strings.Contains(res, want) {
			t.Errorf("src/**/*.go missed %q; got:\n%s", want, res)
		}
	}
	if strings.Contains(res, "app.go") {
		t.Errorf("src/**/*.go should not match root app.go; got:\n%s", res)
	}
}

func TestGlobDoubleStarCharacterClassesAndBoundaries(t *testing.T) {
	tests := []struct {
		pattern string
		path    string
		want    bool
	}{
		// Character classes combined with **
		{pattern: "**/[a-z]*.go", path: "main.go", want: true},
		{pattern: "**/[a-z]*.go", path: "pkg/main.go", want: true},
		{pattern: "**/[a-z]*.go", path: "pkg/Main.go", want: false},
		{pattern: "**/[a-z]*.go", path: "pkg/123.go", want: false},
		{pattern: "src/**/[0-9]*.sql", path: "src/01_init.sql", want: true},
		{pattern: "src/**/[0-9]*.sql", path: "src/db/02_seed.sql", want: true},
		{pattern: "src/**/[0-9]*.sql", path: "src/db/init.sql", want: false},
		{pattern: "**/[^0-9]*.go", path: "pkg/main.go", want: true},
		{pattern: "**/[^0-9]*.go", path: "pkg/123.go", want: false},
		{pattern: "src/**/[^a]b.go", path: "src/xb.go", want: true},
		{pattern: "src/**/[^a]b.go", path: "src/x/b.go", want: false},
		// Match Go path.Match semantics: '!' is literal inside [...], both with and without **.
		{pattern: "src/**/[!a]*.go", path: "src/!main.go", want: true},
		{pattern: "src/**/[!a]*.go", path: "src/app.go", want: true},
		{pattern: "src/**/[!a]*.go", path: "src/main.go", want: false},
		{pattern: "src/[!a]*.go", path: "src/!main.go", want: true},
		{pattern: "src/[!a]*.go", path: "src/app.go", want: true},
		{pattern: "src/[!a]*.go", path: "src/main.go", want: false},
		// Malformed hyphen placement must not match via globMatcher (matches path.Match).
		{pattern: "**/[a-]*.go", path: "dir/a.go", want: false},
		{pattern: "**/[-a]*.go", path: "dir/a.go", want: false},
		{pattern: "**/[a-b-c]*.go", path: "dir/a.go", want: false},
		{pattern: "**/[{,}]id*.ts", path: "{id}.ts", want: true},
		{pattern: "**/[{,}]id*.ts", path: "src/{id}.ts", want: true},
		{pattern: "**/[.-0]*.txt", path: "a/.env.txt", want: true},
		{pattern: "**/[.-0]*.txt", path: "a/0.txt", want: true},
		{pattern: "a/**/[.-0]b.txt", path: "a/x/b.txt", want: false},
		// Non-segment-boundary **/ must still require a literal '/'
		{pattern: "src/foo**/bar.go", path: "src/foobar.go", want: false},
		{pattern: "src/foo**/bar.go", path: "src/foo/bar.go", want: true},
		{pattern: "src/foo**/bar.go", path: "src/foobaz/bar.go", want: true},
		{pattern: "src/foo**/bar.go", path: "src/foo/sub/bar.go", want: true},
	}

	for _, tc := range tests {
		match, err := globMatcher(tc.pattern)
		if err != nil {
			t.Fatalf("globMatcher(%q) error: %v", tc.pattern, err)
		}
		if got := match(tc.path); got != tc.want {
			t.Errorf("globMatcher(%q)(%q) = %v, want %v", tc.pattern, tc.path, got, tc.want)
		}
	}

	// Verify end-to-end glob tool execution with character classes and non-boundary **/.
	dir := t.TempDir()
	for _, rel := range []string{
		"pkg/main.go",
		"pkg/Main.go",
		"src/foobar.go",
		"src/foo/bar.go",
	} {
		full := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0755); err != nil {
			t.Fatalf("mkdir %s: %v", rel, err)
		}
		if err := os.WriteFile(full, []byte("x"), 0644); err != nil {
			t.Fatalf("write %s: %v", rel, err)
		}
	}

	r := NewRegistry()
	r.RegisterBuiltinTools("glob")
	ctx := context.Background()

	argsJSON, _ := json.Marshal(map[string]string{"path": dir, "pattern": "**/[a-z]*.go"})
	res, err := r.Execute(ctx, "glob", string(argsJSON))
	if err != nil {
		t.Fatalf("glob error: %v", err)
	}
	if !strings.Contains(res, filepath.Join(dir, "pkg", "main.go")) {
		t.Errorf("**/[a-z]*.go missed pkg/main.go; got:\n%s", res)
	}
	if strings.Contains(res, filepath.Join(dir, "pkg", "Main.go")) {
		t.Errorf("**/[a-z]*.go should not match pkg/Main.go; got:\n%s", res)
	}

	argsJSON, _ = json.Marshal(map[string]string{"path": dir, "pattern": "src/foo**/bar.go"})
	res, err = r.Execute(ctx, "glob", string(argsJSON))
	if err != nil {
		t.Fatalf("glob error: %v", err)
	}
	if !strings.Contains(res, filepath.Join(dir, "src", "foo", "bar.go")) {
		t.Errorf("src/foo**/bar.go missed src/foo/bar.go; got:\n%s", res)
	}
	if strings.Contains(res, filepath.Join(dir, "src", "foobar.go")) {
		t.Errorf("src/foo**/bar.go should not match src/foobar.go; got:\n%s", res)
	}

	// Escaped metacharacters and invalid patterns in compileDoubleStarGlob.
	re, err := compileDoubleStarGlob(`**/\[a\]*.go`)
	if err != nil {
		t.Fatalf("compileDoubleStarGlob escaped brackets: %v", err)
	}
	if !re.MatchString("dir/[a]1.go") || re.MatchString("dir/a1.go") {
		t.Errorf("escaped bracket glob behaved unexpectedly")
	}
	for _, pat := range []string{`**/[a\-]*.go`, `**/[\-a]*.go`} {
		re, err := compileDoubleStarGlob(pat)
		if err != nil {
			t.Fatalf("compileDoubleStarGlob(%q) error: %v", pat, err)
		}
		if !re.MatchString("pkg/-main.go") || !re.MatchString("pkg/app.go") || re.MatchString("pkg/b.go") {
			t.Errorf("compileDoubleStarGlob(%q) escaped hyphen behaved unexpectedly", pat)
		}
	}
	for _, bad := range []string{"**/[abc", "**/[]", "**/[^]", "**/[z-a]", "**/[a-]", "**/[-a]", "**/[a-b-c]", "**/[a--z]", `**/foo\`} {
		if _, err := compileDoubleStarGlob(bad); err == nil {
			t.Errorf("compileDoubleStarGlob(%q) succeeded, want error", bad)
		}
	}
}

func TestGlobToolDotSlashPrefix(t *testing.T) {
	dir := t.TempDir()
	nestedDir := filepath.Join(dir, "src", "nested")
	if err := os.MkdirAll(nestedDir, 0755); err != nil {
		t.Fatalf("failed to create nestedDir: %v", err)
	}
	for _, f := range []string{
		filepath.Join(dir, "app.go"),
		filepath.Join(dir, "src", "helper.go"),
		filepath.Join(nestedDir, "deep.go"),
	} {
		if err := os.WriteFile(f, []byte("x"), 0644); err != nil {
			t.Fatalf("failed to write %s: %v", f, err)
		}
	}

	r := NewRegistry()
	r.RegisterBuiltinTools()
	escapedDir := strings.ReplaceAll(dir, `\`, `\\`)
	ctx := context.Background()

	tests := []struct {
		pattern string
		want    []string
		notWant []string
	}{
		{"./src/*.go", []string{filepath.Join(dir, "src", "helper.go")}, []string{"app.go", "deep.go"}},
		{"./src/**/*.go", []string{filepath.Join(dir, "src", "helper.go"), filepath.Join(nestedDir, "deep.go")}, []string{"app.go"}},
		{"./*.go", []string{filepath.Join(dir, "app.go")}, []string{"helper.go", "deep.go"}},
	}
	for _, tc := range tests {
		res, err := r.Execute(ctx, "glob", `{"path": "`+escapedDir+`", "pattern": "`+tc.pattern+`"}`)
		if err != nil {
			t.Fatalf("%s: unexpected error executing glob: %v", tc.pattern, err)
		}
		for _, want := range tc.want {
			if !strings.Contains(res, want) {
				t.Errorf("%s missed %q; got:\n%s", tc.pattern, want, res)
			}
		}
		for _, notWant := range tc.notWant {
			if strings.Contains(res, notWant) {
				t.Errorf("%s should not match %q; got:\n%s", tc.pattern, notWant, res)
			}
		}
	}
}

func TestGrepIncludeAndGlobPatterns(t *testing.T) {
	dir := t.TempDir()
	files := []string{
		"Makefile", "app.go", "app.ts", "package.json", "{id}.ts",
		"src/helper.go", "src/view.tsx", "src/package.json", "src/nested/deep.ts",
		"test/view.tsx",
	}
	for _, f := range files {
		p := filepath.Join(dir, filepath.FromSlash(f))
		if err := os.MkdirAll(filepath.Dir(p), 0755); err != nil {
			t.Fatalf("failed to create directory for %s: %v", f, err)
		}
		if err := os.WriteFile(p, []byte("needle"), 0644); err != nil {
			t.Fatalf("failed to write %s: %v", f, err)
		}
	}

	r := NewRegistry()
	r.RegisterBuiltinTools("grep", "glob")

	// run returns the files a tool reports, relative to dir and in walk order.
	run := func(tool string, args map[string]string) string {
		t.Helper()
		argsJSON, err := json.Marshal(args)
		if err != nil {
			t.Fatal(err)
		}
		res, err := r.Execute(context.Background(), tool, string(argsJSON))
		if err != nil {
			t.Fatalf("%s %s: %v", tool, argsJSON, err)
		}
		var got []string
		for _, line := range strings.Split(res, "\n") {
			if rel, ok := strings.CutPrefix(line, dir+string(filepath.Separator)); ok {
				got = append(got, filepath.ToSlash(strings.TrimSuffix(rel, ":1:needle")))
			}
		}
		return strings.Join(got, " ")
	}

	both := []struct{ pattern, want string }{
		{"*.go", "app.go src/helper.go"},
		{"**/*.go", "app.go src/helper.go"},
		{"src/*.go", "src/helper.go"},
		{"./src/**/*.ts", "src/nested/deep.ts"},
		{"*.{ts,tsx}", "app.ts src/nested/deep.ts src/view.tsx test/view.tsx {id}.ts"},
		{"src/**/*.{ts,tsx}", "src/nested/deep.ts src/view.tsx"},
		{"{src,test}/*.tsx", "src/view.tsx test/view.tsx"},
		{"*.{go,ts{,x}}", "app.go app.ts src/helper.go src/nested/deep.ts src/view.tsx test/view.tsx {id}.ts"},
		{"{id}.*", "{id}.ts"},
		{"*.{go,ts", ""},
		{"[{,}]id*", "{id}.ts"},
		{`\{app,id\}.go`, ""},
		{"package.json", "package.json src/package.json"},
		{"src/package.json", "src/package.json"},
	}
	for _, tc := range both {
		if got := run("glob", map[string]string{"path": dir, "pattern": tc.pattern}); got != tc.want {
			t.Errorf("glob %q: got %q, want %q", tc.pattern, got, tc.want)
		}
		if got := run("grep", map[string]string{"path": dir, "pattern": "needle", "include": tc.pattern}); got != tc.want {
			t.Errorf("grep include %q: got %q, want %q", tc.pattern, got, tc.want)
		}
	}

	// For grep, a plain word is a file name or an extension.
	for _, tc := range []struct{ include, want string }{
		{"Makefile", "Makefile"},
		{"go", "app.go src/helper.go"},
		{".go", "app.go src/helper.go"},
		{"json", "package.json src/package.json"},
		{"{.go,json}", "app.go package.json src/helper.go src/package.json"},
		{"{Makefile,*.tsx,.go}", "Makefile app.go src/helper.go src/view.tsx test/view.tsx"},
		{"ackage.json", ""},
	} {
		if got := run("grep", map[string]string{"path": dir, "pattern": "needle", "include": tc.include}); got != tc.want {
			t.Errorf("grep include %q: got %q, want %q", tc.include, got, tc.want)
		}
	}

	// Every brace group multiplies the patterns, so a long row of them is refused instead of expanded.
	many := strings.Repeat("{a,b}", 40)
	for tool, args := range map[string]string{
		"glob": `{"pattern": "` + many + `"}`,
		"grep": `{"pattern": "needle", "include": "` + many + `"}`,
	} {
		if _, err := r.Execute(context.Background(), tool, args); err == nil || !strings.Contains(err.Error(), "braces expand to more than") {
			t.Errorf("%s with 40 brace groups: got error %v, want the expansion limit", tool, err)
		}
	}

	// The search path can also be a single file.
	file := filepath.Join(dir, "src", "view.tsx")
	if got := run("grep", map[string]string{"path": file, "pattern": "needle", "include": "**/*.{ts,tsx}"}); got != "src/view.tsx" {
		t.Errorf("grep in a single file: got %q, want src/view.tsx", got)
	}
}

func TestRegisterKeenableTool(t *testing.T) {
	r := NewRegistry()
	r.RegisterBuiltinTools("web_search_keenable")
	if !r.Has("web_search_keenable") {
		t.Error("expected registry to have web_search_keenable")
	}
	if r.Has("web_search_exa") {
		t.Error("expected registry to NOT have web_search_exa")
	}
}

func TestRegisterSofyaTool(t *testing.T) {
	r := NewRegistry()
	r.RegisterBuiltinTools("web_search_sofya")
	if !r.Has("web_search_sofya") {
		t.Error("expected registry to have web_search_sofya")
	}
	if r.Has("web_search_keenable") {
		t.Error("expected registry to NOT have web_search_keenable")
	}
}

func TestRegisterSpecStreamTool(t *testing.T) {
	r := NewRegistry()
	r.RegisterBuiltinTools("web_search_specstream")
	if !r.Has("web_search_specstream") {
		t.Error("expected registry to have web_search_specstream")
	}
	if r.Has("web_search_sofya") {
		t.Error("expected registry to NOT have web_search_sofya")
	}
}

func TestRegisterSearchapiTool(t *testing.T) {
	r := NewRegistry()
	r.RegisterBuiltinTools("web_search_searchapi")
	if !r.Has("web_search_searchapi") {
		t.Error("expected registry to have web_search_searchapi")
	}
	if r.Has("web_search_specstream") {
		t.Error("expected registry to NOT have web_search_specstream")
	}
}

func TestRegisterWebRouterTool(t *testing.T) {
	r := NewRegistry()
	r.RegisterBuiltinTools("web_search_webrouter")
	if !r.Has("web_search_webrouter") {
		t.Error("expected registry to have web_search_webrouter")
	}
	if r.Has("web_search_searchapi") {
		t.Error("expected registry to NOT have web_search_searchapi")
	}
}

func TestParallelToolSelection(t *testing.T) {
	if parsed, ok := ParseToolList("web_search_parallel"); !ok || len(parsed) != 1 {
		t.Fatal("Parallel tool not selectable")
	}
	r := NewRegistry()
	r.RegisterBuiltinTools("web_search_parallel")
	if !r.Has("web_search_parallel") || r.Has("web_search_exa") {
		t.Fatal("tool selection ignored")
	}
	for _, args := range []string{`{}`, `{"query":"q","num_results":0}`, `{"query":"q","num_results":1.5}`} {
		if _, err := r.Execute(context.Background(), "web_search_parallel", args); err == nil {
			t.Fatalf("accepted invalid arguments %s", args)
		}
	}
	disabled := NewRegistry()
	disabled.RegisterBuiltinTools("read_file")
	if _, err := disabled.Execute(context.Background(), "web_search_parallel", `{"query":"q"}`); err == nil {
		t.Fatal("unselected search tool executed")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := r.Execute(ctx, "web_search_parallel", `{"query":"q"}`); err == nil {
		t.Fatal("cancelled search executed")
	}
}

func TestWebFetchFollowsRedirect(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/old" {
			http.Redirect(w, r, "/new", http.StatusMovedPermanently)
			return
		}
		fmt.Fprint(w, "<html><body><article><h1>Target page</h1><p>"+strings.Repeat("real page content ", 40)+"</p></article></body></html>")
	}))
	defer srv.Close()

	r := NewRegistry()
	r.RegisterBuiltinTools("web_fetch")
	res, err := r.Execute(context.Background(), "web_fetch", `{"url":"`+srv.URL+`/old"}`)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(res, "Target page") {
		t.Fatalf("expected content from the redirect target, got %q", res)
	}
}

func TestWebFetchDetectsBotChallenge(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		fmt.Fprint(w, "<html><head><title>Just a moment...</title></head><body>Enable JavaScript and cookies to continue</body></html>")
	}))
	defer srv.Close()

	r := NewRegistry()
	r.RegisterBuiltinTools("web_fetch")
	_, err := r.Execute(context.Background(), "web_fetch", `{"url":"`+srv.URL+`/"}`)
	if err == nil || !strings.Contains(err.Error(), "bot challenge") {
		t.Fatalf("expected bot challenge error, got %v", err)
	}
}

func TestIsBotChallenge(t *testing.T) {
	prose := "<html><head><title>Notes on waiting</title></head><body><p>Just a moment, I'm still writing. Attention required for the next step.</p></body></html>"
	interstitial := "<html><head><title>Just a moment...</title></head><body>Enable JavaScript and cookies to continue</body></html>"
	tokenOnly := "<html><head><title>acme.io</title></head><body><script src=\"/cdn-cgi/challenge-platform/h/b/orchestrate/chl_page/v1\"></script></body></html>"
	jsdPage := "<html><head><title>Acme docs</title></head><body><h1>Install</h1><p>Run the installer and reload.</p><script src=\"/cdn-cgi/challenge-platform/scripts/jsd/main.js\"></script></body></html>"
	bigRealPage := "<html><head><title>Crunchbase</title></head><body>" + strings.Repeat("company data ", 5000) + "<script src=/cdn-cgi/challenge-platform/h/b/orchestrate/chl_page/v1></script></body></html>"
	cases := []struct {
		name      string
		status    int
		mitigated string
		body      string
		want      bool
	}{
		{"200 interstitial title", 200, "", interstitial, true},
		{"200 small page whose prose says just a moment", 200, "", prose, false},
		{"200 interstitial path without a title", 200, "", tokenOnly, true},
		{"200 real page with the JSD script", 200, "", jsdPage, false},
		{"200 large real page with challenge script", 200, "", bigRealPage, false},
		{"200 cf-mitigated challenge header", 200, "challenge", prose, true},
		{"403 interstitial", 403, "", interstitial, true},
		{"403 phrase without title", 403, "", "<html><body>Verifying Connection</body></html>", true},
		{"404 that mentions a phrase", 404, "", "<html><body>Sorry, just a moment of downtime: page not found</body></html>", false},
		{"503 interstitial", 503, "", interstitial, true},
		{"502 with a phrase", 502, "", "<html><body>Attention required upstream</body></html>", false},
	}
	for _, c := range cases {
		if got := isBotChallenge(c.status, c.mitigated, c.body); got != c.want {
			t.Errorf("%s: isBotChallenge = %v, want %v", c.name, got, c.want)
		}
	}
}

func TestExaFetchAllowed(t *testing.T) {
	cases := []struct {
		url  string
		want bool
	}{
		{"https://example.com/page", true},
		{"https://news.example.co.uk/a", true},
		{"http://localhost:8080/x", false},
		{"http://127.0.0.1/admin", false},
		{"http://[::1]/", false},
		{"http://192.168.1.10/admin", false},
		{"http://10.0.0.5/", false},
		{"http://172.16.4.2/", false},
		{"http://169.254.1.1/", false},
		{"http://intranet/", false},
		{"http://printer.local/", false},
		{"http://wiki.internal/", false},
		{"https://user:pass@example.com/", false},
	}
	for _, c := range cases {
		if got := exaFetchAllowed(c.url); got != c.want {
			t.Errorf("exaFetchAllowed(%q) = %v, want %v", c.url, got, c.want)
		}
	}
}

func TestWebFetchExaToolBlocksPrivateURLs(t *testing.T) {
	r := NewRegistry()
	r.RegisterBuiltinTools("web_fetch_exa")
	if !r.Has("web_fetch_exa") {
		t.Fatal("expected registry to have web_fetch_exa")
	}
	_, err := r.Execute(context.Background(), "web_fetch_exa", `{"url":"http://127.0.0.1/admin"}`)
	if err == nil || !strings.Contains(err.Error(), "refusing to send") {
		t.Fatalf("expected private URL refusal, got %v", err)
	}
}

// A CRLF file (Windows checkout) edited with the LF text a model sends back
// after read_file: old_content must still match and the file stays CRLF.
func TestEditFileToolCRLF(t *testing.T) {
	dir := t.TempDir()
	filePath := filepath.Join(dir, "crlf.go")
	if err := os.WriteFile(filePath, []byte("func foo() {\r\n\treturn 1\r\n}\r\n"), 0644); err != nil {
		t.Fatalf("failed to create test file: %v", err)
	}

	r := NewRegistry()
	r.RegisterBuiltinTools()
	escapedPath := strings.ReplaceAll(filePath, `\`, `\\`)
	ctx := context.WithValue(context.Background(), AutoExecKey, true)

	argsJSON := `{"path": "` + escapedPath + `", "old_content": "foo() {\n\treturn 1", "new_content": "foo() {\n\tlog()\n\treturn 2"}`
	if _, err := r.Execute(ctx, "edit_file", argsJSON); err != nil {
		t.Fatalf("unexpected error executing edit_file: %v", err)
	}

	readBack, err := os.ReadFile(filePath)
	if err != nil {
		t.Fatalf("failed to read back edited file: %v", err)
	}
	expected := "func foo() {\r\n\tlog()\r\n\treturn 2\r\n}\r\n"
	if string(readBack) != expected {
		t.Fatalf("expected %q, got %q", expected, string(readBack))
	}
}

// A hidden directory given as the search path (".github", ".config") was skipped as if it were
// a nested hidden directory, so grep and glob reported nothing inside it.
func TestGrepGlobInHiddenSearchRoot(t *testing.T) {
	dir := filepath.Join(t.TempDir(), ".github")
	if err := os.MkdirAll(filepath.Join(dir, "workflows"), 0755); err != nil {
		t.Fatalf("failed to create hidden dir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "workflows", "ci.yml"), []byte("name: ci\n"), 0644); err != nil {
		t.Fatalf("failed to write ci.yml: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(dir, ".cache"), 0755); err != nil {
		t.Fatalf("failed to create nested hidden dir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".cache", "hidden.yml"), []byte("name: hidden\n"), 0644); err != nil {
		t.Fatalf("failed to write hidden.yml: %v", err)
	}

	r := NewRegistry()
	r.RegisterBuiltinTools()
	escapedDir := strings.ReplaceAll(dir, `\`, `\\`)
	ctx := context.Background()

	res, err := r.Execute(ctx, "grep", `{"path": "`+escapedDir+`", "pattern": "name:"}`)
	if err != nil {
		t.Fatalf("unexpected error executing grep: %v", err)
	}
	if !strings.Contains(res, "ci.yml") {
		t.Errorf("grep should search inside a hidden search root; got:\n%s", res)
	}
	if strings.Contains(res, "hidden.yml") {
		t.Errorf("grep should still skip nested hidden directories; got:\n%s", res)
	}

	res, err = r.Execute(ctx, "glob", `{"path": "`+escapedDir+`", "pattern": "**/*.yml"}`)
	if err != nil {
		t.Fatalf("unexpected error executing glob: %v", err)
	}
	if !strings.Contains(res, "ci.yml") {
		t.Errorf("glob should search inside a hidden search root; got:\n%s", res)
	}
	if strings.Contains(res, "hidden.yml") {
		t.Errorf("glob should still skip nested hidden directories; got:\n%s", res)
	}
}

// A single line over the scanner buffer (a minified bundle, a one-line JSON dump) made grep
// stop reading the file, so matches on the lines after it were never reported.
func TestGrepContinuesPastVeryLongLine(t *testing.T) {
	dir := t.TempDir()
	long := strings.Repeat("x", 2*1024*1024)
	content := "first needle\n" + long + "\nlast needle\n"
	if err := os.WriteFile(filepath.Join(dir, "bundle.min.js"), []byte(content), 0644); err != nil {
		t.Fatalf("failed to write bundle: %v", err)
	}

	r := NewRegistry()
	r.RegisterBuiltinTools()
	res, err := r.Execute(context.Background(), "grep", `{"path": "`+strings.ReplaceAll(dir, `\`, `\\`)+`", "pattern": "needle"}`)
	if err != nil {
		t.Fatalf("unexpected error executing grep: %v", err)
	}
	if !strings.Contains(res, ":1:first needle") {
		t.Errorf("grep should report the line before the long line; got:\n%.300s", res)
	}
	if !strings.Contains(res, ":3:last needle") {
		t.Errorf("grep should report the line after the long line; got:\n%.300s", res)
	}
}
