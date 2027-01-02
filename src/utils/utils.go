package utils

import (
	"encoding/hex"
	"fmt"
	"io"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/aandrew-me/tgpt/v2/src/client"
	http "github.com/bogdanfinn/fhttp"
	crypto_rand "crypto/rand"

	"github.com/fatih/color"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/text"
)

func GenerateHexString(length int) (string, error) {
	if length <= 0 {
		return "", nil
	}

	byteLength := (length + 1) / 2
	b := make([]byte, byteLength)

	if _, err := crypto_rand.Read(b); err != nil {
		return "", err
	}

	// Encode to hex and truncate to handle odd lengths
	hexString := hex.EncodeToString(b)
	return hexString[:length], nil
}

func RandomString(length int) string {
	characters := "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-"
	result := make([]byte, length)

	for i := 0; i < length; i++ {
		result[i] = characters[rand.Intn(len(characters))]
	}
	return string(result)
}

func GenerateRandomNumber(length int) string {
	numbers := []rune("0123456789")
	result := make([]rune, length)
	for i := range result {
		result[i] = numbers[rand.Intn(len(numbers))]
	}

	return string(result)
}

func LogToFile(text string, logType string, logPath string) {
	logTxt := logType + ": " + text

	file, err := os.OpenFile(logPath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		fmt.Fprintln(os.Stderr, "Error:", err)

	}
	defer file.Close()

	_, err = file.WriteString(logTxt + "\n\n")
	if err != nil {
		fmt.Fprintln(os.Stderr, "Error:", err)

	}
}

func PrintError(text string) {
	red := color.New(color.FgRed)

	red.Fprintln(os.Stderr, text)
}

func DownloadImage(url string, destDir string) error {
	client, err := client.NewClient()
	if err != nil {
		return err
	}

	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		// Handle error
		return err
	}

	response, err := client.Do(req)

	if err != nil {
		return err
	}
	defer response.Body.Close()

	fileName := filepath.Join(destDir, filepath.Base(url))
	file, err := os.Create(fileName)
	if err != nil {
		return err
	}
	defer file.Close()

	_, err = io.Copy(file, response.Body)
	if err != nil {
		return err
	}
	fmt.Println("Saved image", fileName)

	return nil
}

func OpenImage(path string) error {
	switch runtime.GOOS {
	case "linux":
		return exec.Command("xdg-open", path).Start()
	case "darwin":
		return exec.Command("open", path).Start()
	case "windows":
		return exec.Command("cmd", "/c", "start", "", path).Start()
	default:
		return exec.ErrNotFound
	}
}

// GetLastCodeBlock returns the code of the last finished code block, without the
// indentation it has inside a list item.
func GetLastCodeBlock(markdown string) string {
	lastBlock := ""
	for _, lines := range fencedCodeBlocks(markdown) {
		end := lines.At(lines.Len() - 1).Stop
		next, _, _ := strings.Cut(markdown[end:], "\n")
		fence := strings.IndexAny(next, "`~")
		if fence < 0 {
			continue
		}
		// The next line closed the block if other text in its place would be
		// part of the block. Otherwise the list or quote around it ended first.
		blocks := fencedCodeBlocks(markdown[:end] + next[:fence] + "x")
		if blocks[len(blocks)-1].Len() > lines.Len() {
			lastBlock = strings.TrimSuffix(string(lines.Value([]byte(markdown))), "\n")
		}
	}
	return lastBlock
}

// fencedCodeBlocks returns the lines of each code block that is not empty.
func fencedCodeBlocks(markdown string) []*text.Segments {
	var blocks []*text.Segments
	document := goldmark.DefaultParser().Parse(text.NewReader([]byte(markdown)))
	_ = ast.Walk(document, func(node ast.Node, entering bool) (ast.WalkStatus, error) {
		if block, ok := node.(*ast.FencedCodeBlock); ok && entering && block.Lines().Len() > 0 {
			blocks = append(blocks, block.Lines())
		}
		return ast.WalkContinue, nil
	})
	return blocks
}
