package utils

import "testing"

func TestGetLastCodeBlock(t *testing.T) {
	tests := []struct {
		name     string
		markdown string
		want     string
	}{
		{
			name:     "no code block",
			markdown: "just text",
			want:     "",
		},
		{
			name:     "last of two blocks",
			markdown: "```sh\nfirst\n```\ntext\n```sh\nsecond\n```",
			want:     "second",
		},
		{
			name:     "indented block in a list",
			markdown: "1. Check:\n   ```sh\n   git status\n   ```",
			want:     "git status",
		},
		{
			name:     "indented block after a top level one",
			markdown: "```sh\nfirst\n```\n1. Then:\n   ```py\n   if x:\n       run()\n   ```",
			want:     "if x:\n    run()",
		},
		{
			name:     "indented backticks inside a block",
			markdown: "```py\ndoc = \"\"\"\n    ```\n\"\"\"\n```",
			want:     "doc = \"\"\"\n    ```\n\"\"\"",
		},
		{
			name:     "unfinished last block",
			markdown: "```sh\nfirst\n```\ntext\n```sh\nsec",
			want:     "first",
		},
		{
			name:     "inline triple backticks",
			markdown: "```ls```\n```sh\npwd\n```",
			want:     "pwd",
		},
		{
			name:     "four backtick block",
			markdown: "````md\n```sh\nls\n```\n````",
			want:     "```sh\nls\n```",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := GetLastCodeBlock(tt.markdown); got != tt.want {
				t.Errorf("GetLastCodeBlock() = %q, want %q", got, tt.want)
			}
		})
	}
}
