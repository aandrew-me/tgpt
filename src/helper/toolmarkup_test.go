package helper

import (
	"encoding/json"
	stdhttp "net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/aandrew-me/tgpt/v2/src/structs"
	"github.com/aandrew-me/tgpt/v2/src/tools"
)

func contentChunkServer(t *testing.T, chunks []string) *httptest.Server {
	t.Helper()
	step := 0
	return httptest.NewServer(stdhttp.HandlerFunc(func(w stdhttp.ResponseWriter, r *stdhttp.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		if step == 0 {
			step++
			for _, chunk := range chunks {
				payload, _ := json.Marshal(map[string]any{
					"choices": []any{map[string]any{"delta": map[string]any{"content": chunk}}},
				})
				_, _ = w.Write([]byte("data: " + string(payload) + "\n\n"))
			}
		} else {
			_, _ = w.Write([]byte("data: {\"choices\":[{\"delta\":{\"content\":\"done\"}}]}\n\n"))
		}
	}))
}

func toolMessageContents(turnMsgs []interface{}) []string {
	var contents []string
	for _, msg := range turnMsgs {
		if tm, ok := msg.(structs.ToolMessage); ok {
			contents = append(contents, tm.Content)
		}
	}
	return contents
}

// A gateway that streams DeepSeek DSML markup as content (instead of
// structured tool_calls) must still have the call executed, and the markup
// must not leak into the displayed text or history. Chunks split the marker
// and the parameter value across deltas.
func TestDSMLToolCallInContentExecutes(t *testing.T) {
	server := contentChunkServer(t, []string{
		"<｜DSM",
		"L｜function_calls><｜DSML｜invoke name=\"execute_command\"><｜DSML｜parameter name=\"command\" string=\"true\">echo dsml_",
		"output</｜DSML｜parameter></｜DSML｜invoke></｜DSML｜function_calls>",
	})
	defer server.Close()

	tools.DefaultRegistry.RegisterBuiltinTools("execute_command")
	params := structs.Params{Provider: "openai", Url: server.URL, Tools: tools.DefaultRegistry.GetOpenAITools()}
	extraOptions := structs.ExtraOptions{IsNormal: true, AutoExec: true}

	resultText, turnMsgs, err := MakeRequestAndGetData("run it", params, extraOptions)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if strings.Contains(resultText, "DSML") {
		t.Errorf("expected DSML markup to be consumed, got result %q", resultText)
	}
	contents := toolMessageContents(turnMsgs)
	if len(contents) != 1 || !strings.Contains(contents[0], "dsml_output") {
		t.Errorf("expected one executed tool call with dsml_output, got %#v", contents)
	}
}

func TestXMLToolCallInContentExecutes(t *testing.T) {
	server := contentChunkServer(t, []string{
		`<tool_call>{"name":"execute_command","arguments":{"command":"echo xml_output"}}</tool_call>`,
	})
	defer server.Close()

	tools.DefaultRegistry.RegisterBuiltinTools("execute_command")
	params := structs.Params{Provider: "openai", Url: server.URL, Tools: tools.DefaultRegistry.GetOpenAITools()}
	extraOptions := structs.ExtraOptions{IsNormal: true, AutoExec: true}

	resultText, turnMsgs, err := MakeRequestAndGetData("run it", params, extraOptions)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if strings.Contains(resultText, "<tool_call>") {
		t.Errorf("expected tool_call markup to be consumed, got result %q", resultText)
	}
	contents := toolMessageContents(turnMsgs)
	if len(contents) != 1 || !strings.Contains(contents[0], "xml_output") {
		t.Errorf("expected one executed tool call with xml_output, got %#v", contents)
	}
}

// Markup naming a tool that is not enabled is ordinary text: it must be shown
// verbatim rather than executed or silently dropped.
func TestUnknownToolMarkupInContentIsShown(t *testing.T) {
	dsml := "<｜DSML｜function_calls><｜DSML｜invoke name=\"no_such_tool\"><｜DSML｜parameter name=\"command\" string=\"true\">echo hi</｜DSML｜parameter></｜DSML｜invoke></｜DSML｜function_calls>"
	server := contentChunkServer(t, []string{dsml})
	defer server.Close()

	tools.DefaultRegistry.RegisterBuiltinTools("execute_command")
	params := structs.Params{Provider: "openai", Url: server.URL, Tools: tools.DefaultRegistry.GetOpenAITools()}
	extraOptions := structs.ExtraOptions{IsNormal: true, AutoExec: true}

	resultText, turnMsgs, err := MakeRequestAndGetData("run it", params, extraOptions)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(resultText, "DSML") {
		t.Errorf("expected unknown-tool markup to be shown as text, got %q", resultText)
	}
	if contents := toolMessageContents(turnMsgs); len(contents) != 0 {
		t.Errorf("expected no tool execution, got %#v", contents)
	}
}

// Markup inside a markdown fence is a quoted example, not a call: it must be
// shown as text and never executed.
func TestFencedToolCallInContentIsShownNotExecuted(t *testing.T) {
	server := contentChunkServer(t, []string{
		"Example:\n```\n<tool_call>{\"name\":\"execute_command\",\"arguments\":{\"command\":\"echo fenced_output\"}}</tool_call>\n```\nDone.",
	})
	defer server.Close()

	tools.DefaultRegistry.RegisterBuiltinTools("execute_command")
	params := structs.Params{Provider: "openai", Url: server.URL, Tools: tools.DefaultRegistry.GetOpenAITools()}
	extraOptions := structs.ExtraOptions{IsNormal: true, AutoExec: true}

	resultText, turnMsgs, err := MakeRequestAndGetData("show an example", params, extraOptions)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(resultText, "<tool_call>") || !strings.Contains(resultText, "fenced_output") {
		t.Errorf("expected fenced example to be shown as text, got %q", resultText)
	}
	if contents := toolMessageContents(turnMsgs); len(contents) != 0 {
		t.Errorf("expected no tool execution for fenced markup, got %#v", contents)
	}
}

// A real call after the fence closes still executes; only the fenced example
// is treated as text.
func TestToolCallAfterFenceClosesExecutes(t *testing.T) {
	server := contentChunkServer(t, []string{
		"```\n<tool_call>{\"name\":\"execute_command\",\"arguments\":{\"command\":\"echo fenced_output\"}}</tool_call>\n```\n" +
			"<tool_call>{\"name\":\"execute_command\",\"arguments\":{\"command\":\"echo real_output\"}}</tool_call>",
	})
	defer server.Close()

	tools.DefaultRegistry.RegisterBuiltinTools("execute_command")
	params := structs.Params{Provider: "openai", Url: server.URL, Tools: tools.DefaultRegistry.GetOpenAITools()}
	extraOptions := structs.ExtraOptions{IsNormal: true, AutoExec: true}

	resultText, turnMsgs, err := MakeRequestAndGetData("run it", params, extraOptions)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	contents := toolMessageContents(turnMsgs)
	if len(contents) != 1 || !strings.Contains(contents[0], "real_output") {
		t.Fatalf("expected only the unfenced call to execute with real_output, got %#v", contents)
	}
	if !strings.Contains(resultText, "fenced_output") {
		t.Errorf("expected fenced example to remain in result text, got %q", resultText)
	}
	if strings.Contains(resultText, "real_output") {
		t.Errorf("expected real call markup to be consumed, got %q", resultText)
	}
}

// A fence split across streamed chunks ("“" then "`...") must still be
// recognised before the following marker is judged.
func TestToolTextFilterFenceSplitAcrossChunks(t *testing.T) {
	tools.DefaultRegistry.RegisterBuiltinTools("execute_command")
	f := newToolTextFilter(tools.DefaultRegistry.GetOpenAITools())

	out := f.write("``")
	out += f.write("`\n<tool_call>{\"name\":\"execute_command\",\"arguments\":{\"command\":\"echo x\"}}</tool_call>\n```")
	out += f.flush()

	if !strings.Contains(out, "<tool_call>") {
		t.Errorf("expected fenced markup to be shown as text, got %q", out)
	}
	if len(f.calls) != 0 {
		t.Errorf("expected no captured calls, got %#v", f.calls)
	}
}
