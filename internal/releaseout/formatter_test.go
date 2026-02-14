package releaseout

import (
	"strings"
	"testing"

	"gitversion-generator/internal/gitanalyzer"
)

func TestBuildMarkdown(t *testing.T) {
	out, err := Build("## 2026-02-13\n### 新功能\n- A", []gitanalyzer.Commit{
		{Date: "2026-02-13 10:20:30"},
	}, "day", "markdown")
	if err != nil {
		t.Fatalf("Build error: %v", err)
	}
	if !strings.Contains(out, "# Release Notes") || !strings.Contains(out, "涵蓋期間: 2026-02-13") {
		t.Fatalf("unexpected markdown output: %s", out)
	}
}

func TestBuildJSON(t *testing.T) {
	out, err := Build("text", []gitanalyzer.Commit{
		{Date: "2026-02-13 10:20:30"},
		{Date: "2026-02-11 10:20:30"},
	}, "month", "json")
	if err != nil {
		t.Fatalf("Build error: %v", err)
	}
	if !strings.Contains(out, `"group_by": "month"`) || !strings.Contains(out, `"periods":`) {
		t.Fatalf("unexpected json output: %s", out)
	}
}
