package search

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"
)

func TestWebRouterArgs(t *testing.T) {
	got := webrouterArgs(SearchParams{Query: "-rf docker tutorial", NumResults: 3, SiteFilter: "reddit.com"})
	want := []string{
		"--python", ">=3.11", "--from", "webrouter==0.19.0", "webrouter", "search",
		"-n", "3", "--no-data-apis", "--timeout", "30",
		"--include-domain", "reddit.com", "--", "-rf docker tutorial",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("unexpected args:\n got %q\nwant %q", got, want)
	}
	if got := webrouterArgs(SearchParams{Query: "q", NumResults: 500}); got[7] != "20" {
		t.Errorf("expected results capped at 20, got %q", got[7])
	}
	if got := webrouterArgs(SearchParams{Query: "q"}); got[7] != "5" || strings.Contains(strings.Join(got, " "), "--include-domain") {
		t.Errorf("expected 5 results by default and no domain filter, got %q", got)
	}
}

func sortedEnv(env []string) []string {
	sort.Strings(env)
	return env
}

func TestWebRouterEnvDropsKeys(t *testing.T) {
	environ := []string{
		"PATH=/usr/bin", "HOME=/home/me", "TMPDIR=/tmp", "LANG=en_US.UTF-8",
		"TAVILY_API_KEY=secret", "EXA_API_KEY=secret", "OPENAI_API_KEY=secret",
		"KEENABLE_API_KEY=secret", "AI_API_KEY=secret", "Path=/ignored-off-windows",
		"UV_DEFAULT_INDEX=https://mirror.example/simple", "UV_NATIVE_TLS=1",
	}
	got, err := webrouterEnv(environ, "linux", "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := []string{"HOME=/home/me", "LANG=en_US.UTF-8", "PATH=/usr/bin", "TMPDIR=/tmp",
		"UV_DEFAULT_INDEX=https://mirror.example/simple", "UV_NATIVE_TLS=1"}
	if !reflect.DeepEqual(sortedEnv(got), want) {
		t.Errorf("unexpected env:\n got %q\nwant %q", got, want)
	}
}

func TestWebRouterEnvWindowsCase(t *testing.T) {
	environ := []string{"Path=C:\\bin", "SystemRoot=C:\\Windows", "temp=C:\\t", "TEMP=C:\\T", "tavily_api_key=secret"}
	got, err := webrouterEnv(environ, "windows", "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := []string{"PATH=C:\\bin", "SYSTEMROOT=C:\\Windows", "TEMP=C:\\T"}
	if !reflect.DeepEqual(sortedEnv(got), want) {
		t.Errorf("unexpected env:\n got %q\nwant %q", got, want)
	}
}

func TestWebRouterEnvProxy(t *testing.T) {
	got, err := webrouterEnv([]string{"PATH=/usr/bin"}, "linux", "http://127.0.0.1:8080")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := []string{"HTTPS_PROXY=http://127.0.0.1:8080", "HTTP_PROXY=http://127.0.0.1:8080", "PATH=/usr/bin"}
	if !reflect.DeepEqual(sortedEnv(got), want) {
		t.Errorf("unexpected env:\n got %q\nwant %q", got, want)
	}
	if _, err := webrouterEnv(nil, "linux", "socks5://127.0.0.1:1080"); err == nil {
		t.Error("expected an error for a SOCKS proxy")
	}
}

func TestParseWebRouterResponse(t *testing.T) {
	body := []byte(`{"provider": "nimble", "query": "go errors", "results": [
		{"url": "https://go.dev/blog/error-handling-and-go", "title": "Error handling and Go", "description": "Errors are values.", "content": "Go code uses error values to indicate an abnormal state."},
		{"url": "javascript:alert(1)", "title": "Bad scheme", "description": "skipped", "content": ""},
		{"url": "/relative/path", "title": "Relative", "description": "skipped", "content": ""},
		{"url": "ftp://files.example.com/a.txt", "title": "FTP", "description": "skipped", "content": ""},
		{"url": "https://go.dev/doc/effective_go", "title": "", "description": "Same text.", "content": "Same text."},
		{"url": "https://example.com/third", "title": "Third", "description": "over the limit", "content": ""}
	]}`)

	results, err := parseWebRouterResponse(body, 2, false)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(results) != 2 {
		t.Fatalf("expected 2 results (bad links skipped, limit applied), got %d", len(results))
	}
	if results[0].Snippet != "Errors are values." || results[0].Content != "Go code uses error values to indicate an abnormal state." {
		t.Errorf("unexpected first result: %+v", results[0])
	}
	if results[1].Title != "https://go.dev/doc/effective_go" || results[1].Content != "" {
		t.Errorf("expected URL as title and no duplicate content, got %+v", results[1])
	}
	if _, err := parseWebRouterResponse([]byte(`not json`), 5, false); err == nil {
		t.Error("expected an error for invalid JSON")
	}
}

func TestWebRouterSearchRunsKeyless(t *testing.T) {
	original := runWebRouterCommand
	defer func() { runWebRouterCommand = original }()

	var gotArgs, gotEnv []string
	runWebRouterCommand = func(ctx context.Context, args []string, env []string, dir string) ([]byte, error) {
		gotArgs, gotEnv = args, env
		if dir == "" {
			t.Error("expected a working directory")
		}
		return []byte(`{"results": [{"url": "https://go.dev/doc/go1.27", "title": "Go 1.27 Release Notes", "description": "The latest Go release.", "content": ""}]}`), nil
	}

	results, err := webrouterSearch(context.Background(), SearchParams{Query: "go release"}, []string{"PATH=/usr/bin", "TAVILY_API_KEY=secret"}, "linux", "", false)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(results) != 1 || results[0].URL != "https://go.dev/doc/go1.27" {
		t.Errorf("unexpected results: %+v", results)
	}
	if gotArgs[len(gotArgs)-1] != "go release" {
		t.Errorf("expected the query last, got %q", gotArgs)
	}
	for _, entry := range gotEnv {
		if strings.Contains(entry, "API_KEY") {
			t.Errorf("provider key leaked into the WebRouter environment: %s", entry)
		}
	}
}

func TestWebRouterSearchErrors(t *testing.T) {
	original := runWebRouterCommand
	defer func() { runWebRouterCommand = original }()

	runWebRouterCommand = func(ctx context.Context, args []string, env []string, dir string) ([]byte, error) {
		return nil, &exec.Error{Name: "uvx", Err: exec.ErrNotFound}
	}
	_, err := webrouterSearch(context.Background(), SearchParams{Query: "q"}, nil, "linux", "", false)
	if err == nil || !strings.Contains(err.Error(), "needs uv") {
		t.Errorf("expected a missing-uv error, got %v", err)
	}

	runWebRouterCommand = func(ctx context.Context, args []string, env []string, dir string) ([]byte, error) {
		return nil, errors.New("exit status 1: secret provider detail")
	}
	_, err = webrouterSearch(context.Background(), SearchParams{Query: "q"}, nil, "linux", "", false)
	if err == nil || strings.Contains(err.Error(), "secret") {
		t.Errorf("expected a fixed error message, got %v", err)
	}
}

func TestWebRouterSearchCapsResults(t *testing.T) {
	original := runWebRouterCommand
	defer func() { runWebRouterCommand = original }()

	var items []string
	for i := 0; i < 25; i++ {
		items = append(items, fmt.Sprintf(`{"url": "https://example.com/%d", "title": "t%d", "description": "d%d"}`, i, i, i))
	}
	body := []byte(`{"results": [` + strings.Join(items, ",") + `]}`)
	runWebRouterCommand = func(ctx context.Context, args []string, env []string, dir string) ([]byte, error) {
		return body, nil
	}
	for _, tc := range []struct{ asked, want int }{{0, 5}, {50, 20}, {3, 3}} {
		got, err := webrouterSearch(context.Background(), SearchParams{Query: "q", NumResults: tc.asked}, nil, "linux", "", false)
		if err != nil {
			t.Fatalf("asked %d: unexpected error: %v", tc.asked, err)
		}
		if len(got) != tc.want {
			t.Errorf("asked %d: got %d results, want %d", tc.asked, len(got), tc.want)
		}
	}
}

func TestWebRouterSearchHonoursCancel(t *testing.T) {
	original := runWebRouterCommand
	defer func() { runWebRouterCommand = original }()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	runWebRouterCommand = func(ctx context.Context, args []string, env []string, dir string) ([]byte, error) {
		if ctx.Err() == nil {
			t.Error("the caller's cancellation did not reach the command")
		}
		return nil, ctx.Err()
	}
	if _, err := PerformWebRouterSearch(ctx, SearchParams{Query: "q"}, false); !errors.Is(err, context.Canceled) {
		t.Errorf("expected a cancelled search, got %v", err)
	}
}

func TestWebRouterInheritedPipes(t *testing.T) {
	// Use this test binary as a stand-in for uvx and its worker.
	switch os.Getenv("TGPT_TEST_UVX") {
	case "worker":
		for i := 0; i < 300; i++ {
			if _, err := os.Stat("stop"); err == nil {
				_ = os.WriteFile("stopped", nil, 0600)
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
		return
	case "parent":
		child := exec.Command(os.Getenv("TGPT_TEST_WORKER"), "-test.run=^TestWebRouterInheritedPipes$")
		child.Env = append(os.Environ(), "TGPT_TEST_UVX=worker")
		child.Stdout, child.Stderr = os.Stdout, os.Stderr
		if err := child.Start(); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile("ready", nil, 0600); err != nil {
			t.Fatal(err)
		}
		_ = child.Wait()
		return
	}
	dir := t.TempDir()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	name := "uvx"
	if filepath.Ext(exe) == ".exe" {
		name += ".exe"
	}
	data, err := os.ReadFile(exe)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(dir, name), data, 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	t.Setenv("TGPT_TEST_WORKER", exe)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() {
		_, err := runWebRouterCommand(ctx, []string{"-test.run=^TestWebRouterInheritedPipes$"}, append(os.Environ(), "TGPT_TEST_UVX=parent"), dir)
		done <- err
	}()
	for {
		if _, err := os.Stat(filepath.Join(dir, "ready")); err == nil {
			break
		}
		select {
		case err := <-done:
			t.Fatalf("worker failed to start: %v", err)
		case <-ctx.Done():
			t.Fatal("worker startup timed out")
		case <-time.After(10 * time.Millisecond):
		}
	}
	defer func() {
		_ = os.WriteFile(filepath.Join(dir, "stop"), nil, 0600)
		for i := 0; i < 100; i++ {
			if _, err := os.Stat(filepath.Join(dir, "stopped")); err == nil {
				break
			}
			time.Sleep(10 * time.Millisecond)
		}
	}()
	cancel()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("cancellation succeeded unexpectedly")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("child kept output pipes open after cancellation")
	}
}
