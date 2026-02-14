package llm

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"gitversion-generator/internal/gitanalyzer"
)

func TestHTTPProviderSummarize(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Fatalf("unexpected method: %s", r.Method)
		}
		if r.URL.Path != "/v1/chat/completions" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer secret" {
			t.Fatalf("unexpected auth header: %s", got)
		}

		body, _ := io.ReadAll(r.Body)
		var payload map[string]any
		_ = json.Unmarshal(body, &payload)
		prompt := extractPrompt(payload)
		if !strings.Contains(prompt, "abc1234 2026-02-13 10:20:30 feat: add export") {
			t.Fatalf("prompt missing expected line: %s", prompt)
		}

		_, _ = w.Write([]byte(`{"response":"- 新功能：新增匯出\n- 修復：無"}`))
	}))
	defer server.Close()

	provider := NewHTTPProvider(Config{
		PostURL: server.URL,
		Model:   "m1",
		APIKey:  "secret",
	}, server.Client())

	summary, err := provider.Summarize([]gitanalyzer.Commit{
		{
			Hash:    "abc1234",
			Date:    "2026-02-13 10:20:30",
			Subject: "feat: add export",
		},
	}, SummarizeOptions{GroupBy: "day"})
	if err != nil {
		t.Fatalf("Summarize error: %v", err)
	}
	if !strings.Contains(summary, "新功能") {
		t.Fatalf("unexpected summary: %s", summary)
	}
}

func TestBuildPromptForPeriod(t *testing.T) {
	prompt := buildPromptForPeriod("2026-02", []gitanalyzer.Commit{
		{Hash: "a1", Date: "2026-02-13 10:20:30", Subject: "feat: a"},
		{Hash: "a2", Date: "2026-02-01 08:00:00", Subject: "fix: b"},
	}, "month")

	if !strings.Contains(prompt, "輸入分組粒度：month") {
		t.Fatalf("missing month marker: %s", prompt)
	}
	if !strings.Contains(prompt, "期間：2026-02") {
		t.Fatalf("missing period marker: %s", prompt)
	}
}

func TestGroupCommitsByPeriodMonth(t *testing.T) {
	grouped := groupCommitsByPeriod([]gitanalyzer.Commit{
		{Hash: "a1", Date: "2026-02-13 10:20:30"},
		{Hash: "a2", Date: "2026-02-01 08:00:00"},
		{Hash: "b1", Date: "2026-01-31 07:00:00"},
	}, "month")
	if len(grouped["2026-02"]) != 2 || len(grouped["2026-01"]) != 1 {
		t.Fatalf("unexpected grouping result: %+v", grouped)
	}
}

func extractPrompt(payload map[string]any) string {
	if prompt, ok := payload["prompt"].(string); ok {
		return prompt
	}
	messages, ok := payload["messages"].([]any)
	if !ok || len(messages) == 0 {
		return ""
	}
	first, ok := messages[0].(map[string]any)
	if !ok {
		return ""
	}
	content, _ := first["content"].(string)
	return content
}
