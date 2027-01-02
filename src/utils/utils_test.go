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
		{
			name:     "fence on the line of a list marker",
			markdown: "1. ```sh\n   ls\n   ```\n\n```sh\nreal\n```",
			want:     "real",
		},
		{
			name:     "last fence on the line of a list marker",
			markdown: "- ```sh\n  ls -l\n  ```",
			want:     "ls -l",
		},
		{
			name:     "backticks in indented code",
			markdown: "    ```\n\n```sh\nactual\n```",
			want:     "actual",
		},
		{
			name:     "indented opening fence",
			markdown: "   ```text\n   before\n      ```\n   after\n   ```",
			want:     "before\n   ```\nafter",
		},
		{
			name:     "unfinished block in a list before another block",
			markdown: "1. Example:\n   ```sh\n   unfinished\n\noutside\n\n```sh\nactual\n```",
			want:     "actual",
		},
		{
			name:     "tilde block with backticks in it",
			markdown: "> ~~~~sh\n> ls\n> ```\n> ~~~~",
			want:     "ls\n```",
		},
		{
			name:     "unfinished block before a fence of another kind",
			markdown: "```sh\nfirst\n```\n- ````sh\n  unfinished\n\n```\nalso unfinished",
			want:     "first",
		},
		{
			name:     "unfinished block in a list before a top-level fence",
			markdown: "```sh\nfirst\n```\n1. Example:\n   ```sh\n   unfinished\n~~~",
			want:     "first",
		},
		{
			name:     "unfinished block in a quote before a longer block",
			markdown: "> ````sh\n> unfinished\n```",
			want:     "",
		},
		{
			name:     "unfinished block in a quote before the same fence",
			markdown: "> ```sh\n> unfinished\n```",
			want:     "",
		},
		{
			name:     "unfinished block in a list after another block",
			markdown: "```sh\nfirst\n```\n1. Example:\n   ```sh\n   unfinished\n\noutside",
			want:     "first",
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
