package gitanalyzer

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

type Commit struct {
	Hash    string
	Author  string
	Date    string
	Subject string
	Body    string
}

type AnalysisResult struct {
	RepoPath string
	BaseTag  string
	Commits  []Commit
}

type Analyzer struct{}

func (a *Analyzer) ResolveRepoPath(initialPath string, in io.Reader, out io.Writer) (string, error) {
	if initialPath != "" {
		return a.validateRepoPath(initialPath)
	}

	cwd, err := os.Getwd()
	if err != nil {
		return "", err
	}

	if repoPath, err := a.validateRepoPath(cwd); err == nil {
		return repoPath, nil
	}

	reader := bufio.NewReader(in)
	for {
		fmt.Fprint(out, "找不到目前目錄的 Git 專案，請貼上目標專案路徑: ")
		line, readErr := reader.ReadString('\n')
		if readErr != nil && !errors.Is(readErr, io.EOF) {
			return "", readErr
		}

		line = strings.TrimSpace(line)
		if line == "" {
			if errors.Is(readErr, io.EOF) {
				return "", errors.New("empty path input")
			}
			fmt.Fprintln(out, "路徑不可為空，請重新輸入。")
			continue
		}

		repoPath, validErr := a.validateRepoPath(line)
		if validErr != nil {
			fmt.Fprintf(out, "路徑驗證失敗: %v\n", validErr)
			if errors.Is(readErr, io.EOF) {
				return "", validErr
			}
			continue
		}
		return repoPath, nil
	}
}

func (a *Analyzer) AnalyzeRepo(repoPath string) (*AnalysisResult, error) {
	repoPath, err := a.validateRepoPath(repoPath)
	if err != nil {
		return nil, err
	}

	baseTag, _ := runGit(repoPath, "describe", "--tags", "--abbrev=0")
	baseTag = strings.TrimSpace(baseTag)

	rangeArg := "HEAD"
	if baseTag != "" {
		rangeArg = fmt.Sprintf("%s..HEAD", baseTag)
	}

	logOutput, err := runGit(repoPath, "log", rangeArg, "--date=format-local:%Y-%m-%d %H:%M:%S", "--pretty=format:%H%x1f%an%x1f%ad%x1f%s%x1f%b%x1e")
	if err != nil {
		return nil, err
	}

	commits := parseCommits(logOutput)
	for i := range commits {
		commits[i].Subject = redactSensitive(commits[i].Subject)
		commits[i].Body = redactSensitive(commits[i].Body)
	}

	return &AnalysisResult{
		RepoPath: repoPath,
		BaseTag:  baseTag,
		Commits:  commits,
	}, nil
}

func (a *Analyzer) validateRepoPath(path string) (string, error) {
	absPath, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}

	info, err := os.Stat(absPath)
	if err != nil {
		return "", err
	}
	if !info.IsDir() {
		return "", fmt.Errorf("not a directory: %s", absPath)
	}

	if _, err = runGit(absPath, "rev-parse", "--is-inside-work-tree"); err != nil {
		return "", fmt.Errorf("not a git repository: %s", absPath)
	}

	return absPath, nil
}

func runGit(repoPath string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = repoPath
	var out bytes.Buffer
	var stderr bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if stderr.Len() > 0 {
			return "", fmt.Errorf("%w: %s", err, strings.TrimSpace(stderr.String()))
		}
		return "", err
	}
	return out.String(), nil
}

func parseCommits(raw string) []Commit {
	entries := strings.Split(raw, "\x1e")
	commits := make([]Commit, 0, len(entries))
	for _, entry := range entries {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		parts := strings.Split(entry, "\x1f")
		if len(parts) < 5 {
			continue
		}
		commits = append(commits, Commit{
			Hash:    strings.TrimSpace(parts[0]),
			Author:  strings.TrimSpace(parts[1]),
			Date:    strings.TrimSpace(parts[2]),
			Subject: strings.TrimSpace(parts[3]),
			Body:    strings.TrimSpace(parts[4]),
		})
	}
	return commits
}

var sensitivePatterns = []*regexp.Regexp{
	regexp.MustCompile(`(?i)\b(api[-_ ]?key|token|secret|password)\b\s*[:=]\s*[^\s,;]+`),
	regexp.MustCompile(`(?i)\bbearer\s+[a-z0-9\-\._~\+\/]+=*`),
	regexp.MustCompile(`\bghp_[A-Za-z0-9]{20,}\b`),
	regexp.MustCompile(`\bhttps?://[^\s]+`),
}

func redactSensitive(input string) string {
	output := input
	for _, pattern := range sensitivePatterns {
		output = pattern.ReplaceAllString(output, "[REDACTED]")
	}
	return output
}
