//go:build !freebsd
// +build !freebsd

package clipboard

import (
	"context"
	"fmt"

	"golang.design/x/clipboard"
)

// CopyToClipboard copies text to the system clipboard
func CopyToClipboard(text string) {
	if err := clipboard.Init(); err != nil {
		return
	}
	if _, err := clipboard.Write(context.Background(), clipboard.FmtText, []byte(text)); err == nil {
		fmt.Println("Copied command to clipboard")
	}
}
