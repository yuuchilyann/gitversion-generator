package main

import (
	"flag"
	"fmt"
	"os"
	"strings"

	"gitversion-generator/internal/gitanalyzer"
	"gitversion-generator/internal/llm"
	"gitversion-generator/internal/releaseout"
)

func main() {
	repoFlag := flag.String("repo", "", "target git repository path")
	groupByFlag := flag.String("group-by", "day", "group commits for summary input: day|month")
	outputFormatFlag := flag.String("format", "markdown", "release notes output format: markdown|json")
	outputPathFlag := flag.String("output", "", "write release notes to file path")
	flag.Parse()

	analyzer := &gitanalyzer.Analyzer{}
	repoPath, err := analyzer.ResolveRepoPath(*repoFlag, os.Stdin, os.Stdout)
	if err != nil {
		fmt.Fprintf(os.Stderr, "resolve repo failed: %v\n", err)
		os.Exit(1)
	}

	result, err := analyzer.AnalyzeRepo(repoPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "analyze repo failed: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("Repo: %s\n", result.RepoPath)
	if result.BaseTag != "" {
		fmt.Printf("Range: %s..HEAD\n", result.BaseTag)
	} else {
		fmt.Println("Range: all commits (no tag found)")
	}
	fmt.Printf("Commits analyzed: %d\n", len(result.Commits))
	for i, commit := range result.Commits {
		if i >= 10 {
			fmt.Printf("... (%d more)\n", len(result.Commits)-10)
			break
		}
		fmt.Printf("- %s %s %s\n", commit.Hash[:7], commit.Date, commit.Subject)
	}

	configPath, err := llm.DefaultConfigPath()
	if err != nil {
		fmt.Fprintf(os.Stderr, "resolve llm config path failed: %v\n", err)
		os.Exit(1)
	}

	cfg, err := llm.LoadOrPromptConfig(configPath, os.Stdin, os.Stdout)
	if err != nil {
		fmt.Fprintf(os.Stderr, "load llm config failed: %v\n", err)
		os.Exit(1)
	}

	provider := llm.NewHTTPProvider(cfg, nil)
	fmt.Println("\n正在分組並傳送資料給 LLM...")
	summary, err := provider.Summarize(result.Commits, llm.SummarizeOptions{
		GroupBy: *groupByFlag,
		OnProgress: func(current, total int, period string) {
			width := 20
			done := int(float64(current) / float64(total) * float64(width))
			if done < 0 {
				done = 0
			}
			if done > width {
				done = width
			}
			bar := strings.Repeat("=", done) + strings.Repeat(" ", width-done)
			fmt.Printf("\rLLM 處理進度 [%s] %d/%d (%s)", bar, current, total, period)
			if current == total {
				fmt.Println()
			}
		},
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "llm summarize failed: %v\n", err)
		os.Exit(1)
	}

	outputText, err := releaseout.Build(summary, result.Commits, *groupByFlag, *outputFormatFlag)
	if err != nil {
		fmt.Fprintf(os.Stderr, "format release notes failed: %v\n", err)
		os.Exit(1)
	}

	if *outputPathFlag != "" {
		if err := os.WriteFile(*outputPathFlag, []byte(outputText), 0o644); err != nil {
			fmt.Fprintf(os.Stderr, "write output failed: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("\nRelease Notes written: %s\n", *outputPathFlag)
		return
	}

	fmt.Println("\nGenerated Release Notes:")
	fmt.Println(outputText)
}
