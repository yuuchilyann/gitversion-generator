package releaseout

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"gitversion-generator/internal/gitanalyzer"
)

func Build(summary string, commits []gitanalyzer.Commit, groupBy, format string) (string, error) {
	format = strings.ToLower(strings.TrimSpace(format))
	if format == "" {
		format = "markdown"
	}

	periods := collectPeriods(commits, groupBy)
	switch format {
	case "markdown", "md":
		return buildMarkdown(summary, len(commits), periods), nil
	case "json":
		return buildJSON(summary, len(commits), normalizeGroupBy(groupBy), periods)
	default:
		return "", fmt.Errorf("unsupported output format: %s", format)
	}
}

func buildMarkdown(summary string, commitCount int, periods []string) string {
	var b strings.Builder
	b.WriteString("# Release Notes\n\n")
	b.WriteString(fmt.Sprintf("- 產生時間: %s\n", time.Now().Format("2006-01-02 15:04:05")))
	b.WriteString(fmt.Sprintf("- Commit 數量: %d\n", commitCount))
	if len(periods) > 0 {
		b.WriteString(fmt.Sprintf("- 涵蓋期間: %s\n", strings.Join(periods, ", ")))
	}
	b.WriteString("\n")
	b.WriteString(strings.TrimSpace(summary))
	b.WriteString("\n")
	return b.String()
}

func buildJSON(summary string, commitCount int, groupBy string, periods []string) (string, error) {
	payload := map[string]any{
		"generated_at":  time.Now().Format(time.RFC3339),
		"group_by":      groupBy,
		"commit_count":  commitCount,
		"periods":       periods,
		"release_notes": strings.TrimSpace(summary),
	}
	out, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return "", err
	}
	return string(out), nil
}

func collectPeriods(commits []gitanalyzer.Commit, groupBy string) []string {
	groupBy = normalizeGroupBy(groupBy)
	uniq := map[string]struct{}{}
	for _, commit := range commits {
		period := extractPeriod(commit.Date, groupBy)
		uniq[period] = struct{}{}
	}
	periods := make([]string, 0, len(uniq))
	for p := range uniq {
		periods = append(periods, p)
	}
	sort.Sort(sort.Reverse(sort.StringSlice(periods)))
	return periods
}

func normalizeGroupBy(groupBy string) string {
	groupBy = strings.ToLower(strings.TrimSpace(groupBy))
	if groupBy == "month" {
		return "month"
	}
	return "day"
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
