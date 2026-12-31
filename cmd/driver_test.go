package cmd

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/havluma/maren/internal/config"
)

func addConfig(t *testing.T, extra string) {
	t.Helper()
	p := filepath.Join(config.Home(), "config.toml")
	b, _ := os.ReadFile(p)
	if err := os.WriteFile(p, []byte(extra+"\n"+string(b)), 0o644); err != nil {
		t.Fatal(err)
	}
}

// anthropicSSE is a Messages API answer of text.
func anthropicSSE(text string) string {
	b, _ := json.Marshal(text)
	return `data: {"type":"message_start","message":{"usage":{"input_tokens":10,"output_tokens":1}}}

data: {"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}

data: {"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":` + string(b) + `}}

data: {"type":"content_block_stop","index":0}

data: {"type":"message_delta","delta":{"stop_reason":"end_turn"},"usage":{"output_tokens":5}}

data: {"type":"message_stop"}

`
}
