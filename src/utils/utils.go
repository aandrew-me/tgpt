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

func GetLastCodeBlock(markdown string) string {
	var lastBlock, block []string
	fence := "" // backticks of the fence that is open, if any
	indent := 0

	// Read top down: which ``` opens a block and which closes it depends on the ones before it.
	for _, line := range strings.Split(markdown, "\n") {
		// Blocks inside list items are indented along with their fences
		trimmed := strings.TrimLeft(line, " \t")
		lineIndent := len(line) - len(trimmed)
		info := strings.TrimLeft(trimmed, "`")
		ticks := trimmed[:len(trimmed)-len(info)]

		if fence == "" {
			// ```inline code``` on its own line is not a fence
			if len(ticks) >= 3 && !strings.Contains(info, "`") {
				fence, indent, block = ticks, lineIndent, nil
			}
			continue
		}

		if strings.HasPrefix(ticks, fence) && lineIndent <= indent+3 && strings.TrimSpace(info) == "" {
			lastBlock, fence = block, ""
			continue
		}

		block = append(block, line[min(lineIndent, indent):])
	}

	return strings.Join(lastBlock, "\n")
}
