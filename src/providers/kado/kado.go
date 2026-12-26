package kado

import (
	"cmp"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/aandrew-me/tgpt/v2/src/providers/openai"
	"github.com/aandrew-me/tgpt/v2/src/structs"
	http "github.com/bogdanfinn/fhttp"
	"github.com/google/uuid"
)

func NewRequest(input string, params structs.Params) (*http.Response, error) {
	params.ApiKey = cmp.Or(params.ApiKey, os.Getenv("KADO_API_KEY"), os.Getenv("AI_API_KEY"))
	if params.ApiKey == "" {
		return nil, errors.New("Kado requires an API key via --key, KADO_API_KEY, or AI_API_KEY")
	}
	id, err := safetyIdentifier()
	if err != nil {
		return nil, fmt.Errorf("load or create Kado user ID: %w (or set KADO_SAFETY_IDENTIFIER)", err)
	}

	params.ApiModel = cmp.Or(params.ApiModel, os.Getenv("KADO_MODEL"), "kado")
	params.Url = cmp.Or(params.Url, "https://api.kado.so/v1/chat/completions")
	return openai.ChatCompletion(input, params, id)
}

func safetyIdentifier() (string, error) {
	if id := strings.TrimSpace(os.Getenv("KADO_SAFETY_IDENTIFIER")); id != "" {
		return id, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return loadOrCreateID(filepath.Join(home, ".config", "tgpt", "kado-user-id"))
}

func loadOrCreateID(path string) (string, error) {
	if id, err := readID(path); !errors.Is(err, os.ErrNotExist) {
		return id, err
	}

	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return "", err
	}
	id, err := uuid.NewRandom()
	if err != nil {
		return "", err
	}
	file, err := os.CreateTemp(dir, ".kado-user-id-*")
	if err != nil {
		return "", err
	}
	defer os.Remove(file.Name())
	_, writeErr := file.WriteString(id.String() + "\n")
	if err := errors.Join(writeErr, file.Close()); err != nil {
		return "", err
	}

	// Publish the complete ID without replacing one saved by another invocation.
	if err := publishID(file.Name(), path); errors.Is(err, os.ErrExist) {
		return readID(path)
	} else if err != nil {
		return "", err
	}
	return id.String(), nil
}

func readID(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	id, err := uuid.Parse(strings.TrimSpace(string(data)))
	if err != nil {
		return "", fmt.Errorf("invalid UUID in %s: %w", path, err)
	}
	return id.String(), nil
}
