package helper

import (
	"bytes"
	"encoding/json"
	"fmt"
	"html"
	"regexp"
	"strings"

	"github.com/aandrew-me/tgpt/v2/src/structs"
)

// Some providers/gateways serving DeepSeek models fail to convert the model's
// native tool-call markup into structured tool_calls deltas and instead stream
// it as plain text content (e.g. "<｜DSML｜function_calls>..."). Structured-only
// handling then prints that markup to the terminal and never executes it.
// toolTextFilter holds such markup back while streaming and, when a complete
// block parses into a call for an enabled tool, hands it to the normal tool
// execution path; anything else is shown as ordinary text.
var toolMarkupFormats = []struct{ start, end string }{
	{"<｜DSML｜function_calls>", "</｜DSML｜function_calls>"},
	{"<tool_call>", "</tool_call>"},
}

var (
	dsmlInvokeRe   = regexp.MustCompile(`(?s)<｜DSML｜invoke name="([^"]+)">(.*?)</｜DSML｜invoke>`)
	dsmlParamRe    = regexp.MustCompile(`(?s)<｜DSML｜parameter name="([^"]+)"(?:\s+string="([^"]*)")?>(.*?)</｜DSML｜parameter>`)
	toolCallOpenRe = regexp.MustCompile(`(?s)<tool_call>\s*(.*?)\s*</tool_call>`)
)

type toolTextFilter struct {
	allowed   map[string]bool
	calls     []structs.ToolCall
	buf       string
	capturing bool
	format    struct{ start, end string }
	nextID    int
	// ticks counts "```" occurrences in text already emitted for display, so
	// parity tells whether a marker sits inside a fenced code block (quoted
	// example) rather than being a real call.
	ticks int
}

func newToolTextFilter(toolDefs []any) *toolTextFilter {
	allowed := make(map[string]bool)
	for _, def := range toolDefs {
		raw, err := json.Marshal(def)
		if err != nil {
			continue
		}
		var probe struct {
			Name     string `json:"name"`
			Function struct {
				Name string `json:"name"`
			} `json:"function"`
		}
		if err := json.Unmarshal(raw, &probe); err != nil {
			continue
		}
		if probe.Function.Name != "" {
			allowed[probe.Function.Name] = true
		} else if probe.Name != "" {
			allowed[probe.Name] = true
		}
	}
	return &toolTextFilter{allowed: allowed}
}

// acceptBlock parses a captured markup block. It reports whether the block
// was consumed as tool calls; unparseable blocks and calls for tools that are
// not enabled are left to be displayed as text.
func (f *toolTextFilter) acceptBlock(block string) bool {
	calls, ok := parseToolMarkupBlock(block)
	if !ok {
		return false
	}
	for _, call := range calls {
		if len(f.allowed) > 0 && !f.allowed[call.Function.Name] {
			return false
		}
	}
	for i := range calls {
		calls[i].ID = fmt.Sprintf("call_%d", f.nextID)
		f.nextID++
	}
	f.calls = append(f.calls, calls...)
	return true
}

// write consumes a streamed text chunk and returns the part that is safe to
// display now. A trailing fragment that could be the start of a markup block
// split across chunks is held back. A marker inside a fenced code block is
// quoted prose, not a call: it is emitted as plain text and only a marker
// after the fence closes starts capturing.
func (f *toolTextFilter) write(text string) string {
	f.buf += text
	var out strings.Builder
	emit := func(s string) {
		out.WriteString(s)
		f.ticks += strings.Count(s, "```")
	}
	for {
		if !f.capturing {
			idx, format, found := earliestToolMarkupStart(f.buf)
			if !found {
				hold := toolMarkupPrefixSuffixLen(f.buf)
				if tickHold := trailingBacktickHold(f.buf); tickHold > hold {
					hold = tickHold
				}
				emit(f.buf[:len(f.buf)-hold])
				f.buf = f.buf[len(f.buf)-hold:]
				break
			}
			if (f.ticks+strings.Count(f.buf[:idx], "```"))%2 == 1 {
				emit(f.buf[:idx+len(format.start)])
				f.buf = f.buf[idx+len(format.start):]
				continue
			}
			emit(f.buf[:idx])
			f.buf = f.buf[idx:]
			f.capturing = true
			f.format = format
			continue
		}
		idx := strings.Index(f.buf, f.format.end)
		if idx == -1 {
			break
		}
		end := idx + len(f.format.end)
		block := f.buf[:end]
		f.buf = f.buf[end:]
		f.capturing = false
		if !f.acceptBlock(block) {
			emit(block)
		}
	}
	return out.String()
}

// flush resolves whatever is held back at end of stream: a complete captured
// block becomes tool calls, anything else is returned for display.
func (f *toolTextFilter) flush() string {
	if f.capturing {
		block := f.buf
		f.buf = ""
		f.capturing = false
		if f.acceptBlock(block) {
			return ""
		}
		return block
	}
	out := f.buf
	f.buf = ""
	return out
}

func earliestToolMarkupStart(s string) (int, struct{ start, end string }, bool) {
	best := -1
	var bestFormat struct{ start, end string }
	for _, format := range toolMarkupFormats {
		if idx := strings.Index(s, format.start); idx >= 0 && (best == -1 || idx < best) {
			best = idx
			bestFormat = format
		}
	}
	return best, bestFormat, best >= 0
}

// trailingBacktickHold holds back up to two trailing backticks so a "```"
// fence split across chunks is counted whole once the rest arrives.
func trailingBacktickHold(s string) int {
	n := 0
	for i := len(s) - 1; i >= 0 && s[i] == '`' && n < 2; i-- {
		n++
	}
	return n
}

func toolMarkupPrefixSuffixLen(s string) int {
	best := 0
	for _, format := range toolMarkupFormats {
		maxHold := len(format.start) - 1
		if maxHold > len(s) {
			maxHold = len(s)
		}
		for hold := maxHold; hold > best; hold-- {
			if strings.HasPrefix(format.start, s[len(s)-hold:]) {
				best = hold
				break
			}
		}
	}
	return best
}

func parseToolMarkupBlock(block string) ([]structs.ToolCall, bool) {
	switch {
	case strings.Contains(block, "<｜DSML｜function_calls>"):
		return parseDSMLToolCalls(block)
	case strings.Contains(block, "<tool_call>"):
		return parseXMLToolCalls(block)
	default:
		return nil, false
	}
}

func parseDSMLToolCalls(block string) ([]structs.ToolCall, bool) {
	invokes := dsmlInvokeRe.FindAllStringSubmatch(block, -1)
	if len(invokes) == 0 {
		return nil, false
	}
	calls := make([]structs.ToolCall, 0, len(invokes))
	for _, invoke := range invokes {
		args := make(map[string]any)
		for _, param := range dsmlParamRe.FindAllStringSubmatch(invoke[2], -1) {
			raw := strings.TrimSpace(param[3])
			if param[2] == "false" {
				var value any
				if err := json.Unmarshal([]byte(raw), &value); err == nil {
					args[param[1]] = value
					continue
				}
			}
			args[param[1]] = html.UnescapeString(raw)
		}
		argBytes, err := json.Marshal(args)
		if err != nil {
			return nil, false
		}
		calls = append(calls, structs.ToolCall{
			Type: "function",
			Function: structs.ToolCallFunction{
				Name:      invoke[1],
				Arguments: string(argBytes),
			},
		})
	}
	return calls, true
}

func parseXMLToolCalls(block string) ([]structs.ToolCall, bool) {
	match := toolCallOpenRe.FindStringSubmatch(block)
	if match == nil {
		return nil, false
	}
	inner := strings.TrimSpace(match[1])
	inner = strings.TrimPrefix(inner, "```json")
	inner = strings.TrimPrefix(inner, "```")
	inner = strings.TrimSuffix(strings.TrimSpace(inner), "```")

	var probe struct {
		Name       string          `json:"name"`
		Arguments  json.RawMessage `json:"arguments"`
		Parameters json.RawMessage `json:"parameters"`
	}
	if err := json.Unmarshal([]byte(inner), &probe); err != nil || probe.Name == "" {
		return nil, false
	}
	rawArgs := probe.Arguments
	if len(rawArgs) == 0 {
		rawArgs = probe.Parameters
	}
	if len(rawArgs) == 0 {
		rawArgs = []byte("{}")
	}
	argStr, ok := normalizeToolCallArgs(rawArgs)
	if !ok {
		return nil, false
	}
	return []structs.ToolCall{{
		Type: "function",
		Function: structs.ToolCallFunction{
			Name:      probe.Name,
			Arguments: argStr,
		},
	}}, true
}

func normalizeToolCallArgs(raw []byte) (string, bool) {
	text := strings.TrimSpace(string(raw))
	if strings.HasPrefix(text, "\"") {
		var decoded string
		if err := json.Unmarshal([]byte(text), &decoded); err != nil {
			return "", false
		}
		text = strings.TrimSpace(decoded)
	}
	if text == "" {
		text = "{}"
	}
	if !json.Valid([]byte(text)) || !strings.HasPrefix(text, "{") {
		return "", false
	}
	var compact bytes.Buffer
	if err := json.Compact(&compact, []byte(text)); err != nil {
		return "", false
	}
	return compact.String(), true
}
