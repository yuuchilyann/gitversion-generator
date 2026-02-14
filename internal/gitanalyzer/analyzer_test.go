package gitanalyzer

import "testing"

func TestParseCommits(t *testing.T) {
	raw := "abc123\x1fayu\x1f2026-01-01\x1ffeat: add login\x1fdetail\x1e"
	commits := parseCommits(raw)
	if len(commits) != 1 {
		t.Fatalf("expected 1 commit, got %d", len(commits))
	}
	if commits[0].Hash != "abc123" || commits[0].Subject != "feat: add login" {
		t.Fatalf("unexpected commit parse result: %+v", commits[0])
	}
}

func TestRedactSensitive(t *testing.T) {
	input := "api_key=12345 and Bearer abcdefghijklmnop and https://internal.example.com/path"
	output := redactSensitive(input)
	if output == input {
		t.Fatal("expected sensitive text to be redacted")
	}
	if output != "[REDACTED] and [REDACTED] and [REDACTED]" {
		t.Fatalf("unexpected redaction output: %s", output)
	}
}
