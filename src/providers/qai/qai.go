package qai

import (
	"crypto/md5"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/aandrew-me/tgpt/v2/src/client"
	"github.com/aandrew-me/tgpt/v2/src/structs"
	http "github.com/bogdanfinn/fhttp"
)

const (
	b64Cuid   = "NzczYWRiNmM1NTFiNDg4MTI3ZDBiZGNkNDA5NWQ4ZjY0NTY0ZjZkNg=="
	b64Tok = "dEltNXl2NmFsYw=="
	prefix    = "8&%d*"
	endpoint  = "https://us.questionai.com/mathai/chat/askstream"
)

func decodeB64(s string) string {
	b, _ := base64.StdEncoding.DecodeString(s)
	return string(b)
}

var (
	defaultCuid   = decodeB64(b64Cuid)
	defaultSecret = decodeB64(b64Tok)
)

type StreamChunk struct {
	ErrNo  int    `json:"errNo"`
	ErrMsg string `json:"errMsg"`
	Text   string `json:"text"`
}

func md5Hex(data string) string {
	h := md5.Sum([]byte(data))
	return hex.EncodeToString(h[:])
}

func randomHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func CalculateSign(params map[string]string, secret string) string {
	paramList := make([]string, 0, len(params))
	for k, v := range params {
		paramList = append(paramList, k+"="+v)
	}
	sort.Strings(paramList)
	joined := strings.Join(paramList, "")

	b64 := base64.StdEncoding.EncodeToString([]byte(joined))
	secretMd5 := md5Hex(secret)
	cat := fmt.Sprintf("%s[%s]@%s", prefix, secretMd5, b64)
	return md5Hex(cat)
}

func NewRequest(input string, params structs.Params) (*http.Response, error) {
	client, err := client.NewClient()
	if err != nil {
		return nil, fmt.Errorf("failed to create http client: %w", err)
	}

	cuid := defaultCuid
	secret := defaultSecret

	nowSec := strconv.FormatInt(time.Now().Unix(), 10)
	localMsgId := randomHex(16)

	fullContent := input
	if len(params.PrevMessages) > 0 || params.SystemPrompt != "" {
		var sb strings.Builder
		if params.SystemPrompt != "" {
			sb.WriteString(params.SystemPrompt)
			sb.WriteString("\n\n")
		}
		for _, prev := range params.PrevMessages {
			if m, ok := prev.(structs.DefaultMessage); ok {
				sb.WriteString(m.Role)
				sb.WriteString(": ")
				sb.WriteString(m.Content)
				sb.WriteString("\n")
			}
		}
		sb.WriteString("user: ")
		sb.WriteString(input)
		fullContent = sb.String()
	}

	formMap := map[string]string{
		"_t_":         nowSec,
		"appId":       "aihomework",
		"content":     fullContent,
		"cuid":        cuid,
		"localMsgId":  localMsgId,
		"msgCategory": "200",
		"presetId":    "91",
		"vc":          "995",
		"vcname":      "3.8.0",
	}

	formMap["sign"] = CalculateSign(formMap, secret)

	formData := url.Values{}
	for k, v := range formMap {
		formData.Set(k, v)
	}

	req, err := http.NewRequest("POST", endpoint, strings.NewReader(formData.Encode()))
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("User-Agent", "okhttp/4.11.0")
	req.Header.Set("Accept", "text/event-stream")

	return client.Do(req)
}

func GetMainText(line string) string {
	if len(line) < 6 || !strings.HasPrefix(line, "data:") {
		return ""
	}
	raw := strings.TrimSpace(line[5:])
	if raw == "" || raw == "{}" {
		return ""
	}

	var data StreamChunk
	if err := json.Unmarshal([]byte(raw), &data); err != nil {
		return ""
	}

	if data.ErrNo != 0 && data.ErrMsg != "" && data.ErrMsg != "succ" {
		return fmt.Sprintf("\nQAI Error: %s\n", data.ErrMsg)
	}

	return data.Text
}
