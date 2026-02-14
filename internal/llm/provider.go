package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"gitversion-generator/internal/gitanalyzer"
)

type Provider interface {
	Summarize(commits []gitanalyzer.Commit, options SummarizeOptions) (string, error)
}

type SummarizeOptions struct {
	GroupBy   string
	OnProgress func(current, total int, period string)
}

type HTTPProvider struct {
	config Config
	client *http.Client
}

func NewHTTPProvider(cfg Config, client *http.Client) *HTTPProvider {
	if client == nil {
		timeoutSec := cfg.RequestTimeoutSec
		if timeoutSec <= 0 {
			timeoutSec = 120
		}
		client = &http.Client{Timeout: time.Duration(timeoutSec) * time.Second}
	}
	return &HTTPProvider{config: cfg, client: client}
}

func (p *HTTPProvider) Summarize(commits []gitanalyzer.Commit, options SummarizeOptions) (string, error) {
	groupBy := normalizeGroupBy(options.GroupBy)
	grouped := groupCommitsByPeriod(commits, groupBy)
	periods := make([]string, 0, len(grouped))
	for period := range grouped {
		periods = append(periods, period)
	}
	sort.Sort(sort.Reverse(sort.StringSlice(periods)))

	endpoint := normalizeEndpointURL(p.config.PostURL)
	sections := make([]string, 0, len(periods))
	for i, period := range periods {
		prompt := buildPromptForPeriod(period, grouped[period], groupBy)
		section, err := p.requestSummary(endpoint, prompt)
		if err != nil {
			return "", err
		}
		sections = append(sections, formatSection(period, section))
		if options.OnProgress != nil {
			options.OnProgress(i+1, len(periods), period)
		}
	}
	return strings.Join(sections, "\n\n"), nil
}

func (p *HTTPProvider) requestSummary(endpoint, prompt string) (string, error) {
	reqBody := buildRequestBody(endpoint, p.config.Model, prompt)

	payload, err := json.Marshal(reqBody)
	if err != nil {
		return "", err
	}

	maxAttempts := 3
	for attempt := 1; attempt <= maxAttempts; attempt++ {
		req, reqErr := http.NewRequest(http.MethodPost, endpoint, bytes.NewReader(payload))
		if reqErr != nil {
			return "", reqErr
		}
		req.Header.Set("Content-Type", "application/json")
		if strings.TrimSpace(p.config.APIKey) != "" {
			req.Header.Set("Authorization", "Bearer "+p.config.APIKey)
		}

		resp, doErr := p.client.Do(req)
		if doErr != nil {
			if isTimeoutError(doErr) && attempt < maxAttempts {
				time.Sleep(time.Duration(attempt) * time.Second)
				continue
			}
			if isTimeoutError(doErr) {
				return "", fmt.Errorf("llm request timeout after %d seconds", int(p.client.Timeout.Seconds()))
			}
			return "", doErr
		}

		body, readErr := io.ReadAll(resp.Body)
		resp.Body.Close()
		if readErr != nil {
			return "", readErr
		}
		if resp.StatusCode >= 400 {
			return "", fmt.Errorf("llm http %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
		}

		text, parseErr := parseLLMText(body)
		if parseErr != nil {
			return "", parseErr
		}
		if strings.TrimSpace(text) != "" {
			return strings.TrimSpace(text), nil
		}
		return "", fmt.Errorf("empty llm response")
	}
	return "", fmt.Errorf("llm request failed")
}

func buildRequestBody(endpoint, model, prompt string) map[string]any {
	if strings.Contains(strings.ToLower(endpoint), "/chat/completions") {
		return map[string]any{
			"model": model,
			"messages": []map[string]string{
				{"role": "user", "content": prompt},
			},
			"stream": false,
		}
	}
	return map[string]any{
		"model":  model,
		"prompt": prompt,
		"stream": false,
	}
}

func normalizeEndpointURL(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return raw
	}
	parsed, err := url.Parse(raw)
	if err != nil {
		return raw
	}
	path := strings.ToLower(strings.TrimSpace(parsed.Path))
	if strings.Contains(path, "/chat/completions") || strings.Contains(path, "/api/generate") {
		return raw
	}
	if path == "" || path == "/" {
		parsed.Path = "/v1/chat/completions"
		return parsed.String()
	}
	if path == "/v1" || path == "/v1/" {
		parsed.Path = "/v1/chat/completions"
		return parsed.String()
	}
	return raw
}

func buildPromptForPeriod(period string, commits []gitanalyzer.Commit, groupBy string) string {
	var b strings.Builder
	b.WriteString("請根據以下 Git commit 條目，產生使用者可讀的版本更新資訊（臺灣繁體中文）。\n")
	b.WriteString("需求：\n")
	b.WriteString("1. 僅保留新功能與功能修復重點。\n")
	b.WriteString("2. 移除技術細節、內部代碼名、敏感資訊。\n")
	b.WriteString("3. 請只輸出此期間的內容，格式為：### 新功能、### 修復項目。\n")
	b.WriteString("4. 若資訊不足，不要臆測。\n")
	b.WriteString("5. 僅使用提供資料，勿補充未提供資訊。\n\n")
	b.WriteString(fmt.Sprintf("輸入分組粒度：%s\n", normalizeGroupBy(groupBy)))
	b.WriteString(fmt.Sprintf("期間：%s\n", period))
	b.WriteString("Commit 條目：\n")
	for _, c := range commits {
		b.WriteString("- ")
		b.WriteString(c.Hash)
		b.WriteString(" ")
		b.WriteString(c.Date)
		b.WriteString(" ")
		b.WriteString(strings.TrimSpace(c.Subject))
		b.WriteString("\n")
	}
	return b.String()
}

func normalizeGroupBy(groupBy string) string {
	groupBy = strings.ToLower(strings.TrimSpace(groupBy))
	if groupBy == "month" {
		return "month"
	}
	return "day"
}

func groupCommitsByPeriod(commits []gitanalyzer.Commit, groupBy string) map[string][]gitanalyzer.Commit {
	groupBy = normalizeGroupBy(groupBy)
	grouped := make(map[string][]gitanalyzer.Commit)
	for _, commit := range commits {
		period := extractPeriod(commit.Date, groupBy)
		grouped[period] = append(grouped[period], commit)
	}
	return grouped
}

func extractPeriod(dateTime, groupBy string) string {
	dateTime = strings.TrimSpace(dateTime)
	if len(dateTime) >= 10 {
		if normalizeGroupBy(groupBy) == "month" && len(dateTime) >= 7 {
			return dateTime[:7]
		}
		return dateTime[:10]
	}
	if dateTime == "" {
		return "unknown"
	}
	return dateTime
}

func parseLLMText(body []byte) (string, error) {
	var parsed struct {
		Response string `json:"response"`
		Choices  []struct {
			Text    string `json:"text"`
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return "", err
	}
	if strings.TrimSpace(parsed.Response) != "" {
		return strings.TrimSpace(parsed.Response), nil
	}
	if len(parsed.Choices) > 0 {
		if strings.TrimSpace(parsed.Choices[0].Message.Content) != "" {
			return strings.TrimSpace(parsed.Choices[0].Message.Content), nil
		}
		if strings.TrimSpace(parsed.Choices[0].Text) != "" {
			return strings.TrimSpace(parsed.Choices[0].Text), nil
		}
	}
	return "", nil
}

func isTimeoutError(err error) bool {
	var netErr net.Error
	return errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &netErr) && netErr.Timeout())
}

func formatSection(period, section string) string {
	trimmed := strings.TrimSpace(section)
	if trimmed == "" {
		trimmed = "### 新功能\n- 無\n\n### 修復項目\n- 無"
	}
	return fmt.Sprintf("## %s\n%s", period, trimmed)
}
